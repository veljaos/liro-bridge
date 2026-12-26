//go:build windows

package main

import (
	"testing"

	"github.com/veljaos/liro-bridge/internal/consent"
	"github.com/veljaos/liro-bridge/internal/i18n"
	"github.com/veljaos/liro-bridge/internal/trust/classify"
)

// The sentence is on the screen, above the button it is about, in every
// language, and it takes nothing away: the button stays inside the window.
func TestThePINSentenceIsOnTheApprovalScreen(t *testing.T) {
	win, _ := sharedConsentWindow(t)
	for _, locale := range []string{"en", "sr-Latn", "sr-Cyrl"} {
		c := i18n.Load(locale)
		want := c.T("consent.pin_stays")
		vm := consent.BuildViewModel(consent.ApplicationLocal, [][]byte{{1}}, []string{"ugovor.pdf"}, []classify.Info{stampTestCertificate()})
		if err := win.PostJSON(buildConsentInit(c, vm, "", want)); err != nil {
			t.Fatal(err)
		}
		if got := evalString(t, win, "document.getElementById('pin-stays').innerText"); got != want {
			t.Errorf("%s: the screen says %q", locale, got)
		}
		gap := evalNumber(t, win, "document.getElementById('approve-btn').getBoundingClientRect().top - document.getElementById('pin-stays').getBoundingClientRect().bottom")
		below := evalNumber(t, win, "document.getElementById('approve-btn').getBoundingClientRect().bottom - window.innerHeight")
		if gap < 0 || below > 0 {
			t.Errorf("%s: the sentence is %v px above the button, which is %v px past the window's edge", locale, gap, below)
		}
	}
	c := i18n.Load("sr-Latn")
	vm := consent.BuildViewModel(consent.ApplicationLocal, [][]byte{{1}}, []string{"ugovor.pdf"}, []classify.Info{stampTestCertificate()})
	if err := win.PostJSON(buildConsentInit(c, vm, "", "")); err != nil {
		t.Fatal(err)
	}
	if h := evalNumber(t, win, "document.getElementById('pin-stays').offsetHeight"); h != 0 {
		t.Errorf("where the sentence is not true it still takes %v px", h)
	}
}
