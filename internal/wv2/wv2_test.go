//go:build windows

package wv2

import (
	"os"
	"runtime"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestWebView3VTableLayout(t *testing.T) {
	// IUnknown (3) + ICoreWebView2 (58) + ICoreWebView2_2 (7) + ICoreWebView2_3 (5) = 73 slots
	const wantSlots = 3 + 58 + 7 + 5
	wantSize := uintptr(wantSlots) * unsafe.Sizeof(comProc(0))
	if got := unsafe.Sizeof(iCoreWebView2_3Vtbl{}); got != wantSize {
		t.Fatalf("iCoreWebView2_3Vtbl size = %d bytes, want %d (%d slots)", got, wantSize, wantSlots)
	}
}

func TestWebView19VTableLayout(t *testing.T) {
	// ICoreWebView2_3 (73) + _4.._18 (46) + get/put MemoryUsageTargetLevel (2) = 121 slots
	const wantSlots = 121
	wantSize := uintptr(wantSlots) * unsafe.Sizeof(comProc(0))
	if got := unsafe.Sizeof(iCoreWebView2_19Vtbl{}); got != wantSize {
		t.Fatalf("iCoreWebView2_19Vtbl size = %d bytes, want %d (%d slots)", got, wantSize, wantSlots)
	}
}

func testMeasureAndTrimTree(rootPID uint32, trim bool) (count int, totalWS, totalPriv uint64) {
	if rootPID == 0 {
		return 0, 0, 0
	}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0, 0, 0
	}
	defer windows.CloseHandle(snap)

	children := make(map[uint32][]uint32)
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	if err := windows.Process32First(snap, &pe); err == nil {
		for {
			children[pe.ParentProcessID] = append(children[pe.ParentProcessID], pe.ProcessID)
			if err := windows.Process32Next(snap, &pe); err != nil {
				break
			}
		}
	}

	psapi := windows.NewLazySystemDLL("psapi.dll")
	getMem := psapi.NewProc("GetProcessMemoryInfo")
	kernel32 := windows.NewLazySystemDLL("kernel32.dll")
	setWS := kernel32.NewProc("SetProcessWorkingSetSize")

	type processMemoryCountersEx struct {
		cb                         uint32
		pageFaultCount             uint32
		peakWorkingSetSize         uintptr
		workingSetSize             uintptr
		quotaPeakPagedPoolUsage    uintptr
		quotaPagedPoolUsage        uintptr
		quotaPeakNonPagedPoolUsage uintptr
		quotaNonPagedPoolUsage     uintptr
		pagefileUsage              uintptr
		peakPagefileUsage          uintptr
		privateUsage               uintptr
	}

	seen := map[uint32]struct{}{rootPID: {}}
	queue := []uint32{rootPID}
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		for _, ch := range children[pid] {
			if _, ok := seen[ch]; !ok && ch != 0 {
				seen[ch] = struct{}{}
				queue = append(queue, ch)
			}
		}
		h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
		if err != nil || h == 0 {
			continue
		}
		if trim {
			_, _, _ = setWS.Call(uintptr(h), ^uintptr(0), ^uintptr(0))
		}
		var pmc processMemoryCountersEx
		pmc.cb = uint32(unsafe.Sizeof(pmc))
		if ok, _, _ := getMem.Call(uintptr(h), uintptr(unsafe.Pointer(&pmc)), uintptr(pmc.cb)); ok != 0 {
			count++
			totalWS += uint64(pmc.workingSetSize)
			totalPriv += uint64(pmc.privateUsage)
		}
		_ = windows.CloseHandle(h)
	}
	return count, totalWS, totalPriv
}

