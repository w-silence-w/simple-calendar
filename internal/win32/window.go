//go:build windows

package win32

import (
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"jianli/internal/store"
	"jianli/internal/wv2"
)

const (
	logicalWidth           = 396
	logicalHeightCollapsed = 556
	logicalHeightExpanded  = 692
	marginLogical          = 0
)

type AppCallbacks struct {
	GetSettings     func() store.Settings
	SaveSettings    func(store.Settings) (store.Settings, error)
	OnManualSync    func()
	OnSystemResume  func()
	OnWindowHidden  func()
	OnCleanShutdown func()
}

type AppWindow struct {
	hwnd     uintptr
	webview  *wv2.WebView
	tray     *Tray
	hook     *TaskbarHook
	cb       AppCallbacks
	dataDir  string
	debug    bool

	mu                 sync.Mutex
	settings           store.Settings
	drawerOpen         bool
	resizeWaiters      []chan struct{}
	pendingEvents      []string
	lastDeactivateHide time.Time
	lastShownDay       int
	lastLogicalHeight  int32
	suppressAutoHide   int32
	hideSeq            uint64
	quitting           bool
}

var globalApp *AppWindow

func NewAppWindow(dataDir string, debug bool, initialSettings store.Settings, cb AppCallbacks) *AppWindow {
	return &AppWindow{
		dataDir:      dataDir,
		debug:        debug,
		settings:     initialSettings,
		cb:           cb,
		lastShownDay: time.Now().Day(),
	}
}

func (a *AppWindow) HWND() uintptr {
	return a.hwnd
}

// Thread-safe post helpers callable from HTTP handlers or background goroutines.
func (a *AppWindow) PostApplySettings(s store.Settings) {
	a.mu.Lock()
	a.settings = s
	a.mu.Unlock()
	if a.hwnd != 0 {
		_, _, _ = procPostMessageW.Call(a.hwnd, WM_APP_APPLY_SETTING, 0, 0)
	}
}

func (a *AppWindow) PostHide() {
	if a.hwnd != 0 {
		_, _, _ = procPostMessageW.Call(a.hwnd, WM_APP_HIDE, 0, 0)
	}
}

func (a *AppWindow) PostQuit() {
	if a.hwnd != 0 {
		_, _, _ = procPostMessageW.Call(a.hwnd, WM_APP_QUIT, 0, 0)
	}
}

func (a *AppWindow) PostNotifyUI(eventType string) {
	a.mu.Lock()
	dup := false
	for _, ev := range a.pendingEvents {
		if ev == eventType {
			dup = true
			break
		}
	}
	if !dup {
		a.pendingEvents = append(a.pendingEvents, eventType)
	}
	a.mu.Unlock()
	if a.hwnd != 0 && a.isVisible() {
		_, _, _ = procPostMessageW.Call(a.hwnd, WM_APP_NOTIFY_UI, 0, 0)
	}
}

func (a *AppWindow) trimIdleMemory(seq uint64, browserPID uint32, delay time.Duration) {
	go func() {
		TrimProcessMemory()
		if browserPID == 0 {
			return
		}
		if delay > 0 {
			time.Sleep(delay)
		}
		if a.quitting || atomic.LoadUint64(&a.hideSeq) != seq {
			return
		}
		TrimProcessTree(browserPID)
	}()
}

func (a *AppWindow) scheduleSuspend(delay time.Duration) {
	seq := atomic.AddUint64(&a.hideSeq, 1)
	hwnd := a.hwnd
	if hwnd == 0 {
		return
	}
	time.AfterFunc(delay, func() {
		if atomic.LoadUint64(&a.hideSeq) == seq {
			_, _, _ = procPostMessageW.Call(hwnd, WM_APP_SUSPEND_WV, uintptr(seq), 0)
		}
	})
}

