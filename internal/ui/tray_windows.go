//go:build windows

package ui

// The tray icon (F5 §3): a notification-area icon with a right-click
// menu, present from startup and independent of any WebView2 window's
// lifetime — it runs its own dedicated OS thread and message loop, with
// no COM involved at all (Shell_NotifyIconW is a plain shell32 call).
import (
	"fmt"
	"log/slog"
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	shell32DLL = windows.NewLazySystemDLL("shell32.dll")

	procShellNotifyIconW = shell32DLL.NewProc("Shell_NotifyIconW")
	procCreatePopupMenu  = user32DLL.NewProc("CreatePopupMenu")
	procAppendMenuW      = user32DLL.NewProc("AppendMenuW")
	procTrackPopupMenu   = user32DLL.NewProc("TrackPopupMenu")
	procDestroyMenu      = user32DLL.NewProc("DestroyMenu")
	procLoadIconW        = user32DLL.NewProc("LoadIconW")

	procRegisterWindowMessageW = user32DLL.NewProc("RegisterWindowMessageW")
)

const (
	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	// nifGuid tells Shell_NotifyIconW to identify this icon by
	// NOTIFYICONDATA.GUIDItem rather than by (hWnd, uID) (Task 7, F5
	// first-real-run review). Without it, Windows falls back to
	// identifying the icon by the executable's path plus that pair —
	// fragile the moment the icon's owning window is a message-only
	// window created fresh on every launch (as this tray's is), and
	// exactly why a user's choice to promote the icon out of the
	// overflow area was not being remembered across restarts: Windows
	// had no stable identity to remember it *by*.
	nifGuid = 0x00000020

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002

	// wmTrayCallback is the private message Shell_NotifyIconW delivers
	// mouse events on, chosen one past wmRunFunc (win32_windows.go) so
	// the two message spaces never collide even though tray windows and
	// WebView2 windows use different WndProcs entirely.
	wmTrayCallback = wmApp + 2

	mfString    = 0x00000000
	mfSeparator = 0x00000800

	// D-089's rule — a menu item that looks enabled and does nothing
	// reads as a broken program, so a placeholder is greyed out rather
	// than silently inert — needed MF_GRAYED|MF_DISABLED while Open was
	// one. F6 §1 gives Open a window, nothing else in this menu is a
	// placeholder, and the constants and their helper are deleted
	// rather than kept for a hypothetical next one: unused code that
	// documents a rule is worse at it than the rule written down, which
	// it is, here and in D-089.

	tpmRightButton = 0x0002
	tpmReturnCmd   = 0x0100

	// idiApplication is IDI_APPLICATION, a MAKEINTRESOURCE ordinal — the
	// default Windows application icon. F5 §3 requires an icon present
	// from startup, not a specific brand mark; a proper .ico asset
	// arrives with F10's packaging pipeline (D-082).
	idiApplication = 32512
)

// notifyIconDataW mirrors NOTIFYICONDATAW. The fixed-size WCHAR arrays
// match the Win32 struct exactly; Go's fixed-size array types give the
// same layout as C arrays with no padding surprises here since every
// preceding field is naturally aligned.
type notifyIconDataW struct {
	CbSize          uint32
	Hwnd            uintptr
	ID              uint32
	Flags           uint32
	CallbackMessage uint32
	Icon            uintptr
	Tip             [128]uint16
	State           uint32
	StateMask       uint32
	Info            [256]uint16
	Version         uint32
	InfoTitle       [64]uint16
	InfoFlags       uint32
	GUIDItem        windows.GUID
	BalloonIcon     uintptr
}

// trayIconGUID is this tray icon's permanent identity (Task 7): fixed
// forever, never regenerated or derived from anything build- or
// machine-specific, so Shell_NotifyIconW's NIF_GUID promotion state
// (the user having dragged the icon out of the overflow area) survives
// every future restart of the agent, not just this one.
var trayIconGUID = windows.GUID{
	Data1: 0x4fc9e32a,
	Data2: 0xd77f,
	Data3: 0x4142,
	Data4: [8]byte{0x91, 0xd3, 0xb3, 0x54, 0x75, 0xde, 0x27, 0x68},
}

