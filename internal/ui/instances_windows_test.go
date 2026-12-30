//go:build windows

package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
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

const askOlder = "LIRO_TEST_OLDER"

// TestOlderChild is not a test of its own: it is the processes the one
// below starts.
func TestOlderChild(t *testing.T) {
	switch os.Getenv(askOlder) {
	case "":
		t.Skip("the child of the test below")
	case "wait":
		_, _ = os.Stdin.Read(make([]byte, 1))
	case "ask":
		t.Logf("OLDER=%v.", olderProcesses())
	}
}

// The real list, on files of the test's own. An older version runs, its
// file is renamed under it and a new one put in its place, as Windows
// Installer does; the new one finds it. A copy in another folder is not
// found, nor does anything find itself. Nothing is ended.
func TestOlderIsWhatRanFromThisFileBefore(t *testing.T) {
	raw, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	dir, elsewhere := t.TempDir(), t.TempDir()
	put := func(dir string) string {
		p := filepath.Join(dir, "liro-older-test.exe")
		if err := os.WriteFile(p, raw, 0o700); err != nil {
			t.Fatal(err)
		}
		return p
	}
	start := func(path string) int {
		cmd := exec.Command(path, "-test.run=^TestOlderChild$")
		cmd.Env = append(os.Environ(), askOlder+"=wait")
		in, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = in.Close(); _ = cmd.Wait() })
		return cmd.Process.Pid
	}
	replaced := start(put(dir))
	if err := os.Rename(filepath.Join(dir, "liro-older-test.exe"), filepath.Join(dir, "16b05f.rbf")); err != nil {
		t.Fatal(err)
	}
	now := put(dir)
	same, other := start(now), start(put(elsewhere))

	cmd := exec.Command(now, "-test.run=^TestOlderChild$", "-test.v")
	cmd.Env = append(os.Environ(), askOlder+"=ask")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the child: %v\n%s", err, out)
	}
	_, list, ok := strings.Cut(string(out), "OLDER=[")
	list, _, _ = strings.Cut(list, "]")
	got := strings.Fields(list)
	slices.Sort(got)
	want := []string{strconv.Itoa(replaced), strconv.Itoa(same)}
	slices.Sort(want)
	if !ok || !slices.Equal(got, want) {
		t.Errorf("found %v, want %v: the replaced one %d and one of the same file %d, not the copy elsewhere %d", got, want, replaced, same, other)
	}
}

func TestWithNothingElseRunningNothingIsEnded(t *testing.T) {
	withProcesses(t)
	if n, err := EndOtherInstances(time.Second); n != 0 || err != nil {
		t.Fatalf("%d, %v", n, err)
	}
}
