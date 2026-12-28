//go:build windows

package ui

// NewWindow ties together win32_windows.go (the native frame),
// loader_windows.go (finding and calling into WebView2Loader.dll) and
// webview2_windows.go (the COM calls once an environment exists) into
// one window: a native HWND with a WebView2 control filling its
// client area.
//
// Every window in this process lives on one OS thread with one STA COM
// apartment (F5 §2.1) and one WebView2 environment — uithread_windows.go
// is that thread, and J-6 is why it is one rather than one per window.
// Every COM call this package makes for a window's lifetime, Go->page or
// page->Go, is marshaled onto it. This is not an optimisation; calling a
// single-threaded-apartment COM object from any other thread is
// undefined behaviour, so PostJSON and Close must never touch a COM
// pointer directly — they hand a closure to the owning thread via
// wmRunFunc instead (see invoke below).
//
// Nothing a *caller* supplies ever runs on that thread. OnMessage,
// OnFilesDropped and OnClosed are queued by the thread that produces
// them and delivered, in order, by one goroutine per window
// (dispatchEvents below). This is not tidiness. Before it, every
// callback ran inside wndProc, so a handler that blocked — and every
// handler in this project is a send on a bounded channel, which blocks
// as soon as the code draining it is busy with something else — stopped
// the window's message loop dead. The window then had no way back:
// it did not repaint, did not answer the title bar, and Close's posted
// WM_CLOSE was never dispatched, so the window stayed on screen with
// Windows calling it "not responding". Measured directly: a settings
// window whose caller was waiting on another window froze on the ninth
// click, with its own goroutine parked in "chan send, locked to thread"
// inside webMessageReceivedInvoke.
//
// Teardown obeys the same rule, and D-101 records what happened when it
// only nearly did. One thread owns the WebView2 controller — the thread
// that created it — and it is the only thread that may release it.
// Everything else asks: Close posts WM_CLOSE and waits on closedCh for
// that thread to say it is done, and touches no COM pointer of its own.
//
// Owning the release is necessary but not sufficient, because the
// owning thread can be asked to do it twice, and can be asked while it
// is already doing it: ICoreWebView2Controller::Close runs a nested
// message loop, which dispatches whatever else is in this window's
// queue — including a second WM_CLOSE — back into wndProc, on this same
// thread, from inside the first Close. Making the release idempotent by
// zeroing pointers afterwards does not help against that, because the
// second entry reads the pointers before the first entry has finished
// with them and zeroed them. The teardown is therefore guarded by a
// flag set on entry rather than on exit (tearingDown, below), which is
// what actually makes "exactly once" true.
import (
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// coreWebView2HostResourceAccessKindDeny is
// COREWEBVIEW2_HOST_RESOURCE_ACCESS_KIND_DENY (0): other origins get no
// access to the virtual host's resources. The agent's own pages never
// need to be reachable from anywhere else.
const coreWebView2HostResourceAccessKindDeny = 0

// coreWebView2HostResourceAccessKindAllow is
// COREWEBVIEW2_HOST_RESOURCE_ACCESS_KIND_ALLOW (1): other origins may
// load the virtual host's resources.
//
// The scratch host needs it and the asset host does not. A page served
// from the asset host loading an image from the scratch host is a
// cross-origin load, and Deny is exactly what stops one — measured, not
// reasoned about: the placement window came up with its page and its
// stamp both showing a broken-image icon and nothing else wrong.
//
// "Other origins" inside one WebView2 instance means the agent's own
// page and nothing else. There is no third origin: the only two hosts
// that resolve at all in this instance are the ones mapped here, and
// neither is reachable from outside it.
const coreWebView2HostResourceAccessKindAllow = 1

type window struct {
	hwnd       uintptr
	controller uintptr
	cw2        uintptr // ICoreWebView2 (base)
	cw2v3      uintptr // ICoreWebView2_3, QueryInterface'd once at setup

	// Every handler must outlive its subscription — see
	// coreWebView2AddWebMessageReceived's doc comment. They are this
	// package's own COM references to those objects, and closeWebView
	// releases them after ICoreWebView2Controller::Close has released
	// WebView2's.
	webMessageHandler *webMessageReceivedHandler
	navHandler        *navigationCompletedHandler

	// The three guards of navguard_windows.go: this window refuses to
	// become any document but one of its own pages, and refuses to open
	// a second browser window at all. Subscribed before the first
	// Navigate, so there is no moment in the window's life during which
	// it is unguarded.
	navGuard    *navigationStartingHandler
	frameGuard  *navigationStartingHandler
	windowGuard *newWindowRequestedHandler

	widthPts, heightPts int

	// virtualHost is Options.VirtualHost, kept so Navigate can build the
	// same "https://host/path" URL setUpWebView2 built for StartPage —
	// and so that the only thing a caller can hand Navigate is a path
	// within Assets, never a URL of its own.
	virtualHost string

	// threadID is the OS thread that created this window's WebView2
	// controller and is the only one allowed to release it (see this
	// file's package doc comment). It is the process's one UI thread
	// (uithread_windows.go) and therefore the same value for every
	// window; it is kept per window anyway, because what it answers is
	// a question about this window — am I the thread allowed to touch
	// it — and an answer that happens to be shared is still that
	// window's answer. Written once, while the window is being created
	// on that thread, and only read afterwards.
	threadID uintptr

	workCh    chan func()
	closedCh  chan struct{}
	closeOnce sync.Once

	// iconSmall and iconBig are the two icons setWindowIcons loaded for
	// this window's title bar and Alt+Tab entry. WM_SETICON does not
	// take ownership and DestroyWindow does not free them, so this
	// package owns them for the window's life and gives them back in
	// wndProc's wmClose case, after DestroyWindow.
	iconSmall, iconBig uintptr

	// owner is the window this one was opened from, disabled for as
	// long as this window is up and re-enabled before it is destroyed
	// (Options.Owner). Zero when this window stands on its own.
	owner uintptr

	onMessage      func(Message)
	onClosed       func()
	onFilesDropped func([]string)
	closingFromGo  atomic.Bool

	// events is the queue between the window's own thread, which
	// produces callbacks, and dispatchEvents, which delivers them. It
	// is a slice under a mutex rather than a channel because it must
	// never make the producer wait: a channel of any fixed size
	// eventually blocks, and blocking the producer here is the defect
	// this whole arrangement exists to remove.
	eventMu     sync.Mutex
	eventQueue  []windowEvent
	eventSignal chan struct{}

	// dropTargets are this window's registered IDropTargets — one per
	// window in the hosted tree, because a drop lands on exactly one of
	// them (droptarget_windows.go). Empty when the window asked for no
	// drops, or when registration failed.
	dropTargets []*dropTarget

	// dropWatchOn and cover belong to the once-a-second watch that
	// registers windows the browser creates after the first snapshot,
	// and says when something is in front of this one
	// (dropwatch_windows.go). Both are touched only on the UI thread,
	// which is also the only thread that registers, revokes and tears
	// down — so neither needs a lock.
	dropWatchOn bool
	cover       coverState

	// tearingDown is set by the owning thread, on entry to the teardown
	// and before it releases anything, so that a second WM_CLOSE — from
	// the title bar, from Close, or dispatched by the nested message
	// loop inside ICoreWebView2Controller::Close itself — is a no-op
	// rather than a second release of the same pointers. Only ever
	// touched by the owning thread, which is why it is a plain bool: a
	// mutex here would make two threads take turns at a teardown only
	// one of them is allowed to perform at all.
	tearingDown bool

	// webViewReleased says the COM pointers below have already been
	// released. Separate from tearingDown because closeWebView is also
	// reached from setUpWebView2's failure path, which is not a WM_CLOSE
	// at all; both flags are set on entry, never on exit.
	webViewReleased bool
}

// NewWindow implements ui.NewWindow (window.go) on Windows: it spawns
// the dedicated OS thread described in this file's package doc comment,
// waits for the window and its WebView2 control to be fully ready (or
// for setup to fail), and returns only then — by the time it returns
// successfully, PostJSON is safe to call immediately.
func NewWindow(opts Options) (Window, error) {
	if opts.Width <= 0 || opts.Height <= 0 {
		return nil, fmt.Errorf("ui: Options.Width and Height must be positive")
	}

	w := &window{
		widthPts: opts.Width, heightPts: opts.Height,
		virtualHost:    opts.VirtualHost,
		workCh:         make(chan func(), 8),
		closedCh:       make(chan struct{}),
		eventSignal:    make(chan struct{}, 1),
		owner:          opts.Owner,
		onMessage:      opts.OnMessage,
		onClosed:       opts.OnClosed,
		onFilesDropped: opts.OnFilesDropped,
	}

	t, err := ensureUIThread()
	if err != nil {
		return nil, err
	}
	go w.dispatchEvents()
	var createErr error
	t.do(func() { createErr = w.create(t, opts) })
	if createErr != nil {
		return nil, createErr
	}
	return w, nil
}

// windowEvent is one queued caller callback. Exactly one field is set.
type windowEvent struct {
	message *Message
	dropped []string
	closed  bool
}

// queueEvent hands an event to dispatchEvents and returns immediately.
// Called from the window's own message-loop thread, which is why it may
// not wait for anything.
func (w *window) queueEvent(ev windowEvent) {
	w.eventMu.Lock()
	w.eventQueue = append(w.eventQueue, ev)
	w.eventMu.Unlock()
	select {
	case w.eventSignal <- struct{}{}:
	default:
	}
}

// dispatchEvents delivers queued callbacks, in order, on its own
// goroutine. It drains once more after the window has closed so that a
// message the page sent, or the OnClosed a user-driven close queued,
// is never lost to the teardown that followed it.
func (w *window) dispatchEvents() {
	for {
		select {
		case <-w.eventSignal:
			w.drainEvents()
		case <-w.closedCh:
			w.drainEvents()
			return
		}
	}
}

func (w *window) drainEvents() {
	for {
		w.eventMu.Lock()
		if len(w.eventQueue) == 0 {
			w.eventMu.Unlock()
			return
		}
		ev := w.eventQueue[0]
		w.eventQueue = w.eventQueue[1:]
		w.eventMu.Unlock()

		switch {
		case ev.message != nil:
			if w.onMessage != nil {
				w.onMessage(*ev.message)
			}
		case ev.dropped != nil:
			if w.onFilesDropped != nil {
				w.onFilesDropped(ev.dropped)
			}
		case ev.closed:
			if w.onClosed != nil {
				w.onClosed()
			}
		}
	}
}

// create builds the native frame and its WebView2 control. It runs on
// the process's one UI thread (uithread_windows.go), which is the
// thread that owns the apartment, the environment and — from here on —
// this window's controller.
//
// It does not pump: the UI thread's own loop, and the nested pumps this
// function's own calls run, are what dispatch this window's messages
// from now on. That is the whole difference from the thread-per-window
// shape it replaces.
func (w *window) create(t *uiThread, opts Options) error {
	w.threadID = currentThreadID()

	dpi := uint32(96)
	hwnd, err := w.createNativeWindow(opts, dpi)
	if err != nil {
		return err
	}
	w.hwnd = hwnd
	setWindowUserData(hwnd, unsafe.Pointer(w))
	// Task 4 (F5 second-real-run review): the real Liro mark in the
	// title bar and in Alt+Tab, for every window this package creates —
	// the tray icon already came from icon.ico, the windows did not.
	w.iconSmall, w.iconBig = setWindowIcons(hwnd)

	// The window's actual monitor — and so its actual DPI — is only
	// known once CreateWindowExW has placed it; correct the size
	// immediately if the 96 assumed above was wrong, rather than waiting
	// for a WM_DPICHANGED that will not arrive for a window created
	// directly on an already-scaled monitor.
	if real := getDpiForWindow(hwnd); real != dpi {
		dpi = real
		w.resizeToClientPoints(opts.Width, opts.Height, dpi)
	}

	if err := w.setUpWebView2(t, opts); err != nil {
		if w.owner != 0 {
			enableWindow(w.owner, true)
		}
		w.closeWebView()
		// DestroyWindow dispatches WM_DESTROY synchronously on this same
		// thread, which is what closes closedCh (wndProc's wmDestroy
		// case, below) — no separate call needed here.
		_, _, _ = procDestroyWindow.Call(hwnd)
		// This path never reaches WM_CLOSE, which is where the success
		// path gives the two icons back; without this a window that
		// failed to open kept six GDI objects (C21, [[D-457]]).
		destroyWindowIcons(w.iconSmall, w.iconBig)
		w.iconSmall, w.iconBig = 0, 0
		return err
	}

	// Settings is taller than many screens. What does not fit is the
	// page's to scroll; its buttons have to be on the screen.
	if r, ok := windowRect(hwnd); ok {
		if area, ok := workAreaFor(hwnd); ok &&
			(r.Top < area.Top || r.Bottom > area.Bottom || r.Left < area.Left || r.Right > area.Right) {
			w.setClientSize(opts.Width, opts.Height)
		}
	}

	showAndFocusWindow(hwnd, opts.AlwaysOnTop)
	return nil
}

func (w *window) setUpWebView2(t *uiThread, opts Options) error {
	// The process's one environment, created on this thread at the
	// first window and shared by every one after it (J-6). It is not
	// this window's to release, and closeWebView does not.
	env, err := t.environment()
	if err != nil {
		return fmt.Errorf("ui: creating WebView2 environment: %w", err)
	}

	controller, err := environmentCreateController(env, w.hwnd)
	if err != nil {
		return fmt.Errorf("ui: creating WebView2 controller: %w", err)
	}
	w.controller = controller

	cw2, err := controllerGetCoreWebView2(controller)
	if err != nil {
		return fmt.Errorf("ui: getting CoreWebView2: %w", err)
	}
	w.cw2 = cw2

	cw2v3, err := queryInterface(cw2, iidCoreWebView2_3)
	if err != nil {
		return fmt.Errorf("ui: querying ICoreWebView2_3: %w", err)
	}
	w.cw2v3 = cw2v3

	if opts.Assets != nil && opts.VirtualHost != "" {
		assetsDir, err := materializeAssets(opts.Assets)
		if err != nil {
			return fmt.Errorf("ui: materialising assets: %w", err)
		}
		if err := coreWebView2SetVirtualHost(cw2v3, opts.VirtualHost, assetsDir, coreWebView2HostResourceAccessKindDeny); err != nil {
			return fmt.Errorf("ui: SetVirtualHostNameToFolderMapping: %w", err)
		}
	}

	if opts.ScratchHost != "" && opts.ScratchDir != "" {
		if err := coreWebView2SetVirtualHost(cw2v3, opts.ScratchHost, opts.ScratchDir, coreWebView2HostResourceAccessKindAllow); err != nil {
			return fmt.Errorf("ui: SetVirtualHostNameToFolderMapping for the scratch host: %w", err)
		}
	}

	// Switch WebView2's own external-drop handling off, before the page
	// is ever navigated, so Chromium never registers a drop target of
	// its own.
	//
	// This is unconditional, for every window. It was not: F6 §1 needed
	// it only for the window that takes documents, and so only that
	// window asked for it — which left Chromium's drop target in place
	// on all seven others, where dropping a PDF made the window
	// *navigate to it*, because that is what dropping a file on a
	// browser means. Measured on Settings, Certificates and the audit
	// log: one drop target under each, owned by the msedgewebview2
	// process, registered by nobody here.
	//
	// A window that takes no drops has nothing to gain from Chromium's
	// handling of them and everything to lose, so the switch belongs to
	// every window rather than to the one that happened to need it
	// first. The page could only ever see a File object anyway, never a
	// path (D-114).
	//
	// The other half — registering this side's drop targets, for the
	// one window that wants them — waits until the bottom of this
	// function, once the page has loaded and the browser's window tree
	// has stopped changing shape.
	controller4, err := queryInterface(controller, iidCoreWebView2Controller4)
	if err != nil {
		return fmt.Errorf("ui: querying ICoreWebView2Controller4 for AllowExternalDrop: %w", err)
	}
	defer comRelease(controller4)
	if err := controllerSetAllowExternalDrop(controller4, false); err != nil {
		return fmt.Errorf("ui: put_AllowExternalDrop(FALSE): %w", err)
	}

	// The navigation guards (navguard_windows.go). Subscribed here,
	// before anything is navigated to and before the page can run a
	// line of script, so the window is guarded for the whole of its
	// life rather than from some point during it. A window with no
	// virtual host has no page of its own to allow, and the rule then
	// refuses everything but about:blank, which is correct: such a
	// window is never navigated by this program either.
	navGuard, err := coreWebView2AddNavigationStarting(cw2, opts.VirtualHost)
	if err != nil {
		return fmt.Errorf("ui: add_NavigationStarting: %w", err)
	}
	w.navGuard = navGuard

	frameGuard, err := coreWebView2AddFrameNavigationStarting(cw2, opts.VirtualHost)
	if err != nil {
		return fmt.Errorf("ui: add_FrameNavigationStarting: %w", err)
	}
	w.frameGuard = frameGuard

	windowGuard, err := coreWebView2AddNewWindowRequested(cw2)
	if err != nil {
		return fmt.Errorf("ui: add_NewWindowRequested: %w", err)
	}
	w.windowGuard = windowGuard

	if opts.OnMessage != nil {
		// The handler WebView2 calls queues; it never calls the caller's
		// OnMessage itself. See this file's package doc comment.
		h, err := coreWebView2AddWebMessageReceived(cw2, func(m Message) {
			w.queueEvent(windowEvent{message: &m})
		})
		if err != nil {
			return fmt.Errorf("ui: add_WebMessageReceived: %w", err)
		}
		w.webMessageHandler = h
	}

	dpi := getDpiForWindow(w.hwnd)
	clientW, clientH := scaleForDPI(opts.Width, dpi), scaleForDPI(opts.Height, dpi)
	if err := controllerSetBounds(controller, 0, 0, clientW, clientH); err != nil {
		return fmt.Errorf("ui: setting WebView2 bounds: %w", err)
	}
	if err := controllerSetVisible(controller, true); err != nil {
		return fmt.Errorf("ui: showing WebView2 control: %w", err)
	}

	if opts.StartPage != "" && opts.VirtualHost != "" {
		// Subscribed before Navigate, and waited on synchronously here, so
		// that NewWindow never returns until the page's own <script> tags
		// (bridge.js, then the page script) have actually run — otherwise
		// the caller's first PostJSON (carrying every localised string)
		// races the page load and is silently dropped by bridge.js's
		// "window.__liroReceive &&" guard. See navigationCompletedHandler's
		// doc comment (webview2_windows.go).
		navDone, err := coreWebView2AddNavigationCompleted(cw2)
		if err != nil {
			return fmt.Errorf("ui: add_NavigationCompleted: %w", err)
		}
		// Kept on the window, not just for the length of this function:
		// the subscription lives as long as the window does, and WebView2
		// holds this object's bare address for all of it (D-101).
		w.navHandler = navDone
		if err := coreWebView2Navigate(cw2, "https://"+opts.VirtualHost+opts.StartPage); err != nil {
			return fmt.Errorf("ui: Navigate: %w", err)
		}
		pumpUntil(func() bool { return navDone.done })
	}

	// F6 §1, second half. Registered here, after the page has finished
	// loading, because the browser's window tree is what receives a
	// drop and it is not complete until then — the compositor's own
	// window appears somewhere between controller creation and the
	// first frame. Each page in this project navigates exactly once, so
	// the tree measured here is the tree that lives for the window's
	// whole life.
	if opts.OnFilesDropped != nil {
		w.dropTargets = registerDropTargets(w.hwnd, func(paths []string) {
			w.queueEvent(windowEvent{dropped: paths})
		})
		if len(w.dropTargets) == 0 {
			// Not fatal: a window that cannot take drops is still a
			// usable window, with Browse and the Explorer menu. Loud,
			// though — silence here is exactly what produced a window
			// that looked like a drop target and refused every drop.
			slog.Error("ui: this window will not accept dropped files")
		}
		// The WM_DROPFILES fallback, for a drop that lands on the frame
		// itself rather than on the browser's windows. One call.
		setDragAcceptFiles(w.hwnd, true)
		// The snapshot above is a snapshot: the compositor's own window
		// is created after it, and D-123 recorded that a window the
		// browser adds later gets no target and refuses drops over it
		// in silence. The watch registers those as they appear, and
		// separately says when something is in front of this window —
		// which is the one state that makes a drop vanish with nothing
		// in any log (dropwatch_windows.go).
		w.startDropWatch()
	}
	return nil
}

func (w *window) createNativeWindow(opts Options, dpi uint32) (uintptr, error) {
	style := uintptr(wsPopup | wsCaption | wsSysMenu)
	exStyle := uintptr(0)
	if opts.AlwaysOnTop {
		exStyle |= wsExTopMost
	}

	clientW, clientH := scaleForDPI(opts.Width, dpi), scaleForDPI(opts.Height, dpi)
	r := rect{Left: 0, Top: 0, Right: clientW, Bottom: clientH}
	_, _, _ = procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&r)), style, 0, exStyle)
	winW, winH := r.Right-r.Left, r.Bottom-r.Top

	// An owned window is centred on its owner, not on the monitor under
	// the cursor: the cursor can be anywhere by the time a second window
	// opens, and a window that appears somewhere else does not read as
	// belonging to the one that opened it.
	box := cursorMonitorRect()
	if opts.Owner != 0 {
		if ob, ok := windowRect(opts.Owner); ok {
			box = ob
		}
	}
	x := box.Left + ((box.Right - box.Left - winW) / 2)
	y := box.Top + ((box.Bottom - box.Top - winH) / 2)

	titlePtr, err := windows.UTF16PtrFromString(opts.Title)
	if err != nil {
		return 0, err
	}
	// opts.Owner goes in CreateWindowExW's hWndParent slot. For a
	// WS_POPUP window that makes it the *owner*, not the parent:
	// Windows then keeps this window above that one in z-order
	// unconditionally — which is the half that was missing, since the
	// window this project opened from an always-on-top Settings window
	// was created underneath it and could not be seen at all.
	hwnd, _, callErr := procCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(windowClassName)),
		uintptr(unsafe.Pointer(titlePtr)),
		style,
		uintptr(x), uintptr(y), uintptr(winW), uintptr(winH),
		opts.Owner, 0, moduleHandle(), 0,
	)
	if hwnd == 0 {
		return 0, fmt.Errorf("ui: CreateWindowExW: %v", callErr)
	}
	// The owner is disabled for as long as this window is up. The
	// caller that opened it is blocked waiting for its answer, so the
	// owner is not listening to clicks anyway; disabling it is what
	// makes that visible instead of making the program look broken.
	if opts.Owner != 0 {
		enableWindow(opts.Owner, false)
	}
	return hwnd, nil
}