// The menu's commands. trayCmdQuit is 1005 in every version there has been,
// and a newly installed agent sends it to the one it replaces: not to be
// moved.
const (
	trayCmdOpen = iota + 1001
	trayCmdSettings
	trayCmdCertificates
	trayCmdAuditLog
	trayCmdQuit
)

type tray struct {
	hwnd uintptr
	icon uintptr

	// byWindow says the icon is known to the shell by its window rather
	// than by trayIconGUID, and shown whether the shell has it at all.
	// Both belong to the tray's own thread.
	byWindow bool
	shown    bool

	opts TrayOptions

	closedCh  chan struct{}
	closeOnce sync.Once
}

var trayClassOnce sync.Once

// trayWindowClass names the tray's window. Every version of this program
// has used it, which is how a newly installed one finds the agent it
// replaces (instances_windows.go): not to be changed.
const trayWindowClass = "LiroBridgeTray"

var trayClassName = windows.StringToUTF16Ptr(trayWindowClass)
var trayWndProcCallback = windows.NewCallback(trayWndProc)

func registerTrayClass() {
	trayClassOnce.Do(func() {
		var wc wndClassExW
		wc.Size = uint32(unsafe.Sizeof(wc))
		wc.WndProc = trayWndProcCallback
		wc.Instance = moduleHandle()
		wc.ClassName = trayClassName
		r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		if r == 0 {
			panic(fmt.Sprintf("ui: RegisterClassExW (tray) failed: %v", err))
		}
	})
}

func newTray(opts TrayOptions) (Tray, error) {
	ensureDPIAware()

	t := &tray{opts: opts, closedCh: make(chan struct{})}
	ready := make(chan error, 1)
	go t.run(ready)
	if err := <-ready; err != nil {
		return nil, err
	}
	return t, nil
}

func (t *tray) run(ready chan<- error) {
	runtime.LockOSThread()

	registerTrayClass()

	// A hidden top-level window, not a message-only one. Explorer says
	// that it has made a new taskbar with a broadcast, TaskbarCreated,
	// and a message-only window is sent no broadcasts: after Explorer
	// restarted, the agent had no icon until the next sign-in (P27e).
	title := windows.StringToUTF16Ptr("Liro Bridge")
	hwnd, _, callErr := procCreateWindowExW.Call(
		wsExToolWindow, uintptr(unsafe.Pointer(trayClassName)), uintptr(unsafe.Pointer(title)), wsPopup,
		0, 0, 0, 0,
		0, 0, moduleHandle(), 0,
	)
	if hwnd == 0 {
		ready <- fmt.Errorf("ui: CreateWindowExW (tray): %v", callErr)
		return
	}
	t.hwnd = hwnd
	setWindowUserData(hwnd, unsafe.Pointer(t))

	// Task 5, F5 review: the real Liro mark (scripts/genicon), not the
	// generic Windows application icon — falls back to IDI_APPLICATION
	// only if the embedded .ico can't be extracted or loaded, so a
	// packaging problem degrades the tray icon rather than stopping the
	// agent from starting at all.
	// ownIcon is the one this process loaded from the file and so owns
	// (LoadImageW with LR_LOADFROMFILE, no LR_SHARED); IDI_APPLICATION
	// is the system's, shared, and is never destroyed. Given back once
	// the shell no longer shows it (C21, [[D-457]]).
	ownIcon := loadTrayIcon(hwnd)
	icon := ownIcon
	if icon == 0 {
		icon, _, _ = procLoadIconW.Call(0, uintptr(idiApplication))
	}
	defer destroyWindowIcons(ownIcon, 0)

	t.icon = icon

	// An agent whose icon cannot be shown yet still runs. This used to be
	// an error that ended the agent, with nothing on the screen and
	// nothing in the log; at sign-in the taskbar may simply not be there
	// yet, and TaskbarCreated or the timer below finds it when it is.
	if !t.showIcon() {
		slog.Warn("tray: Windows did not take the icon, so the agent runs without one and keeps trying")
	}
	_, _, _ = procSetTimer.Call(hwnd, trayTimerID, trayIconCheckMillis, 0)

	ready <- nil
	pumpUntil(func() bool { return false })

	if t.shown {
		nid := t.iconData()
		_ = shellNotifyIcon(nimDelete, &nid)
	}
}

