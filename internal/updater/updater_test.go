//go:build windows

package updater

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"jianli/internal/netutil"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.5.5", "1.5.5", 0},
		{"v1.5.5", "1.5.5", 0},
		{"1.5.5", "1.6.0", -1},
		{"v1.10.0", "v1.2.9", 1},
		{"1.6.0-beta.1", "1.6.0", -1},
		{"1.6.0", "1.6.0-rc.1", 1},
		{"1.6", "1.6.0", 0},
		{"1.6.8", "1.6.8.1", -1},
		{"1.6.8.1", "1.6.9", -1},
		{"2.0.0", "1.99.99", 1},
	}
	for _, tc := range cases {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestParseSHA256Sums(t *testing.T) {
	h := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	content := "# comment\n" + h + "  ./simple-calendar-windows-amd64.exe\n"
	got, ok := ParseSHA256Sums(content, "simple-calendar-windows-amd64.exe")
	if !ok || got != h {
		t.Fatalf("ParseSHA256Sums failed: got=%q ok=%v", got, ok)
	}
	contentBin := h + " *Simple-Calendar-Windows-AMD64.exe\r\n"
	if got, ok := ParseSHA256Sums(contentBin, "simple-calendar-windows-amd64.exe"); !ok || got != h {
		t.Fatalf("ParseSHA256Sums binary mode failed: got=%q ok=%v", got, ok)
	}
	if _, ok := ParseSHA256Sums(content, "other.exe"); ok {
		t.Fatal("expected not found for other.exe")
	}
}

func TestSelectAssetsAndURLCheck(t *testing.T) {
	assets := []ghAsset{
		{Name: "app-arm64.exe", BrowserDownloadURL: "https://github.com/a/b/arm64.exe"},
		{Name: "SHA256SUMS.txt", BrowserDownloadURL: "https://github.com/a/b/SHA256SUMS.txt"},
		{Name: "简单日历.exe", BrowserDownloadURL: "https://github.com/a/b/cn.exe"},
		{Name: DefaultAssetName, BrowserDownloadURL: "https://github.com/a/b/default.exe"},
	}
	exe, sum := SelectAssets(assets)
	if exe == nil || exe.Name != DefaultAssetName {
		t.Fatalf("expected %s, got %+v", DefaultAssetName, exe)
	}
	if sum == nil || sum.Name != ChecksumAssetName {
		t.Fatalf("expected %s, got %+v", ChecksumAssetName, sum)
	}

	if !IsAllowedDownloadURL("https://github.com/w-silence-w/simple-calendar/releases/download/v1.6.0/app.exe") {
		t.Fatal("expected github.com https URL allowed")
	}
	if !IsAllowedDownloadURL("https://objects.githubusercontent.com/some/path") {
		t.Fatal("expected githubusercontent.com https URL allowed")
	}
	if IsAllowedDownloadURL("http://github.com/a/b.exe") {
		t.Fatal("expected http URL rejected")
	}
	if IsAllowedDownloadURL("https://evil.example.com/a.exe") {
		t.Fatal("expected non-github host rejected")
	}
}

func TestCheckUpdateStates(t *testing.T) {
	// 200 available
	svc := NewService("1.5.5", nil)
	svc.fetch = func(_ context.Context, _ string, _ int64) (int, []byte, error) {
		b, _ := json.Marshal(ghRelease{
			TagName:     "v1.6.0",
			HTMLURL:     "https://github.com/w-silence-w/simple-calendar/releases/tag/v1.6.0",
			Body:        "新增自动更新",
			PublishedAt: "2026-12-23T00:00:00Z",
			Assets: []ghAsset{
				{Name: DefaultAssetName, Size: 1024, BrowserDownloadURL: "https://github.com/w-silence-w/simple-calendar/releases/download/v1.6.0/" + DefaultAssetName},
				{Name: ChecksumAssetName, Size: 100, BrowserDownloadURL: "https://github.com/w-silence-w/simple-calendar/releases/download/v1.6.0/" + ChecksumAssetName},
			},
		})
		return 200, b, nil
	}
	st, err := svc.Check(context.Background(), true)
	if err != nil || !st.HasUpdate || st.State != "available" || st.LatestVersion != "1.6.0" {
		t.Fatalf("expected available v1.6.0, got st=%+v err=%v", st, err)
	}

	// 200 up-to-date
	svcSame := NewService("1.6.0", nil)
	svcSame.fetch = svc.fetch
	st, err = svcSame.Check(context.Background(), true)
	if err != nil || st.HasUpdate || st.State != "up_to_date" {
		t.Fatalf("expected up_to_date, got st=%+v err=%v", st, err)
	}

	// 404 (no releases yet) treated as up_to_date without error
	svc404 := NewService("1.6.0", nil)
	svc404.fetch = func(_ context.Context, _ string, _ int64) (int, []byte, error) {
		return 404, nil, nil
	}
	st, err = svc404.Check(context.Background(), true)
	if err != nil || st.HasUpdate || st.State != "up_to_date" {
		t.Fatalf("expected 404 => up_to_date, got st=%+v err=%v", st, err)
	}

	// 403 rate limit
	svc403 := NewService("1.6.0", nil)
	svc403.fetch = func(_ context.Context, _ string, _ int64) (int, []byte, error) {
		return 403, nil, nil
	}
	st, err = svc403.Check(context.Background(), true)
	if err == nil || st.State != "error" || !st.FallbackBrowser {
		t.Fatalf("expected 403 => error+fallback, got st=%+v err=%v", st, err)
	}
}

func waitFinalState(t *testing.T, svc *Service) Status {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		st := svc.Status()
		if st.State == "restarting" || st.State == "error" {
			return st
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for apply completion, last=%+v", svc.Status())
	return Status{}
}

func TestApplyUpdateSuccessAndRollback(t *testing.T) {
	oldBytes := append([]byte("MZ"), bytes.Repeat([]byte("OLD"), 200)...)
	newBytes := append([]byte("MZ"), bytes.Repeat([]byte("NEW"), 500)...)
	sum := sha256.Sum256(newBytes)
	goodHash := hex.EncodeToString(sum[:])

	var servedSums string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api":
			b, _ := json.Marshal(ghRelease{
				TagName: "v1.6.0",
				HTMLURL: "https://github.com/w-silence-w/simple-calendar/releases/tag/v1.6.0",
				Assets: []ghAsset{
					{Name: DefaultAssetName, Size: int64(len(newBytes)), BrowserDownloadURL: "http://" + r.Host + "/app.exe"},
					{Name: ChecksumAssetName, Size: int64(len(servedSums)), BrowserDownloadURL: "http://" + r.Host + "/sums.txt"},
				},
			})
			_, _ = w.Write(b)
		case "/app.exe":
			_, _ = w.Write(newBytes)
		case "/sums.txt":
			_, _ = w.Write([]byte(servedSums))
		}
	}))
	defer srv.Close()

	// 1. Success path
	dir1 := t.TempDir()
	exe1 := filepath.Join(dir1, "简单日历.exe")
	if err := os.WriteFile(exe1, oldBytes, 0o755); err != nil {
		t.Fatal(err)
	}
	servedSums = goodHash + "  " + DefaultAssetName + "\n"

	quitCh := make(chan struct{}, 1)
	launched := false
	svc1 := NewService("1.5.5", nil)
	svc1.apiURL = srv.URL + "/api"
	svc1.allowAnyHost = true
	svc1.minExeSize = 100
	svc1.exePathFn = func() (string, error) { return exe1, nil }
	svc1.launchFn = func(path string, oldPID int, silent bool) error {
		launched = (path == exe1 && oldPID == os.Getpid() && !silent)
		return nil
	}
	if _, err := svc1.Check(context.Background(), true); err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if _, err := svc1.StartApply(func() { quitCh <- struct{}{} }); err != nil {
		t.Fatalf("StartApply failed: %v", err)
	}
	st := waitFinalState(t, svc1)
	if st.State != "restarting" || !launched {
		t.Fatalf("expected restarting+launched, got st=%+v launched=%v", st, launched)
	}
	select {
	case <-quitCh:
	case <-time.After(2 * time.Second):
		t.Fatal("expected onQuit called")
	}
	gotNew, _ := os.ReadFile(exe1)
	if !bytes.Equal(gotNew, newBytes) {
		t.Fatal("expected exe1 replaced with newBytes")
	}
	gotOld, _ := os.ReadFile(exe1 + ".old")
	if !bytes.Equal(gotOld, oldBytes) {
		t.Fatal("expected exe1.old to preserve oldBytes")
	}

	// 2. Checksum mismatch rejects and preserves original exe
	dir2 := t.TempDir()
	exe2 := filepath.Join(dir2, "简单日历.exe")
	if err := os.WriteFile(exe2, oldBytes, 0o755); err != nil {
		t.Fatal(err)
	}
	servedSums = "ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff  " + DefaultAssetName + "\n"
	svc2 := NewService("1.5.5", nil)
	svc2.apiURL = srv.URL + "/api"
	svc2.allowAnyHost = true
	svc2.minExeSize = 100
	svc2.exePathFn = func() (string, error) { return exe2, nil }
	svc2.sha256File = netutil.SHA256File
	svc2.launchFn = func(_ string, _ int, _ bool) error { t.Fatal("should not launch on bad hash"); return nil }
	_, _ = svc2.Check(context.Background(), true)
	_, _ = svc2.StartApply(nil)
	st = waitFinalState(t, svc2)
	if st.State != "error" || !st.FallbackBrowser {
		t.Fatalf("expected error on bad checksum, got %+v", st)
	}
	afterBad, _ := os.ReadFile(exe2)
	if !bytes.Equal(afterBad, oldBytes) {
		t.Fatal("expected original exe2 preserved on checksum mismatch")
	}
	if _, err := os.Stat(exe2 + ".new"); !os.IsNotExist(err) {
		t.Fatal("expected .new cleaned up on checksum mismatch")
	}

	// 3. Launch failure rolls back original exe
	dir3 := t.TempDir()
	exe3 := filepath.Join(dir3, "简单日历.exe")
	if err := os.WriteFile(exe3, oldBytes, 0o755); err != nil {
		t.Fatal(err)
	}
	servedSums = goodHash + "  " + DefaultAssetName + "\n"
	svc3 := NewService("1.5.5", nil)
	svc3.apiURL = srv.URL + "/api"
	svc3.allowAnyHost = true
	svc3.minExeSize = 100
	svc3.exePathFn = func() (string, error) { return exe3, nil }
	svc3.launchFn = func(_ string, _ int, _ bool) error { return errors.New("boom") }
	_, _ = svc3.Check(context.Background(), true)
	_, _ = svc3.StartApply(nil)
	st = waitFinalState(t, svc3)
	if st.State != "error" || !st.FallbackBrowser {
		t.Fatalf("expected error on launch failure, got %+v", st)
	}
	afterRollback, _ := os.ReadFile(exe3)
	if !bytes.Equal(afterRollback, oldBytes) {
		t.Fatal("expected original exe3 rolled back on launch failure")
	}
}

