package edge

import "unsafe"

// ProcessFailed: a WebView2 process (the page's, the graphics one...) ended
// or stopped answering.

type _ICoreWebView2ProcessFailedEventHandlerVtbl struct {
	_IUnknownVtbl
	Invoke ComProc
}

type ICoreWebView2ProcessFailedEventHandler struct {
	vtbl *_ICoreWebView2ProcessFailedEventHandlerVtbl
	impl _ICoreWebView2ProcessFailedEventHandlerImpl
}

func _ICoreWebView2ProcessFailedEventHandlerIUnknownQueryInterface(this *ICoreWebView2ProcessFailedEventHandler, refiid, object uintptr) uintptr {
	return this.impl.QueryInterface(refiid, object)
}

func _ICoreWebView2ProcessFailedEventHandlerIUnknownAddRef(this *ICoreWebView2ProcessFailedEventHandler) uintptr {
	return this.impl.AddRef()
}

func _ICoreWebView2ProcessFailedEventHandlerIUnknownRelease(this *ICoreWebView2ProcessFailedEventHandler) uintptr {
	return this.impl.Release()
}

func _ICoreWebView2ProcessFailedEventHandlerInvoke(this *ICoreWebView2ProcessFailedEventHandler, sender *ICoreWebView2, args *ICoreWebView2ProcessFailedEventArgs) uintptr {
	return this.impl.ProcessFailed(sender, args)
}

type _ICoreWebView2ProcessFailedEventHandlerImpl interface {
	_IUnknownImpl
	ProcessFailed(sender *ICoreWebView2, args *ICoreWebView2ProcessFailedEventArgs) uintptr
}

var _ICoreWebView2ProcessFailedEventHandlerFn = _ICoreWebView2ProcessFailedEventHandlerVtbl{
	_IUnknownVtbl{
		NewComProc(_ICoreWebView2ProcessFailedEventHandlerIUnknownQueryInterface),
		NewComProc(_ICoreWebView2ProcessFailedEventHandlerIUnknownAddRef),
		NewComProc(_ICoreWebView2ProcessFailedEventHandlerIUnknownRelease),
	},
	NewComProc(_ICoreWebView2ProcessFailedEventHandlerInvoke),
}

func newICoreWebView2ProcessFailedEventHandler(impl _ICoreWebView2ProcessFailedEventHandlerImpl) *ICoreWebView2ProcessFailedEventHandler {
	return &ICoreWebView2ProcessFailedEventHandler{
		vtbl: &_ICoreWebView2ProcessFailedEventHandlerFn,
		impl: impl,
	}
}

type _ICoreWebView2ProcessFailedEventArgsVtbl struct {
	_IUnknownVtbl
	GetProcessFailedKind ComProc
}

// ICoreWebView2ProcessFailedEventArgs says which process failed.
type ICoreWebView2ProcessFailedEventArgs struct {
	vtbl *_ICoreWebView2ProcessFailedEventArgsVtbl
}

// Kinds of process failure (COREWEBVIEW2_PROCESS_FAILED_KIND).
const (
	ProcessFailedBrowserExited      = 0
	ProcessFailedRenderExited       = 1
	ProcessFailedRenderUnresponsive = 2
	ProcessFailedFrameRenderExited  = 3
	ProcessFailedGPUExited          = 6
)

// Kind is which process failed (-1 when it can't be read).
func (a *ICoreWebView2ProcessFailedEventArgs) Kind() int {
	var k int32 = -1
	if a == nil {
		return -1
	}
	_, _, _ = a.vtbl.GetProcessFailedKind.Call(uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(&k)))
	return int(k)
}
