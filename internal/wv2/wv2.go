//go:build windows

package wv2

import (
	"fmt"
	"math"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

// Rect mirrors Win32 RECT.
type Rect struct {
	Left, Top, Right, Bottom int32
}

type comProc uintptr

//go:uintptrescapes
func (p comProc) call(a ...uintptr) (uintptr, uintptr, error) {
	switch len(a) {
	case 1:
		return syscall.SyscallN(uintptr(p), a[0])
	case 2:
		return syscall.SyscallN(uintptr(p), a[0], a[1])
	case 3:
		return syscall.SyscallN(uintptr(p), a[0], a[1], a[2])
	case 4:
		return syscall.SyscallN(uintptr(p), a[0], a[1], a[2], a[3])
	default:
		return syscall.SyscallN(uintptr(p), a...)
	}
}

type iUnknownVtbl struct {
	QueryInterface comProc
	AddRef         comProc
	Release        comProc
}

type eventRegistrationToken struct {
	value int64
}

type colorRGBA struct {
	A, R, G, B uint8
}

type physicalKeyStatus struct {
	RepeatCount          uint32
	ScanCode             uint32
	IsExtendedKey        int32
	IsMenuKeyDown        int32
	WasKeyDown           int32
	IsKeyReleased        int32
}

const (
	boundsModeUseRawPixels      = 0
	moveFocusReasonProgrammatic = 0
	keyEventKindKeyDown         = 0
	keyEventKindSystemKeyDown   = 2

	leanBrowserArgs = "--disable-gpu --disable-background-networking --disable-component-update --disable-sync --disable-default-apps --disable-extensions --disable-speech-api --no-first-run --js-flags=--max-old-space-size=64"

	MemoryUsageNormal uint32 = 0
	MemoryUsageLow    uint32 = 1
)

var (
	iidController2 = windows.GUID{
		Data1: 0xc979903e, Data2: 0xd4ca, Data3: 0x4228,
		Data4: [8]byte{0x92, 0xeb, 0x47, 0xee, 0x3f, 0xa9, 0x6e, 0xab},
	}
	iidController3 = windows.GUID{
		Data1: 0xf9614724, Data2: 0x5d2b, Data3: 0x41dc,
		Data4: [8]byte{0xae, 0xf7, 0x73, 0xd6, 0x2b, 0x51, 0x54, 0x3b},
	}
	iidWebView2_3 = windows.GUID{
		Data1: 0xa0d6df20, Data2: 0x3b92, Data3: 0x416d,
		Data4: [8]byte{0xaa, 0x0c, 0x43, 0x7a, 0x9c, 0x72, 0x78, 0x57},
	}
	iidWebView2_19 = windows.GUID{
		Data1: 0x6921f954, Data2: 0x79b0, Data3: 0x437f,
		Data4: [8]byte{0xa9, 0x97, 0xc8, 0x58, 0x11, 0x89, 0x7c, 0x68},
	}
)

// --- ICoreWebView2Environment ---

type iCoreWebView2EnvironmentVtbl struct {
	iUnknownVtbl
	CreateCoreWebView2Controller     comProc
	CreateWebResourceResponse        comProc
	GetBrowserVersionString          comProc
	AddNewBrowserVersionAvailable    comProc
	RemoveNewBrowserVersionAvailable comProc
}

type iCoreWebView2Environment struct {
	vtbl *iCoreWebView2EnvironmentVtbl
}

// --- ICoreWebView2Controller / 2 / 3 ---

type iCoreWebView2ControllerVtbl struct {
	iUnknownVtbl
	GetIsVisible                       comProc
	PutIsVisible                       comProc
	GetBounds                          comProc
	PutBounds                          comProc
	GetZoomFactor                      comProc
	PutZoomFactor                      comProc
	AddZoomFactorChanged               comProc
	RemoveZoomFactorChanged            comProc
	SetBoundsAndZoomFactor             comProc
	MoveFocus                          comProc
	AddMoveFocusRequested              comProc
	RemoveMoveFocusRequested           comProc
	AddGotFocus                        comProc
	RemoveGotFocus                     comProc
	AddLostFocus                       comProc
	RemoveLostFocus                    comProc
	AddAcceleratorKeyPressed           comProc
	RemoveAcceleratorKeyPressed        comProc
	GetParentWindow                    comProc
	PutParentWindow                    comProc
	NotifyParentWindowPositionChanged  comProc
	Close                              comProc
	GetCoreWebView2                    comProc
	GetDefaultBackgroundColor          comProc
	PutDefaultBackgroundColor          comProc
	GetRasterizationScale              comProc
	PutRasterizationScale              comProc
	GetShouldDetectMonitorScaleChanges comProc
	PutShouldDetectMonitorScaleChanges comProc
	AddRasterizationScaleChanged       comProc
	RemoveRasterizationScaleChanged    comProc
	GetBoundsMode                      comProc
	PutBoundsMode                      comProc
}

type iCoreWebView2Controller struct {
	vtbl *iCoreWebView2ControllerVtbl
}

// --- ICoreWebView2 ---

type iCoreWebView2Vtbl struct {
	iUnknownVtbl
	GetSettings                            comProc
	GetSource                              comProc
	Navigate                               comProc
	NavigateToString                       comProc
	AddNavigationStarting                  comProc
	RemoveNavigationStarting               comProc
	AddContentLoading                      comProc
	RemoveContentLoading                   comProc
	AddSourceChanged                       comProc
	RemoveSourceChanged                    comProc
	AddHistoryChanged                      comProc
	RemoveHistoryChanged                   comProc
	AddNavigationCompleted                 comProc
	RemoveNavigationCompleted              comProc
	AddFrameNavigationStarting             comProc
	RemoveFrameNavigationStarting          comProc
	AddFrameNavigationCompleted            comProc
	RemoveFrameNavigationCompleted         comProc
	AddScriptDialogOpening                 comProc
	RemoveScriptDialogOpening              comProc
	AddPermissionRequested                 comProc
	RemovePermissionRequested              comProc
	AddProcessFailed                       comProc
	RemoveProcessFailed                    comProc
	AddScriptToExecuteOnDocumentCreated    comProc
	RemoveScriptToExecuteOnDocumentCreated comProc
	ExecuteScript                          comProc
	CapturePreview                         comProc
	Reload                                 comProc
	PostWebMessageAsJSON                   comProc
	PostWebMessageAsString                 comProc
	AddWebMessageReceived                  comProc
	RemoveWebMessageReceived               comProc
	CallDevToolsProtocolMethod             comProc
	GetBrowserProcessID                    comProc
	GetCanGoBack                           comProc
	GetCanGoForward                        comProc
	GoBack                                 comProc
	GoForward                              comProc
	GetDevToolsProtocolEventReceiver       comProc
	Stop                                   comProc
	AddNewWindowRequested                  comProc
	RemoveNewWindowRequested               comProc
	AddDocumentTitleChanged                comProc
	RemoveDocumentTitleChanged             comProc
	GetDocumentTitle                       comProc
	AddHostObjectToScript                  comProc
	RemoveHostObjectFromScript             comProc
	OpenDevToolsWindow                     comProc
	AddContainsFullScreenElementChanged    comProc
	RemoveContainsFullScreenElementChanged comProc
	GetContainsFullScreenElement           comProc
	AddWebResourceRequested                comProc
	RemoveWebResourceRequested             comProc
	AddWebResourceRequestedFilter          comProc
	RemoveWebResourceRequestedFilter       comProc
	AddWindowCloseRequested                comProc
	RemoveWindowCloseRequested             comProc
}

type iCoreWebView2 struct {
	vtbl *iCoreWebView2Vtbl
}

type iCoreWebView2_2Vtbl struct {
	iCoreWebView2Vtbl
	AddWebResourceResponseReceived    comProc
	RemoveWebResourceResponseReceived comProc
	NavigateWithWebResourceRequest    comProc
	AddDomContentLoaded               comProc
	RemoveDomContentLoaded            comProc
	GetCookieManager                  comProc
	GetEnvironment                    comProc
}

type iCoreWebView2_3Vtbl struct {
	iCoreWebView2_2Vtbl
	TrySuspend                          comProc
	Resume                              comProc
	GetIsSuspended                      comProc
	SetVirtualHostNameToFolderMapping   comProc
	ClearVirtualHostNameToFolderMapping comProc
}

type iCoreWebView2_3 struct {
	vtbl *iCoreWebView2_3Vtbl
}

type iCoreWebView2_19Vtbl struct {
	iCoreWebView2_3Vtbl
	_pad4to18                 [46]comProc
	GetMemoryUsageTargetLevel comProc
	PutMemoryUsageTargetLevel comProc
}

type iCoreWebView2_19 struct {
	vtbl *iCoreWebView2_19Vtbl
}

// --- ICoreWebView2Settings ---

type iCoreWebView2SettingsVtbl struct {
	iUnknownVtbl
	GetIsScriptEnabled                comProc
	PutIsScriptEnabled                comProc
	GetIsWebMessageEnabled            comProc
	PutIsWebMessageEnabled            comProc
	GetAreDefaultScriptDialogsEnabled comProc
	PutAreDefaultScriptDialogsEnabled comProc
	GetIsStatusBarEnabled             comProc
	PutIsStatusBarEnabled             comProc
	GetAreDevToolsEnabled             comProc
	PutAreDevToolsEnabled             comProc
	GetAreDefaultContextMenusEnabled  comProc
	PutAreDefaultContextMenusEnabled  comProc
	GetAreHostObjectsAllowed          comProc
	PutAreHostObjectsAllowed          comProc
	GetIsZoomControlEnabled           comProc
	PutIsZoomControlEnabled           comProc
	GetIsBuiltInErrorPageEnabled      comProc
	PutIsBuiltInErrorPageEnabled      comProc
}

type iCoreWebView2Settings struct {
	vtbl *iCoreWebView2SettingsVtbl
}

// --- COM Event Handlers ---

type accelArgsVtbl struct {
	iUnknownVtbl
	GetKeyEventKind      comProc
	GetVirtualKey        comProc
	GetKeyEventLParam    comProc
	GetPhysicalKeyStatus comProc
	GetHandled           comProc
	PutHandled           comProc
}

type iCoreWebView2AccelArgs struct {
	vtbl *accelArgsVtbl
}

type genericHandlerVtbl struct {
	iUnknownVtbl
	Invoke comProc
}

type ctrlCompletedHandler struct {
	vtbl *genericHandlerVtbl
	wv   *WebView
}

type accelHandler struct {
	vtbl *genericHandlerVtbl
	wv   *WebView
}

type lostFocusHandler struct {
	vtbl *genericHandlerVtbl
	wv   *WebView
}

type suspendCompletedHandler struct {
	vtbl *genericHandlerVtbl
	wv   *WebView
}

var (
	ctrlHandlerVtbl = genericHandlerVtbl{
		iUnknownVtbl: iUnknownVtbl{
			QueryInterface: comProc(windows.NewCallback(func(_, _, _ uintptr) uintptr { return 0 })),
			AddRef:         comProc(windows.NewCallback(func(_ uintptr) uintptr { return 1 })),
			Release:        comProc(windows.NewCallback(func(_ uintptr) uintptr { return 1 })),
		},
		Invoke: comProc(windows.NewCallback(ctrlCompletedInvoke)),
	}
	accelHandlerVtbl = genericHandlerVtbl{
		iUnknownVtbl: iUnknownVtbl{
			QueryInterface: comProc(windows.NewCallback(func(_, _, _ uintptr) uintptr { return 0 })),
			AddRef:         comProc(windows.NewCallback(func(_ uintptr) uintptr { return 1 })),
			Release:        comProc(windows.NewCallback(func(_ uintptr) uintptr { return 1 })),
		},
		Invoke: comProc(windows.NewCallback(accelInvoke)),
	}
	lostFocusHandlerVtbl = genericHandlerVtbl{
		iUnknownVtbl: iUnknownVtbl{
			QueryInterface: comProc(windows.NewCallback(func(_, _, _ uintptr) uintptr { return 0 })),
			AddRef:         comProc(windows.NewCallback(func(_ uintptr) uintptr { return 1 })),
			Release:        comProc(windows.NewCallback(func(_ uintptr) uintptr { return 1 })),
		},
		Invoke: comProc(windows.NewCallback(lostFocusInvoke)),
	}
	suspendHandlerVtbl = genericHandlerVtbl{
		iUnknownVtbl: iUnknownVtbl{
			QueryInterface: comProc(windows.NewCallback(func(_, _, _ uintptr) uintptr { return 0 })),
			AddRef:         comProc(windows.NewCallback(func(_ uintptr) uintptr { return 1 })),
			Release:        comProc(windows.NewCallback(func(_ uintptr) uintptr { return 1 })),
		},
		Invoke: comProc(windows.NewCallback(suspendCompletedInvoke)),
	}
)

func ctrlCompletedInvoke(this *ctrlCompletedHandler, res uintptr, ctrl *iCoreWebView2Controller) uintptr {
	return this.wv.onControllerCompleted(res, ctrl)
}

func accelInvoke(this *accelHandler, _ uintptr, args *iCoreWebView2AccelArgs) uintptr {
	return this.wv.onAcceleratorKey(args)
}

func lostFocusInvoke(this *lostFocusHandler, _, _ uintptr) uintptr {
	if this != nil && this.wv != nil && this.wv.OnLostFocus != nil {
		this.wv.OnLostFocus()
	}
	return 0
}

func suspendCompletedInvoke(this *suspendCompletedHandler, errCode uintptr, isSuccessful uintptr) uintptr {
	if this == nil || this.wv == nil {
		return 0
	}
	ok := int32(errCode) >= 0 && isSuccessful != 0
	if ok {
		atomic.StoreUint32(&this.wv.suspended, 1)
	}
	if this.wv.OnSuspendCompleted != nil {
		this.wv.OnSuspendCompleted(ok)
	}
	return 0
}

type envCompletedAdapter struct {
	wv *WebView
}

func (a *envCompletedAdapter) EnvironmentCompleted(hr webviewloader.HRESULT, createdEnv *webviewloader.ICoreWebView2Environment) webviewloader.HRESULT {
	if createdEnv == nil || int32(hr) < 0 {
		a.wv.initErr = fmt.Errorf("CreateCoreWebView2Environment failed: 0x%08x", uint32(hr))
		atomic.StoreUint32(&a.wv.inited, 1)
		return hr
	}
	env := (*iCoreWebView2Environment)(unsafe.Pointer(createdEnv))
	_, _, _ = env.vtbl.AddRef.call(uintptr(unsafe.Pointer(env)))
	a.wv.env = env
	callHR, _, _ := env.vtbl.CreateCoreWebView2Controller.call(
		uintptr(unsafe.Pointer(env)),
		a.wv.hwnd,
		uintptr(unsafe.Pointer(a.wv.ctrlHandler)),
	)
	if int32(callHR) < 0 {
		a.wv.initErr = fmt.Errorf("CreateCoreWebView2Controller failed: 0x%08x", uint32(callHR))
		atomic.StoreUint32(&a.wv.inited, 1)
	}
	return hr
}

// WebView is a minimal pure-Go WebView2 controller wrapper without net/http or crypto/* deps.
type WebView struct {
	hwnd         uintptr
	env          *iCoreWebView2Environment
	controller   *iCoreWebView2Controller
	controller2    *iCoreWebView2Controller
	controller3    *iCoreWebView2Controller
	webview        *iCoreWebView2
	webview3       *iCoreWebView2_3
	webview19      *iCoreWebView2_19
	ctrlHandler      *ctrlCompletedHandler
	accelHandler     *accelHandler
	lostFocusHandler *lostFocusHandler
	suspendHandler   *suspendCompletedHandler
	inited           uint32
	suspended        uint32
	initErr          error
	shuttingDown     bool

	AcceleratorKeyCallback func(vk uint) bool
	OnLostFocus            func()
	OnSuspendCompleted     func(ok bool)
}

func New() *WebView {
	wv := &WebView{}
	wv.ctrlHandler = &ctrlCompletedHandler{vtbl: &ctrlHandlerVtbl, wv: wv}
	wv.accelHandler = &accelHandler{vtbl: &accelHandlerVtbl, wv: wv}
	wv.lostFocusHandler = &lostFocusHandler{vtbl: &lostFocusHandlerVtbl, wv: wv}
	wv.suspendHandler = &suspendCompletedHandler{vtbl: &suspendHandlerVtbl, wv: wv}
	return wv
}

var (
	user32DLL           = windows.NewLazySystemDLL("user32.dll")
	procGetMessageW     = user32DLL.NewProc("GetMessageW")
	procTranslateMsg    = user32DLL.NewProc("TranslateMessage")
	procDispatchMsgW    = user32DLL.NewProc("DispatchMessageW")
	procGetClientRectW  = user32DLL.NewProc("GetClientRect")
)

type winMsg struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	PtX     int32
	PtY     int32
}

