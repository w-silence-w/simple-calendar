//go:build windows

package win32

import (
	"fmt"
	"net/url"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	WndClassName = "JianLiCalendarWndClass"

	// Window styles
	WS_POPUP = 0x80000000

	WS_EX_TOOLWINDOW = 0x00000080
	WS_EX_TOPMOST    = 0x00000008

	CS_DROPSHADOW = 0x00020000
	CS_HREDRAW    = 0x0002
	CS_VREDRAW    = 0x0001

	// Messages
	WM_NULL           = 0x0000
	WM_DESTROY        = 0x0002
	WM_CLOSE          = 0x0010
	WM_ACTIVATE       = 0x0006
	WM_SETTINGCHANGE               = 0x001A
	WM_POWERBROADCAST              = 0x0218
	PBT_APMRESUMESUSPEND           = 0x0007
	PBT_APMRESUMEAUTOMATIC         = 0x0012
	WM_DWMCOLORIZATIONCOLORCHANGED = 0x0320
	WM_DPICHANGED                  = 0x02E0
	WM_HOTKEY         = 0x0312
	WM_APP            = 0x8000
	WM_LBUTTONDOWN    = 0x0201
	WM_LBUTTONUP      = 0x0202
	WM_RBUTTONDOWN    = 0x0204
	WM_RBUTTONUP      = 0x0205
	WM_MBUTTONDOWN    = 0x0207
	WM_CONTEXTMENU    = 0x007B
	WM_LBUTTONDBLCLK  = 0x0203

	// Custom app messages (posted to main UI thread)
	WM_APP_TRAY          = WM_APP + 1
	WM_APP_SHOW          = WM_APP + 2
	WM_APP_TOGGLE_CLOCK  = WM_APP + 3
	WM_APP_TOGGLE_TRAY   = WM_APP + 4
	WM_APP_HIDE          = WM_APP + 5
	WM_APP_APPLY_SETTING = WM_APP + 6
	WM_APP_NOTIFY_UI     = WM_APP + 7
	WM_APP_UPDATE_ICON   = WM_APP + 8
	WM_APP_QUIT          = WM_APP + 9
	WM_APP_RESTORE_FOCUS = WM_APP + 10
	WM_APP_SUSPEND_WV    = WM_APP + 11
	WM_APP_HIDE_OUTSIDE  = WM_APP + 12
	WM_APP_DRAWER_STATE  = WM_APP + 13

	WA_INACTIVE = 0

	// SW / SWP
	SW_HIDE       = 0
	SW_SHOWNORMAL = 1
	SW_SHOW       = 5
	SWP_NOSIZE    = 0x0001
	SWP_NOMOVE    = 0x0002
	SWP_NOACTIVATE = 0x0010
	SWP_SHOWWINDOW = 0x0040
	HWND_TOPMOST   = ^uintptr(0) // -1
	HWND_BROADCAST = 0xFFFF
	SMTO_ABORTIFHUNG = 0x0002

	// Ancestor & Hook
	GA_ROOT      = 2
	WH_MOUSE_LL  = 14
	VK_SHIFT     = 0x10
	VK_F5        = 0x74
	MOD_ALT      = 0x0001
	MOD_NOREPEAT = 0x4000
	HOTKEY_ID    = 1

	// Monitor
	MONITOR_DEFAULTTONEAREST = 2

	// Menu flags
	MF_STRING     = 0x00000000
	MF_SEPARATOR  = 0x00000800
	MF_CHECKED    = 0x00000008
	MF_UNCHECKED  = 0x00000000
	TPM_RIGHTBUTTON = 0x0002
	TPM_BOTTOMALIGN = 0x0020
	TPM_RIGHTALIGN  = 0x0008

	// Accent / DWM
	WCA_ACCENT_POLICY             = 19
	ACCENT_ENABLE_ACRYLICBLURBEHIND = 4
	DWMWA_USE_IMMERSIVE_DARK_MODE = 20
	DWMWA_WINDOW_CORNER_PREFERENCE = 33
	DWMWCP_ROUND                  = 2

	// Tray
	NIM_ADD    = 0x00000000
	NIM_MODIFY = 0x00000001
	NIM_DELETE = 0x00000002
	NIF_MESSAGE = 0x00000001
	NIF_ICON    = 0x00000002
	NIF_TIP     = 0x00000004

	IDI_APPLICATION = 32512
	IDC_ARROW       = 32512
	IMAGE_ICON      = 1
	LR_DEFAULTCOLOR = 0x00000000
	SM_CXSMICON     = 49
)

