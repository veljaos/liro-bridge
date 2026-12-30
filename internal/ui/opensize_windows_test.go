//go:build windows

package ui

import "testing"

// A window opens no larger than the screen it is on, and all of it on that
// screen. Settings asks for 880 points: on a screen 823 high it opened with
// its Save button off the bottom, and at 125 % it would on one of 1080
// (session 41, P37). Resize always had this rule; opening did not.
func TestAWindowOpensWithinTheScreen(t *testing.T) {
	for _, size := range []struct {
		name          string
		width, height int
	}{{"taller than any screen", 520, 5000}, {"ordinary", 420, 300}} {
		w, err := NewWindow(Options{Title: "liro-bridge size test", Width: size.width, Height: size.height})
		if err != nil {
			t.Fatal(err)
		}
		got, ok := windowRect(w.Handle())
		area, haveArea := workAreaFor(w.Handle())
		dpi := getDpiForWindow(w.Handle())
		_ = w.Close()
		if !ok || !haveArea {
			t.Fatal("the window's place could not be read")
		}
		if got.Top < area.Top || got.Bottom > area.Bottom || got.Left < area.Left || got.Right > area.Right {
			t.Errorf("%s: the window is %+v and the screen's usable part is %+v", size.name, got, area)
		}
		if size.height == 300 && got.Bottom-got.Top < scaleForDPI(300, dpi) {
			t.Errorf("%s: a window that fits was made smaller: %+v", size.name, got)
		}
	}
}