func (w *WebView) onControllerCompleted(res uintptr, ctrl *iCoreWebView2Controller) uintptr {
	if ctrl == nil || int32(res) < 0 {
		w.initErr = fmt.Errorf("controller completed with error: 0x%08x", uint32(res))
		atomic.StoreUint32(&w.inited, 1)
		return res
	}
	_, _, _ = ctrl.vtbl.AddRef.call(uintptr(unsafe.Pointer(ctrl)))
	w.controller = ctrl

	// Query ICoreWebView2Controller2 for transparent background support
	var c2 *iCoreWebView2Controller
	if hr, _, _ := ctrl.vtbl.QueryInterface.call(uintptr(unsafe.Pointer(ctrl)), uintptr(unsafe.Pointer(&iidController2)), uintptr(unsafe.Pointer(&c2))); hr == 0 && c2 != nil {
		w.controller2 = c2
	}
	// Query ICoreWebView2Controller3 for raw pixel bounds mode
	var c3 *iCoreWebView2Controller
	if hr, _, _ := ctrl.vtbl.QueryInterface.call(uintptr(unsafe.Pointer(ctrl)), uintptr(unsafe.Pointer(&iidController3)), uintptr(unsafe.Pointer(&c3))); hr == 0 && c3 != nil {
		w.controller3 = c3
		_, _, _ = c3.vtbl.PutBoundsMode.call(uintptr(unsafe.Pointer(c3)), boundsModeUseRawPixels)
		_, _, _ = c3.vtbl.PutShouldDetectMonitorScaleChanges.call(uintptr(unsafe.Pointer(c3)), 0)
	}

	var core *iCoreWebView2
	if hr, _, _ := ctrl.vtbl.GetCoreWebView2.call(uintptr(unsafe.Pointer(ctrl)), uintptr(unsafe.Pointer(&core))); hr != 0 || core == nil {
		w.initErr = fmt.Errorf("GetCoreWebView2 failed: 0x%08x", uint32(hr))
		atomic.StoreUint32(&w.inited, 1)
		return hr
	}
	_, _, _ = core.vtbl.AddRef.call(uintptr(unsafe.Pointer(core)))
	w.webview = core

	// Query ICoreWebView2_3 for native TrySuspend / Resume idle memory saving
	var wv3 *iCoreWebView2_3
	if hr, _, _ := core.vtbl.QueryInterface.call(
		uintptr(unsafe.Pointer(core)),
		uintptr(unsafe.Pointer(&iidWebView2_3)),
		uintptr(unsafe.Pointer(&wv3)),
	); hr == 0 && wv3 != nil {
		w.webview3 = wv3
	}

	// Query ICoreWebView2_19 for native MemoryUsageTargetLevel (NORMAL / LOW)
	var wv19 *iCoreWebView2_19
	if hr, _, _ := core.vtbl.QueryInterface.call(
		uintptr(unsafe.Pointer(core)),
		uintptr(unsafe.Pointer(&iidWebView2_19)),
		uintptr(unsafe.Pointer(&wv19)),
	); hr == 0 && wv19 != nil {
		w.webview19 = wv19
	}

	var tok eventRegistrationToken
	_, _, _ = ctrl.vtbl.AddAcceleratorKeyPressed.call(uintptr(unsafe.Pointer(ctrl)), uintptr(unsafe.Pointer(w.accelHandler)), uintptr(unsafe.Pointer(&tok)))
	var lostTok eventRegistrationToken
	_, _, _ = ctrl.vtbl.AddLostFocus.call(uintptr(unsafe.Pointer(ctrl)), uintptr(unsafe.Pointer(w.lostFocusHandler)), uintptr(unsafe.Pointer(&lostTok)))

	atomic.StoreUint32(&w.inited, 1)
	return 0
}