type POINT struct {
	X, Y int32
}

type RECT struct {
	Left, Top, Right, Bottom int32
}

type MSG struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      POINT
}

type WNDCLASSEXW struct {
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

type MARGINS struct {
	CxLeftWidth, CxRightWidth, CyTopHeight, CyBottomHeight int32
}

type ACCENT_POLICY struct {
	AccentState   uint32
	AccentFlags   uint32
	GradientColor uint32
	AnimationId   uint32
}

type WINDOWCOMPOSITIONATTRIBDATA struct {
	Attribute  uint32
	Data       uintptr
	SizeOfData uintptr
}

type MONITORINFO struct {
	CbSize    uint32
	RcMonitor RECT
	RcWork    RECT
	DwFlags   uint32
}

type MSLLHOOKSTRUCT struct {
	Pt          POINT
	MouseData   uint32
	Flags       uint32
	Time        uint32
	DwExtraInfo uintptr
}

type NOTIFYICONDATAW struct {
	CbSize           uint32
	HWnd             uintptr
	UID              uint32
	UFlags           uint32
	UCallbackMessage uint32
	HIcon            uintptr
	SzTip            [128]uint16
	DwState          uint32
	DwStateMask      uint32
	SzInfo           [256]uint16
	UVersion         uint32
	SzInfoTitle      [64]uint16
	DwInfoFlags      uint32
	GuidItem         windows.GUID
	HBalloonIcon     uintptr
}

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	dwmapi   = windows.NewLazySystemDLL("dwmapi.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	ole32    = windows.NewLazySystemDLL("ole32.dll")
	shcore   = windows.NewLazySystemDLL("shcore.dll")

	procRegisterClassExW              = user32.NewProc("RegisterClassExW")
	procCreateWindowExW               = user32.NewProc("CreateWindowExW")
	procDefWindowProcW                = user32.NewProc("DefWindowProcW")
	procDestroyWindow                 = user32.NewProc("DestroyWindow")
	procShowWindow                    = user32.NewProc("ShowWindow")
	procIsWindowVisible               = user32.NewProc("IsWindowVisible")
	procSetWindowPos                  = user32.NewProc("SetWindowPos")
	procGetWindowRect                 = user32.NewProc("GetWindowRect")
	procGetMessageW                   = user32.NewProc("GetMessageW")
	procTranslateMessage              = user32.NewProc("TranslateMessage")
	procDispatchMessageW              = user32.NewProc("DispatchMessageW")
	procPostMessageW                  = user32.NewProc("PostMessageW")
	procSendMessageTimeoutW           = user32.NewProc("SendMessageTimeoutW")
	procPostQuitMessage               = user32.NewProc("PostQuitMessage")
	procFindWindowW                   = user32.NewProc("FindWindowW")
	procEnumChildWindows              = user32.NewProc("EnumChildWindows")
	procGetClassNameW                 = user32.NewProc("GetClassNameW")
	procWindowFromPoint               = user32.NewProc("WindowFromPoint")
	procGetAncestor                   = user32.NewProc("GetAncestor")
	procGetParent                     = user32.NewProc("GetParent")
	procIsChild                       = user32.NewProc("IsChild")
	procGetCursorPos                  = user32.NewProc("GetCursorPos")
	procGetForegroundWindow           = user32.NewProc("GetForegroundWindow")
	procSetForegroundWindow           = user32.NewProc("SetForegroundWindow")
	procBringWindowToTop              = user32.NewProc("BringWindowToTop")
	procGetWindowThreadProcessId      = user32.NewProc("GetWindowThreadProcessId")
	procAttachThreadInput             = user32.NewProc("AttachThreadInput")
	procGetAsyncKeyState              = user32.NewProc("GetAsyncKeyState")
	procSetWindowsHookExW             = user32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx           = user32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx                = user32.NewProc("CallNextHookEx")
	procRegisterHotKey                = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey              = user32.NewProc("UnregisterHotKey")
	procRegisterWindowMessageW        = user32.NewProc("RegisterWindowMessageW")
	procLoadCursorW                   = user32.NewProc("LoadCursorW")
	procLoadIconW                     = user32.NewProc("LoadIconW")
	procLoadImageW                    = user32.NewProc("LoadImageW")
	procDestroyIcon                   = user32.NewProc("DestroyIcon")
	procCreateIconFromResourceEx      = user32.NewProc("CreateIconFromResourceEx")
	procCreatePopupMenu               = user32.NewProc("CreatePopupMenu")
	procAppendMenuW                   = user32.NewProc("AppendMenuW")
	procTrackPopupMenuEx              = user32.NewProc("TrackPopupMenuEx")
	procDestroyMenu                   = user32.NewProc("DestroyMenu")
	procMonitorFromPoint              = user32.NewProc("MonitorFromPoint")
	procMonitorFromRect               = user32.NewProc("MonitorFromRect")
	procGetMonitorInfoW               = user32.NewProc("GetMonitorInfoW")
	procGetDpiForWindow               = user32.NewProc("GetDpiForWindow")
	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procSetWindowCompositionAttribute = user32.NewProc("SetWindowCompositionAttribute")
	procSystemParametersInfoW         = user32.NewProc("SystemParametersInfoW")
	procGetSystemMetrics              = user32.NewProc("GetSystemMetrics")

	procDwmExtendFrameIntoClientArea = dwmapi.NewProc("DwmExtendFrameIntoClientArea")
	procDwmSetWindowAttribute        = dwmapi.NewProc("DwmSetWindowAttribute")

	procShell_NotifyIconW = shell32.NewProc("Shell_NotifyIconW")
	procShellExecuteW     = shell32.NewProc("ShellExecuteW")

	procGetModuleHandleW        = kernel32.NewProc("GetModuleHandleW")
	procGetCurrentThreadId      = kernel32.NewProc("GetCurrentThreadId")
	procGetCurrentProcess       = kernel32.NewProc("GetCurrentProcess")
	procSetProcessWorkingSetSize = kernel32.NewProc("SetProcessWorkingSetSize")
	procGetDateFormatEx         = kernel32.NewProc("GetDateFormatEx")
	procLstrcpynW           = kernel32.NewProc("lstrcpynW")
	procOleInitialize       = ole32.NewProc("OleInitialize")
	procOleUninitialize     = ole32.NewProc("OleUninitialize")
	procSetProcessDpiAware  = shcore.NewProc("SetProcessDpiAwareness")
)

func utf16Ptr(s string) *uint16 {
	p, _ := windows.UTF16PtrFromString(s)
	return p
}

func EnableDPIAwareness() {
	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = -4
	if procSetProcessDpiAwarenessContext.Find() == nil {
		r, _, _ := procSetProcessDpiAwarenessContext.Call(^uintptr(3))
		if r != 0 {
			return
		}
	}
	if procSetProcessDpiAware.Find() == nil {
		// PROCESS_PER_MONITOR_DPI_AWARE = 2
		_, _, _ = procSetProcessDpiAware.Call(2)
	}
}

func GetWindowDPI(hwnd uintptr) uint32 {
	if procGetDpiForWindow.Find() == nil && hwnd != 0 {
		dpi, _, _ := procGetDpiForWindow.Call(hwnd)
		if dpi > 0 {
			return uint32(dpi)
		}
	}
	return 96
}

func GetClassName(hwnd uintptr) string {
	if hwnd == 0 {
		return ""
	}
	var buf [128]uint16
	n, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

func GetWindowRect(hwnd uintptr) (RECT, bool) {
	var r RECT
	if hwnd == 0 {
		return r, false
	}
	ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	return r, ok != 0
}

func IsPointInRect(pt POINT, r RECT) bool {
	return pt.X >= r.Left && pt.X < r.Right && pt.Y >= r.Top && pt.Y < r.Bottom
}

func pointToUintptr(pt POINT) uintptr {
	// Pack POINT (two int32s) into single 64-bit register argument on amd64
	return uintptr(uint32(pt.X)) | (uintptr(uint32(pt.Y)) << 32)
}

func ApplyBackdrop(hwnd uintptr, dark bool) {
	if hwnd == 0 {
		return
	}
	margins := MARGINS{-1, -1, -1, -1}
	_, _, _ = procDwmExtendFrameIntoClientArea.Call(hwnd, uintptr(unsafe.Pointer(&margins)))

	// Win11 rounded corners (silently ignored on Win10)
	corner := uint32(DWMWCP_ROUND)
	_, _, _ = procDwmSetWindowAttribute.Call(hwnd, DWMWA_WINDOW_CORNER_PREFERENCE, uintptr(unsafe.Pointer(&corner)), 4)

	// Dark mode attribute
	var darkVal uint32
	if dark {
		darkVal = 1
	}
	_, _, _ = procDwmSetWindowAttribute.Call(hwnd, DWMWA_USE_IMMERSIVE_DARK_MODE, uintptr(unsafe.Pointer(&darkVal)), 4)

	// Win10/11 Acrylic blur behind via SetWindowCompositionAttribute
	// GradientColor is 0xAABBGGRR; alpha MUST be non-zero on Win10!
	grad := uint32(0xCCF4F7F9) // warm porcelain frosted glass (RGB: F9,F7,F4)
	if dark {
		grad = uint32(0xCC1E1A18) // deep obsidian frosted glass (RGB: 18,1A,1E)
	}
	policy := ACCENT_POLICY{
		AccentState:   ACCENT_ENABLE_ACRYLICBLURBEHIND,
		AccentFlags:   0,
		GradientColor: grad,
		AnimationId:   0,
	}
	data := WINDOWCOMPOSITIONATTRIBDATA{
		Attribute:  WCA_ACCENT_POLICY,
		Data:       uintptr(unsafe.Pointer(&policy)),
		SizeOfData: unsafe.Sizeof(policy),
	}
	if procSetWindowCompositionAttribute.Find() == nil {
		_, _, _ = procSetWindowCompositionAttribute.Call(hwnd, uintptr(unsafe.Pointer(&data)))
	}
}

func isClockClass(cls string) bool {
	return cls == "TrayClockWClass" || cls == "ClockButton"
}

func isTaskbarRootClass(cls string) bool {
	return cls == "Shell_TrayWnd" || cls == "Shell_SecondaryTrayWnd"
}

var (
	clockEnumMu    sync.Mutex
	clockEnumFound uintptr
	clockEnumRect  RECT
	clockEnumProc  = syscall.NewCallback(enumClockChildCallback)
)

func enumClockChildCallback(h, _ uintptr) uintptr {
	if isClockClass(GetClassName(h)) {
		if vis, _, _ := procIsWindowVisible.Call(h); vis != 0 {
			if r, ok := GetWindowRect(h); ok && r.Right > r.Left && r.Bottom > r.Top {
				clockEnumFound = h
				clockEnumRect = r
				return 0 // stop enumeration
			}
		}
	}
	return 1
}

func findClockInTaskbar(taskbarHwnd uintptr) (uintptr, RECT, bool) {
	clockEnumMu.Lock()
	defer clockEnumMu.Unlock()
	clockEnumFound = 0
	clockEnumRect = RECT{}
	_, _, _ = procEnumChildWindows.Call(taskbarHwnd, clockEnumProc, 0)
	return clockEnumFound, clockEnumRect, clockEnumFound != 0
}

// FindPrimaryClockRect finds the primary taskbar clock RECT on Win10/Win11.
func FindPrimaryClockRect() (RECT, bool) {
	tray, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(utf16Ptr("Shell_TrayWnd"))), 0)
	if tray == 0 {
		return RECT{}, false
	}
	_, r, ok := findClockInTaskbar(tray)
	return r, ok
}

