//go:build windows

package netutil

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestFetch(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("hello-winhttp"))
		case "/missing":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("nope"))
		case "/big":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(strings.Repeat("a", 1024)))
		}
	}))
	defer srv.Close()

	status, body, err := Fetch(context.Background(), srv.URL+"/ok", 4096)
	if err != nil {
		t.Fatalf("Fetch /ok failed: %v", err)
	}
	if status != 200 || string(body) != "hello-winhttp" {
		t.Fatalf("unexpected /ok result: status=%d body=%q", status, string(body))
	}

	status, _, err = Fetch(context.Background(), srv.URL+"/missing", 4096)
	if err != nil {
		t.Fatalf("Fetch /missing failed: %v", err)
	}
	if status != 404 {
		t.Fatalf("expected 404, got %d", status)
	}

	if _, _, err := Fetch(context.Background(), srv.URL+"/big", 128); err == nil {
		t.Fatal("expected error when response exceeds maxBytes")
	}

	hx, err := RandomHex(16)
	if err != nil || len(hx) != 32 {
		t.Fatalf("RandomHex failed: len=%d err=%v", len(hx), err)
	}
}

func TestDownloadToFile(t *testing.T) {
	payload := bytes.Repeat([]byte("MZ-download-test-payload-0123456789"), 2000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redir":
			http.Redirect(w, r, "/file", http.StatusFound)
		case "/file":
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(payload)
		case "/404":
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	dest := filepath.Join(dir, "out.bin")
	var lastDown, lastTotal int64
	callbacks := 0
	code, err := DownloadToFile(context.Background(), srv.URL+"/redir", dest, 1<<20, func(downloaded, total int64) {
		lastDown = downloaded
		lastTotal = total
		callbacks++
	})
	if err != nil || code != 200 {
		t.Fatalf("DownloadToFile /redir failed: code=%d err=%v", code, err)
	}
	got, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("downloaded payload mismatch: len=%d want=%d err=%v", len(got), len(payload), err)
	}
	if callbacks == 0 || lastDown != int64(len(payload)) || lastTotal != int64(len(payload)) {
		t.Fatalf("unexpected progress: callbacks=%d lastDown=%d lastTotal=%d want=%d", callbacks, lastDown, lastTotal, len(payload))
	}

	dest404 := filepath.Join(dir, "missing.bin")
	code, err = DownloadToFile(context.Background(), srv.URL+"/404", dest404, 1<<20, nil)
	if err != nil || code != 404 {
		t.Fatalf("expected 404 nil err, got code=%d err=%v", code, err)
	}
	if _, statErr := os.Stat(dest404); !os.IsNotExist(statErr) {
		t.Fatalf("expected dest404 not created, statErr=%v", statErr)
	}

	destBig := filepath.Join(dir, "big.bin")
	if _, err := DownloadToFile(context.Background(), srv.URL+"/file", destBig, 1024, nil); err == nil {
		t.Fatal("expected error when downloaded file exceeds maxBytes")
	}
	if _, statErr := os.Stat(destBig); !os.IsNotExist(statErr) {
		t.Fatalf("expected partial destBig cleaned up, statErr=%v", statErr)
	}
}