func (w *WebView) onAcceleratorKey(args *iCoreWebView2AccelArgs) uintptr {
	if w.AcceleratorKeyCallback == nil || args == nil {
		return 0
	}
	var kind uint32
	_, _, _ = args.vtbl.GetKeyEventKind.call(uintptr(unsafe.Pointer(args)), uintptr(unsafe.Pointer(&kind)))
	if kind == keyEventKindKeyDown || kind == keyEventKindSystemKeyDown {
		var vk uint32
		_, _, _ = args.vtbl.GetVirtualKey.call(uintptr(unsafe.Pointer(args)), uintptr(unsafe.Pointer(&vk)))
		var st physicalKeyStatus
		_, _, _ = args.vtbl.GetPhysicalKeyStatus.call(uintptr(unsafe.Pointer(args)), uintptr(unsafe.Pointer(&st)))
		if st.WasKeyDown == 0 && w.AcceleratorKeyCallback(uint(vk)) {
			_, _, _ = args.vtbl.PutHandled.call(uintptr(unsafe.Pointer(args)), 1)
			return 0
		}
	}
	_, _, _ = args.vtbl.PutHandled.call(uintptr(unsafe.Pointer(args)), 0)
	return 0
}

func (w *WebView) Embed(hwnd uintptr, dataPath string) error {
	w.hwnd = hwnd
	adapter := &envCompletedAdapter{wv: w}
	if err := webviewloader.CreateCoreWebView2EnvironmentWithOptions(
		adapter,
		webviewloader.WithUserDataFolder(dataPath),
		webviewloader.WithAdditionalBrowserArguments(leanBrowserArgs),
	); err != nil {
		return fmt.Errorf("CreateCoreWebView2EnvironmentWithOptions: %w", err)
	}

	var msg winMsg
	for atomic.LoadUint32(&w.inited) == 0 {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if r == 0 || int32(r) == -1 {
			break
		}
		_, _, _ = procTranslateMsg.Call(uintptr(unsafe.Pointer(&msg)))
		_, _, _ = procDispatchMsgW.Call(uintptr(unsafe.Pointer(&msg)))
	}
	if w.initErr != nil {
		return w.initErr
	}
	if w.webview == nil || w.controller == nil {
		return fmt.Errorf("WebView2 failed to initialize")
	}
	return nil
}

