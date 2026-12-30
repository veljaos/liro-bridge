//go:build windows

package ui

// The handler objects this package implements (direction 2 from
// com_windows.go's doc comment), and the thin Go wrappers around the
// WebView2 interfaces this package calls into (direction 1). Every slot
// index is annotated with the WebView2.idl interface and method it
// corresponds to, in declaration order starting after IUnknown's three
// slots (0=QueryInterface, 1=AddRef, 2=Release) — see D-080.
import (
	"fmt"
	"log/slog"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

// --- ICoreWebView2CreateCoreWebView2EnvironmentCompletedHandler ---
// (IDL: interface ...EnvironmentCompletedHandler : IUnknown { HRESULT
// Invoke(HRESULT errorCode, ICoreWebView2Environment* result); })

type environmentCompletedHandler struct {
	comBase
	hr   uintptr
	env  uintptr
	done bool
}

// newEnvironmentCompletedHandler creates the handler and pins it. Every
// handler constructor in this file ends with pinHandler for the reason
// com_windows.go's pinning commentary sets out: WebView2 is handed the
// object's bare address and calls back into it later, so the object
// must neither move nor be collected in between, and neither property
// holds for an ordinary Go value.
func newEnvironmentCompletedHandler() *environmentCompletedHandler {
	h := &environmentCompletedHandler{}
	h.vtbl = uintptr(unsafe.Pointer(environmentCompletedVtbl))
	h.refs = 1
	pinHandler(h)
	return h
}

// environmentCompletedInvoke is called by the WebView2 runtime,
// synchronously, from inside this thread's own message loop (COM
// apartment marshaling delivers it via a posted message — see
// window_windows.go's package doc comment). It never runs concurrently
// with the loop that reads h.done, so plain field writes are safe with
// no atomics.
// environmentCompletedInvoke must AddRef env itself before returning:
// the pointer WebView2Loader hands to a *CompletedHandler is a borrowed
// reference, valid only for the duration of this call, exactly like any
// other COM [out] parameter with no [retval] — [retval] out-parameters
// (ordinary property getters) transfer a reference already accounted
// for by convention, but this is not one. Without an explicit AddRef
// here, the pointer this package keeps and uses later (once pumpUntil,
// win32_windows.go, returns control to createEnvironment) would be
// dangling.
func environmentCompletedInvoke(this, hr, env uintptr) uintptr {
	h := (*environmentCompletedHandler)(unsafe.Pointer(this))
	if int32(hr) >= 0 && env != 0 {
		_, _ = comCall(env, 1) // AddRef
	}
	h.hr, h.env, h.done = hr, env, true
	return sOK
}

// --- ICoreWebView2CreateCoreWebView2ControllerCompletedHandler ---
// (IDL: HRESULT Invoke(HRESULT errorCode, ICoreWebView2Controller* result);)

type controllerCompletedHandler struct {
	comBase
	hr         uintptr
	controller uintptr
	done       bool
}

func newControllerCompletedHandler() *controllerCompletedHandler {
	h := &controllerCompletedHandler{}
	h.vtbl = uintptr(unsafe.Pointer(controllerCompletedVtbl))
	h.refs = 1
	pinHandler(h)
	return h
}

// controllerCompletedInvoke: see environmentCompletedInvoke's comment —
// the same borrowed-reference rule applies to the controller pointer.
func controllerCompletedInvoke(this, hr, controller uintptr) uintptr {
	h := (*controllerCompletedHandler)(unsafe.Pointer(this))
	if int32(hr) >= 0 && controller != 0 {
		_, _ = comCall(controller, 1) // AddRef
	}
	h.hr, h.controller, h.done = hr, controller, true
	return sOK
}

// --- ICoreWebView2NavigationCompletedEventHandler ---
// (IDL: HRESULT Invoke(ICoreWebView2* sender, ICoreWebView2NavigationCompletedEventArgs* args);)
//
// Subscribed once per window, before Navigate is called, so that
// setUpWebView2 (window_windows.go) can pump the message loop until the
// very first navigation has actually finished before returning from
// NewWindow. Without this, ExecuteScript (PostJSON's init call, the one
// carrying every localised string — F5 §2.4) races Navigate: Navigate
// only starts the load, so a script run immediately afterward can
// execute against the still-loading (or, worse, prior about:blank)
// document, before the page's own <script> tags have defined
// window.__liroReceive — "window.__liroReceive &&" then silently no-ops
// and every data-i18n label is left blank while the native window title
// and any text hard-coded in the HTML render normally. Verified directly
// against the running binary, not inferred: see docs/decisions.md.
type navigationCompletedHandler struct {
	comBase
	done bool
}

func newNavigationCompletedHandler() *navigationCompletedHandler {
	h := &navigationCompletedHandler{}
	h.vtbl = uintptr(unsafe.Pointer(navigationCompletedVtbl))
	h.refs = 1
	pinHandler(h)
	return h
}

// navigationCompletedInvoke deliberately ignores args (IsSuccess /
// WebErrorStatus): a failed navigation still unblocks setUpWebView2 —
// there is nothing more useful to do here than let the page load
// whatever it managed to load and let the rest of the window behave
// exactly as it would for any other broken page.
func navigationCompletedInvoke(this, _sender, _args uintptr) uintptr {
	h := (*navigationCompletedHandler)(unsafe.Pointer(this))
	h.done = true
	return sOK
}

// --- ICoreWebView2WebMessageReceivedEventHandler ---
// (IDL: HRESULT Invoke(ICoreWebView2* sender, ICoreWebView2WebMessageReceivedEventArgs* args);)

type webMessageReceivedHandler struct {
	comBase
	onMessage func(Message)
}

func newWebMessageReceivedHandler(onMessage func(Message)) *webMessageReceivedHandler {
	h := &webMessageReceivedHandler{onMessage: onMessage}
	h.vtbl = uintptr(unsafe.Pointer(webMessageReceivedVtbl))
	h.refs = 1
	pinHandler(h)
	return h
}

// webMessageReceivedInvoke reads WebMessageAsJson (IDL:
// ICoreWebView2WebMessageReceivedEventArgs, [propget] WebMessageAsJson,
// slot 4 = 3 (get_Source) + 1) and hands the raw bytes to
// dispatchMessage (messages.go), which validates before anything is
// acted on (F5 §2.4).
func webMessageReceivedInvoke(this, _sender, args uintptr) uintptr {
	h := (*webMessageReceivedHandler)(unsafe.Pointer(this))
	var pin runtime.Pinner
	defer pin.Unpin()
	var jsonPtr uintptr
	if _, err := comCall(args, 4, pinPtr(&pin, &jsonPtr)); err != nil {
		slog.Warn("ui: WebMessageAsJson failed", "error", err)
		return sOK
	}
	raw := stringFromLPWSTR(jsonPtr)
	dispatchMessage(h.onMessage, []byte(raw))
	return sOK
}

// --- ICoreWebView2ExecuteScriptCompletedHandler ---
// (IDL: HRESULT Invoke(HRESULT errorCode, LPCWSTR result);)
//
// A fresh instance is created per ExecuteScript call (window_windows.go's
// coreWebView2Eval), mirroring environmentCompletedHandler/
// controllerCompletedHandler above — the shared vtable singleton
// (com_windows.go) is what stays fixed, not the object. This exists
// because Window.Eval (used by the settings window to read back its
// form state through ExecuteScript's own return-value channel, rather
// than widening the page->Go message surface past the three types F5
// §2.4 specifies — see D-08x) needs each call's own result, not a
// shared, overwritten-by-the-next-call field.
type executeScriptCompletedHandler struct {
	comBase
	hr     uintptr
	result string
	done   bool
}

func newExecuteScriptCompletedHandler() *executeScriptCompletedHandler {
	h := &executeScriptCompletedHandler{}
	h.vtbl = uintptr(unsafe.Pointer(executeScriptCompletedVtbl))
	h.refs = 1
	pinHandler(h)
	return h
}

// executeScriptCompletedInvoke's result parameter is `[in] LPCWSTR`,
// not `[out, retval]` (contrast WebMessageAsJson above) — WebView2.idl
// documents ownership only for retval out-parameters ("the caller must
// free with CoTaskMemFree"); an [in] parameter is the callee's own
// memory for the duration of the call and must not be freed here, so
// its content is copied out (windows.UTF16PtrToString) rather than
// retaining the pointer.
func executeScriptCompletedInvoke(this, hr, result uintptr) uintptr {
	h := (*executeScriptCompletedHandler)(unsafe.Pointer(this))
	if int32(hr) < 0 {
		slog.Warn("ui: ExecuteScript reported failure", "hresult", fmt.Sprintf("0x%08X", uint32(hr)))
	} else if result != 0 {
		h.result = windows.UTF16PtrToString((*uint16)(unsafe.Pointer(result)))
	}
	h.hr, h.done = hr, true
	return sOK
}

// --- Thin wrappers over the interfaces this package calls into ---

// environmentCreateController calls
// ICoreWebView2Environment::CreateCoreWebView2Controller (IDL slot 3)
// and pumps the message loop until the completion handler fires.
//
// This is the call D-101 measured hanging roughly one time in
// twenty-five. The handler was stack-allocated; pumpUntil is a deep
// call chain that runs foreign callbacks on this goroutine, so it
// regularly needs more stack than the goroutine has, and growing a
// stack copies it to a new address. WebView2 then invoked the handler
// at the address it had been given — inside the abandoned copy — so
// `done` was set on memory nothing reads, and the loop below waited
// forever. newControllerCompletedHandler now pins the handler, which
// both puts it on the heap and keeps it there.
func environmentCreateController(env uintptr, hwnd uintptr) (uintptr, error) {
	h := newControllerCompletedHandler()
	defer h.release()
	if _, err := comCall(env, 3, hwnd, h.addr()); err != nil {
		return 0, fmt.Errorf("CreateCoreWebView2Controller: %w", err)
	}
	pumpUntil(func() bool { return h.done })
	if int32(h.hr) < 0 {
		return 0, fmt.Errorf("CreateCoreWebView2Controller completed with HRESULT 0x%08X", uint32(h.hr))
	}
	return h.controller, nil
}

// controllerSetBounds calls ICoreWebView2Controller::put_Bounds (IDL
// slot 6: 3=get_IsVisible? no — slots: 3 propget IsVisible, 4 propput
// IsVisible, 5 propget Bounds, 6 propput Bounds).
func controllerSetBounds(controller uintptr, x, y, w, h int32) error {
	var pin runtime.Pinner
	defer pin.Unpin()
	r := rect{Left: x, Top: y, Right: x + w, Bottom: y + h}
	_, err := comCall(controller, 6, pinPtr(&pin, &r))
	return err
}

// controllerSetVisible calls ICoreWebView2Controller::put_IsVisible
// (IDL slot 4).
func controllerSetVisible(controller uintptr, visible bool) error {
	v := uintptr(0)
	if visible {
		v = 1
	}
	_, err := comCall(controller, 4, v)
	return err
}

// controllerSetAllowExternalDrop calls
// ICoreWebView2Controller4::put_AllowExternalDrop (IDL slot 37).
// Counted from the real WebView2.idl and cross-checked against the
// slots this file already uses: ICoreWebView2Controller occupies 3..25
// (put_IsVisible=4 and put_Bounds=6 above, Close=24 and
// get_CoreWebView2=25 below, all confirmed working), Controller2 adds
// 26..27, Controller3 adds 28..35, and Controller4's two methods are
// 36 (propget) and 37 (propput).
//
// controller must already be the ICoreWebView2Controller4-queried
// pointer, not the base controller — slot 37 does not exist on that
// vtable. Its own doc comment on the property: "The default value is
// TRUE"; setting it FALSE is what lets a host application handle
// dropped files itself.
func controllerSetAllowExternalDrop(controller4 uintptr, allow bool) error {
	v := uintptr(0)
	if allow {
		v = 1
	}
	_, err := comCall(controller4, 37, v)
	return err
}

// moveFocusReasonProgrammatic is COREWEBVIEW2_MOVE_FOCUS_REASON_PROGRAMMATIC
// (0): focus is being set by the host rather than by a Tab from either
// direction (1 is NEXT, 2 is PREVIOUS).
const moveFocusReasonProgrammatic = 0

// controllerMoveFocus calls ICoreWebView2Controller::MoveFocus (IDL slot
// 12), which puts the keyboard inside the page.
//
// D55/D-504: **the page never had the keyboard on Windows.** Escape was
// pressed on the origin window with another window in front, and again
// after a click inside the page, and refused nothing;
// GetGUIThreadInfo reported the focused window as the host
// LiroBridgeWindow and never WebView2's Chrome_RenderWidgetHostHWND.
// Nothing in internal/ui called MoveFocus, window_windows.go had no
// WM_ACTIVATE, WM_SETFOCUS or WM_KEYDOWN case, and showAndFocusWindow
// called SetFocus on the host — so the key died in DefWindowProc and the
// listener eight of our pages register was never reached, while F5 §5.6
// promises Escape cancels on all of them. The X was the only thing that
// worked.
//
// Slot 12, counted the same way this file's other slots were and
// cross-checked against the two it has already confirmed: slots 3..25
// are ICoreWebView2Controller, with Close at 24 and get_CoreWebView2 at
// 25 (both working), and the 21 methods before Close run
// get_IsVisible(3), put_IsVisible(4), get_Bounds(5), put_Bounds(6),
// get_ZoomFactor(7), put_ZoomFactor(8), add/remove_ZoomFactorChanged
// (9, 10), SetBoundsAndZoomFactor(11), **MoveFocus(12)**,
// add/remove_MoveFocusRequested(13, 14), add/remove_GotFocus(15, 16),
// add/remove_LostFocus(17, 18), add/remove_AcceleratorKeyPressed
// (19, 20), get_ParentWindow(21), put_ParentWindow(22),
// NotifyParentWindowPositionChanged(23).
func controllerMoveFocus(controller uintptr, reason uintptr) error {
	_, err := comCall(controller, 12, reason)
	return err
}

// controllerClose calls ICoreWebView2Controller::Close (IDL slot 24:
// counted from put_IsVisible=4 through the 21 methods listed in
// WebView2.idl before Close).
func controllerClose(controller uintptr) { _, _ = comCall(controller, 24) }

// controllerGetCoreWebView2 calls
// ICoreWebView2Controller::get_CoreWebView2 (IDL slot 25, immediately
// after Close).
func controllerGetCoreWebView2(controller uintptr) (uintptr, error) {
	var pin runtime.Pinner
	defer pin.Unpin()
	var out uintptr
	if _, err := comCall(controller, 25, pinPtr(&pin, &out)); err != nil {
		return 0, err
	}
	return out, nil
}

// coreWebView2SetVirtualHost calls
// ICoreWebView2_3::SetVirtualHostNameToFolderMapping (IDL slot 71: base
// ICoreWebView2's 58 methods [3..60], plus ICoreWebView2_2's own 7
// [61..67], plus TrySuspend/Resume/get_IsSuspended [68..70], then this
// method). cw2 must already be the ICoreWebView2_3-queried pointer
// (window_windows.go does this once at setup), not the base
// ICoreWebView2 pointer — slot 71 does not exist on the base vtable.
func coreWebView2SetVirtualHost(cw2v3 uintptr, hostName, folderPath string, accessKindDeny uintptr) error {
	hBuf, err := utf16Buf(hostName)
	if err != nil {
		return err
	}
	fBuf, err := utf16Buf(folderPath)
	if err != nil {
		return err
	}
	var pin runtime.Pinner
	defer pin.Unpin()
	_, err = comCall(cw2v3, 71, pinUTF16(&pin, hBuf), pinUTF16(&pin, fBuf), accessKindDeny)
	return err
}

// coreWebView2Navigate calls ICoreWebView2::Navigate (IDL slot 5:
// 3=get_Settings, 4=get_Source, 5=Navigate).
func coreWebView2Navigate(cw2 uintptr, uri string) error {
	uBuf, err := utf16Buf(uri)
	if err != nil {
		return err
	}
	var pin runtime.Pinner
	defer pin.Unpin()
	_, err = comCall(cw2, 5, pinUTF16(&pin, uBuf))
	return err
}

// coreWebView2AddNavigationCompleted calls
// ICoreWebView2::add_NavigationCompleted (IDL slot 15: 5=Navigate,
// 6=NavigateToString, 7/8=add/remove_NavigationStarting,
// 9/10=add/remove_ContentLoading, 11/12=add/remove_SourceChanged,
// 13/14=add/remove_HistoryChanged, 15=add_NavigationCompleted). Must be
// called before coreWebView2Navigate so the subscription is active
// before the navigation it needs to observe starts.
// The returned handler must be kept until the subscription ends, and
// released with (*comBase).release then — exactly like the
// WebMessageReceived handler below, and for exactly the same reason.
// Before D-101 it was dropped on the floor the moment setUpWebView2
// returned, leaving WebView2 holding the address of an object Go was
// free to collect and reuse.
func coreWebView2AddNavigationCompleted(cw2 uintptr) (*navigationCompletedHandler, error) {
	h := newNavigationCompletedHandler()
	var pin runtime.Pinner
	defer pin.Unpin()
	var token uintptr
	if _, err := comCall(cw2, 15, h.addr(), pinPtr(&pin, &token)); err != nil {
		h.release()
		return nil, err
	}
	return h, nil
}

// coreWebView2AddWebMessageReceived calls
// ICoreWebView2::add_WebMessageReceived (IDL slot 34 — counted directly
// against the method list in the package doc comment of
// webview2_windows.go's source; see also com_windows.go's package doc).
// The returned *webMessageReceivedHandler must be kept alive by the
// caller (window_windows.go stores it on the Window) for as long as the
// subscription lives: WebView2 holds a raw pointer to it, not a Go
// reference, so nothing stops the garbage collector from reclaiming an
// otherwise-unreferenced handler object out from under the runtime —
// which then corrupts whatever WebView2 finds at that address the next
// time it touches the handler (observed directly: ICoreWebView2Controller::Close
// releases every registered event handler as part of closing, and an
// uncollected-but-unreferenced handler crashed there with SEH
// 0xc0000005 before this field was added — see D-080).
func coreWebView2AddWebMessageReceived(cw2 uintptr, onMessage func(Message)) (*webMessageReceivedHandler, error) {
	h := newWebMessageReceivedHandler(onMessage)
	var pin runtime.Pinner
	defer pin.Unpin()
	var token uintptr // EventRegistrationToken is a single __int64; 8 bytes fits one uintptr on amd64
	_, err := comCall(cw2, 34, h.addr(), pinPtr(&pin, &token))
	if err != nil {
		h.release()
		return nil, err
	}
	return h, nil
}

// coreWebView2ExecuteScript calls ICoreWebView2::ExecuteScript (IDL
// slot 29: 27=AddScriptToExecuteOnDocumentCreated,
// 28=RemoveScriptToExecuteOnDocumentCreated, 29=ExecuteScript) and pumps
// the message loop (like environmentCreateController above) until the
// completion handler fires, returning the script's JSON-encoded result
// — ExecuteScript's own result value, not a page->Go message (see
// executeScriptCompletedHandler's doc comment for why this channel,
// not a new Message type, backs Window.Eval).
func coreWebView2ExecuteScript(cw2 uintptr, script string) (string, error) {
	sBuf, err := utf16Buf(script)
	if err != nil {
		return "", err
	}
	// ExecuteScript is asynchronous: it keeps reading the script buffer
	// after this call returns, and it invokes the completion handler
	// later still. Both are pinned for the whole wait below, not merely
	// across comCall — and pinned rather than runtime.KeepAlive'd, which
	// is what this used to do: KeepAlive stops the collector freeing
	// memory and does nothing at all about a stack copy moving it, which
	// is the failure D-101 measured.
	var pin runtime.Pinner
	defer pin.Unpin()
	h := newExecuteScriptCompletedHandler()
	defer h.release()
	if _, err := comCall(cw2, 29, pinUTF16(&pin, sBuf), h.addr()); err != nil {
		return "", err
	}
	pumpUntil(func() bool { return h.done })
	if int32(h.hr) < 0 {
		return "", fmt.Errorf("ExecuteScript completed with HRESULT 0x%08X", uint32(h.hr))
	}
	return h.result, nil
}
