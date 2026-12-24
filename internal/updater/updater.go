package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"jianli/internal/netutil"
)

const (
	RepoOwner         = "w-silence-w"
	RepoName          = "simple-calendar"
	LatestReleaseAPI  = "https://api.github.com/repos/w-silence-w/simple-calendar/releases/latest"
	ReleasesPageURL   = "https://github.com/w-silence-w/simple-calendar/releases"
	DefaultAssetName  = "simple-calendar-windows-amd64.exe"
	ChecksumAssetName = "SHA256SUMS.txt"

	maxAPIBodyBytes      = 512 << 10
	maxChecksumBodyBytes = 64 << 10
	maxExeBytes          = 64 << 20
	maxNotesRunes        = 4000
	defaultMinExeSize    = 512 << 10
)

type Status struct {
	State           string `json:"state"` // idle | checking | up_to_date | available | downloading | verifying | ready | restarting | error
	CurrentVersion  string `json:"currentVersion"`
	LatestVersion   string `json:"latestVersion"`
	ReleaseURL      string `json:"releaseUrl"`
	ReleaseNotes    string `json:"releaseNotes"`
	PublishedAt     string `json:"publishedAt"`
	AssetName       string `json:"assetName"`
	AssetSize       int64  `json:"assetSize"`
	DownloadURL     string `json:"downloadUrl"`
	ChecksumURL     string `json:"checksumUrl"`
	HasUpdate       bool   `json:"hasUpdate"`
	DownloadedBytes int64  `json:"downloadedBytes"`
	TotalBytes      int64  `json:"totalBytes"`
	Progress        int    `json:"progress"`
	CheckedAt       string `json:"checkedAt"`
	Error           string `json:"error"`
	CanSelfUpdate   bool   `json:"canSelfUpdate"`
	FallbackBrowser bool   `json:"fallbackBrowser"`
}

type ghRelease struct {
	TagName     string    `json:"tag_name"`
	HTMLURL     string    `json:"html_url"`
	Body        string    `json:"body"`
	PublishedAt string    `json:"published_at"`
	Draft       bool      `json:"draft"`
	Prerelease  bool      `json:"prerelease"`
	Assets      []ghAsset `json:"assets"`
}

type ghAsset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type parsedVersion struct {
	nums []int
	pre  string
}

func parseVersion(raw string) parsedVersion {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	var pre string
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		pre = s[idx+1:]
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	nums := make([]int, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			break
		}
		nums = append(nums, n)
	}
	return parsedVersion{nums: nums, pre: pre}
}

// CompareVersions compares two semver-like version strings (optional v prefix and -prerelease).
// Returns -1 if a < b, 0 if equal, +1 if a > b.
func CompareVersions(a, b string) int {
	va := parseVersion(a)
	vb := parseVersion(b)
	maxLen := len(va.nums)
	if len(vb.nums) > maxLen {
		maxLen = len(vb.nums)
	}
	for i := 0; i < maxLen; i++ {
		na, nb := 0, 0
		if i < len(va.nums) {
			na = va.nums[i]
		}
		if i < len(vb.nums) {
			nb = vb.nums[i]
		}
		if na < nb {
			return -1
		}
		if na > nb {
			return 1
		}
	}
	if va.pre == vb.pre {
		return 0
	}
	if va.pre == "" {
		return 1 // stable > prerelease
	}
	if vb.pre == "" {
		return -1
	}
	if va.pre < vb.pre {
		return -1
	}
	return 1
}

// ParseSHA256Sums parses lines formatted as "<64-hex>  <name>" or "<64-hex> *<name>".
func ParseSHA256Sums(content, targetName string) (string, bool) {
	want := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(targetName), "./"))
	if want == "" {
		return "", false
	}
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		hash := strings.ToLower(fields[0])
		if len(hash) != 64 || !isHexString(hash) {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		name = strings.TrimPrefix(name, "./")
		if strings.ToLower(name) == want {
			return hash, true
		}
	}
	return "", false
}