func (w *WebView) SetBackgroundColor(r, g, b, a uint8) {
	if w.controller2 == nil {
		return
	}
	if a > 0 && a < 255 {
		a = 255
	}
	col := colorRGBA{A: a, R: r, G: g, B: b}
	colVal := *(*uint32)(unsafe.Pointer(&col))
	_, _, _ = w.controller2.vtbl.PutDefaultBackgroundColor.call(
		uintptr(unsafe.Pointer(w.controller2)),
		uintptr(colVal),
	)
}

func (w *WebView) ConfigureSettings(debug bool) {
	if w.webview == nil {
		return
	}
	var s *iCoreWebView2Settings
	if hr, _, _ := w.webview.vtbl.GetSettings.call(uintptr(unsafe.Pointer(w.webview)), uintptr(unsafe.Pointer(&s))); hr != 0 || s == nil {
		return
	}
	defer s.vtbl.Release.call(uintptr(unsafe.Pointer(s)))

	boolVal := func(b bool) uintptr {
		if b {
			return 1
		}
		return 0
	}
	ptr := uintptr(unsafe.Pointer(s))
	_, _, _ = s.vtbl.PutIsScriptEnabled.call(ptr, 1)
	_, _, _ = s.vtbl.PutIsStatusBarEnabled.call(ptr, 0)
	_, _, _ = s.vtbl.PutIsZoomControlEnabled.call(ptr, 0)
	_, _, _ = s.vtbl.PutAreDefaultContextMenusEnabled.call(ptr, boolVal(debug))
	_, _, _ = s.vtbl.PutAreDevToolsEnabled.call(ptr, boolVal(debug))
	_, _, _ = s.vtbl.PutIsBuiltInErrorPageEnabled.call(ptr, 0)
}