func (a *AppWindow) PostUpdateDayIcon(day int) {
	if a.hwnd != 0 {
		_, _, _ = procPostMessageW.Call(a.hwnd, WM_APP_UPDATE_ICON, uintptr(day), 0)
	}
}

func (a *AppWindow) SetSuppressAutoHide(suppress bool) {
	if suppress {
		atomic.AddInt32(&a.suppressAutoHide, 1)
		return
	}
	for {
		cur := atomic.LoadInt32(&a.suppressAutoHide)
		if cur <= 0 {
			return
		}
		if atomic.CompareAndSwapInt32(&a.suppressAutoHide, cur, cur-1) {
			return
		}
	}
}

func (a *AppWindow) PostRestoreFocus() {
	if a.hwnd != 0 {
		_, _, _ = procPostMessageW.Call(a.hwnd, WM_APP_RESTORE_FOCUS, 0, 0)
	}
}

func (a *AppWindow) SetDrawerOpen(open bool) {
	a.mu.Lock()
	a.drawerOpen = open
	if a.hwnd == 0 || a.quitting {
		a.mu.Unlock()
		return
	}
	done := make(chan struct{}, 1)
	a.resizeWaiters = append(a.resizeWaiters, done)
	hwnd := a.hwnd
	a.mu.Unlock()

	_, _, _ = procPostMessageW.Call(hwnd, WM_APP_DRAWER_STATE, 0, 0)
	select {
	case <-done:
	case <-time.After(150 * time.Millisecond):
	}
}

func (a *AppWindow) Run(serverURL, authToken string, startSilent bool) error {
	globalApp = a

	// Initialize COM STA for WebView2
	_, _, _ = procOleInitialize.Call(0)
	defer procOleUninitialize.Call()

	hInst, _, _ := procGetModuleHandleW.Call(0)
	cursor, _, _ := procLoadCursorW.Call(0, IDC_ARROW)
	className := utf16Ptr(WndClassName)

	wc := WNDCLASSEXW{
		CbSize:        uint32(unsafe.Sizeof(WNDCLASSEXW{})),
		Style:         CS_HREDRAW | CS_VREDRAW | CS_DROPSHADOW,
		LpfnWndProc:   syscall.NewCallback(wndProc),
		HInstance:     hInst,
		HIcon:         LoadAppIcon(32),
		HIconSm:       LoadAppIcon(SmallIconSize()),
		HCursor:       cursor,
		HbrBackground: 0,
		LpszClassName: className,
	}
	if atom, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		return fmt.Errorf("RegisterClassExW failed: %w", err)
	}

	title := utf16Ptr("简单日历")
	hwnd, _, err := procCreateWindowExW.Call(
		WS_EX_TOOLWINDOW|WS_EX_TOPMOST,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(title)),
		WS_POPUP,
		0, 0, logicalWidth, logicalHeightCollapsed,
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW failed: %w", err)
	}
	a.hwnd = hwnd

	// Apply Acrylic backdrop matching current theme
	ApplyBackdrop(hwnd, ResolveIsDark(a.settings.Theme))

	// System tray with today's day badge
	a.tray = NewTray(hwnd, time.Now().Day())

	// Taskbar clock hook & hotkey
	a.hook = NewTaskbarHook(hwnd)
	a.applyRuntimeSettings()

	// Initialize lean pure-Go WebView2 wrapper
	web := wv2.New()
	web.AcceleratorKeyCallback = func(vk uint) bool {
		if !a.debug && vk == VK_F5 {
			return true
		}
		return false
	}
	web.OnLostFocus = func() {
		if a.quitting || a.currentSettings().Pinned || atomic.LoadInt32(&a.suppressAutoHide) > 0 {
			return
		}
		if a.isVisible() && !IsForegroundOwnedBy(a.hwnd) {
			a.hide()
			a.lastDeactivateHide = time.Now()
		}
	}
	web.OnSuspendCompleted = func(ok bool) {
		if ok && !a.quitting && !a.isVisible() {
			seq := atomic.LoadUint64(&a.hideSeq)
			a.trimIdleMemory(seq, web.BrowserProcessID(), 200*time.Millisecond)
		}
	}
	a.webview = web

	if err := web.Embed(hwnd, filepath.Join(a.dataDir, "webview2")); err != nil {
		return fmt.Errorf("failed to embed WebView2: %w", err)
	}

	// Transparent background so Acrylic blur shows through HTML body
	web.SetBackgroundColor(0, 0, 0, 0)
	web.ConfigureSettings(a.debug)
	web.InitScript(fmt.Sprintf("window.__APP_TOKEN__ = %q;", authToken))
	web.Navigate(serverURL)

	// Initial sizing & positioning
	if rect, ok := FindPrimaryClockRect(); ok {
		a.positionAndResize(rect, true)
	} else {
		a.positionAndResize(RECT{}, false)
	}

	if !startSilent {
		a.show(RECT{}, false)
	} else {
		web.Hide()
		a.scheduleSuspend(6 * time.Second)
	}

	// Win32 message loop
	var msg MSG
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if ret == 0 || int32(ret) == -1 {
			break
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}

	a.cleanup()
	return nil
}