// FindExistingInstance returns the HWND of an already running JianLi window, if any.
func FindExistingInstance() uintptr {
	hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(utf16Ptr(WndClassName))), 0)
	return hwnd
}

func PostShowExisting(hwnd uintptr) {
	if hwnd != 0 {
		_, _, _ = procPostMessageW.Call(hwnd, WM_APP_SHOW, 0, 0)
	}
}

// IsForegroundOwnedBy reports whether the current foreground window belongs to hwnd or its child tree.
func IsForegroundOwnedBy(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	fg, _, _ := procGetForegroundWindow.Call()
	if fg == 0 {
		return false
	}
	if fg == hwnd {
		return true
	}
	if ic, _, _ := procIsChild.Call(hwnd, fg); ic != 0 {
		return true
	}
	if root, _, _ := procGetAncestor.Call(fg, GA_ROOT); root == hwnd {
		return true
	}
	return false
}

func ForceForeground(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	fg, _, _ := procGetForegroundWindow.Call()
	if fg == hwnd {
		return
	}
	r, _, _ := procSetForegroundWindow.Call(hwnd)
	if r != 0 {
		return
	}
	// Fallback: briefly attach to foreground thread input queue
	curTid, _, _ := procGetCurrentThreadId.Call()
	fgTid, _, _ := procGetWindowThreadProcessId.Call(fg, 0)
	if fgTid != 0 && fgTid != curTid {
		_, _, _ = procAttachThreadInput.Call(curTid, fgTid, 1)
		_, _, _ = procSetForegroundWindow.Call(hwnd)
		_, _, _ = procBringWindowToTop.Call(hwnd)
		_, _, _ = procAttachThreadInput.Call(curTid, fgTid, 0)
	} else {
		_, _, _ = procBringWindowToTop.Call(hwnd)
		_, _, _ = procSetForegroundWindow.Call(hwnd)
	}
}

