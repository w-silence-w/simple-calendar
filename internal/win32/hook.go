//go:build windows

package win32

import (
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

type TaskbarHook struct {
	mu              sync.Mutex
	mainHwnd        uintptr
	hookHandle      uintptr
	hookProc        uintptr
	takeoverEnabled bool
	outsideDismiss  bool
	takeoverFlag    int32
	outsideFlag     int32
	swallowingDown  bool
	lastClockRect   RECT
	hasClockRect    bool
}

var activeHook *TaskbarHook

func NewTaskbarHook(mainHwnd uintptr) *TaskbarHook {
	h := &TaskbarHook{
		mainHwnd: mainHwnd,
	}
	h.hookProc = syscall.NewCallback(lowLevelMouseProc)
	activeHook = h
	return h
}

func (h *TaskbarHook) syncHookLocked() {
	need := h.takeoverEnabled || h.outsideDismiss
	if need {
		if h.hookHandle != 0 {
			return
		}
		mod, _, _ := procGetModuleHandleW.Call(0)
		hh, _, _ := procSetWindowsHookExW.Call(WH_MOUSE_LL, h.hookProc, mod, 0)
		h.hookHandle = hh
	} else {
		if h.hookHandle != 0 {
			_, _, _ = procUnhookWindowsHookEx.Call(h.hookHandle)
			h.hookHandle = 0
		}
		h.swallowingDown = false
	}
}

func (h *TaskbarHook) SetEnabled(enabled bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.takeoverEnabled = enabled
	if enabled {
		atomic.StoreInt32(&h.takeoverFlag, 1)
	} else {
		atomic.StoreInt32(&h.takeoverFlag, 0)
		h.swallowingDown = false
	}
	h.syncHookLocked()
}

func (h *TaskbarHook) SetOutsideDismiss(enabled bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.outsideDismiss = enabled
	if enabled {
		atomic.StoreInt32(&h.outsideFlag, 1)
	} else {
		atomic.StoreInt32(&h.outsideFlag, 0)
	}
	h.syncHookLocked()
}

func (h *TaskbarHook) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.takeoverEnabled = false
	h.outsideDismiss = false
	atomic.StoreInt32(&h.takeoverFlag, 0)
	atomic.StoreInt32(&h.outsideFlag, 0)
	h.swallowingDown = false
	h.syncHookLocked()
}

func (h *TaskbarHook) LastClockRect() (RECT, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.lastClockRect, h.hasClockRect
}

// isTaskbarClockHit checks strictly whether pt hits a taskbar clock control inside Shell_TrayWnd or Shell_SecondaryTrayWnd.
// Must remain ultra-fast (< 1ms) with zero I/O or allocations on hot path.
func isTaskbarClockHit(pt POINT) (RECT, bool) {
	hwndAtPt, _, _ := procWindowFromPoint.Call(pointToUintptr(pt))
	if hwndAtPt == 0 {
		return RECT{}, false
	}
	root, _, _ := procGetAncestor.Call(hwndAtPt, GA_ROOT)
	if root == 0 || !isTaskbarRootClass(GetClassName(root)) {
		return RECT{}, false
	}
	// Walk up at most 3 levels to match TrayClockWClass / ClockButton
	cur := hwndAtPt
	for i := 0; i < 4 && cur != 0 && cur != root; i++ {
		if isClockClass(GetClassName(cur)) {
			if r, ok := GetWindowRect(cur); ok {
				return r, true
			}
		}
		cur, _, _ = procGetParent.Call(cur)
	}
	// Fallback: check clock child rect directly within this taskbar root
	if _, r, ok := findClockInTaskbar(root); ok && IsPointInRect(pt, r) {
		return r, true
	}
	return RECT{}, false
}

var procRtlMoveMemory = kernel32.NewProc("RtlMoveMemory")

func readHookPoint(lParam uintptr) POINT {
	var pt POINT
	_, _, _ = procRtlMoveMemory.Call(
		uintptr(unsafe.Pointer(&pt)),
		lParam,
		unsafe.Sizeof(pt),
	)
	return pt
}

func lowLevelMouseProc(nCode int, wParam uintptr, lParam uintptr) uintptr {
	h := activeHook
	if nCode >= 0 && h != nil && lParam != 0 {
		switch wParam {
		case WM_LBUTTONDOWN:
			pt := readHookPoint(lParam)
			if atomic.LoadInt32(&h.takeoverFlag) != 0 {
				// Shift + Left-Click bypasses our calendar and opens native Windows calendar
				if shift, _, _ := procGetAsyncKeyState.Call(VK_SHIFT); shift&0x8000 == 0 {
					if rect, ok := isTaskbarClockHit(pt); ok {
						h.mu.Lock()
						h.swallowingDown = true
						h.lastClockRect = rect
						h.hasClockRect = true
						h.mu.Unlock()
						_, _, _ = procPostMessageW.Call(h.mainHwnd, WM_APP_TOGGLE_CLOCK, 0, 0)
						return 1 // swallow native clock click
					}
				}
			}
			if atomic.LoadInt32(&h.outsideFlag) != 0 {
				if winRect, ok := GetWindowRect(h.mainHwnd); ok && !IsPointInRect(pt, winRect) {
					_, _, _ = procPostMessageW.Call(h.mainHwnd, WM_APP_HIDE_OUTSIDE, 0, 0)
				}
			}
		case WM_RBUTTONDOWN, WM_MBUTTONDOWN:
			if atomic.LoadInt32(&h.outsideFlag) != 0 {
				pt := readHookPoint(lParam)
				if winRect, ok := GetWindowRect(h.mainHwnd); ok && !IsPointInRect(pt, winRect) {
					_, _, _ = procPostMessageW.Call(h.mainHwnd, WM_APP_HIDE_OUTSIDE, 0, 0)
				}
			}
		case WM_LBUTTONUP:
			h.mu.Lock()
			swallow := h.swallowingDown
			h.swallowingDown = false
			h.mu.Unlock()
			if swallow {
				return 1
			}
		}
	}
	r, _, _ := procCallNextHookEx.Call(0, uintptr(nCode), wParam, lParam)
	return r
}

func SetGlobalHotkey(hwnd uintptr, enabled bool) {
	if hwnd == 0 {
		return
	}
	_, _, _ = procUnregisterHotKey.Call(hwnd, HOTKEY_ID)
	if enabled {
		_, _, _ = procRegisterHotKey.Call(hwnd, HOTKEY_ID, MOD_ALT|MOD_NOREPEAT, uintptr('C'))
	}
}