func isHexString(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func isArchExcluded(lowerName string) bool {
	return strings.Contains(lowerName, "arm64") || strings.Contains(lowerName, "aarch64") || strings.Contains(lowerName, "386") || strings.Contains(lowerName, "x86.")
}

// SelectAssets selects the preferred Windows amd64 executable and optional SHA256SUMS.txt asset.
func SelectAssets(assets []ghAsset) (exe *ghAsset, checksum *ghAsset) {
	var exactDefault, exactCN, archExe, anyExe *ghAsset
	for i := range assets {
		a := &assets[i]
		lower := strings.ToLower(strings.TrimSpace(a.Name))
		if lower == strings.ToLower(ChecksumAssetName) {
			checksum = a
			continue
		}
		if !strings.HasSuffix(lower, ".exe") {
			continue
		}
		switch {
		case lower == strings.ToLower(DefaultAssetName):
			exactDefault = a
		case a.Name == "简单日历.exe":
			exactCN = a
		case !isArchExcluded(lower) && (strings.Contains(lower, "amd64") || strings.Contains(lower, "x64") || strings.Contains(lower, "win64")):
			if archExe == nil {
				archExe = a
			}
		case !isArchExcluded(lower):
			if anyExe == nil {
				anyExe = a
			}
		}
	}
	switch {
	case exactDefault != nil:
		exe = exactDefault
	case exactCN != nil:
		exe = exactCN
	case archExe != nil:
		exe = archExe
	default:
		exe = anyExe
	}
	return exe, checksum
}

// IsAllowedDownloadURL restricts auto-updater requests to official GitHub HTTPS origins.
func IsAllowedDownloadURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || !strings.EqualFold(u.Scheme, "https") {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "github.com" || strings.HasSuffix(host, ".github.com") || strings.HasSuffix(host, ".githubusercontent.com")
}

func truncateRunes(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	rs := []rune(s)
	return string(rs[:maxRunes]) + "\n…"
}

func isPEFile(path string, minSize int64) error {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	if fi.Size() < minSize {
		return fmt.Errorf("下载文件体积异常（%d 字节），已取消替换", fi.Size())
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	var hdr [2]byte
	if _, err := f.Read(hdr[:]); err != nil {
		return err
	}
	if hdr[0] != 'M' || hdr[1] != 'Z' {
		return errors.New("下载文件不是有效的 Windows 可执行文件")
	}
	return nil
}

func normalizeVersionText(tag string) string {
	return strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(tag), "v"), "V")
}

type Service struct {
	mu            sync.Mutex
	status        Status
	onStatus      func(Status)
	fetch         netutil.FetchFunc
	download      func(context.Context, string, string, int64, func(int64, int64)) (int, error)
	sha256File    func(string) (string, error)
	exePathFn     func() (string, error)
	launchFn      func(exePath string, oldPID int, silent bool) error
	apiURL        string
	allowAnyHost  bool
	minExeSize    int64
	busy          bool
	stagedPath    string
	stagedVer     string
	autoFailedVer string
}

func NewService(currentVersion string, onStatus func(Status)) *Service {
	cur := normalizeVersionText(currentVersion)
	return &Service{
		status: Status{
			State:          "idle",
			CurrentVersion: cur,
			ReleaseURL:     ReleasesPageURL,
		},
		onStatus:   onStatus,
		fetch:      netutil.Fetch,
		download:   netutil.DownloadToFile,
		sha256File: netutil.SHA256File,
		exePathFn:  os.Executable,
		launchFn:   launchUpdatedExe,
		apiURL:     LatestReleaseAPI,
		minExeSize: defaultMinExeSize,
	}
}

func (s *Service) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

func (s *Service) emit(st Status) {
	if s.onStatus != nil {
		s.onStatus(st)
	}
}