// resizeToClientPoints repositions/resizes the native window so its
// client area is Options.Width x Options.Height points at dpi,
// recentred on the monitor under the cursor — used only for the
// one-shot correction right after creation (run, above); WM_DPICHANGED
// uses the OS-suggested rect instead (wndProc, below), not this.
func (w *window) resizeToClientPoints(widthPts, heightPts int, dpi uint32) {
	style := uintptr(wsPopup | wsCaption | wsSysMenu)
	clientW, clientH := scaleForDPI(widthPts, dpi), scaleForDPI(heightPts, dpi)
	r := rect{Left: 0, Top: 0, Right: clientW, Bottom: clientH}
	_, _, _ = procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&r)), style, 0, 0)
	winW, winH := r.Right-r.Left, r.Bottom-r.Top

	mon := cursorMonitorRect()
	x := mon.Left + ((mon.Right - mon.Left - winW) / 2)
	y := mon.Top + ((mon.Bottom - mon.Top - winH) / 2)
	setWindowPos(w.hwnd, 0, x, y, winW, winH, 0)
}

// wndProc is the single, process-wide window procedure registered for
// every window this package creates (win32_windows.go's
// registerWindowClass). It looks up the owning *window from
// GWLP_USERDATA, set immediately after CreateWindowExW in run above.
func wndProc(hwnd uintptr, msg uint32, wparam, lparam uintptr) uintptr {
	p := getWindowUserData(hwnd)
	if p == nil {
		return defWindowProc(hwnd, msg, wparam, lparam)
	}
	w := (*window)(p)

	switch msg {
	case wmRunFunc:
		// Drains exactly one pending closure per message — PostJSON
		// posts exactly one wmRunFunc per invoke (window.go's PostJSON),
		// so there is never more than one waiting when this fires.
		select {
		case fn := <-w.workCh:
			// Not once teardown has begun. The nested message loop that
			// ICoreWebView2Controller::Close runs dispatches whatever is
			// queued, and a closure queued by Eval or PostJSON would call
			// into COM pointers that are in the middle of being released.
			// The caller is not left hanging: it also selects on closedCh,
			// which wmDestroy closes moments later.
			if !w.tearingDown {
				fn()
			}
		default:
		}
		return 0

	case wmSetFocus, wmActivate:
		// D55/D-504: put the keyboard inside the page.
		//
		// The host window took focus and kept it — showAndFocusWindow
		// calls SetFocus on the host, a click inside the page focuses
		// the host too (measured: GetGUIThreadInfo named
		// LiroBridgeWindow, never Chrome_RenderWidgetHostHWND), and
		// nothing ever handed focus on. So every key this program's
		// windows received died in DefWindowProc, and the "Escape
		// cancels" listener that origin.js, pairing.js, consent.js,
		// main.js, certificates.js, auditlog.js, place.js and stamp.js
		// all register — and which F5 §5.6 promises on all of them —
		// had never once been reached by a person on Windows.
		//
		// Both messages, not one: WM_ACTIVATE arrives when the window
		// comes forward from another application, WM_SETFOCUS when
		// focus lands on the host from within this one, and D-504
		// pressed Escape after both.
		//
		// On wmActivate, only when the window is being activated rather
		// than deactivated: wparam is WA_INACTIVE (0) when it is losing
		// activation, and moving focus into the page then would be
		// taking focus from whatever is gaining it.
		if msg == wmActivate && wparam == 0 {
			return defWindowProc(hwnd, msg, wparam, lparam)
		}
		if w.controller != 0 && !w.tearingDown {
			if err := controllerMoveFocus(w.controller, moveFocusReasonProgrammatic); err != nil {
				// Not fatal and not silent: a window whose page has no
				// keyboard still works with the mouse and the X, which
				// is exactly the state D-504 measured and nobody could
				// see from a log.
				slog.Warn("ui: moving focus into the page failed, so keys will not reach it", "error", err)
			}
		}
		// DefWindowProc still runs: the host's own focus bookkeeping is
		// not this handler's to replace.
		return defWindowProc(hwnd, msg, wparam, lparam)

	case wmTimer:
		if wparam == dropWatchTimerID {
			w.watchDropSurface()
		}
		return 0

	case wmDropFiles:
		// wparam is the HDROP. droppedFiles reads every path out of it
		// and releases it; the callback runs on this window's own
		// thread, so a slow handler would block the message loop —
		// callers hand the paths straight to a channel for that reason.
		//
		// This arriving at all is worth a log line: it is the fallback
		// path, taken only when the drop landed on the frame rather
		// than on the browser's own child windows, and knowing which of
		// the two delivered a drop is the difference between reading a
		// bug report and guessing at one.
		if w.onFilesDropped != nil {
			paths := droppedFiles(wparam)
			slog.Info("ui: WM_DROPFILES received on the native frame", "paths", len(paths))
			if len(paths) > 0 {
				w.queueEvent(windowEvent{dropped: paths})
			}
		} else {
			// Nothing asked for these; release the HDROP anyway rather
			// than leak the shell's memory for the drop.
			droppedFiles(wparam)
		}
		return 0

	case wmDPIChanged:
		newDPI := uint32(wparam & 0xFFFF)
		suggested := (*rect)(unsafe.Pointer(lparam))
		setWindowPos(hwnd, 0, suggested.Left, suggested.Top, suggested.Right-suggested.Left, suggested.Bottom-suggested.Top, 0)
		if w.controller != 0 {
			cw, ch := scaleForDPI(w.widthPts, newDPI), scaleForDPI(w.heightPts, newDPI)
			if err := controllerSetBounds(w.controller, 0, 0, cw, ch); err != nil {
				slog.Warn("ui: resizing WebView2 bounds after WM_DPICHANGED failed", "error", err)
			}
		}
		return 0

	case wmClose:
		// Exactly one WM_CLOSE per window does any work. Every later one
		// — a second close request, or one the nested message loop inside
		// ICoreWebView2Controller::Close dispatches back into here while
		// the first is still running — returns immediately. See this
		// file's package doc comment for why the flag is set here, on
		// entry, rather than inferred from pointers zeroed on the way
		// out.
		if w.tearingDown {
			return 0
		}
		w.tearingDown = true

		// F5 §2.3: closing the window is equivalent to Cancel. A
		// Go-initiated Close (window.go's Close method) sets
		// closingFromGo first, so OnClosed only fires for a user-driven
		// close (title bar, Alt+F4) — see window.go's doc comment on
		// Options.OnClosed.
		if !w.closingFromGo.Load() && w.onClosed != nil {
			w.queueEvent(windowEvent{closed: true})
		}
		// ICoreWebView2Controller::Close must run before DestroyWindow,
		// not after (in a WM_DESTROY handler): DestroyWindow tears down
		// this window's children — including the WebView2 control's own
		// child HWND — before this window's own WM_DESTROY is
		// dispatched, so calling Close() afterward operates on an
		// already-torn-down control and crashes. Closing explicitly
		// here, first, is the order Microsoft's own samples use.
		// The owner is re-enabled before this window is destroyed, not
		// after: destroying a window whose owner is still disabled hands
		// activation to whatever else is on the desktop, and the person
		// is left looking at somebody else's window.
		if w.owner != 0 {
			enableWindow(w.owner, true)
		}
		// Give the drop registrations back while the windows they are on
		// still exist — before the controller is closed, not after.
		// ICoreWebView2Controller::Close takes the browser's own windows
		// away, and four of the five targets are on those; a revoke on a
		// window that is gone fails, OLE keeps the reference
		// RegisterDragDrop took, and the target — with this *window its
		// callback captures — stayed pinned for the life of the process
		// (C21, [[D-457]]). Harmless when nothing was registered.
		if w.onFilesDropped != nil {
			// The watch first: it is the only thing that adds to
			// dropTargets after creation, and it must not run again
			// between the revoke and the destroy.
			w.stopDropWatch()
			revokeDropTargets(w.dropTargets)
			w.dropTargets = nil
			setDragAcceptFiles(hwnd, false)
		}
		w.closeWebView()
		_, _, _ = procDestroyWindow.Call(hwnd)
		// The two icons WM_SETICON handed this window are this
		// package's to free, and only now that the window is gone —
		// see destroyWindowIcons. Six GDI objects per window, measured.
		destroyWindowIcons(w.iconSmall, w.iconBig)
		w.iconSmall, w.iconBig = 0, 0
		return 0

	case wmDestroy:
		// The apartment is not shut down and no WM_QUIT is posted: this
		// window's thread is the process's one UI thread and it outlives
		// every window on it (uithread_windows.go). Posting WM_QUIT here
		// would end the loop every other window depends on, and
		// uninitialising the apartment would take the environment and
		// the controllers of any window still open with it.
		//
		// Once: DestroyWindow is reached from the WM_CLOSE path and from
		// create's failure path, and a closed channel closed twice
		// panics — which would turn a teardown ordering bug into a dead
		// process rather than a harmless repeat.
		w.closeOnce.Do(func() { close(w.closedCh) })
		return 0

	default:
		return defWindowProc(hwnd, msg, wparam, lparam)
	}
}

