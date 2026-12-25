//go:build windows
// +build windows

package edge

import (
	"log"
	"math"
	"os"
	"path/filepath"
	"sync/atomic"
	"unsafe"

	"github.com/jchv/go-webview2/internal/w32"
	"golang.org/x/sys/windows"
)

type Chromium struct {
	zoom                  float64 // the page's zoom (0 = never set)
	hwnd                  uintptr
	focusOnInit           bool
	controller            *ICoreWebView2Controller
	webview               *ICoreWebView2
	inited                uintptr
	envCompleted          *iCoreWebView2CreateCoreWebView2EnvironmentCompletedHandler
	controllerCompleted   *iCoreWebView2CreateCoreWebView2ControllerCompletedHandler
	webMessageReceived    *iCoreWebView2WebMessageReceivedEventHandler
	permissionRequested   *iCoreWebView2PermissionRequestedEventHandler
	webResourceRequested  *iCoreWebView2WebResourceRequestedEventHandler
	acceleratorKeyPressed *ICoreWebView2AcceleratorKeyPressedEventHandler
	navigationCompleted   *ICoreWebView2NavigationCompletedEventHandler
	processFailed         *ICoreWebView2ProcessFailedEventHandler
	trySuspendCompleted   *ICoreWebView2TrySuspendCompletedHandler
	asleep                bool
	whileAsleep           []string

	// to start WebView2 again when its browser process ends
	dataPath   string
	inits      []string // scripts added with Init, in order
	url        string   // the page last navigated to
	recreating bool

	environment *ICoreWebView2Environment

	// Settings
	DataPath string
	Debug    bool // context menu and developer tools

	// Dispatch runs f on the UI thread later (set by the window).
	Dispatch func(f func())

	// permissions
	permissions      map[CoreWebView2PermissionKind]CoreWebView2PermissionState
	globalPermission *CoreWebView2PermissionState

	// Callbacks
	MessageCallback              func(string)
	WebResourceRequestedCallback func(request *ICoreWebView2WebResourceRequest, args *ICoreWebView2WebResourceRequestedEventArgs)
	NavigationCompletedCallback  func(sender *ICoreWebView2, args *ICoreWebView2NavigationCompletedEventArgs)
	// ProcessFailedCallback is told when a WebView2 process fails (its kind).
	ProcessFailedCallback func(kind int)
	// RecreatedCallback is told when WebView2 was started again after its
	// browser process ended (true) or that failed (false).
	RecreatedCallback      func(ok bool)
	AcceleratorKeyCallback func(uint) bool
}

func NewChromium() *Chromium {
	e := &Chromium{}
	/*
	 All these handlers are passed to native code through syscalls with 'uintptr(unsafe.Pointer(handler))' and we know
	 that a pointer to those will be kept in the native code. Furthermore these handlers als contain pointer to other Go
	 structs like the vtable.
	 This violates the unsafe.Pointer rule '(4) Conversion of a Pointer to a uintptr when calling syscall.Syscall.' because
	 theres no guarantee that Go doesn't move these objects.
	 AFAIK currently the Go runtime doesn't move HEAP objects, so we should be safe with these handlers. But they don't
	 guarantee it, because in the future Go might use a compacting GC.
	 There's a proposal to add a runtime.Pin function, to prevent moving pinned objects, which would allow to easily fix
	 this issue by just pinning the handlers. The https://go-review.googlesource.com/c/go/+/367296/ should land in Go 1.19.
	*/
	e.envCompleted = newICoreWebView2CreateCoreWebView2EnvironmentCompletedHandler(e)
	e.controllerCompleted = newICoreWebView2CreateCoreWebView2ControllerCompletedHandler(e)
	e.webMessageReceived = newICoreWebView2WebMessageReceivedEventHandler(e)
	e.permissionRequested = newICoreWebView2PermissionRequestedEventHandler(e)
	e.webResourceRequested = newICoreWebView2WebResourceRequestedEventHandler(e)
	e.acceleratorKeyPressed = newICoreWebView2AcceleratorKeyPressedEventHandler(e)
	e.navigationCompleted = newICoreWebView2NavigationCompletedEventHandler(e)
	e.processFailed = newICoreWebView2ProcessFailedEventHandler(e)
	e.permissions = make(map[CoreWebView2PermissionKind]CoreWebView2PermissionState)

	return e
}