func (s *Service) Check(ctx context.Context, manual bool) (Status, error) {
	s.mu.Lock()
	if s.busy || s.status.State == "downloading" || s.status.State == "verifying" || s.status.State == "restarting" {
		st := s.status
		s.mu.Unlock()
		return st, nil
	}
	if !manual && s.status.State == "ready" && s.stagedPath != "" && s.stagedVer != "" {
		// Keep ready state unless a strictly newer release is found below.
	}
	prevHasUpdate := s.status.HasUpdate
	prevLatest := s.status.LatestVersion
	prevState := s.status.State
	curVer := s.status.CurrentVersion
	if manual {
		s.status.State = "checking"
		s.status.Error = ""
		s.status.FallbackBrowser = false
	}
	apiURL := s.apiURL
	fetchFn := s.fetch
	exePathFn := s.exePathFn
	allowAny := s.allowAnyHost
	s.mu.Unlock()

	code, body, err := fetchFn(ctx, apiURL, maxAPIBodyBytes)
	nowISO := time.Now().Format(time.RFC3339)
	if err != nil {
		s.mu.Lock()
		s.status.CheckedAt = nowISO
		s.status.Error = "检查更新失败：" + err.Error()
		s.status.FallbackBrowser = true
		if manual || !s.status.HasUpdate {
			s.status.State = "error"
		}
		st := s.status
		s.mu.Unlock()
		return st, err
	}

	if code == 404 {
		s.mu.Lock()
		s.status = Status{
			State:          "up_to_date",
			CurrentVersion: curVer,
			LatestVersion:  curVer,
			ReleaseURL:     ReleasesPageURL,
			CheckedAt:      nowISO,
		}
		st := s.status
		s.mu.Unlock()
		if manual || prevState != st.State {
			s.emit(st)
		}
		return st, nil
	}

	if code == 403 {
		errMsg := "GitHub API 请求频率受限，请稍后再试或点击前往下载"
		s.mu.Lock()
		s.status.CheckedAt = nowISO
		s.status.State = "error"
		s.status.Error = errMsg
		s.status.FallbackBrowser = true
		if s.status.ReleaseURL == "" {
			s.status.ReleaseURL = ReleasesPageURL
		}
		st := s.status
		s.mu.Unlock()
		return st, errors.New(errMsg)
	}

	if code != 200 {
		errMsg := fmt.Sprintf("检查更新失败 (HTTP %d)", code)
		s.mu.Lock()
		s.status.CheckedAt = nowISO
		s.status.State = "error"
		s.status.Error = errMsg
		s.status.FallbackBrowser = true
		if s.status.ReleaseURL == "" {
			s.status.ReleaseURL = ReleasesPageURL
		}
		st := s.status
		s.mu.Unlock()
		return st, errors.New(errMsg)
	}

	var rel ghRelease
	if err := json.Unmarshal(body, &rel); err != nil {
		errMsg := "解析 GitHub Release 响应失败"
		s.mu.Lock()
		s.status.CheckedAt = nowISO
		s.status.State = "error"
		s.status.Error = errMsg
		s.status.FallbackBrowser = true
		st := s.status
		s.mu.Unlock()
		return st, errors.New(errMsg)
	}

	latest := normalizeVersionText(rel.TagName)
	relURL := strings.TrimSpace(rel.HTMLURL)
	if relURL == "" {
		relURL = ReleasesPageURL
	}
	exeAsset, sumAsset := SelectAssets(rel.Assets)
	hasUpdate := !rel.Draft && !rel.Prerelease && latest != "" && CompareVersions(latest, curVer) > 0 && exeAsset != nil

	var dlURL, sumURL, assetName string
	var assetSize int64
	if exeAsset != nil {
		if allowAny || IsAllowedDownloadURL(exeAsset.BrowserDownloadURL) {
			dlURL = strings.TrimSpace(exeAsset.BrowserDownloadURL)
			assetName = exeAsset.Name
			assetSize = exeAsset.Size
		} else if hasUpdate {
			hasUpdate = false
		}
	}
	if sumAsset != nil && (allowAny || IsAllowedDownloadURL(sumAsset.BrowserDownloadURL)) {
		sumURL = strings.TrimSpace(sumAsset.BrowserDownloadURL)
	}

	canSelf := false
	if exePath, eerr := exePathFn(); eerr == nil && exePath != "" {
		canSelf = isDirWritable(filepath.Dir(exePath))
	}

	next := Status{
		State:          "up_to_date",
		CurrentVersion: curVer,
		LatestVersion:  latest,
		ReleaseURL:     relURL,
		ReleaseNotes:   truncateRunes(strings.TrimSpace(rel.Body), maxNotesRunes),
		PublishedAt:    strings.TrimSpace(rel.PublishedAt),
		AssetName:      assetName,
		AssetSize:      assetSize,
		DownloadURL:    dlURL,
		ChecksumURL:    sumURL,
		HasUpdate:      hasUpdate,
		TotalBytes:     assetSize,
		CheckedAt:      nowISO,
		CanSelfUpdate:  canSelf,
	}
	if hasUpdate {
		next.State = "available"
	}

	s.mu.Lock()
	if !manual && s.status.State == "ready" && s.stagedPath != "" && s.stagedVer != "" {
		if !next.HasUpdate || CompareVersions(next.LatestVersion, s.stagedVer) <= 0 {
			s.status.CheckedAt = nowISO
			st := s.status
			s.mu.Unlock()
			return st, nil
		}
		_ = os.Remove(s.stagedPath)
		s.stagedPath = ""
		s.stagedVer = ""
	}
	s.status = next
	s.mu.Unlock()

	if manual || (next.HasUpdate && (!prevHasUpdate || prevLatest != next.LatestVersion)) || prevState != next.State {
		s.emit(next)
	}
	return next, nil
}

