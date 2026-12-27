//go:build windows

package ui

// Finding and ending the other processes of this program, which only a
// newly installed agent does ([[D-536]]).
//
// Windows Installer cannot. It asks Restart Manager, which reads this
// executable as a console program, because it is linked as one, and asks a
// console program to close through its console. The agent has given its
// console back (console_windows.go), so nothing is reached and the event
// log says "could not be shut down". No version was ever closed by an
// installation: the old agent ran on, out of a file already replaced.

import (
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procFindWindowExW = user32DLL.NewProc("FindWindowExW")

// hwndMessageParent is HWND_MESSAGE, under which every version up to 0.9.3
// kept its tray's window.
const hwndMessageParent = ^uintptr(2)

// instanceWindow is one window of another process of this program.
type instanceWindow struct {
	hwnd uintptr
	pid  uint32
}

// windowsOfOthers lists the windows of one class on this desktop that
// belong to other processes. A class name is this program's own, so what
// it finds is this program, wherever it was started from and whatever its
// file is called now: Windows Installer renames the file of a running one.
func windowsOfOthers(class string) []instanceWindow {
	name, err := windows.UTF16PtrFromString(class)
	if err != nil {
		return nil
	}
	self := uint32(os.Getpid())
	var out []instanceWindow
	for _, parent := range []uintptr{0, hwndMessageParent} {
		var after uintptr
		// Bounded: a window that closes while it is being passed ends the
		// walk or starts it again.
		for range 1000 {
			h, _, _ := procFindWindowExW.Call(parent, after, uintptr(unsafe.Pointer(name)), 0)
			if h == 0 {
				break
			}
			after = h
			var pid uint32
			_, _, _ = procGetWindowThreadPID.Call(h, uintptr(unsafe.Pointer(&pid)))
			if pid != 0 && pid != self {
				out = append(out, instanceWindow{hwnd: h, pid: pid})
			}
		}
	}
	return out
}

// instances is what EndOtherInstances asks of Windows. A variable so that a
// test never ends a program on the machine it runs on.
var instances = instanceCalls{
	windows: windowsOfOthers,
	post: func(w instanceWindow, msg uint32, wparam uintptr) {
		postMessage(w.hwnd, msg, wparam, 0)
	},
	older:     olderProcesses,
	waitEnded: waitForProcessEnd,
	kill:      killProcess,
}

type instanceCalls struct {
	windows   func(class string) []instanceWindow
	post      func(w instanceWindow, msg uint32, wparam uintptr)
	older     func() []uint32
	waitEnded func(pid uint32, d time.Duration) bool
	kill      func(pid uint32) error
}

// EndOtherInstances ends every other process of this program in this
// session, and returns how many it ended.
//
// It asks first: each window is closed as its X would close it, and each
// agent is told what its own menu's Quit tells it. The windows go first
// because an older agent answers nothing while its window is open. A
// process that has not gone by itself within wait is terminated, which is
// what Windows' own dialog has just told the person would happen.
//
// A process with no window of ours cannot be asked, and is only waited for
// and then terminated. That is a 0.9.4 which Windows Installer has closed:
// its tray's window goes and the process does not (P31b).
//
// The caller makes sure that nothing is being signed.
func EndOtherInstances(wait time.Duration) (int, error) {
	pids := map[uint32]bool{}
	ask := func() {
		for _, w := range instances.windows(windowClassOfOurs) {
			pids[w.pid] = true
			instances.post(w, wmClose, 0)
		}
		for _, w := range instances.windows(trayWindowClass) {
			pids[w.pid] = true
			instances.post(w, wmCommand, trayCmdQuit)
		}
		for _, pid := range instances.older() {
			pids[pid] = true
		}
	}
	ask()

	var failed error
	deadline := time.Now().Add(wait)
	for pid := range pids {
		for !instances.waitEnded(pid, min(time.Second, max(0, time.Until(deadline)))) {
			if time.Now().Before(deadline) {
				// Asked again: a window that was opening when it was
				// asked, or one opened since.
				ask()
				continue
			}
			slog.Warn("install: an older Liro Bridge did not close when asked, so it is ended", "pid", pid)
			if err := instances.kill(pid); err != nil {
				failed = errors.Join(failed, err)
				break
			}
			if !instances.waitEnded(pid, 5*time.Second) {
				failed = errors.Join(failed, errors.New("ui: an ended process is still there"))
			}
			break
		}
	}
	return len(pids), failed
}

// olderProcesses lists the processes in this session that were started
// from this program's file before this one was: the file that is there
// now, or the one that was there before the installer replaced it. That
// one Windows Installer has renamed under the running process, to
// C:\Config.Msi\16b05f.rbf (P33a), and the process keeps the name it was
// started by. The same name in another folder is another copy, which no
// installation touches.
//
// Started before: what this agent starts itself, and whatever a person
// opens after the update, is not an older version.
func olderProcesses() []uint32 {
	self := windows.GetCurrentProcessId()
	var session uint32
	path, started, ok := processFile(self)
	if !ok || windows.ProcessIdToSessionId(self, &session) != nil {
		return nil
	}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		slog.Warn("install: the running processes could not be listed", "error", err)
		return nil
	}
	defer func() { _ = windows.CloseHandle(snap) }()
	var out []uint32
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		var s uint32
		if e.ProcessID == self || windows.ProcessIdToSessionId(e.ProcessID, &s) != nil || s != session {
			continue
		}
		name := filepath.Base(path)
		if !strings.EqualFold(windows.UTF16ToString(e.ExeFile[:]), name) {
			continue
		}
		p, at, ok := processFile(e.ProcessID)
		if ok && at < started && (strings.EqualFold(p, path) || !strings.EqualFold(filepath.Base(p), name)) {
			out = append(out, e.ProcessID)
		}
	}
	return out
}

// processFile is the file a process runs from, by the name the file has
// now, and when the process was started.
func processFile(pid uint32) (path string, started int64, ok bool) {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return "", 0, false
	}
	defer func() { _ = windows.CloseHandle(h) }()
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return "", 0, false
	}
	var created, exited, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &created, &exited, &kernel, &user); err != nil {
		return "", 0, false
	}
	return windows.UTF16ToString(buf[:n]), created.Nanoseconds(), true
}

// waitForProcessEnd reports whether pid has ended, waiting up to d.
func waitForProcessEnd(pid uint32, d time.Duration) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
	if err != nil {
		// No such process. One this user may not open is not one of ours
		// that could be ended either way.
		return errors.Is(err, windows.ERROR_INVALID_PARAMETER)
	}
	defer func() { _ = windows.CloseHandle(h) }()
	r, err := windows.WaitForSingleObject(h, uint32(d.Milliseconds()))
	return err == nil && r == windows.WAIT_OBJECT_0
}

func killProcess(pid uint32) error {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, pid)
	if err != nil {
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			return nil
		}
		return err
	}
	defer func() { _ = windows.CloseHandle(h) }()
	return windows.TerminateProcess(h, 1)
}
