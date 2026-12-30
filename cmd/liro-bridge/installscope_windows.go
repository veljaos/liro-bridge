//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"

	"github.com/veljaos/liro-bridge/internal/update"
)

// installedScope is who this copy of the program was installed for, which
// decides the package that can replace it: Windows Installer does not
// replace a per-user installation with a per-machine one or the other way
// round, it adds a second (D63).
func installedScope() string {
	exe, err := os.Executable()
	if err != nil {
		return update.ScopePerUser
	}
	home, _ := os.UserHomeDir()
	return scopeOf(exe, home, perMachineInstalled())
}

// scopeOf is installedScope's rule. The per-machine package marks HKLM
// (liro-bridge.wxs, InstallFolderCleanup) and never installs inside
// somebody's profile, so a copy in the profile is that person's own even
// where both are installed.
//
// Anything else is per-user, the plain EXE included: that package needs no
// administrator, and refuses by itself where it would make a second copy.
func scopeOf(exe, home string, perMachineMarked bool) string {
	if !perMachineMarked || within(exe, home) {
		return update.ScopePerUser
	}
	return update.ScopePerMachine
}

func within(path, dir string) bool {
	if dir == "" {
		return false
	}
	path, dir = filepath.Clean(path), filepath.Clean(dir)
	return len(path) > len(dir) && strings.EqualFold(path[:len(dir)], dir) && os.IsPathSeparator(path[len(dir)])
}

func perMachineInstalled() bool {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `Software\Liro\Bridge`, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return false
	}
	defer func() { _ = k.Close() }()
	_, _, err = k.GetValue("InstalledFolder", nil)
	return err == nil
}