func (s *Service) IsReady() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.busy && s.status.State == "ready" && s.stagedPath != "" && s.stagedVer != ""
}

func (s *Service) CanAutoStage() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.busy &&
		s.status.HasUpdate &&
		s.status.State == "available" &&
		s.status.CanSelfUpdate &&
		s.status.DownloadURL != "" &&
		s.status.LatestVersion != "" &&
		s.autoFailedVer != s.status.LatestVersion
}

func (s *Service) setError(msg string, fallback bool) Status {
	s.mu.Lock()
	s.busy = false
	s.status.State = "error"
	s.status.Error = msg
	s.status.FallbackBrowser = fallback
	st := s.status
	s.mu.Unlock()
	s.emit(st)
	return st
}

func (s *Service) StartStage(onReady func()) (Status, bool) {
	s.mu.Lock()
	if s.busy || !s.status.HasUpdate || s.status.State != "available" || !s.status.CanSelfUpdate || s.status.DownloadURL == "" || s.status.LatestVersion == "" || s.autoFailedVer == s.status.LatestVersion {
		st := s.status
		s.mu.Unlock()
		return st, false
	}
	if !s.allowAnyHost && !IsAllowedDownloadURL(s.status.DownloadURL) {
		st := s.status
		s.mu.Unlock()
		return st, false
	}
	exePathFn := s.exePathFn
	curExe, err := exePathFn()
	if err != nil || curExe == "" || !isDirWritable(filepath.Dir(curExe)) {
		st := s.status
		s.mu.Unlock()
		return st, false
	}
	targetVer := s.status.LatestVersion
	s.busy = true
	s.status.State = "downloading"
	s.status.Error = ""
	s.status.FallbackBrowser = false
	s.status.DownloadedBytes = 0
	s.status.Progress = 0
	if s.status.AssetSize > 0 {
		s.status.TotalBytes = s.status.AssetSize
	}
	st := s.status
	s.mu.Unlock()
	s.emit(st)

	go s.stage(curExe, targetVer, onReady)
	return st, true
}