func (a *AppWindow) cleanup() {
	if a.quitting {
		return
	}
	a.quitting = true
	SetGlobalHotkey(a.hwnd, false)
	if a.hook != nil {
		a.hook.Close()
	}
	if a.tray != nil {
		a.tray.Remove()
	}
	if a.webview != nil {
		a.webview.ShuttingDown()
	}
	if a.cb.OnCleanShutdown != nil {
		a.cb.OnCleanShutdown()
	}
}

func (a *AppWindow) currentSettings() store.Settings {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings
}

func (a *AppWindow) targetLogicalHeight() int32 {
	a.mu.Lock()
	expanded := a.settings.AgendaExpanded || a.drawerOpen
	a.mu.Unlock()
	if expanded {
		return logicalHeightExpanded
	}
	return logicalHeightCollapsed
}

func (a *AppWindow) resizeIfNeeded() {
	if a.hwnd != 0 && a.targetLogicalHeight() != a.lastLogicalHeight {
		if r, ok := FindPrimaryClockRect(); ok {
			a.positionAndResize(r, true)
		} else {
			a.positionAndResize(RECT{}, false)
		}
		if a.webview != nil {
			a.webview.NotifyParentWindowPositionChanged()
		}
	}
}

func (a *AppWindow) syncOutsideDismiss() {
	if a.hook != nil {
		a.hook.SetOutsideDismiss(!a.quitting && a.isVisible() && !a.currentSettings().Pinned)
	}
}

func (a *AppWindow) applyRuntimeSettings() {
	s := a.currentSettings()
	ApplyBackdrop(a.hwnd, ResolveIsDark(s.Theme))
	if a.hook != nil {
		a.hook.SetEnabled(s.TakeoverTaskbarClock)
	}
	a.syncOutsideDismiss()
	SetGlobalHotkey(a.hwnd, s.EnableHotkey)
	// Keep autostart registry synced if toggled in settings
	_ = SetAutostart(s.Autostart)
	// Resize flush against taskbar when agenda expand/collapse changes
	a.resizeIfNeeded()
}

func (a *AppWindow) IsVisible() bool {
	return a.isVisible()
}

func (a *AppWindow) isVisible() bool {
	if a.hwnd == 0 {
		return false
	}
	r, _, _ := procIsWindowVisible.Call(a.hwnd)
	return r != 0
}

