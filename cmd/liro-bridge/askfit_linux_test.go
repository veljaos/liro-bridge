//go:build linux

package main

import (
	"errors"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/veljaos/liro-bridge/internal/ui"
)

// openAsk skips where no window can be opened, for the two reasons
// internal/ui's own window tests skip: no display, and a bubblewrap that
// cannot make WebKit's sandbox, which would end the process (D-324).
func openAsk(t *testing.T, a askCase) ui.Window {
	t.Helper()
	if v := os.Getenv("WEBKIT_DISABLE_SANDBOX_THIS_IS_DANGEROUS"); v == "" || v == "0" {
		if out, err := exec.Command("bwrap", "--dev-bind", "/", "/", "true").CombinedOutput(); err != nil {
			t.Skipf("WebKitGTK cannot start here (D-324): %v: %s", err, out)
		}
	}
	win, err := ui.NewWindow(ui.Options{Title: "test", Width: a.width, Height: a.height, Assets: assetsFS, VirtualHost: liroVirtualHost, StartPage: a.page})
	if errors.Is(err, ui.ErrNoDisplay) {
		t.Skip("no windowing system on this machine: ", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = win.Close() })
	return win
}

// resizeAndSettle waits until the page has the size asked for: it learns of
// one after Resize has returned.
func resizeAndSettle(t *testing.T, win ui.Window, width, height int) {
	t.Helper()
	if err := win.Resize(width, height); err != nil {
		t.Fatalf("Resize(%dx%d): %v", width, height, err)
	}
	var got []float64
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		got = evalNumbers(t, win, "window.innerWidth", "window.innerHeight")
		if int(got[0]) == width && int(got[1]) == height {
			return
		}
	}
	t.Fatalf("10s after Resize(%dx%d) the page is still %vx%v", width, height, got[0], got[1])
}
