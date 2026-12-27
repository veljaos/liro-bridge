//go:build windows

package ui

import (
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// fakeShell is Explorer's side of Shell_NotifyIconW: which process holds
// which identity. None of these tests may use the real one, which holds
// the icon of the agent on the machine they run on.
type fakeShell struct {
	// guidOwner is whose window holds trayIconGUID: 0 for nobody.
	guidOwner uintptr
	// ownerIsAlive is whether that is another running agent.
	ownerIsAlive bool
	byWindow     map[uintptr]bool
	// noTaskbar is a shell that takes nothing.
	noTaskbar bool
}

func (f *fakeShell) notify(op uintptr, nid *notifyIconDataW) bool {
	if f.noTaskbar {
		return false
	}
	guid := nid.Flags&nifGuid != 0
	if guid && nid.GUIDItem != trayIconGUID {
		panic("another identity")
	}
	switch op {
	case nimAdd:
		if guid {
			if f.guidOwner != 0 {
				return false
			}
			f.guidOwner = nid.Hwnd
			return true
		}
		f.byWindow[nid.Hwnd] = true
		return true
	case nimDelete:
		if guid {
			had := f.guidOwner != 0
			f.guidOwner = 0
			return had
		}
		delete(f.byWindow, nid.Hwnd)
		return true
	case nimModify:
		if guid {
			return f.guidOwner != 0
		}
		return f.byWindow[nid.Hwnd]
	}
	return false
}

func withShell(t *testing.T, f *fakeShell) {
	t.Helper()
	f.byWindow = map[uintptr]bool{}
	oldNotify, oldOther := shellNotifyIcon, otherTrayIsUp
	shellNotifyIcon, otherTrayIsUp = f.notify, func() bool { return f.ownerIsAlive }
	t.Cleanup(func() { shellNotifyIcon, otherTrayIsUp = oldNotify, oldOther })
}

const mine, theirs = uintptr(100), uintptr(200)

// P27a: a second agent took the icon off the first, which ran on with none.
func TestASecondAgentDoesNotTakeTheFirstOnesIcon(t *testing.T) {
	f := &fakeShell{guidOwner: theirs, ownerIsAlive: true}
	withShell(t, f)
	tr := &tray{hwnd: mine}
	if !tr.showIcon() {
		t.Fatal("the second agent has no icon at all")
	}
	if f.guidOwner != theirs {
		t.Fatal("the first agent's icon was deleted")
	}
	if !tr.byWindow || !f.byWindow[mine] {
		t.Fatal("the second agent's icon is not known by its own window")
	}
}

// What the deletion was for, and still does: an identity the shell holds
// for a process that died.
func TestAnIdentityLeftByADeadAgentIsTakenBack(t *testing.T) {
	f := &fakeShell{guidOwner: theirs}
	withShell(t, f)
	tr := &tray{hwnd: mine}
	if !tr.showIcon() || f.guidOwner != mine || tr.byWindow {
		t.Fatalf("shown=%v owner=%d byWindow=%v", tr.shown, f.guidOwner, tr.byWindow)
	}
}

// An icon the shell has lost comes back by itself, whoever took it.
func TestALostIconIsGivenAgain(t *testing.T) {
	f := &fakeShell{}
	withShell(t, f)
	tr := &tray{hwnd: mine}
	tr.showIcon()
	f.guidOwner = 0
	tr.keepIcon()
	if f.guidOwner != mine {
		t.Fatal("the icon is still missing")
	}
}

// At sign-in there may be no taskbar yet. The agent runs, and has its icon
// once there is one.
func TestAnIconRefusedAtSignInIsShownLater(t *testing.T) {
	f := &fakeShell{noTaskbar: true}
	withShell(t, f)
	tr := &tray{hwnd: mine}
	if tr.showIcon() || tr.shown {
		t.Fatal("a shell that takes nothing took the icon")
	}
	f.noTaskbar = false
	tr.keepIcon()
	if !tr.shown || f.guidOwner != mine {
		t.Fatal("the icon never arrived")
	}
}

// The whole tray, on a real window and a stand-in shell: it starts with no
// taskbar, and TaskbarCreated — sent to its window alone, not to the
// desktop — gives it the icon. P27e's half that needs no Explorer: the
// window is one a broadcast reaches.
func TestTheTrayRunsWithoutATaskbarAndHearsOfANewOne(t *testing.T) {
	f := &fakeShell{noTaskbar: true}
	withShell(t, f)
	made, err := NewTray(TrayOptions{Version: "test"})
	if err != nil {
		t.Fatalf("the agent does not start when the taskbar refuses its icon: %v", err)
	}
	tr := made.(*tray)
	defer func() {
		_ = tr.Close()
		<-tr.closedCh
	}()
	const gaParent = 1
	parent, _, _ := user32DLL.NewProc("GetAncestor").Call(tr.hwnd, gaParent)
	desktop, _, _ := user32DLL.NewProc("GetDesktopWindow").Call()
	if parent != desktop {
		t.Error("the tray's window is not a top-level one, so no broadcast reaches it: after Explorer restarts there is no icon")
	}
	f.noTaskbar = false
	sendMessage(tr.hwnd, taskbarCreatedMessage(), 0, 0)
	if f.guidOwner != tr.hwnd {
		t.Error("a new taskbar was announced and the icon was not given to it")
	}
}

// A newly installed agent finds the older ones by these, so they are the
// ones every released version has.
func TestWhatOlderVersionsAreFoundByHasNotMoved(t *testing.T) {
	if trayWindowClass != "LiroBridgeTray" || windowClassOfOurs != "LiroBridgeWindow" || trayCmdQuit != 1005 || wmCommand != 0x0111 {
		t.Fatal("an older version's agent can no longer be found, or no longer understands Quit")
	}
	if windows.UTF16PtrToString(trayClassName) != trayWindowClass {
		t.Fatal("the tray's window is not of the class it is looked for by")
	}
}

// Windows Installer closes the tray's window before it replaces the
// program, and that has to end the agent (P31b).
func TestClosingTheTrayFromOutsideQuits(t *testing.T) {
	withShell(t, &fakeShell{byWindow: map[uintptr]bool{}})
	quit := make(chan struct{}, 4)
	tr, err := newTray(TrayOptions{OnQuit: func() { quit <- struct{}{} }})
	if err != nil {
		t.Fatal(err)
	}
	postMessage(tr.(*tray).hwnd, wmClose, 0, 0)
	select {
	case <-quit:
	case <-time.After(5 * time.Second):
		t.Fatal("the tray's window was closed and the agent was not told to quit")
	}
	<-tr.(*tray).closedCh
}