func (e *Chromium) Embed(hwnd uintptr) bool {
	e.hwnd = hwnd

	dataPath := e.DataPath
	if dataPath == "" {
		currentExePath := make([]uint16, windows.MAX_PATH)
		_, err := windows.GetModuleFileName(windows.Handle(0), &currentExePath[0], windows.MAX_PATH)
		if err != nil {
			// What to do here?
			return false
		}
		currentExeName := filepath.Base(windows.UTF16ToString(currentExePath))
		dataPath = filepath.Join(os.Getenv("AppData"), currentExeName)
	}
	e.dataPath = dataPath

	res, err := createCoreWebView2EnvironmentWithOptions(nil, windows.StringToUTF16Ptr(dataPath), 0, e.envCompleted)
	if err != nil {
		log.Printf("Error calling Webview2Loader: %v", err)
		return false
	} else if res != 0 {
		log.Printf("Result: %08x", res)
		return false
	}
	var msg w32.Msg
	for {
		if atomic.LoadUintptr(&e.inited) != 0 {
			break
		}
		r, _, _ := w32.User32GetMessageW.Call(
			uintptr(unsafe.Pointer(&msg)),
			0,
			0,
			0,
		)
		if r == 0 {
			break
		}
		_, _, _ = w32.User32TranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		_, _, _ = w32.User32DispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
	e.Init("window.external={invoke:s=>window.chrome.webview.postMessage(s)}")
	return true
}

func (e *Chromium) Navigate(url string) {
	e.url = url
	if e.webview == nil {
		return
	}
	_, _, _ = e.webview.vtbl.Navigate.Call(
		uintptr(unsafe.Pointer(e.webview)),
		uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(url))),
	)
}

func (e *Chromium) NavigateToString(htmlContent string) {
	_, _, _ = e.webview.vtbl.NavigateToString.Call(
		uintptr(unsafe.Pointer(e.webview)),
		uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(htmlContent))),
	)
}

func (e *Chromium) Init(script string) {
	e.inits = append(e.inits, script)
	e.addScript(script)
}

func (e *Chromium) addScript(script string) {
	if e.webview == nil {
		return
	}
	_, _, _ = e.webview.vtbl.AddScriptToExecuteOnDocumentCreated.Call(
		uintptr(unsafe.Pointer(e.webview)),
		uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(script))),
		0,
	)
}

func (e *Chromium) Eval(script string) {
	if e.asleep {
		// held until Wake, so nothing the page waits for is lost
		if len(e.whileAsleep) < 1000 {
			e.whileAsleep = append(e.whileAsleep, script)
		}
		return
	}
	if e.webview == nil { // being started again: the page loads anew anyway
		return
	}
	_script, err := windows.UTF16PtrFromString(script)
	if err != nil {
		log.Fatal(err)
	}

	_, _, _ = e.webview.vtbl.ExecuteScript.Call(
		uintptr(unsafe.Pointer(e.webview)),
		uintptr(unsafe.Pointer(_script)),
		0,
	)
}

func (e *Chromium) Show() error {
	if e.controller == nil {
		return nil
	}
	return e.controller.PutIsVisible(true)
}

func (e *Chromium) Hide() error {
	if e.controller == nil {
		return nil
	}
	return e.controller.PutIsVisible(false)
}

func (e *Chromium) QueryInterface(_, _ uintptr) uintptr {
	return 0
}

func (e *Chromium) AddRef() uintptr {
	return 1
}

func (e *Chromium) Release() uintptr {
	return 1
}

func (e *Chromium) EnvironmentCompleted(res uintptr, env *ICoreWebView2Environment) uintptr {
	if int64(res) < 0 {
		if e.recreating {
			e.recreateFailed(res)
			return 0
		}
		log.Fatalf("Creating environment failed with %08x", res)
	}
	_, _, _ = env.vtbl.AddRef.Call(uintptr(unsafe.Pointer(env)))
	e.environment = env

	_, _, _ = env.vtbl.CreateCoreWebView2Controller.Call(
		uintptr(unsafe.Pointer(env)),
		e.hwnd,
		uintptr(unsafe.Pointer(e.controllerCompleted)),
	)
	return 0
}