func GetWorkAreaForRect(r RECT) RECT {
	hMon, _, _ := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&r)), MONITOR_DEFAULTTONEAREST)
	var mi MONITORINFO
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	if hMon != 0 {
		if ok, _, _ := procGetMonitorInfoW.Call(hMon, uintptr(unsafe.Pointer(&mi))); ok != 0 {
			return mi.RcWork
		}
	}
	var work RECT
	// SPI_GETWORKAREA = 0x0030
	_, _, _ = procSystemParametersInfoW.Call(0x0030, 0, uintptr(unsafe.Pointer(&work)), 0)
	return work
}

func GetMonitorRectForRect(r RECT) RECT {
	hMon, _, _ := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&r)), MONITOR_DEFAULTTONEAREST)
	var mi MONITORINFO
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	if hMon != 0 {
		if ok, _, _ := procGetMonitorInfoW.Call(hMon, uintptr(unsafe.Pointer(&mi))); ok != 0 {
			return mi.RcMonitor
		}
	}
	return GetWorkAreaForRect(r)
}

func GetCursorWorkArea() (POINT, RECT) {
	var pt POINT
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	hMon, _, _ := procMonitorFromPoint.Call(pointToUintptr(pt), MONITOR_DEFAULTTONEAREST)
	var mi MONITORINFO
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	if hMon != 0 {
		if ok, _, _ := procGetMonitorInfoW.Call(hMon, uintptr(unsafe.Pointer(&mi))); ok != 0 {
			return pt, mi.RcWork
		}
	}
	var work RECT
	_, _, _ = procSystemParametersInfoW.Call(0x0030, 0, uintptr(unsafe.Pointer(&work)), 0)
	return pt, work
}