func TestStageAndCommitSilent(t *testing.T) {
	oldBytes := append([]byte("MZ"), bytes.Repeat([]byte("OLD"), 200)...)
	newBytes := append([]byte("MZ"), bytes.Repeat([]byte("NEW"), 500)...)
	sum := sha256.Sum256(newBytes)
	goodHash := hex.EncodeToString(sum[:])

	var servedSums string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api":
			b, _ := json.Marshal(ghRelease{
				TagName: "v1.6.9",
				HTMLURL: "https://github.com/w-silence-w/simple-calendar/releases/tag/v1.6.9",
				Assets: []ghAsset{
					{Name: DefaultAssetName, Size: int64(len(newBytes)), BrowserDownloadURL: "http://" + r.Host + "/app.exe"},
					{Name: ChecksumAssetName, Size: int64(len(servedSums)), BrowserDownloadURL: "http://" + r.Host + "/sums.txt"},
				},
			})
			_, _ = w.Write(b)
		case "/app.exe":
			_, _ = w.Write(newBytes)
		case "/sums.txt":
			_, _ = w.Write([]byte(servedSums))
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	exe := filepath.Join(dir, "简单日历.exe")
	if err := os.WriteFile(exe, oldBytes, 0o755); err != nil {
		t.Fatal(err)
	}
	servedSums = goodHash + "  " + DefaultAssetName + "\n"

	readyCh := make(chan struct{}, 1)
	quitCh := make(chan struct{}, 1)
	gotSilent := false
	svc := NewService("1.6.8", nil)
	svc.apiURL = srv.URL + "/api"
	svc.allowAnyHost = true
	svc.minExeSize = 100
	svc.exePathFn = func() (string, error) { return exe, nil }
	svc.launchFn = func(path string, oldPID int, silent bool) error {
		gotSilent = (path == exe && oldPID == os.Getpid() && silent)
		return nil
	}

	if _, err := svc.Check(context.Background(), false); err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if !svc.CanAutoStage() {
		t.Fatal("expected CanAutoStage() to be true")
	}
	if _, ok := svc.StartStage(func() { readyCh <- struct{}{} }); !ok {
		t.Fatal("expected StartStage to succeed")
	}
	select {
	case <-readyCh:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for stage ready")
	}
	if !svc.IsReady() {
		t.Fatalf("expected IsReady() true, state=%s", svc.Status().State)
	}
	if _, err := svc.CommitStaged(true, func() { quitCh <- struct{}{} }); err != nil {
		t.Fatalf("CommitStaged failed: %v", err)
	}
	if !gotSilent {
		t.Fatal("expected launchFn called with silent=true")
	}
	select {
	case <-quitCh:
	case <-time.After(2 * time.Second):
		t.Fatal("expected onQuit called")
	}
	after, _ := os.ReadFile(exe)
	if !bytes.Equal(after, newBytes) {
		t.Fatal("expected exe replaced with staged newBytes")
	}
}