func (s *Service) StartApply(onQuit func()) (Status, error) {
	s.mu.Lock()
	if s.busy || s.status.State == "downloading" || s.status.State == "verifying" || s.status.State == "restarting" {
		st := s.status
		s.mu.Unlock()
		return st, errors.New("正在更新中，请稍候")
	}
	if s.status.State == "ready" && s.stagedPath != "" {
		st := s.status
		s.mu.Unlock()
		go func() {
			_, _ = s.CommitStaged(false, onQuit)
		}()
		return st, nil
	}
	if !s.status.HasUpdate || s.status.DownloadURL == "" {
		st := s.status
		s.mu.Unlock()
		return st, errors.New("当前没有可下载的新版本")
	}
	if !s.allowAnyHost && !IsAllowedDownloadURL(s.status.DownloadURL) {
		st := s.status
		s.mu.Unlock()
		return st, errors.New("更新下载地址不受信任，请前往 Releases 页面下载")
	}
	exePathFn := s.exePathFn
	curExe, err := exePathFn()
	if err != nil || curExe == "" {
		s.mu.Unlock()
		return s.setError("无法定位当前程序路径，请点击「前往下载」手动替换", true), errors.New("cannot locate executable")
	}
	if !isDirWritable(filepath.Dir(curExe)) {
		s.mu.Unlock()
		msg := "当前程序目录无写入权限，请点击「前往下载」手动替换"
		return s.setError(msg, true), errors.New(msg)
	}

	s.busy = true
	s.status.State = "downloading"
	s.status.Error = ""
	s.status.FallbackBrowser = false
	s.status.DownloadedBytes = 0
	s.status.Progress = 0
	if s.status.AssetSize > 0 {
		s.status.TotalBytes = s.status.AssetSize
	}
	st := s.status
	s.mu.Unlock()
	s.emit(st)

	go s.apply(curExe, onQuit)
	return st, nil
}

func (s *Service) downloadAndVerify(curExe string) (string, string, bool) {
	s.mu.Lock()
	dlURL := s.status.DownloadURL
	sumURL := s.status.ChecksumURL
	assetName := s.status.AssetName
	allowAny := s.allowAnyHost
	downloadFn := s.download
	fetchFn := s.fetch
	shaFn := s.sha256File
	minSize := s.minExeSize
	s.mu.Unlock()

	newPath := curExe + ".new"
	_ = os.Remove(newPath)

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()

	var lastEmit time.Time
	lastPct := -1
	code, err := downloadFn(ctx, dlURL, newPath, maxExeBytes, func(downloaded, total int64) {
		pct := 0
		if total > 0 {
			pct = int(downloaded * 100 / total)
			if pct > 100 {
				pct = 100
			}
		}
		now := time.Now()
		shouldEmit := now.Sub(lastEmit) >= 200*time.Millisecond || (total > 0 && pct-lastPct >= 5)
		s.mu.Lock()
		s.status.DownloadedBytes = downloaded
		if total > 0 {
			s.status.TotalBytes = total
		}
		s.status.Progress = pct
		st := s.status
		s.mu.Unlock()
		if shouldEmit {
			lastEmit = now
			lastPct = pct
			s.emit(st)
		}
	})
	if err != nil {
		_ = os.Remove(newPath)
		return "", "下载更新失败：" + err.Error(), false
	}
	if code < 200 || code >= 300 {
		_ = os.Remove(newPath)
		return "", fmt.Sprintf("下载更新失败 (HTTP %d)，请点击「前往下载」", code), false
	}

	s.mu.Lock()
	s.status.State = "verifying"
	s.status.Progress = 100
	st := s.status
	s.mu.Unlock()
	s.emit(st)

	if err := isPEFile(newPath, minSize); err != nil {
		_ = os.Remove(newPath)
		return "", err.Error(), false
	}

	if sumURL != "" && (allowAny || IsAllowedDownloadURL(sumURL)) {
		sumCtx, sumCancel := context.WithTimeout(context.Background(), 15*time.Second)
		sCode, sBody, sErr := fetchFn(sumCtx, sumURL, maxChecksumBodyBytes)
		sumCancel()
		if sErr == nil && sCode == 200 {
			if expected, ok := ParseSHA256Sums(string(sBody), assetName); ok {
				actual, herr := shaFn(newPath)
				if herr != nil {
					_ = os.Remove(newPath)
					return "", "文件校验失败：" + herr.Error(), false
				}
				if !strings.EqualFold(actual, expected) {
					_ = os.Remove(newPath)
					return "", "安装包 SHA-256 校验未通过，已取消更新", false
				}
			}
		}
	}
	return newPath, "", true
}

