//go:build windows

package main

import (
	"testing"
	"time"

	"github.com/veljaos/liro-bridge/internal/config"
	"github.com/veljaos/liro-bridge/internal/i18n"
	"github.com/veljaos/liro-bridge/internal/ui"
)

// TestEscapeClosesSettingsButNotFromTheLanguageList: a key made by the
// page's own script, so it proves the listener and not that a person's
// key arrives (D55).
func TestEscapeClosesSettingsButNotFromTheLanguageList(t *testing.T) {
	win, messages := sharedSettingsWindow(t, i18n.Load("sr-Latn"), config.Default())
	press := func(id string) {
		t.Helper()
		if _, err := win.Eval(`document.getElementById('` + id + `').dispatchEvent(new KeyboardEvent('keydown', {key: 'Escape', bubbles: true}))`); err != nil {
			t.Fatal(err)
		}
	}
	press("locale")
	select {
	case msg := <-messages:
		t.Fatalf("Escape in the language list sent %v", msg.Type)
	case <-time.After(500 * time.Millisecond):
	}
	press("output-suffix")
	if msg := recvMessage(t, messages, 5*time.Second); msg.Type != ui.MessageTypeCancel || msg.Trigger != "" {
		t.Errorf("Escape sent %v with trigger %q, want a cancel with none", msg.Type, msg.Trigger)
	}
}