func TestStageFailureFallsBackSilently(t *testing.T) {
	oldBytes := append([]byte("MZ"), bytes.Repeat([]byte("OLD"), 200)...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api":
			b, _ := json.Marshal(ghRelease{
				TagName: "v1.6.9",
				HTMLURL: "https://github.com/w-silence-w/simple-calendar/releases/tag/v1.6.9",
				Assets: []ghAsset{
					{Name: DefaultAssetName, Size: 500, BrowserDownloadURL: "http://" + r.Host + "/app.exe"},
				},
			})
			_, _ = w.Write(b)
		case "/app.exe":
			w.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	exe := filepath.Join(dir, "简单日历.exe")
	if err := os.WriteFile(exe, oldBytes, 0o755); err != nil {
		t.Fatal(err)
	}

	svc := NewService("1.6.8", nil)
	svc.apiURL = srv.URL + "/api"
	svc.allowAnyHost = true
	svc.minExeSize = 100
	svc.exePathFn = func() (string, error) { return exe, nil }
	_, _ = svc.Check(context.Background(), false)
	if _, ok := svc.StartStage(nil); !ok {
		t.Fatal("expected StartStage to start")
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		st := svc.Status()
		if st.State == "available" {
			if st.Error != "" {
				t.Fatalf("expected silent fallback with empty error, got %q", st.Error)
			}
			if svc.CanAutoStage() {
				t.Fatal("expected autoFailedVer to prevent retry loop on same version")
			}
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for silent fallback, got state=%s", svc.Status().State)
}