func (a *AppWindow) positionAndResize(anchor RECT, hasAnchor bool) {
	dpi := GetWindowDPI(a.hwnd)
	scale := float64(dpi) / 96.0
	if scale <= 0 {
		scale = 1
	}
	targetH := a.targetLogicalHeight()
	w := int32(float64(logicalWidth) * scale)
	h := int32(float64(targetH) * scale)
	margin := int32(float64(marginLogical) * scale)

	var work, mon RECT
	if hasAnchor {
		work = GetWorkAreaForRect(anchor)
		mon = GetMonitorRectForRect(anchor)
	} else {
		_, work = GetCursorWorkArea()
		mon = work
	}

	// Safely clamp height on smaller laptop displays
	maxH := (work.Bottom - work.Top) - int32(16*scale)
	if maxH > 200 && h > maxH {
		h = maxH
	}
	a.lastLogicalHeight = targetH

	// Default: flush bottom-right inside work area
	x := work.Right - w - margin
	y := work.Bottom - h - margin

	if hasAnchor {
		// Detect taskbar edge from anchor vs work area and dock tightly flush
		switch {
		case work.Top > mon.Top: // Top taskbar
			x = work.Right - w
			y = work.Top
		case work.Left > mon.Left: // Left taskbar
			x = work.Left
			y = work.Bottom - h
		case work.Right < mon.Right: // Right taskbar
			x = work.Right - w
			y = work.Bottom - h
		default: // Bottom taskbar (standard)
			x = work.Right - w
			y = work.Bottom - h
		}
	}

	// Clamp cleanly inside work area
	if x+w > work.Right {
		x = work.Right - w
	}
	if x < work.Left {
		x = work.Left
	}
	if y+h > work.Bottom {
		y = work.Bottom - h
	}
	if y < work.Top {
		y = work.Top
	}

	_, _, _ = procSetWindowPos.Call(
		a.hwnd,
		HWND_TOPMOST,
		uintptr(int64(x)),
		uintptr(int64(y)),
		uintptr(w),
		uintptr(h),
		SWP_NOACTIVATE,
	)
	if a.webview != nil {
		a.webview.Resize()
		a.webview.PutZoomFactor(scale)
	}
}

func (a *AppWindow) show(anchor RECT, hasAnchor bool) {
	// Cancel any pending idle suspend
	atomic.AddUint64(&a.hideSeq, 1)

	if !hasAnchor {
		if r, ok := FindPrimaryClockRect(); ok {
			anchor = r
			hasAnchor = true
		}
	}
	a.positionAndResize(anchor, hasAnchor)
	ApplyBackdrop(a.hwnd, ResolveIsDark(a.currentSettings().Theme))

	if a.webview != nil {
		a.webview.Resume()
		a.webview.SetMemoryUsageTargetLevel(wv2.MemoryUsageNormal)
	}
	_, _, _ = procShowWindow.Call(a.hwnd, SW_SHOW)
	_, _, _ = procSetWindowPos.Call(a.hwnd, HWND_TOPMOST, 0, 0, 0, 0, SWP_NOMOVE|SWP_NOSIZE|SWP_SHOWWINDOW)
	if a.webview != nil {
		a.webview.Show()
		a.webview.Resize()
		a.webview.NotifyParentWindowPositionChanged()
	}
	ForceForeground(a.hwnd)
	if a.webview != nil {
		a.webview.Focus()
		a.webview.Eval("window.__onPopupShown && window.__onPopupShown()")
		a.drainUIEvents()
	}
	a.syncOutsideDismiss()
}

func (a *AppWindow) hide() {
	a.mu.Lock()
	a.drawerOpen = false
	a.mu.Unlock()
	if !a.isVisible() {
		return
	}
	if a.webview != nil {
		a.webview.Eval("window.__onPopupHidden && window.__onPopupHidden()")
	}
	_, _, _ = procShowWindow.Call(a.hwnd, SW_HIDE)
	if a.webview != nil {
		a.webview.Hide()
	}
	a.syncOutsideDismiss()
	a.scheduleSuspend(3 * time.Second)
	if a.cb.OnWindowHidden != nil {
		go a.cb.OnWindowHidden()
	}
}