func TestWebView2SuspendAndMemoryLive(t *testing.T) {
	if os.Getenv("JIANLI_WV2_LIVE_TEST") != "1" {
		t.Skip("set JIANLI_WV2_LIVE_TEST=1 to run live WebView2 suspend test")
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	ole32 := windows.NewLazySystemDLL("ole32.dll")
	user32 := windows.NewLazySystemDLL("user32.dll")
	kernel32 := windows.NewLazySystemDLL("kernel32.dll")
	dwmapi := windows.NewLazySystemDLL("dwmapi.dll")

	_, _, _ = ole32.NewProc("OleInitialize").Call(0)
	defer ole32.NewProc("OleUninitialize").Call()

	hInst, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	cls, _ := windows.UTF16PtrFromString("JianLiWV2LiveTestCls")
	defWndProc := user32.NewProc("DefWindowProcW")
	cb := syscall.NewCallback(func(h uintptr, m uint32, wp, lp uintptr) uintptr {
		r, _, _ := defWndProc.Call(h, uintptr(m), wp, lp)
		return r
	})

	type wndClassExW struct {
		CbSize        uint32
		Style         uint32
		LpfnWndProc   uintptr
		CbClsExtra    int32
		CbWndExtra    int32
		HInstance     uintptr
		HIcon         uintptr
		HCursor       uintptr
		HbrBackground uintptr
		LpszMenuName  *uint16
		LpszClassName *uint16
		HIconSm       uintptr
	}
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   cb,
		HInstance:     hInst,
		LpszClassName: cls,
	}
	_, _, _ = user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&wc)))

	const (
		wsPopup       = 0x80000000
		wsExToolWin   = 0x00000080
		wsExTopmost   = 0x00000008
		swShow        = 5
		swHide        = 0
		pmRemove      = 1
		wcaAccent     = 19
		accentAcrylic = 4
	)
	hwnd, _, err := user32.NewProc("CreateWindowExW").Call(
		wsExToolWin|wsExTopmost,
		uintptr(unsafe.Pointer(cls)),
		0,
		wsPopup,
		1524, 484, 396, 556,
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		t.Fatalf("CreateWindowExW failed: %v", err)
	}
	defer user32.NewProc("DestroyWindow").Call(hwnd)

	// Apply Win10 Acrylic backdrop matching app.go
	type margins struct{ L, R, T, B int32 }
	m := margins{-1, -1, -1, -1}
	_, _, _ = dwmapi.NewProc("DwmExtendFrameIntoClientArea").Call(hwnd, uintptr(unsafe.Pointer(&m)))
	type accentPolicy struct {
		State, Flags, Gradient, Anim uint32
	}
	type wcad struct {
		Attr uint32
		Data uintptr
		Size uintptr
	}
	ap := accentPolicy{State: accentAcrylic, Gradient: 0xCCF4F7F9}
	wd := wcad{Attr: wcaAccent, Data: uintptr(unsafe.Pointer(&ap)), Size: unsafe.Sizeof(ap)}
	_, _, _ = user32.NewProc("SetWindowCompositionAttribute").Call(hwnd, uintptr(unsafe.Pointer(&wd)))

	wv := New()
	var suspendDone uint32
	var suspendOK uint32
	wv.OnSuspendCompleted = func(ok bool) {
		if ok {
			atomic.StoreUint32(&suspendOK, 1)
		}
		atomic.StoreUint32(&suspendDone, 1)
	}

	userDataDir := t.TempDir()
	t.Logf("TEST_USERDATA=%s", userDataDir)
	if err := wv.Embed(hwnd, userDataDir); err != nil {
		t.Fatalf("Embed failed: %v", err)
	}
	defer wv.Close()

	if !wv.SupportsSuspend() {
		t.Fatal("expected SupportsSuspend() == true")
	}
	if !wv.SupportsMemoryTarget() {
		t.Fatal("expected SupportsMemoryTarget() == true")
	}
	browserPID := wv.BrowserProcessID()
	if browserPID == 0 {
		t.Fatal("expected BrowserProcessID() != 0")
	}
	t.Logf("BROWSER_PID=%d", browserPID)

	wv.SetBackgroundColor(0, 0, 0, 0)
	wv.ConfigureSettings(false)
	_, _, _ = user32.NewProc("ShowWindow").Call(hwnd, swShow)
	wv.Show()
	wv.Resize()

	// Write a real temp HTML file (avoiding data: URL '#' fragment truncation)
	htmlPath := userDataDir + `\test.html`
	htmlContent := `<!doctype html><html><body style="margin:0;background:rgba(248,247,244,0.48);font-family:'Segoe UI','Microsoft YaHei UI';display:flex;align-items:center;justify-content:center;height:100vh;"><div style="padding:22px 28px;border-radius:14px;background:rgba(47,100,232,0.88);box-shadow:0 6px 18px rgba(47,100,232,0.32);font-size:18px;font-weight:600;color:#ffffff;">Acrylic + DisableGPU OK</div></body></html>`
	if err := os.WriteFile(htmlPath, []byte(htmlContent), 0o644); err != nil {
		t.Fatalf("write test.html failed: %v", err)
	}
	wv.Navigate("file:///" + htmlPath)

	pumpFor := func(d time.Duration) {
		deadline := time.Now().Add(d)
		var msg winMsg
		peek := user32.NewProc("PeekMessageW")
		for time.Now().Before(deadline) {
			for {
				r, _, _ := peek.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, pmRemove)
				if r == 0 {
					break
				}
				_, _, _ = procTranslateMsg.Call(uintptr(unsafe.Pointer(&msg)))
				_, _, _ = procDispatchMsgW.Call(uintptr(unsafe.Pointer(&msg)))
			}
			time.Sleep(15 * time.Millisecond)
		}
	}

	pumpFor(1200 * time.Millisecond)
	if n, ws, priv := testMeasureAndTrimTree(browserPID, false); true {
		t.Logf("PHASE=ACTIVE count=%d TotalWS=%.2fMB TotalPriv=%.2fMB", n, float64(ws)/(1024*1024), float64(priv)/(1024*1024))
	}
	pumpFor(1500 * time.Millisecond)

	// Hide, switch to LOW memory target, and suspend
	_, _, _ = user32.NewProc("ShowWindow").Call(hwnd, swHide)
	wv.Hide()
	if !wv.SetMemoryUsageTargetLevel(MemoryUsageLow) {
		t.Fatal("SetMemoryUsageTargetLevel(LOW) returned false")
	}
	if lvl, ok := wv.MemoryUsageTargetLevel(); !ok || lvl != MemoryUsageLow {
		t.Fatalf("expected MemoryUsageTargetLevel == LOW (%d), got (%d, ok=%v)", MemoryUsageLow, lvl, ok)
	}
	if !wv.TrySuspend() {
		t.Fatal("TrySuspend returned false")
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && atomic.LoadUint32(&suspendDone) == 0 {
		pumpFor(50 * time.Millisecond)
	}
	if atomic.LoadUint32(&suspendOK) == 0 || !wv.IsSuspended() {
		t.Fatalf("expected suspended state after TrySuspend (done=%d ok=%d isSuspended=%v)",
			atomic.LoadUint32(&suspendDone), atomic.LoadUint32(&suspendOK), wv.IsSuspended())
	}
	if n, ws, priv := testMeasureAndTrimTree(browserPID, false); true {
		t.Logf("PHASE=SUSPENDED_BEFORE_TRIM isSuspended=%v count=%d TotalWS=%.2fMB TotalPriv=%.2fMB",
			wv.IsSuspended(), n, float64(ws)/(1024*1024), float64(priv)/(1024*1024))
	}
	pumpFor(250 * time.Millisecond)
	testMeasureAndTrimTree(browserPID, true)
	pumpFor(200 * time.Millisecond)
	if n, ws, priv := testMeasureAndTrimTree(browserPID, false); true {
		t.Logf("PHASE=SUSPENDED_AFTER_TRIM isSuspended=%v count=%d TotalWS=%.2fMB TotalPriv=%.2fMB",
			wv.IsSuspended(), n, float64(ws)/(1024*1024), float64(priv)/(1024*1024))
	}
	pumpFor(1000 * time.Millisecond)

	// Resume, restore NORMAL memory target, and re-show
	wv.Resume()
	if !wv.SetMemoryUsageTargetLevel(MemoryUsageNormal) {
		t.Fatal("SetMemoryUsageTargetLevel(NORMAL) returned false")
	}
	if lvl, ok := wv.MemoryUsageTargetLevel(); !ok || lvl != MemoryUsageNormal {
		t.Fatalf("expected MemoryUsageTargetLevel == NORMAL (%d), got (%d, ok=%v)", MemoryUsageNormal, lvl, ok)
	}
	wv.Show()
	_, _, _ = user32.NewProc("ShowWindow").Call(hwnd, swShow)
	pumpFor(300 * time.Millisecond)
	if wv.IsSuspended() {
		t.Fatal("expected IsSuspended() == false after Resume")
	}
	if n, ws, priv := testMeasureAndTrimTree(browserPID, false); true {
		t.Logf("PHASE=RESUMED isSuspended=%v count=%d TotalWS=%.2fMB TotalPriv=%.2fMB",
			wv.IsSuspended(), n, float64(ws)/(1024*1024), float64(priv)/(1024*1024))
	}
}
