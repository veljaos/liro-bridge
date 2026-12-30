package main

import (
	"runtime"

	"github.com/veljaos/liro-bridge/internal/i18n"
)

// macOS ships in v1 as a trial version, by the owner's decision (D-536):
// it was written and measured on CI's Mac, and no person has used it on
// theirs. A person is told so by the program, not only by the page they
// downloaded it from: in the main window's title and beside the version.

// trialPlatform says whether goos is one this program is only on trial on.
func trialPlatform(goos string) bool { return goos == "darwin" }

// markTrial is text, with the words for a trial version after it where
// this is one.
func markTrial(goos string, c *i18n.Catalogue, text string) string {
	if !trialPlatform(goos) {
		return text
	}
	return text + " (" + c.T("main.trial_version") + ")"
}

func markTrialHere(c *i18n.Catalogue, text string) string { return markTrial(runtime.GOOS, c, text) }