func (w *WebView) InitScript(js string) {
	if w.webview == nil {
		return
	}
	p, err := windows.UTF16PtrFromString(js)
	if err != nil {
		return
	}
	_, _, _ = w.webview.vtbl.AddScriptToExecuteOnDocumentCreated.call(
		uintptr(unsafe.Pointer(w.webview)),
		uintptr(unsafe.Pointer(p)),
		0,
	)
}

func (w *WebView) Navigate(rawURL string) {
	if w.webview == nil {
		return
	}
	p, err := windows.UTF16PtrFromString(rawURL)
	if err != nil {
		return
	}
	_, _, _ = w.webview.vtbl.Navigate.call(
		uintptr(unsafe.Pointer(w.webview)),
		uintptr(unsafe.Pointer(p)),
	)
}

func (w *WebView) Eval(js string) {
	if w.webview == nil || w.shuttingDown {
		return
	}
	p, err := windows.UTF16PtrFromString(js)
	if err != nil {
		return
	}
	_, _, _ = w.webview.vtbl.ExecuteScript.call(
		uintptr(unsafe.Pointer(w.webview)),
		uintptr(unsafe.Pointer(p)),
		0,
	)
}

func (w *WebView) Resize() {
	if w.controller == nil || w.hwnd == 0 {
		return
	}
	var rc Rect
	if ok, _, _ := procGetClientRectW.Call(w.hwnd, uintptr(unsafe.Pointer(&rc))); ok == 0 {
		return
	}
	_, _, _ = w.controller.vtbl.PutBounds.call(
		uintptr(unsafe.Pointer(w.controller)),
		uintptr(unsafe.Pointer(&rc)),
	)
}