// closeWebView closes the WebView2 controller and releases every
// interface pointer and handler object this window holds. Must run
// before DestroyWindow — see the comment on wndProc's wmClose case —
// and must run on the thread that created the controller, which is the
// only thread allowed to touch it at all (this file's package doc
// comment).
//
// Runs at most once per window, guarded by tearingDown on entry. The
// previous guard — zeroing each pointer after releasing it — was set
// too late to help: ICoreWebView2Controller::Close pumps this window's
// message queue, so a second WM_CLOSE could be dispatched into wndProc
// and reach this function again while the first call was still inside
// controllerClose, with every pointer still non-zero. That is the
// access violation D-101 records: the controller was read, released,
// and read again before the first release had finished.
func (w *window) closeWebView() {
	if w.webViewReleased {
		return
	}
	w.webViewReleased = true

	if w.controller != 0 {
		controllerClose(w.controller)
	}
	comRelease(w.cw2v3)
	comRelease(w.cw2)
	comRelease(w.controller)
	// The environment is deliberately absent from that list. It is the
	// process's, not this window's (uithread_windows.go): releasing it
	// here would take it away from every window still open and from
	// every one still to be created.
	w.cw2v3, w.cw2, w.controller = 0, 0, 0

	// This package's own references to the two event handlers, dropped
	// after ICoreWebView2Controller::Close has dropped WebView2's. Each
	// unpins its handler object once the last reference goes, which is
	// the point at which nothing outside Go holds its address any more
	// (com_windows.go's pinning commentary).
	if w.navHandler != nil {
		w.navHandler.release()
		w.navHandler = nil
	}
	if w.webMessageHandler != nil {
		w.webMessageHandler.release()
		w.webMessageHandler = nil
	}
	if w.navGuard != nil {
		w.navGuard.release()
		w.navGuard = nil
	}
	if w.frameGuard != nil {
		w.frameGuard.release()
		w.frameGuard = nil
	}
	if w.windowGuard != nil {
		w.windowGuard.release()
		w.windowGuard = nil
	}
}