func (e *Chromium) CreateCoreWebView2ControllerCompleted(res uintptr, controller *ICoreWebView2Controller) uintptr {
	if int64(res) < 0 {
		if e.recreating {
			e.recreateFailed(res)
			return 0
		}
		log.Fatalf("Creating controller failed with %08x", res)
	}
	_, _, _ = controller.vtbl.AddRef.Call(uintptr(unsafe.Pointer(controller)))
	e.controller = controller

	var token _EventRegistrationToken
	_, _, _ = controller.vtbl.GetCoreWebView2.Call(
		uintptr(unsafe.Pointer(controller)),
		uintptr(unsafe.Pointer(&e.webview)),
	)
	_, _, _ = e.webview.vtbl.AddRef.Call(
		uintptr(unsafe.Pointer(e.webview)),
	)
	_, _, _ = e.webview.vtbl.AddWebMessageReceived.Call(
		uintptr(unsafe.Pointer(e.webview)),
		uintptr(unsafe.Pointer(e.webMessageReceived)),
		uintptr(unsafe.Pointer(&token)),
	)
	_, _, _ = e.webview.vtbl.AddPermissionRequested.Call(
		uintptr(unsafe.Pointer(e.webview)),
		uintptr(unsafe.Pointer(e.permissionRequested)),
		uintptr(unsafe.Pointer(&token)),
	)
	_, _, _ = e.webview.vtbl.AddWebResourceRequested.Call(
		uintptr(unsafe.Pointer(e.webview)),
		uintptr(unsafe.Pointer(e.webResourceRequested)),
		uintptr(unsafe.Pointer(&token)),
	)
	_, _, _ = e.webview.vtbl.AddNavigationCompleted.Call(
		uintptr(unsafe.Pointer(e.webview)),
		uintptr(unsafe.Pointer(e.navigationCompleted)),
		uintptr(unsafe.Pointer(&token)),
	)

	_ = e.controller.AddAcceleratorKeyPressed(e.acceleratorKeyPressed, &token)
	_, _, _ = e.webview.vtbl.AddProcessFailed.Call(
		uintptr(unsafe.Pointer(e.webview)),
		uintptr(unsafe.Pointer(e.processFailed)),
		uintptr(unsafe.Pointer(&token)),
	)
	// before the page paints (and while a resize waits for it) the view shows
	// this colour: dark like the program, not a white flash
	if c2 := controller.GetICoreWebView2Controller2(); c2 != nil {
		_ = c2.PutDefaultBackgroundColor(COREWEBVIEW2_COLOR{A: 255, R: 5, G: 1, B: 2})
	}

	atomic.StoreUintptr(&e.inited, 1)

	if e.recreating {
		// the same settings, scripts and page as before, at the window's size
		if st, err := e.webview.GetSettings(); err == nil {
			_ = st.PutAreDefaultContextMenusEnabled(e.Debug)
			_ = st.PutAreDevToolsEnabled(e.Debug)
		}
		for _, js := range e.inits {
			e.addScript(js)
		}
		e.Resize()
		if e.zoom > 0 {
			e.SetZoom(e.zoom)
		}
		_ = e.controller.PutIsVisible(true)
		_ = e.controller.NotifyParentWindowPositionChanged()
		e.recreating = false
		if e.url != "" {
			e.Navigate(e.url)
		}
		e.Focus()
		if e.RecreatedCallback != nil {
			e.RecreatedCallback(true)
		}
		return 0
	}

	if e.focusOnInit {
		e.Focus()
	}

	return 0
}

// recreate starts WebView2 again in the same window after its browser
// process ended (a crash, often caused by a program that hooks into it): a
// window left like that stays black until it is closed. Call it on the UI
// thread.
func (e *Chromium) recreate() {
	if e.recreating || e.hwnd == 0 {
		return
	}
	e.recreating = true
	e.asleep, e.whileAsleep = false, nil
	if old := e.controller; old != nil {
		_, _, _ = old.vtbl.Close.Call(uintptr(unsafe.Pointer(old)))
	}
	e.controller, e.webview, e.environment = nil, nil, nil
	res, err := createCoreWebView2EnvironmentWithOptions(nil, windows.StringToUTF16Ptr(e.dataPath), 0, e.envCompleted)
	if err != nil || res != 0 {
		e.recreateFailed(res)
	}
}

func (e *Chromium) recreateFailed(res uintptr) {
	log.Printf("Starting WebView2 again failed with %08x", res)
	e.recreating = false
	if e.RecreatedCallback != nil {
		e.RecreatedCallback(false)
	}
}