func (w *WebView) PutZoomFactor(factor float64) {
	if w.controller == nil {
		return
	}
	_, _, _ = w.controller.vtbl.PutZoomFactor.call(
		uintptr(unsafe.Pointer(w.controller)),
		uintptr(math.Float64bits(factor)),
	)
}

func (w *WebView) Show() {
	if w.controller == nil {
		return
	}
	_, _, _ = w.controller.vtbl.PutIsVisible.call(uintptr(unsafe.Pointer(w.controller)), 1)
}

func (w *WebView) Hide() {
	if w.controller == nil {
		return
	}
	_, _, _ = w.controller.vtbl.PutIsVisible.call(uintptr(unsafe.Pointer(w.controller)), 0)
}

func (w *WebView) Focus() {
	if w.controller == nil {
		return
	}
	_, _, _ = w.controller.vtbl.MoveFocus.call(uintptr(unsafe.Pointer(w.controller)), moveFocusReasonProgrammatic)
}

func (w *WebView) NotifyParentWindowPositionChanged() {
	if w.controller == nil {
		return
	}
	_, _, _ = w.controller.vtbl.NotifyParentWindowPositionChanged.call(uintptr(unsafe.Pointer(w.controller)))
}

func (w *WebView) SupportsSuspend() bool {
	return w.webview3 != nil
}