// invoke marshals fn onto the window's owning OS thread (see this
// file's package doc comment) by posting wmRunFunc, which wndProc
// handles by draining workCh. Silently drops fn if the window has
// already closed — there is no thread left to run it on.
func (w *window) invoke(fn func()) {
	select {
	case w.workCh <- fn:
		postMessage(w.hwnd, wmRunFunc, 0, 0)
	case <-w.closedCh:
	}
}

// PostJSON implements Window.PostJSON (window.go).
func (w *window) PostJSON(v any) error {
	payload, err := marshalMessagePayload(v)
	if err != nil {
		return err
	}
	_, err = w.Eval(postJSONScript(payload))
	return err
}

// Eval implements Window.Eval (window.go): runs script and returns its
// JSON-encoded result via ExecuteScript's own completion value — see
// executeScriptCompletedHandler's doc comment (webview2_windows.go) for
// why this is the channel Window.Eval uses, rather than a fourth
// page->Go message type.
func (w *window) Eval(script string) (string, error) {
	type evalResult struct {
		s   string
		err error
	}
	result := make(chan evalResult, 1)
	w.invoke(func() {
		s, err := coreWebView2ExecuteScript(w.cw2, script)
		result <- evalResult{s, err}
	})

	select {
	case r := <-result:
		return r.s, r.err
	case <-w.closedCh:
		return "", ErrWindowClosed
	}
}

