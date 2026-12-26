//go:build windows

package main

import (
	"testing"
	"time"

	"github.com/veljaos/liro-bridge/internal/ui"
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
