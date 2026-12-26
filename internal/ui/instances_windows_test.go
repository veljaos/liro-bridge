//go:build windows

package ui

import (
	"slices"
	"testing"
	"time"
)

// fakeProcess is another process of this program. stubborn is one that
// does not answer; busy one that answers Quit only once its window is
// closed, which is how 0.9.x behaves.
type fakeProcess struct {
	pid              uint32
	tray, window     bool
	stubborn, busy   bool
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

func TestWithNothingElseRunningNothingIsEnded(t *testing.T) {
	withProcesses(t)
	if n, err := EndOtherInstances(time.Second); n != 0 || err != nil {
		t.Fatalf("%d, %v", n, err)
	}
}