// Navigate implements Window.Navigate (window.go).
//
// The wait is the same one setUpWebView2 performs for the first page,
// and for the same reason: PostJSON before NavigationCompleted lands in
// a document whose bridge.js has not run, where the payload is silently
// dropped by the "window.__liroReceive &&" guard and every label is
// left blank (D-098). Waiting here means a caller can navigate and post
// on the next line.
//
// The nested pump runs on the window's own thread, inside the wmRunFunc
// handler, exactly as Eval's ExecuteScript wait already does.
func (w *window) Navigate(page string) error {
	if w.virtualHost == "" {
		return fmt.Errorf("ui: this window has no virtual host to navigate within")
	}
	uri := "https://" + w.virtualHost + page
	result := make(chan error, 1)
	w.invoke(func() {
		if w.navHandler == nil {
			result <- fmt.Errorf("ui: this window is not subscribed to navigation events")
			return
		}
		w.navHandler.done = false
		if err := coreWebView2Navigate(w.cw2, uri); err != nil {
			result <- err
			return
		}
		pumpUntil(func() bool { return w.navHandler.done || w.tearingDown })

		// The browser's own child windows are what a drop lands on, and a
		// navigation rebuilds that tree — so the registrations made for
		// the previous page are given back and made again for this one.
		// Without this, dropping a file worked until the first step of a
		// flow and never again.
		//
		// Here, on the window's own thread, and not after the wait on the
		// caller's goroutine where it used to be: RegisterDragDrop binds a
		// target to the calling thread's OLE apartment and fails on a
		// thread with none, and w.dropTargets is the UI thread's — the
		// drop watch reads and appends to it there (C21, [[D-457]]).
		if w.onFilesDropped != nil && !w.tearingDown {
			revokeDropTargets(w.dropTargets)
			w.dropTargets = registerDropTargets(w.hwnd, func(paths []string) {
				w.queueEvent(windowEvent{dropped: paths})
			})
			if len(w.dropTargets) == 0 {
				slog.Error("ui: this window will not accept dropped files after navigating", "page", page)
			}
		}
		result <- nil
	})

	select {
	case err := <-result:
		return err
	case <-w.closedCh:
		return ErrWindowClosed
	}
}

