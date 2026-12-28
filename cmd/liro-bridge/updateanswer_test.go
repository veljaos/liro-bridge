package main

import (
	"strings"
	"testing"
	"time"

	"github.com/veljaos/liro-bridge/internal/i18n"
	"github.com/veljaos/liro-bridge/internal/ui"
	"github.com/veljaos/liro-bridge/internal/update"
)

// An update that failed has something to say, and the window has to be
// there while it is read. Seen in an installed 0.9.2: the window was gone
// the moment the download failed.
func TestTheUpdateWindowStaysToSayItFailed(t *testing.T) {
	messages, closed := make(chan ui.Message, 1), make(chan struct{})
	dismissed := false
	done := make(chan bool, 1)
	go func() {
		done <- answerUpdate(messages, closed, func() bool { return false }, func() { dismissed = true })
	}()
	messages <- ui.Message{Type: ui.MessageTypeApprove}
	select {
	case <-done:
		t.Fatal("the window closed as soon as the update failed")
	case <-time.After(300 * time.Millisecond):
	}
	messages <- ui.Message{Type: ui.MessageTypeCancel}
	if <-done {
		t.Error("a failed update was reported as launched")
	}
	if dismissed {
		t.Error("closing the failure page was taken as \"not now\", so this version would never be offered again")
	}
}

func TestTheUpdateWindowsOtherAnswers(t *testing.T) {
	answer := func(m ui.MessageType, install bool) (launched, dismissed bool) {
		messages := make(chan ui.Message, 1)
		messages <- ui.Message{Type: m}
		launched = answerUpdate(messages, make(chan struct{}), func() bool { return install }, func() { dismissed = true })
		return launched, dismissed
	}
	if launched, dismissed := answer(ui.MessageTypeApprove, true); !launched || dismissed {
		t.Errorf("install: launched %v, dismissed %v", launched, dismissed)
	}
	if launched, dismissed := answer(ui.MessageTypeCancel, true); launched || !dismissed {
		t.Errorf("not now: launched %v, dismissed %v", launched, dismissed)
	}
}

// The date and the sentence each ended with a full stop, so an installed
// 0.9.2 said "Objavljena 28.12.2026..".
func TestTheReleaseDateEndsWithOneFullStop(t *testing.T) {
	res := update.Result{Manifest: update.Manifest{
		Version:  "1.2.3",
		Released: time.Date(2026, 12, 28, 12, 0, 0, 0, time.Local),
	}}
	for _, locale := range []string{"sr-Latn", "sr-Cyrl", "en"} {
		model := updateInitPayload(i18n.Load(locale), res)["model"].(map[string]any)
		line, _ := model["releasedLine"].(string)
		if !strings.HasSuffix(line, " 28.12.2026.") {
			t.Errorf("%s: the update window says %q", locale, line)
		}
	}
}
