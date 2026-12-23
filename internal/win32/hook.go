//go:build windows

package win32

import (
	"sync"
	"syscall"
	"unsafe"
)

type TaskbarHook struct {
	mu             sync.Mutex
	mainHwnd       uintptr
	hookHandle     uintptr
	hookProc       uintptr
	swallowingDown bool
	lastClockRect  RECT
	hasClockRect   bool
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

func (h *TaskbarHook) SetEnabled(enabled bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if enabled {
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

func (h *TaskbarHook) Close() {
	h.SetEnabled(false)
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
			// Shift + Left-Click bypasses our calendar and opens native Windows calendar
			if shift, _, _ := procGetAsyncKeyState.Call(VK_SHIFT); shift&0x8000 != 0 {
				break
			}
			pt := readHookPoint(lParam)
			if rect, ok := isTaskbarClockHit(pt); ok {
				h.mu.Lock()
				h.swallowingDown = true
				h.lastClockRect = rect
				h.hasClockRect = true
				h.mu.Unlock()
				_, _, _ = procPostMessageW.Call(h.mainHwnd, WM_APP_TOGGLE_CLOCK, 0, 0)
				return 1 // swallow native clock click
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
	var handle uintptr
	if h != nil {
		handle = h.hookHandle
	}
	r, _, _ := procCallNextHookEx.Call(handle, uintptr(nCode), wParam, lParam)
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
