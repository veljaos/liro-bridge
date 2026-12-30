//go:build windows

package childproc

import (
	"os/exec"
	"testing"

	"golang.org/x/sys/windows"
)

// The source guard in scripts/guards proves the call is made. This
// proves the call does something: a guard over a function that set no
// flag would be green for exactly the wrong reason (D-510's lesson,
// three times in two days).
func TestHideConsoleSetsCreateNoWindow(t *testing.T) {
	cmd := exec.Command("cmd.exe", "/c", "exit")
	if cmd.SysProcAttr != nil && cmd.SysProcAttr.CreationFlags&windows.CREATE_NO_WINDOW != 0 {
		t.Fatal("CREATE_NO_WINDOW is set before HideConsole is called; this test measures nothing")
	}

	HideConsole(cmd)

	if cmd.SysProcAttr == nil {
		t.Fatal("SysProcAttr is still nil")
	}
	if got := cmd.SysProcAttr.CreationFlags & windows.CREATE_NO_WINDOW; got == 0 {
		t.Errorf("CreationFlags = %#x, CREATE_NO_WINDOW (%#x) not set",
			cmd.SysProcAttr.CreationFlags, uint32(windows.CREATE_NO_WINDOW))
	}
}

// It must not discard flags a caller already set — filedialog_linux.go
// sets Pdeathsig, and a Windows caller could set something too.
func TestHideConsoleKeepsFlagsAlreadySet(t *testing.T) {
	cmd := exec.Command("cmd.exe", "/c", "exit")
	cmd.SysProcAttr = &windows.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}

	HideConsole(cmd)

	if got := cmd.SysProcAttr.CreationFlags & windows.CREATE_NEW_PROCESS_GROUP; got == 0 {
		t.Error("HideConsole discarded CREATE_NEW_PROCESS_GROUP")
	}
	if got := cmd.SysProcAttr.CreationFlags & windows.CREATE_NO_WINDOW; got == 0 {
		t.Error("HideConsole did not set CREATE_NO_WINDOW over an existing flag")
	}
}

// A nil command must not panic: the helper is called at three sites and
// one day will be called at a fourth.
func TestHideConsoleToleratesNil(t *testing.T) {
	HideConsole(nil)
}