func (e *Chromium) MessageReceived(sender *ICoreWebView2, args *iCoreWebView2WebMessageReceivedEventArgs) uintptr {
	var message *uint16
	_, _, _ = args.vtbl.TryGetWebMessageAsString.Call(
		uintptr(unsafe.Pointer(args)),
		uintptr(unsafe.Pointer(&message)),
	)
	if e.MessageCallback != nil {
		e.MessageCallback(w32.Utf16PtrToString(message))
	}
	_, _, _ = sender.vtbl.PostWebMessageAsString.Call(
		uintptr(unsafe.Pointer(sender)),
		uintptr(unsafe.Pointer(message)),
	)
	windows.CoTaskMemFree(unsafe.Pointer(message))
	return 0
}

func (e *Chromium) SetPermission(kind CoreWebView2PermissionKind, state CoreWebView2PermissionState) {
	e.permissions[kind] = state
}

func (e *Chromium) SetGlobalPermission(state CoreWebView2PermissionState) {
	e.globalPermission = &state
}

func (e *Chromium) PermissionRequested(_ *ICoreWebView2, args *iCoreWebView2PermissionRequestedEventArgs) uintptr {
	var kind CoreWebView2PermissionKind
	_, _, _ = args.vtbl.GetPermissionKind.Call(
		uintptr(unsafe.Pointer(args)),
		uintptr(kind),
	)
	var result CoreWebView2PermissionState
	if e.globalPermission != nil {
		result = *e.globalPermission
	} else {
		var ok bool
		result, ok = e.permissions[kind]
		if !ok {
			result = CoreWebView2PermissionStateDefault
		}
	}
	_, _, _ = args.vtbl.PutState.Call(
		uintptr(unsafe.Pointer(args)),
		uintptr(result),
	)
	return 0
}

func (e *Chromium) WebResourceRequested(sender *ICoreWebView2, args *ICoreWebView2WebResourceRequestedEventArgs) uintptr {
	req, err := args.GetRequest()
	if err != nil {
		log.Fatal(err)
	}
	if e.WebResourceRequestedCallback != nil {
		e.WebResourceRequestedCallback(req, args)
	}
	return 0
}

func (e *Chromium) AddWebResourceRequestedFilter(filter string, ctx COREWEBVIEW2_WEB_RESOURCE_CONTEXT) {
	err := e.webview.AddWebResourceRequestedFilter(filter, ctx)
	if err != nil {
		log.Fatal(err)
	}
}

func (e *Chromium) Environment() *ICoreWebView2Environment {
	return e.environment
}

// AcceleratorKeyPressed is called when an accelerator key is pressed.
// If the AcceleratorKeyCallback method has been set, it will defer handling of the keypress
// to the callback. That callback returns a bool indicating if the event was handled.
func (e *Chromium) AcceleratorKeyPressed(sender *ICoreWebView2Controller, args *ICoreWebView2AcceleratorKeyPressedEventArgs) uintptr {
	if e.AcceleratorKeyCallback == nil {
		return 0
	}
	eventKind, _ := args.GetKeyEventKind()
	if eventKind == COREWEBVIEW2_KEY_EVENT_KIND_KEY_DOWN ||
		eventKind == COREWEBVIEW2_KEY_EVENT_KIND_SYSTEM_KEY_DOWN {
		virtualKey, _ := args.GetVirtualKey()
		status, _ := args.GetPhysicalKeyStatus()
		if !status.WasKeyDown {
			_ = args.PutHandled(e.AcceleratorKeyCallback(virtualKey))
			return 0
		}
	}
	_ = args.PutHandled(false)
	return 0
}

func (e *Chromium) GetSettings() (*ICoreWebViewSettings, error) {
	return e.webview.GetSettings()
}

func (e *Chromium) GetController() *ICoreWebView2Controller {
	return e.controller
}

func boolToInt(input bool) int {
	if input {
		return 1
	}
	return 0
}

// ProcessFailed reloads the page when its process ended or stopped
// answering, and starts WebView2 again when its browser process ended (a
// blank or black window otherwise stays that way). The graphics process
// comes back by itself.
func (e *Chromium) ProcessFailed(sender *ICoreWebView2, args *ICoreWebView2ProcessFailedEventArgs) uintptr {
	switch args.Kind() {
	case ProcessFailedBrowserExited:
		if e.Dispatch != nil && sender == e.webview {
			e.Dispatch(e.recreate)
		}
	case ProcessFailedRenderExited, ProcessFailedRenderUnresponsive, ProcessFailedFrameRenderExited:
		e.asleep = false
		e.whileAsleep = nil
		_, _, _ = sender.vtbl.Reload.Call(uintptr(unsafe.Pointer(sender)))
	}
	if e.ProcessFailedCallback != nil {
		e.ProcessFailedCallback(args.Kind())
	}
	return 0
}