func (w *WebView) TrySuspend() bool {
	if w.webview3 == nil || w.shuttingDown {
		return false
	}
	hr, _, _ := w.webview3.vtbl.TrySuspend.call(
		uintptr(unsafe.Pointer(w.webview3)),
		uintptr(unsafe.Pointer(w.suspendHandler)),
	)
	return hr == 0
}

func (w *WebView) Resume() {
	if w.webview3 == nil || w.shuttingDown {
		return
	}
	_, _, _ = w.webview3.vtbl.Resume.call(uintptr(unsafe.Pointer(w.webview3)))
	atomic.StoreUint32(&w.suspended, 0)
}

func (w *WebView) IsSuspended() bool {
	if w.webview3 == nil {
		return false
	}
	var val int32
	hr, _, _ := w.webview3.vtbl.GetIsSuspended.call(
		uintptr(unsafe.Pointer(w.webview3)),
		uintptr(unsafe.Pointer(&val)),
	)
	return hr == 0 && val != 0
}

func (w *WebView) SupportsMemoryTarget() bool {
	return w.webview19 != nil
}

func (w *WebView) SetMemoryUsageTargetLevel(level uint32) bool {
	if w.webview19 == nil || w.shuttingDown {
		return false
	}
	hr, _, _ := w.webview19.vtbl.PutMemoryUsageTargetLevel.call(
		uintptr(unsafe.Pointer(w.webview19)),
		uintptr(level),
	)
	return hr == 0
}

