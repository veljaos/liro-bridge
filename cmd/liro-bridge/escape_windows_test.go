//go:build windows

package main

import (
	"os"
	"testing"
	"time"

	"github.com/veljaos/liro-bridge/internal/config"
	"github.com/veljaos/liro-bridge/internal/i18n"
	"github.com/veljaos/liro-bridge/internal/ui"
)

// TestEscapeWithAListInFocusClosesTheWindow: a list that only has the
// focus is closed, and Escape is the window's (D55, found by the owner's
// hands in Settings). The key is made by the page's own script, so this
// proves the listener; TestEscapeByARealKey proves the rest.
func TestEscapeWithAListInFocusClosesTheWindow(t *testing.T) {
	forEachListWindow(t, func(t *testing.T, win ui.Window, messages chan ui.Message, list string) {
		for _, id := range []string{list, "save-btn"} {
			if _, err := win.Eval(`document.getElementById('` + id + `').dispatchEvent(new KeyboardEvent('keydown', {key: 'Escape', bubbles: true}))`); err != nil {
				t.Fatal(err)
			}
			if msg := recvMessage(t, messages, 5*time.Second); msg.Type != ui.MessageTypeCancel || msg.Trigger != "" {
				t.Errorf("Escape on %s sent %v with trigger %q, want a cancel with none", id, msg.Type, msg.Trigger)
			}
		}
	})
}

// forEachListWindow is every window with a drop-down list, and the list.
func forEachListWindow(t *testing.T, f func(*testing.T, ui.Window, chan ui.Message, string)) {
	c := i18n.Load("sr-Latn")
	t.Run("settings", func(t *testing.T) {
		win, messages := sharedSettingsWindow(t, c, config.Default())
		f(t, win, messages, "locale")
	})
	t.Run("stamp", func(t *testing.T) {
		// Its own window and not the shared one: that stays open, in
		// front of whatever a later test opens and clicks.
		messages := make(chan ui.Message, 16)
		win, err := ui.NewWindow(ui.Options{
			Title: c.T("stampwindow.title"), Width: stampWindowWidth, Height: stampSettingsHeight,
			Assets: assetsFS, VirtualHost: liroVirtualHost, StartPage: "/pages/stamp.html",
			OnMessage: func(m ui.Message) { messages <- m },
		})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = win.Close() }()
		if err := win.PostJSON(buildStampInit(c, config.Default(), stampRoleSettings, stampMethodOf(config.Default()), allStampMethods)); err != nil {
			t.Fatal(err)
		}
		f(t, win, messages, "stamp-page")
	})
}

// TestEscapeByARealKey presses the keyboard: closed list, Escape closes
// the window; open list, the first closes the list and only that, the
// second the window. It types into whatever has the focus, so it runs
// only where it is asked to, in Windows Sandbox and never on a person's
// screen (D-094).
func TestEscapeByARealKey(t *testing.T) {
	if os.Getenv("LIRO_REAL_KEYS") == "" {
		t.Skip("set LIRO_REAL_KEYS=1, in Windows Sandbox only")
	}
	event := user32Test.NewProc("keybd_event")
	const escape, alt, down, up = 0x1B, 0x12, 0x28, 2
	key := func(codes ...uintptr) {
		for _, k := range codes {
			_, _, _ = event.Call(k, 0, 0, 0)
		}
		for i := len(codes) - 1; i >= 0; i-- {
			_, _, _ = event.Call(codes[i], 0, up, 0)
		}
		time.Sleep(700 * time.Millisecond)
	}
	forEachListWindow(t, func(t *testing.T, win ui.Window, messages chan ui.Message, list string) {
		el := `document.getElementById('` + list + `')`
		// Windows does not give a process that has just started the
		// foreground at the first asking, and the page believes it has the
		// focus all the same; so it is Windows that is asked.
		foreground := func() bool {
			h, _, _ := user32Test.NewProc("GetForegroundWindow").Call()
			return h == win.Handle()
		}
		for end := time.Now().Add(8 * time.Second); !foreground(); time.Sleep(300 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("the window never got the keyboard, so nothing here is measured")
			}
			_, _, _ = event.Call(alt, 0, 0, 0)
			_, _, _ = user32Test.NewProc("SetForegroundWindow").Call(win.Handle())
			_, _, _ = event.Call(alt, 0, up, 0)
		}
		time.Sleep(time.Second)
		_, _ = win.Eval(`(function(e){for(var p=e;p;p=p.parentElement)p.hidden=false;e.focus()})(` + el + `)`)
		time.Sleep(700 * time.Millisecond)
		drain(messages)

		key(alt, down)
		if got := evalString(t, win, "String("+el+".matches(':open'))+' '+document.activeElement.id"); got != "true "+list {
			t.Fatalf("the list did not open: %q", got)
		}
		key(escape)
		select {
		case m := <-messages:
			t.Errorf("Escape in the open list sent %v", m.Type)
		default:
		}
		if got := evalString(t, win, "String("+el+".matches(':open'))+' '+document.activeElement.id"); got != "false "+list {
			t.Errorf("after Escape the list is: %q", got)
		}
		key(escape)
		if msg := recvMessage(t, messages, 3*time.Second); msg.Type != ui.MessageTypeCancel {
			t.Errorf("Escape with the list closed sent %v", msg.Type)
		}
	})
}
