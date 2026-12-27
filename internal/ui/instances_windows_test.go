//go:build windows

package ui

import (
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

// fakeProcess is another process of this program. stubborn is one that
// does not answer; busy one that answers Quit only once its window is
// closed, which is how 0.9.x behaves. older is one that is found by its
// file as well, whether or not it has a window.
type fakeProcess struct {
	pid              uint32
	tray, window     bool
	stubborn, busy   bool
	older            bool
	gone, terminated bool
	asked            []string
}

func withProcesses(t *testing.T, ps ...*fakeProcess) {
	t.Helper()
	find := func(pid uint32) *fakeProcess {
		for _, p := range ps {
			if p.pid == pid {
				return p
			}
		}
		t.Fatalf("no process %d", pid)
		return nil
	}
	old := instances
	t.Cleanup(func() { instances = old })
	instances = instanceCalls{
		windows: func(class string) []instanceWindow {
			var out []instanceWindow
			for _, p := range ps {
				if p.gone {
					continue
				}
				if class == trayWindowClass && p.tray || class == windowClassOfOurs && p.window {
					out = append(out, instanceWindow{hwnd: uintptr(p.pid), pid: p.pid})
				}
			}
			return out
		},
		post: func(w instanceWindow, msg uint32, wparam uintptr) {
			p := find(w.pid)
			switch {
			case msg == wmClose:
				p.asked = append(p.asked, "close")
				if !p.stubborn {
					p.window = false
					p.gone = !p.tray
				}
			case msg == wmCommand && wparam == trayCmdQuit:
				p.asked = append(p.asked, "quit")
				if !p.stubborn && (!p.busy || !p.window) {
					p.gone = true
				}
			default:
				t.Fatalf("message %#x", msg)
			}
		},
		older: func() []uint32 {
			var out []uint32
			for _, p := range ps {
				if p.older && !p.gone {
					out = append(out, p.pid)
				}
			}
			return out
		},
		waitEnded: func(pid uint32, d time.Duration) bool {
			if !find(pid).gone {
				time.Sleep(min(d, 5*time.Millisecond))
			}
			return find(pid).gone
		},
		kill: func(pid uint32) error {
			p := find(pid)
			p.gone, p.terminated = true, true
			return nil
		},
	}
}

func TestEveryOlderProcessIsEndedAndAskedFirst(t *testing.T) {
	agent := &fakeProcess{pid: 1, tray: true}
	withWindow := &fakeProcess{pid: 2, tray: true, window: true, busy: true}
	windowOnly := &fakeProcess{pid: 3, window: true}
	stubborn := &fakeProcess{pid: 4, tray: true, stubborn: true}
	withProcesses(t, agent, withWindow, windowOnly, stubborn)

	n, err := EndOtherInstances(50 * time.Millisecond)
	if err != nil || n != 4 {
		t.Fatalf("ended %d, %v; want 4", n, err)
	}
	for _, p := range []*fakeProcess{agent, withWindow, windowOnly} {
		if !p.gone || p.terminated {
			t.Errorf("process %d: gone=%v terminated=%v; it closes when asked", p.pid, p.gone, p.terminated)
		}
	}
	if !slices.Equal(withWindow.asked[:2], []string{"close", "quit"}) {
		t.Errorf("an agent with its window open was asked %v; it answers Quit only once the window has gone", withWindow.asked)
	}
	if !stubborn.gone || !stubborn.terminated || len(stubborn.asked) == 0 {
		t.Errorf("a process that does not answer was not asked and then ended: %+v", stubborn)
	}
}

// A 0.9.4 that Windows Installer has closed has no window left and runs on
// (P31b). It is found by its file and ended; one that is found both ways is
// one process, asked and not killed.
func TestAnOlderProcessWithNoWindowIsEnded(t *testing.T) {
	windowless := &fakeProcess{pid: 5, older: true}
	agent := &fakeProcess{pid: 6, older: true, tray: true}
	withProcesses(t, windowless, agent)
	n, err := EndOtherInstances(50 * time.Millisecond)
	if err != nil || n != 2 {
		t.Fatalf("ended %d, %v; want 2", n, err)
	}
	if !windowless.gone || !windowless.terminated {
		t.Errorf("the process with no window is still there: %+v", windowless)
	}
	if !agent.gone || agent.terminated {
		t.Errorf("the agent closes when asked: %+v", agent)
	}
}

// The real list: a copy of this test started from the same file before a
// child of its own is older to the child, and the child is not older to it.
// Nothing is ended.
func TestOlderIsTheSameFileStartedBefore(t *testing.T) {
	const ask = "LIRO_TEST_OLDER"
	if os.Getenv(ask) != "" {
		t.Logf("OLDER=%v", olderProcesses())
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestOlderIsTheSameFileStartedBefore$", "-test.v")
	cmd.Env = append(os.Environ(), ask+"=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the child: %v\n%s", err, out)
	}
	if want := fmt.Sprintf("%d", os.Getpid()); !slices.Contains(strings.FieldsFunc(string(out), func(r rune) bool { return r < '0' || r > '9' }), want) {
		t.Errorf("the child does not find its parent %s:\n%s", want, out)
	}
	if got := olderProcesses(); slices.Contains(got, uint32(os.Getpid())) {
		t.Errorf("a process finds itself: %v", got)
	}
}

func TestWithNothingElseRunningNothingIsEnded(t *testing.T) {
	withProcesses(t)
	if n, err := EndOtherInstances(time.Second); n != 0 || err != nil {
		t.Fatalf("%d, %v", n, err)
	}
}
