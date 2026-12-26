//go:build windows

package main

import (
	"log/slog"
	"time"

	"github.com/veljaos/liro-bridge/internal/platform"
	"github.com/veljaos/liro-bridge/internal/ui"
)

const (
	// olderAgentGrace is how long an older agent and its windows have to
	// close by themselves once asked.
	olderAgentGrace = 6 * time.Second

	// batchGrace is how long a batch is waited for. The installer has
	// already refused to begin during one, so this is a batch begun in the
	// seconds since.
	batchGrace = 15 * time.Minute
)

// takeOverFrom is what takeOver asks of the machine. A variable so that a
// test ends nothing on the machine it runs on.
var takeOverFrom = struct {
	flag  platform.SigningFlag
	end   func(time.Duration) (int, error)
	pause func()
}{platform.NewSigningFlag(), ui.EndOtherInstances, func() { time.Sleep(time.Second) }}

// takeOver makes the agent the installer has just started the only one:
// every older process of this program in this session is ended first. It
// reports whether this one should run.
//
// Nothing that is signing is ended. A batch is waited for, and if it is
// still going after batchGrace the older agent is left to finish and this
// one does not start, which leaves the new version to the next sign-in.
func takeOver() bool {
	for deadline := time.Now().Add(batchGrace); ; takeOverFrom.pause() {
		held, pid, err := takeOverFrom.flag.Held()
		if err != nil {
			slog.Warn("install: could not read whether a batch is being signed", "error", err)
		}
		if !held {
			break
		}
		if !time.Now().Before(deadline) {
			slog.Warn("install: an older Liro Bridge is still signing, so this version starts at the next sign-in", "pid", pid)
			return false
		}
	}
	n, err := takeOverFrom.end(olderAgentGrace)
	switch {
	case err != nil:
		slog.Warn("install: an older Liro Bridge could not be ended", "found", n, "error", err)
	case n > 0:
		slog.Info("install: older Liro Bridge processes were ended, and this one takes their place", "ended", n)
	}
	return true
}