func (s *Service) swapAndRestart(curExe, newPath string, silent bool, onQuit func()) error {
	s.mu.Lock()
	launchFn := s.launchFn
	s.mu.Unlock()

	oldPath := curExe + ".old"
	_ = os.Remove(oldPath)
	if err := os.Rename(curExe, oldPath); err != nil {
		_ = os.Remove(newPath)
		return fmt.Errorf("替换旧版本失败：%w", err)
	}
	if err := os.Rename(newPath, curExe); err != nil {
		_ = os.Rename(oldPath, curExe)
		_ = os.Remove(newPath)
		return fmt.Errorf("写入新版本失败：%w", err)
	}

	if err := launchFn(curExe, os.Getpid(), silent); err != nil {
		_ = os.Rename(curExe, newPath)
		_ = os.Rename(oldPath, curExe)
		_ = os.Remove(newPath)
		return fmt.Errorf("启动新版本失败：%w", err)
	}

	s.mu.Lock()
	s.busy = false
	s.stagedPath = ""
	s.stagedVer = ""
	s.status.State = "restarting"
	s.status.Progress = 100
	s.status.Error = ""
	st := s.status
	s.mu.Unlock()
	s.emit(st)

	time.Sleep(200 * time.Millisecond)
	if onQuit != nil {
		onQuit()
	}
	return nil
}

func (s *Service) stage(curExe, targetVer string, onReady func()) {
	newPath, _, ok := s.downloadAndVerify(curExe)
	if !ok {
		s.mu.Lock()
		s.busy = false
		s.autoFailedVer = targetVer
		s.status.State = "available"
		s.status.Error = ""
		s.status.Progress = 0
		s.status.DownloadedBytes = 0
		st := s.status
		s.mu.Unlock()
		s.emit(st)
		return
	}
	s.mu.Lock()
	s.busy = false
	s.stagedPath = newPath
	s.stagedVer = targetVer
	s.status.State = "ready"
	s.status.Progress = 100
	s.status.Error = ""
	st := s.status
	s.mu.Unlock()
	s.emit(st)

	if onReady != nil {
		onReady()
	}
}

func (s *Service) CommitStaged(silent bool, onQuit func()) (Status, error) {
	s.mu.Lock()
	if s.busy || s.status.State != "ready" || s.stagedPath == "" {
		st := s.status
		s.mu.Unlock()
		return st, errors.New("当前没有已就绪的更新包")
	}
	stagedPath := s.stagedPath
	exePathFn := s.exePathFn
	curExe, err := exePathFn()
	if err != nil || curExe == "" {
		s.stagedPath = ""
		s.stagedVer = ""
		s.status.State = "available"
		st := s.status
		s.mu.Unlock()
		s.emit(st)
		return st, errors.New("cannot locate executable")
	}
	if _, statErr := os.Stat(stagedPath); statErr != nil {
		s.stagedPath = ""
		s.stagedVer = ""
		s.status.State = "available"
		st := s.status
		s.mu.Unlock()
		s.emit(st)
		return st, statErr
	}
	s.busy = true
	s.mu.Unlock()

	if err := s.swapAndRestart(curExe, stagedPath, silent, onQuit); err != nil {
		s.mu.Lock()
		s.stagedPath = ""
		s.stagedVer = ""
		s.mu.Unlock()
		return s.setError(err.Error(), true), err
	}
	return s.Status(), nil
}

func (s *Service) apply(curExe string, onQuit func()) {
	newPath, errMsg, ok := s.downloadAndVerify(curExe)
	if !ok {
		s.setError(errMsg, true)
		return
	}
	if err := s.swapAndRestart(curExe, newPath, false, onQuit); err != nil {
		s.setError(err.Error(), true)
	}
}
