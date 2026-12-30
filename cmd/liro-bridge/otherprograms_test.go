package main

import (
	"strings"
	"testing"

	"github.com/veljaos/liro-bridge/internal/i18n"
	"github.com/veljaos/liro-bridge/internal/ui"
)

// SPEC §6.5.2: on an Xorg session the consent window says that other
// programs can press its buttons, and nowhere where that is not so.
func TestOtherProgramsAreSaidOnXorgAndNotOnWayland(t *testing.T) {
	for locale, words := range map[string]string{"en": "press the buttons", "sr-Latn": "pritisnu dugmad", "sr-Cyrl": "притисну дугмад"} {
		c := i18n.Load(locale)
		for server, want := range map[string]bool{"": false, ui.DisplayWayland: false, ui.DisplayX11: true, "GdkBroadwayDisplay": true} {
			got := otherProgramsSentence(c, server)
			if (got != "") != want || (want && !strings.Contains(got, words)) {
				t.Errorf("%s, %q: %q", locale, server, got)
			}
		}
	}
}
