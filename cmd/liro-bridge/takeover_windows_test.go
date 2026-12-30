//go:build windows

package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

type scriptedFlag struct{ heldFor int }

func (f *scriptedFlag) Begin() error { return nil }
func (f *scriptedFlag) End() error   { return nil }
func (f *scriptedFlag) Clear() error { return nil }
func (f *scriptedFlag) Held() (bool, int, error) {
	f.heldFor--
	return f.heldFor >= 0, 7, nil
}

// A batch begun while the installer was running is waited for: nothing is
// ended under a signature.
func TestTheTakeOverWaitsForABatch(t *testing.T) {
	old := takeOverFrom
	t.Cleanup(func() { takeOverFrom = old })
	flag := &scriptedFlag{heldFor: 3}
	pauses, ended := 0, 0
	takeOverFrom.flag = flag
	takeOverFrom.pause = func() { pauses++ }
	takeOverFrom.end = func(time.Duration) (int, error) {
		if pauses != 3 {
			t.Errorf("older processes were ended after %d checks, while a batch was being signed", pauses)
		}
		ended++
		return 1, nil
	}
	if !takeOver() || ended != 1 {
		t.Fatalf("ended %d times", ended)
	}
}

// The installer's half: it starts the agent as the one that takes over,
// and it no longer deletes "start with Windows" on every installation.
func TestTheInstallerStartsTheAgentThatTakesOver(t *testing.T) {
	raw, err := os.ReadFile("../../build/msi/liro-bridge.wxs")
	if err != nil {
		t.Fatal(err)
	}
	wxs := regexp.MustCompile(`(?s)<!--.*?-->`).ReplaceAllString(string(raw), "")
	if !strings.Contains(wxs, `ExeCommand="tray `+installedFlag+`"`) {
		t.Error("the installer starts an agent that leaves the old one running beside it")
	}
	if strings.Contains(wxs, "RemoveRegistryValue") {
		t.Error("RemoveRegistryValue acts on installation: it takes away what the person set, and a silent installation has nothing to put it back")
	}
}

// An uninstall ends the program it removes, and not under a signature (D64).
func TestTheUninstallEndsTheAgent(t *testing.T) {
	old := takeOverFrom
	t.Cleanup(func() { takeOverFrom = old })
	ended := 0
	takeOverFrom.end = func(time.Duration) (int, error) { ended++; return 1, nil }

	takeOverFrom.flag = &scriptedFlag{heldFor: 1}
	endTheAgentBeforeUninstall()
	if ended != 0 {
		t.Error("the agent was ended while it was signing")
	}
	takeOverFrom.flag = &scriptedFlag{}
	endTheAgentBeforeUninstall()
	if ended != 1 {
		t.Errorf("the agent was ended %d times, want 1", ended)
	}
}