// trayIconCheckMillis is how often the tray asks the shell whether it
// still has the icon.
const trayIconCheckMillis = 15_000

const trayTimerID = 1

// shellNotifyIcon is Shell_NotifyIconW, and otherTrayIsUp whether another
// process of this session has a tray of ours. Variables so that a test can
// stand in for the shell: a test that used the real one took the icon off
// the owner's own agent (P27a).
var (
	shellNotifyIcon = func(op uintptr, nid *notifyIconDataW) bool {
		r, _, _ := procShellNotifyIconW.Call(op, uintptr(unsafe.Pointer(nid)))
		return r != 0
	}
	otherTrayIsUp = func() bool { return len(windowsOfOthers(trayWindowClass)) > 0 }
)

// iconData is the icon as the shell knows it: by trayIconGUID, or by its
// window when that identity could not be had.
func (t *tray) iconData() notifyIconDataW {
	var nid notifyIconDataW
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	nid.Hwnd = t.hwnd
	nid.ID = 1
	nid.Flags = nifMessage | nifIcon | nifTip
	nid.CallbackMessage = wmTrayCallback
	nid.Icon = t.icon
	if !t.byWindow {
		nid.Flags |= nifGuid
		nid.GUIDItem = trayIconGUID
	}
	copyUTF16(nid.Tip[:], trayTooltip(t.opts.Version))
	return nid
}

// showIcon gives the shell the icon, and reports whether it took it.
//
// The permanent identity first. When that is refused, either another
// agent holds it — which this one must not delete: it did, and the other
// agent ran on with no icon and no way to be closed (P27a) — or the shell
// is still holding it for a process that died. Only the second is cleared,
// which is Microsoft's documented recovery. What is left is an icon known
// by its window, which the shell cannot remember between runs and which is
// better than none.
func (t *tray) showIcon() bool {
	t.byWindow = false
	nid := t.iconData()
	if shellNotifyIcon(nimAdd, &nid) {
		return t.iconShown("identity")
	}
	if !otherTrayIsUp() {
		_ = shellNotifyIcon(nimDelete, &nid)
		if shellNotifyIcon(nimAdd, &nid) {
			return t.iconShown("identity, after clearing a stale one")
		}
	}
	t.byWindow = true
	nid = t.iconData()
	if shellNotifyIcon(nimAdd, &nid) {
		return t.iconShown("window")
	}
	t.shown = false
	return false
}

func (t *tray) iconShown(by string) bool {
	t.shown = true
	slog.Info("tray: the icon is registered", "by", by)
	return true
}

// keepIcon puts the icon back if the shell no longer has it. Changing an
// icon the shell does not know is refused, which is the question asked.
func (t *tray) keepIcon() {
	if t.shown {
		nid := t.iconData()
		if shellNotifyIcon(nimModify, &nid) {
			return
		}
		slog.Warn("tray: Windows no longer has the icon, so it is given again")
	}
	_ = t.showIcon()
}

// trayTooltip implements F5 §3's "tooltip shows the version."
func trayTooltip(version string) string {
	if version == "" {
		return "Liro Bridge"
	}
	return "Liro Bridge " + version
}

// copyUTF16 encodes s into dst as a NUL-terminated UTF-16 string,
// truncating if necessary rather than overflowing the fixed-size
// NOTIFYICONDATAW field it targets.
func copyUTF16(dst []uint16, s string) {
	u := windows.StringToUTF16(s)
	n := len(u)
	if n > len(dst) {
		n = len(dst)
	}
	copy(dst, u[:n])
	dst[len(dst)-1] = 0
}

// taskbarCreatedMessage is the number Windows gives the broadcast Explorer
// sends when it has made a taskbar.
var taskbarCreatedMessage = sync.OnceValue(func() uint32 {
	r, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("TaskbarCreated"))))
	return uint32(r)
})