// Resize implements Window.Resize (window.go).
//
// The window keeps its own centre: a flow that changes shape between
// steps must not also change place, or the person has to find the
// window again every time they press Next. The result is clamped into
// the work area of the monitor the window is on, so a step that is
// taller than the last cannot push its own buttons under the taskbar.
func (w *window) Resize(widthPts, heightPts int) error {
	if widthPts <= 0 || heightPts <= 0 {
		return fmt.Errorf("ui: Resize width and height must be positive")
	}
	done := make(chan struct{})
	w.invoke(func() {
		defer close(done)
		w.setClientSize(widthPts, heightPts)
	})
	select {
	case <-done:
		return nil
	case <-w.closedCh:
		return ErrWindowClosed
	}
}

// setClientSize is Resize on the window's own thread, and what create uses
// for a window that would open past the edge of its screen.
func (w *window) setClientSize(widthPts, heightPts int) {
	w.widthPts, w.heightPts = widthPts, heightPts
	dpi := getDpiForWindow(w.hwnd)
	clientW, clientH := scaleForDPI(widthPts, dpi), scaleForDPI(heightPts, dpi)

	r := rect{Left: 0, Top: 0, Right: clientW, Bottom: clientH}
	style := uintptr(wsPopup | wsCaption | wsSysMenu)
	_, _, _ = procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&r)), style, 0, 0)
	winW, winH := r.Right-r.Left, r.Bottom-r.Top

	// No larger than the work area either: past it, what a window
	// has at its bottom is under the taskbar or off the screen, and
	// those are its buttons.
	area, haveArea := workAreaFor(w.hwnd)
	if haveArea {
		overW, overH := max(0, winW-(area.Right-area.Left)), max(0, winH-(area.Bottom-area.Top))
		winW, winH = winW-overW, winH-overH
		clientW, clientH = clientW-overW, clientH-overH
	}

	x, y := int32(0), int32(0)
	if cur, ok := windowRect(w.hwnd); ok {
		cx := cur.Left + (cur.Right-cur.Left)/2
		cy := cur.Top + (cur.Bottom-cur.Top)/2
		x, y = cx-winW/2, cy-winH/2
	}
	if haveArea {
		x = clampInt32(x, area.Left, area.Right-winW)
		y = clampInt32(y, area.Top, area.Bottom-winH)
	}
	setWindowPos(w.hwnd, 0, x, y, winW, winH, 0)

	if w.controller != 0 {
		if err := controllerSetBounds(w.controller, 0, 0, clientW, clientH); err != nil {
			slog.Warn("ui: resizing WebView2 bounds failed", "error", err)
		}
	}
}

