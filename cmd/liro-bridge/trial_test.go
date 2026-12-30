package main

import (
	"testing"

	"github.com/veljaos/liro-bridge/internal/i18n"
)

func TestAMacIsToldThisIsATrialVersionAndNobodyElseIs(t *testing.T) {
	for locale, want := range map[string]string{
		"sr-Latn": "1.0.0 (probna verzija)", "sr-Cyrl": "1.0.0 (пробна верзија)", "en": "1.0.0 (trial version)",
	} {
		c := i18n.Load(locale)
		if got := markTrial("darwin", c, "1.0.0"); got != want {
			t.Errorf("%s on macOS: %q, want %q", locale, got, want)
		}
		for _, goos := range []string{"windows", "linux"} {
			if got := markTrial(goos, c, "1.0.0"); got != "1.0.0" {
				t.Errorf("%s on %s: %q", locale, goos, got)
			}
		}
	}
}
