//go:build !windows

// Package childproc holds nothing but HideConsole, and that is
// deliberate.
//
// It began in internal/platform, where it belonged by subject, and the
// PKCS#11 worker's own dependency rule refused it: that package's
// closure must not contain internal/platform, because internal/platform
// reaches the secret store, the smart-card service and the shell menu —
// "every way this process could learn what a document is, show a screen,
// or record an approval" (worker/contract_test.go). The rule was right
// and the first version of D53's fix was wrong.
//
// So this is a leaf: os/exec and golang.org/x/sys/windows, nothing else,
// ever. A package that can only ask the operating system not to give a
// child a console window is not a package through which a worker reaches
// a document, and that is the whole argument for admitting it to the
// worker's allow-list — recorded in decisions.md as that test requires,
// rather than added quietly.
package childproc

import "os/exec"

// HideConsole does nothing off Windows, where a child process is not
// given a console window to begin with. It is called at the same places
// all the same, so that the rule scripts/guards enforces is one rule for
// the whole tree rather than one with a platform exception somebody has
// to remember (D53).
func HideConsole(cmd *exec.Cmd) {}