func (e *Chromium) NavigationCompleted(sender *ICoreWebView2, args *ICoreWebView2NavigationCompletedEventArgs) uintptr {
	if e.NavigationCompletedCallback != nil {
		e.NavigationCompletedCallback(sender, args)
	}
	return 0
}

func (e *Chromium) NotifyParentWindowPositionChanged() error {
	//It looks like the wndproc function is called before the controller initialization is complete.
	//Because of this the controller is nil
	if e.controller == nil {
		return nil
	}
	return e.controller.NotifyParentWindowPositionChanged()
}

func (e *Chromium) Focus() {
	if e.controller == nil {
		e.focusOnInit = true
		return
	}
	_ = e.controller.MoveFocus(COREWEBVIEW2_MOVE_FOCUS_REASON_PROGRAMMATIC)
}

// TrySuspendCompleted is called when WebView2 has (or hasn't) suspended the page.
func (e *Chromium) TrySuspendCompleted(errorCode uintptr, isSuccessful bool) uintptr {
	return 0
}

// Sleep hides the page and asks WebView2 to suspend it: its scripts stop and
// it gives back most of its memory until Wake. Call it on the UI thread.
func (e *Chromium) Sleep() {
	if e.controller == nil || e.webview == nil || e.asleep {
		return
	}
	_ = e.controller.PutIsVisible(false)
	if wv3 := e.webview.GetICoreWebView2_3(); wv3 != nil {
		if e.trySuspendCompleted == nil {
			e.trySuspendCompleted = newICoreWebView2TrySuspendCompletedHandler(e)
		}
		_ = wv3.TrySuspend(e.trySuspendCompleted)
	}
	e.asleep = true
}

// SetZoom sets the page's zoom (1 = 100%) and keeps it for a window that is
// started again. Call it on the UI thread.
func (e *Chromium) SetZoom(z float64) {
	e.zoom = z
	if e.controller != nil && z > 0 { // a float argument travels as its bits
		_, _, _ = e.controller.vtbl.PutZoomFactor.Call(uintptr(unsafe.Pointer(e.controller)), uintptr(math.Float64bits(z)))
	}
}

// Kick hides the page and shows it again so WebView2 makes a fresh picture
// of it at the window's current size. Call it on the UI thread.
func (e *Chromium) Kick() {
	if e.controller == nil || e.asleep {
		return
	}
	_ = e.controller.PutIsVisible(false)
	_ = e.controller.PutIsVisible(true)
	e.Resize()
	_ = e.controller.NotifyParentWindowPositionChanged()
}

// Reload loads the page again. Call it on the UI thread.
func (e *Chromium) Reload() {
	if e.webview == nil {
		return
	}
	e.asleep = false
	e.whileAsleep = nil
	_, _, _ = e.webview.vtbl.Reload.Call(uintptr(unsafe.Pointer(e.webview)))
}

// BrowserVersion is the WebView2 runtime's version.
func (e *Chromium) BrowserVersion() string {
	if e.environment == nil {
		return ""
	}
	var p *uint16
	r, _, _ := e.environment.vtbl.GetBrowserVersionString.Call(uintptr(unsafe.Pointer(e.environment)), uintptr(unsafe.Pointer(&p)))
	if r != 0 || p == nil {
		return ""
	}
	v := w32.Utf16PtrToString(p)
	windows.CoTaskMemFree(unsafe.Pointer(p))
	return v
}

// Wake resumes the page and shows it again. Call it on the UI thread.
func (e *Chromium) Wake() {
	if e.controller == nil || e.webview == nil || !e.asleep {
		return
	}
	if wv3 := e.webview.GetICoreWebView2_3(); wv3 != nil {
		_ = wv3.Resume()
	}
	_ = e.controller.PutIsVisible(true)
	e.asleep = false
	held := e.whileAsleep
	e.whileAsleep = nil
	for _, js := range held {
		e.Eval(js)
	}
}