func clampInt32(v, lo, hi int32) int32 {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// closeTeardownTimeout bounds how long Close waits for the window's own
// OS thread to finish tearing down the WebView2 controller and
// releasing every COM reference it holds (Task 8) before giving up and
// returning anyway — a bug in that teardown must not hang the whole
// agent forever, only fail to fully suppress the shutdown noise it
// exists to avoid.
const closeTeardownTimeout = 5 * time.Second

// Close implements Window.Close (window.go).
//
// Waits for the window's dedicated OS thread to finish processing
// WM_CLOSE — closeWebView (releasing the WebView2 controller and every
// COM interface pointer this window holds) and DestroyWindow — before
// returning, rather than posting WM_CLOSE and returning immediately
// (Task 8, F5 first-real-run review). Every caller in this codebase
// already calls Close in a deferred, blocking position right before
// its own function returns (runSettingsWindow, runCertificatesWindow,
// runAuditLogWindow, runSignInteractive), so this was always the
// point at which the caller intended to be done with the window; it
// just was not actually done *waiting* for it. Returning before our
// own COM references were released gave the WebView2 runtime's
// browser-process teardown as little time as possible to run before
// the whole agent process could reach ExitProcess — which is what let
// its own "Failed to unregister class Chrome_WidgetWin_0" console line
// (emitted by that browser process, inheriting this process's
// stderr — not something this codebase logs) fire during or after a
// visible shutdown instead of quietly, before the user ever notices
// the window is gone.
func (w *window) Close() error {
	w.closingFromGo.Store(true)

	// Called from the owning thread — from an OnMessage or OnClosed
	// callback, which run there — there is no other thread to wait for
	// and nothing to wait on: this goroutine IS the message loop, so a
	// posted WM_CLOSE would never be dispatched and the wait below would
	// block until the timeout with the window still open. Dispatch it
	// synchronously instead. SendMessage to a window owned by the
	// calling thread calls wndProc directly, so the teardown still runs
	// on the one thread allowed to run it.
	if currentThreadID() == w.threadID {
		sendMessage(w.hwnd, wmClose, 0, 0)
		return nil
	}

	postMessage(w.hwnd, wmClose, 0, 0)
	select {
	case <-w.closedCh:
	case <-time.After(closeTeardownTimeout):
	}
	return nil
}

// Handle implements Window.Handle (window.go). w.hwnd is set once, in
// run, before NewWindow's ready channel is signalled — safe to read
// without synchronisation for the window's entire remaining lifetime.
func (w *window) Handle() uintptr {
	return w.hwnd
}

// hostURL is HostURL on the platform whose web view maps a virtual host
// under https, which is what SetVirtualHostNameToFolderMapping does.
func hostURL(host, path string) string {
	return "https://" + host + "/" + strings.TrimPrefix(path, "/")
}