func (w *WebView) MemoryUsageTargetLevel() (uint32, bool) {
	if w.webview19 == nil {
		return 0, false
	}
	var level uint32
	hr, _, _ := w.webview19.vtbl.GetMemoryUsageTargetLevel.call(
		uintptr(unsafe.Pointer(w.webview19)),
		uintptr(unsafe.Pointer(&level)),
	)
	return level, hr == 0
}

func (w *WebView) BrowserProcessID() uint32 {
	if w.webview == nil {
		return 0
	}
	var pid uint32
	hr, _, _ := w.webview.vtbl.GetBrowserProcessID.call(
		uintptr(unsafe.Pointer(w.webview)),
		uintptr(unsafe.Pointer(&pid)),
	)
	if hr != 0 {
		return 0
	}
	return pid
}

func (w *WebView) ShuttingDown() {
	w.shuttingDown = true
}

func (w *WebView) Close() {
	w.shuttingDown = true
	if w.webview19 != nil {
		_, _, _ = w.webview19.vtbl.Release.call(uintptr(unsafe.Pointer(w.webview19)))
		w.webview19 = nil
	}
	if w.webview3 != nil {
		_, _, _ = w.webview3.vtbl.Release.call(uintptr(unsafe.Pointer(w.webview3)))
		w.webview3 = nil
	}
	if w.webview != nil {
		_, _, _ = w.webview.vtbl.Release.call(uintptr(unsafe.Pointer(w.webview)))
		w.webview = nil
	}
	if w.controller3 != nil {
		_, _, _ = w.controller3.vtbl.Release.call(uintptr(unsafe.Pointer(w.controller3)))
		w.controller3 = nil
	}
	if w.controller2 != nil {
		_, _, _ = w.controller2.vtbl.Release.call(uintptr(unsafe.Pointer(w.controller2)))
		w.controller2 = nil
	}
	if w.controller != nil {
		_, _, _ = w.controller.vtbl.Close.call(uintptr(unsafe.Pointer(w.controller)))
		_, _, _ = w.controller.vtbl.Release.call(uintptr(unsafe.Pointer(w.controller)))
		w.controller = nil
	}
	if w.env != nil {
		_, _, _ = w.env.vtbl.Release.call(uintptr(unsafe.Pointer(w.env)))
		w.env = nil
	}
}