// TrimProcessMemory returns unused Go heap pages to Windows and trims the process working set.
func TrimProcessMemory() {
	debug.FreeOSMemory()
	if procGetCurrentProcess.Find() == nil && procSetProcessWorkingSetSize.Find() == nil {
		h, _, _ := procGetCurrentProcess.Call()
		if h != 0 {
			_, _, _ = procSetProcessWorkingSetSize.Call(h, ^uintptr(0), ^uintptr(0))
		}
	}
}

func collectProcessTree(rootPID uint32, childrenByParent map[uint32][]uint32) []uint32 {
	if rootPID == 0 {
		return nil
	}
	visited := make(map[uint32]struct{}, 8)
	queue := []uint32{rootPID}
	visited[rootPID] = struct{}{}
	out := make([]uint32, 0, 8)
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		out = append(out, pid)
		for _, child := range childrenByParent[pid] {
			if child == 0 {
				continue
			}
			if _, seen := visited[child]; !seen {
				visited[child] = struct{}{}
				queue = append(queue, child)
			}
		}
	}
	return out
}

// TrimProcessTree trims the working set of rootPID and all of its descendant processes.
func TrimProcessTree(rootPID uint32) {
	if rootPID == 0 || procSetProcessWorkingSetSize.Find() != nil {
		return
	}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return
	}
	defer windows.CloseHandle(snap)

	childrenByParent := make(map[uint32][]uint32)
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	if err := windows.Process32First(snap, &pe); err == nil {
		for {
			childrenByParent[pe.ParentProcessID] = append(childrenByParent[pe.ParentProcessID], pe.ProcessID)
			if err := windows.Process32Next(snap, &pe); err != nil {
				break
			}
		}
	}

	for _, pid := range collectProcessTree(rootPID, childrenByParent) {
		h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
		if err != nil || h == 0 {
			continue
		}
		_, _, _ = procSetProcessWorkingSetSize.Call(uintptr(h), ^uintptr(0), ^uintptr(0))
		_ = windows.CloseHandle(h)
	}
}

// OpenURL opens an http/https URL in the user's default Windows browser via ShellExecuteW.
func OpenURL(rawURL string) error {
	trimmed := strings.TrimSpace(rawURL)
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" {
		return fmt.Errorf("invalid URL: %s", rawURL)
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("unsupported URL scheme: %s", u.Scheme)
	}
	verbPtr := utf16Ptr("open")
	urlPtr := utf16Ptr(trimmed)
	r, _, callErr := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verbPtr)),
		uintptr(unsafe.Pointer(urlPtr)),
		0, 0, SW_SHOWNORMAL,
	)
	if r <= 32 {
		return fmt.Errorf("ShellExecuteW failed (%d): %w", r, callErr)
	}
	return nil
}