func (a *AppWindow) toggle(fromClock bool) {
	if a.isVisible() {
		a.hide()
		return
	}
	// Prevent tray-click double-bounce right after deactivation
	if !fromClock && time.Since(a.lastDeactivateHide) < 350*time.Millisecond {
		return
	}
	var rect RECT
	var ok bool
	if fromClock && a.hook != nil {
		rect, ok = a.hook.LastClockRect()
	}
	if !ok {
		rect, ok = FindPrimaryClockRect()
	}
	a.show(rect, ok)
}

func (a *AppWindow) drainUIEvents() {
	a.mu.Lock()
	evs := a.pendingEvents
	a.pendingEvents = nil
	a.mu.Unlock()
	if a.webview == nil {
		return
	}
	for _, ev := range evs {
		a.webview.Eval(fmt.Sprintf("window.__onBackendEvent && window.__onBackendEvent(%q)", ev))
	}
}

func wndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	a := globalApp
	if a != nil && a.tray != nil && msg == a.tray.TaskbarCreatedWM() && msg != 0 {
		a.tray.Add(time.Now().Day())
		a.PostNotifyUI("explorer_restarted")
		return 0
	}

	switch msg {
	case WM_ACTIVATE:
		if a != nil && (wParam&0xFFFF) == WA_INACTIVE {
			if a.currentSettings().Pinned || atomic.LoadInt32(&a.suppressAutoHide) > 0 {
				return 0
			}
			// Do not hide when focus moved to our own WebView2 child HWND
			if lParam != 0 {
				if lParam == a.hwnd {
					return 0
				}
				if ic, _, _ := procIsChild.Call(a.hwnd, lParam); ic != 0 {
					return 0
				}
				if root, _, _ := procGetAncestor.Call(lParam, GA_ROOT); root == a.hwnd {
					return 0
				}
			}
			if a.isVisible() {
				a.hide()
				a.lastDeactivateHide = time.Now()
			}
		}
		return 0

	case WM_HOTKEY:
		if a != nil && wParam == HOTKEY_ID {
			a.toggle(false)
		}
		return 0

	case WM_POWERBROADCAST:
		if a != nil && (wParam == PBT_APMRESUMEAUTOMATIC || wParam == PBT_APMRESUMESUSPEND) {
			if a.cb.OnSystemResume != nil {
				a.cb.OnSystemResume()
			}
		}
		return 1

	case WM_SETTINGCHANGE, WM_DWMCOLORIZATIONCOLORCHANGED:
		if msg == WM_SETTINGCHANGE && lParam != 0 {
			var areaBuf [32]uint16
			if r, _, _ := procLstrcpynW.Call(uintptr(unsafe.Pointer(&areaBuf[0])), lParam, uintptr(len(areaBuf))); r != 0 {
				area := windows.UTF16ToString(areaBuf[:])
				if strings.EqualFold(area, "intl") || strings.EqualFold(area, "TraySettings") {
					if a != nil {
						a.PostNotifyUI("clock_format_changed")
					}
					return 0
				}
			}
		}
		if a != nil {
			ApplyBackdrop(a.hwnd, ResolveIsDark(a.currentSettings().Theme))
			a.PostNotifyUI("system_theme_changed")
		}
		return 0

	case WM_DPICHANGED:
		if a != nil && a.isVisible() {
			if r, ok := FindPrimaryClockRect(); ok {
				a.positionAndResize(r, true)
			} else {
				a.positionAndResize(RECT{}, false)
			}
		}
		return 0

	case WM_APP_TRAY:
		if a == nil {
			return 0
		}
		switch lParam {
		case WM_LBUTTONUP, WM_LBUTTONDBLCLK:
			a.toggle(false)
		case WM_RBUTTONUP, WM_CONTEXTMENU:
			s := a.currentSettings()
			cmd := a.tray.ShowContextMenu(s.TakeoverTaskbarClock, s.Autostart)
			switch cmd {
			case menuIDToggle:
				a.toggle(false)
			case menuIDTakeover:
				s.TakeoverTaskbarClock = !s.TakeoverTaskbarClock
				if a.cb.SaveSettings != nil {
					if saved, err := a.cb.SaveSettings(s); err == nil {
						s = saved
					}
				}
				a.mu.Lock()
				a.settings = s
				a.mu.Unlock()
				a.applyRuntimeSettings()
				a.PostNotifyUI("settings_updated")
			case menuIDSync:
				if a.cb.OnManualSync != nil {
					a.cb.OnManualSync()
				}
			case menuIDAuto:
				s.Autostart = !s.Autostart
				if a.cb.SaveSettings != nil {
					if saved, err := a.cb.SaveSettings(s); err == nil {
						s = saved
					}
				}
				a.mu.Lock()
				a.settings = s
				a.mu.Unlock()
				a.applyRuntimeSettings()
				a.PostNotifyUI("settings_updated")
			case menuIDQuit:
				_, _, _ = procDestroyWindow.Call(hwnd)
			}
		}
		return 0

	case WM_APP_SHOW:
		if a != nil {
			a.show(RECT{}, false)
		}
		return 0

	case WM_APP_TOGGLE_CLOCK:
		if a != nil {
			a.toggle(true)
		}
		return 0

	case WM_APP_TOGGLE_TRAY:
		if a != nil {
			a.toggle(false)
		}
		return 0

	case WM_APP_HIDE:
		if a != nil {
			a.hide()
		}
		return 0

	case WM_APP_HIDE_OUTSIDE:
		if a != nil && !a.currentSettings().Pinned && atomic.LoadInt32(&a.suppressAutoHide) == 0 && a.isVisible() {
			a.hide()
			a.lastDeactivateHide = time.Now()
		}
		return 0

	case WM_APP_APPLY_SETTING:
		if a != nil {
			a.applyRuntimeSettings()
		}
		return 0

	case WM_APP_DRAWER_STATE:
		if a != nil {
			a.resizeIfNeeded()
			a.mu.Lock()
			waiters := a.resizeWaiters
			a.resizeWaiters = nil
			a.mu.Unlock()
			for _, ch := range waiters {
				close(ch)
			}
		}
		return 0

	case WM_APP_NOTIFY_UI:
		if a != nil {
			a.drainUIEvents()
		}
		return 0

	case WM_APP_UPDATE_ICON:
		if a != nil && a.tray != nil {
			a.tray.UpdateDay(int(wParam))
		}
		return 0

	case WM_APP_SUSPEND_WV:
		if a != nil && !a.quitting && !a.isVisible() && uint64(wParam) == atomic.LoadUint64(&a.hideSeq) {
			var bpid uint32
			if a.webview != nil {
				bpid = a.webview.BrowserProcessID()
				a.webview.SetMemoryUsageTargetLevel(wv2.MemoryUsageLow)
				if !a.webview.TrySuspend() {
					a.trimIdleMemory(uint64(wParam), bpid, 250*time.Millisecond)
					return 0
				}
			}
			go TrimProcessMemory()
		}
		return 0

	case WM_APP_RESTORE_FOCUS:
		if a != nil {
			_, _, _ = procShowWindow.Call(a.hwnd, SW_SHOW)
			_, _, _ = procSetWindowPos.Call(a.hwnd, HWND_TOPMOST, 0, 0, 0, 0, SWP_NOMOVE|SWP_NOSIZE|SWP_SHOWWINDOW)
			if a.webview != nil {
				a.webview.Show()
				a.webview.Resize()
			}
			ForceForeground(a.hwnd)
			if a.webview != nil {
				a.webview.Focus()
			}
			a.syncOutsideDismiss()
		}
		return 0

	case WM_APP_QUIT:
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0

	case WM_CLOSE:
		if a != nil {
			a.hide()
		}
		return 0

	case WM_DESTROY:
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}
