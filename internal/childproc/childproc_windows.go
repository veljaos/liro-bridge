//go:build windows

// Package childproc holds one function, and that is deliberate — see
// childproc_other.go for why it is its own package rather than part of
// internal/platform, where it started.
package childproc

import (
	"os/exec"

	"golang.org/x/sys/windows"
)

// HideConsole stops a child process of this program being given a
// console window of its own.
//
// D53: without it, every child this program starts gets one, and on
// Windows 11 — where the default console host is Windows Terminal — each
// is a window that appears on the person's screen, takes the foreground
// and vanishes. Measured (D-493, D-494): **six per card preparation** on
// a machine with three PKCS#11 modules, one probe child and one worker
// child for each, plus one at the agent's start. A person signing a
// batch watches their screen flash six times for work they never asked
// to see.
//
// CREATE_NO_WINDOW rather than DETACHED_PROCESS: the child keeps a
// console it can write to — a module writing during DllMain still has
// somewhere to go, which probe.go's comment depends on — it simply gets
// no window for it. DETACHED_PROCESS would give it no console at all and
// change where that output lands.
//
// It is applied to every child that is **this program's own binary** and
// to no other: hiding another program's window is not this function's
// business, and for explorer.exe and msiexec the window is the point.
func HideConsole(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &windows.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_NO_WINDOW
}