func trayWndProc(hwnd uintptr, msg uint32, wparam, lparam uintptr) uintptr {
	p := getWindowUserData(hwnd)
	if p == nil {
		return defWindowProc(hwnd, msg, wparam, lparam)
	}
	t := (*tray)(p)

	if msg == taskbarCreatedMessage() {
		// A new taskbar has none of the old one's icons.
		slog.Info("tray: Explorer made a new taskbar, so the icon is given again")
		_ = t.showIcon()
		return 0
	}

	switch msg {
	case wmTimer:
		t.keepIcon()
		return 0

	case wmTrayCallback:
		switch lparam {
		case wmLButtonUp:
			if t.opts.OnOpen != nil {
				t.opts.OnOpen()
			}
		case wmRButtonUp:
			t.showMenu()
		}
		return 0

	case wmCommand:
		switch wparam & 0xFFFF {
		case trayCmdOpen:
			if t.opts.OnOpen != nil {
				t.opts.OnOpen()
			}
		case trayCmdSettings:
			if t.opts.OnSettings != nil {
				t.opts.OnSettings()
			}
		case trayCmdCertificates:
			if t.opts.OnCertificates != nil {
				t.opts.OnCertificates()
			}
		case trayCmdAuditLog:
			if t.opts.OnAuditLog != nil {
				t.opts.OnAuditLog()
			}
		case trayCmdQuit:
			if t.opts.OnQuit != nil {
				t.opts.OnQuit()
			}
			_, _, _ = procDestroyWindow.Call(hwnd)
		}
		return 0

	case wmClose:
		// From outside this is Windows Installer, which closes what it is
		// about to replace. It has to end the agent as Quit does. In 0.9.4
		// it took away only this window, and the process ran on with no
		// icon and nothing the next version could find it by (P31b). From
		// Close it says quit a second time, which is nothing.
		if t.opts.OnQuit != nil {
			t.opts.OnQuit()
		}
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0

	case wmDestroy:
		close(t.closedCh)
		postQuitMessage(0)
		return 0

	default:
		return defWindowProc(hwnd, msg, wparam, lparam)
	}
}

const (
	wmCommand   = 0x0111
	wmLButtonUp = 0x0202
	wmRButtonUp = 0x0205
)

// showMenu implements F5 §3's right-click menu: Open, Settings,
// Certificates, View audit log, Quit.
//
// Open was shown disabled through F5, because it was a placeholder and
// an item that looks enabled and does nothing reads as a broken program
// (D-089). F6 §1 gives it a window to open, so it is an ordinary item
// again.
func (t *tray) showMenu() {
	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	defer func() { _, _, _ = procDestroyMenu.Call(hMenu) }()

	// Asked for every time the menu is built, so a language changed in
	// Settings reaches the menu that opened it.
	var labels TrayLabels
	if t.opts.Labels != nil {
		labels = t.opts.Labels()
	}
	appendMenuItem(hMenu, trayCmdOpen, labels.Open)
	appendMenuItem(hMenu, trayCmdSettings, labels.Settings)
	appendMenuItem(hMenu, trayCmdCertificates, labels.Certificates)
	appendMenuItem(hMenu, trayCmdAuditLog, labels.AuditLog)
	_, _, _ = procAppendMenuW.Call(hMenu, mfSeparator, 0, 0)
	appendMenuItem(hMenu, trayCmdQuit, labels.Quit)

	var pt point
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))

	// The window must be the foreground window before TrackPopupMenu, and
	// a follow-up WM_NULL is posted afterward — both are Microsoft's own
	// documented workaround for the menu not dismissing correctly when
	// the user clicks elsewhere (TrackPopupMenu's own reference page).
	_, _, _ = procSetForegroundWindow.Call(t.hwnd)
	_, _, _ = procTrackPopupMenu.Call(hMenu, tpmRightButton, uintptr(pt.X), uintptr(pt.Y), 0, t.hwnd, 0)
	postMessage(t.hwnd, 0 /* WM_NULL */, 0, 0)
}

func appendMenuItem(hMenu uintptr, id int, label string) {
	l, _ := windows.UTF16PtrFromString(label)
	_, _, _ = procAppendMenuW.Call(hMenu, mfString, uintptr(id), uintptr(unsafe.Pointer(l)))
}

func (t *tray) Close() error {
	t.closeOnce.Do(func() {
		postMessage(t.hwnd, wmClose, 0, 0)
	})
	return nil
}
