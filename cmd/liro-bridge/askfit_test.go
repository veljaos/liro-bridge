//go:build windows || linux

package main

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/veljaos/liro-bridge/internal/api"
	"github.com/veljaos/liro-bridge/internal/i18n"
	"github.com/veljaos/liro-bridge/internal/ui"
)

// largeText is a window as a person with enlarged text has it: the page
// inside is smaller than the window by the factor (D-501: at 225 % a
// window 420 by 406 is a page 187 by 180). Measured on the owner's machine
// and reproduced here by giving the page that size.
type largeText struct {
	ui.Window
	scale float64
	// most is the tallest window this screen allows, or 0.
	most int
}

func (w largeText) Resize(width, height int) error {
	if w.most > 0 {
		height = min(height, w.most)
	}
	return w.Window.Resize(int(math.Round(float64(width)/w.scale)), int(math.Round(float64(height)/w.scale)))
}

// askCase is one of the two windows that ask about somebody by name.
type askCase struct {
	page          string
	width, height int
	init          func(c *i18n.Catalogue, name string) map[string]any
	name          string // the element whose text is being decided on
	yes           string // the last button, which nobody reaches unread
}

var askCases = []askCase{
	{"/pages/origin.html", originWindowWidth, originWindowHeight,
		func(c *i18n.Catalogue, name string) map[string]any { return buildOriginInit(c, name) }, "origin", "allow-btn"},
	{"/pages/pairing.html", pairingWindowWidth, pairingWindowHeight,
		func(c *i18n.Catalogue, name string) map[string]any {
			p := testPrompt()
			p.Origin = name
			return buildPairingInit(c, p)
		}, "app-origin", "deny-btn"},
}

var askNames = map[string]string{
	"an ordinary server":   "https://erp.example.com",
	"the longest there is": "https://" + strings.Repeat("a", api.MaxOriginLength-len("https://.rs")) + ".rs",
}

func edges(t *testing.T, win ui.Window, id string) (top, bottom, viewport float64) {
	t.Helper()
	b := evalNumbers(t, win, "document.getElementById('"+id+"').getBoundingClientRect().top",
		"document.getElementById('"+id+"').getBoundingClientRect().bottom", "window.innerHeight", "0")
	return b[0], b[1], b[2]
}

// D54, on a screen with room: at every text size Windows offers up to its
// largest, the window comes out large enough for everything — the name
// whole, the buttons, and nothing to scroll.
func TestTheNameIsWholeAtAnyTextSize(t *testing.T) {
	for _, a := range askCases {
		win := openAsk(t, a)
		for _, scale := range []float64{1, 1.5, 2.25} {
			for what, name := range askNames {
				for _, locale := range everyLocale {
					where := fmt.Sprintf("%s, %s, %s, %.0f %%", a.page, what, locale, scale*100)
					large := largeText{Window: win, scale: scale}
					resizeAndSettle(t, win, int(math.Round(float64(a.width)/scale)), int(math.Round(float64(a.height)/scale)))
					if err := win.PostJSON(a.init(i18n.Load(locale), name)); err != nil {
						t.Fatal(err)
					}
					fitWindow(large, a.width, a.height)
					for _, id := range []string{a.name, a.yes} {
						if top, bottom, vh := edges(t, win, id); top < -1 || bottom > vh+1 || bottom-top < 5 {
							t.Errorf("%s: #%s is at %.0f to %.0f of a page %.0f high", where, id, top, bottom, vh)
						}
					}
					if over := evalNumber(t, win, "document.documentElement.scrollHeight - document.documentElement.clientHeight"); over > 1 {
						t.Errorf("%s: the page scrolls by %.0f", where, over)
					}
				}
			}
		}
	}
}

// The name's block and the buttons' hide what scrolls under them, so they
// are painted, in the window's own colour: in any other they are strips
// across it (the owner saw them, session 41).
func TestTheAskWindowsHaveNoStrips(t *testing.T) {
	for _, a := range askCases {
		win := openAsk(t, a)
		if err := win.PostJSON(a.init(i18n.Load("sr-Latn"), askNames["an ordinary server"])); err != nil {
			t.Fatal(err)
		}
		fitWindow(win, a.width, a.height)
		if n := evalNumber(t, win, `(function () {
			var page = getComputedStyle(document.body).backgroundColor, painted = 0;
			document.querySelectorAll('.identity, .actions').forEach(function (e) {
				if (e.getClientRects().length === 0) return;
				painted += getComputedStyle(e).backgroundColor === page ? 1 : 100;
			});
			return painted;
		})()`); n != 2 {
			t.Errorf("%s: of the name's block and the buttons', not both are in the page's colour (%v)", a.page, n)
		}
		_ = win.Close()
	}
}

// The same in the order the agent does it: a window just opened, filled and
// made to fit at once, with nothing settled first and at the machine's own
// text size. What it needs there is the machine's font, which is where the
// longest name stops fitting the size the window opens at (open item 68).
func TestTheNameIsWholeInAWindowJustOpened(t *testing.T) {
	for _, a := range askCases {
		for _, locale := range everyLocale {
			where := a.page + ", " + locale
			win := openAsk(t, a)
			if err := win.PostJSON(a.init(i18n.Load(locale), askNames["the longest there is"])); err != nil {
				t.Fatal(err)
			}
			opened, err := readAskSize(win)
			if err != nil {
				t.Fatal(err)
			}
			fitWindow(win, a.width, a.height)
			for _, id := range []string{a.name, a.yes} {
				if top, bottom, vh := edges(t, win, id); top < -1 || bottom > vh+1 || bottom-top < 5 {
					t.Errorf("%s: #%s is at %.0f to %.0f of a page %.0f high", where, id, top, bottom, vh)
				}
			}
			over := evalNumber(t, win, "document.documentElement.scrollHeight - document.documentElement.clientHeight")
			if over > 1 {
				t.Errorf("%s: the page scrolls by %.0f", where, over)
			}
			t.Logf("%s: opened %d high, needed %d, ended %.0f", where, opened.Height, opened.Needed, evalNumber(t, win, "window.innerHeight"))
			_ = win.Close()
		}
	}
}

// D54, on a screen without room: the page is 187 by 180, what a person
// with the largest text has if the window cannot grow at all. An ordinary
// name is on screen from the first moment to the last, wherever the page
// is scrolled to. One that cannot fit is what the page opens on, and the
// button that says yes is not on screen until all of it has been.
func TestTheNameIsNeverOutOfSightOnASmallScreen(t *testing.T) {
	for _, a := range askCases {
		win := openAsk(t, a)
		for what, name := range askNames {
			for _, locale := range everyLocale {
				where := fmt.Sprintf("%s, %s, %s", a.page, what, locale)
				resizeAndSettle(t, win, 187, 180)
				if err := win.PostJSON(a.init(i18n.Load(locale), name)); err != nil {
					t.Fatal(err)
				}
				top, bottom, vh := edges(t, win, a.name)
				if top < -1 || top > vh-20 {
					t.Errorf("%s: the page opens with the name at %.0f to %.0f of %.0f", where, top, bottom, vh)
				}
				if name == askNames["an ordinary server"] && a.page == "/pages/origin.html" {
					for _, to := range []string{"0", "60", "document.documentElement.scrollHeight"} {
						evalNumber(t, win, "(window.scrollTo(0,"+to+"), 1)")
						if top, bottom, vh := edges(t, win, a.name); top < -1 || bottom > vh+1 || bottom-top < 5 {
							t.Errorf("%s, scrolled to %s: the name is at %.0f to %.0f of %.0f", where, to, top, bottom, vh)
						}
					}
				} else {
					// Every place the page can be scrolled to: whenever the
					// button can be pressed, the whole name is above it, and
					// was on screen on the way there.
					seen := 0.0
					for y := 0.0; y <= evalNumber(t, win, "document.documentElement.scrollHeight - window.innerHeight")+40; y += 40 {
						evalNumber(t, win, fmt.Sprintf("(window.scrollTo(0,%v), 1)", y))
						top, bottom, vh := edges(t, win, a.name)
						seen = max(seen, min(vh, bottom)-top)
						yesTop, _, _ := edges(t, win, a.yes)
						if yesTop < vh-1 && seen < bottom-top-1 {
							t.Errorf("%s, scrolled to %.0f: #%s is on screen with %.0f of the name's %.0f shown so far", where, y, a.yes, seen, bottom-top)
							break
						}
					}
				}
				if over := evalNumber(t, win, "document.documentElement.scrollWidth - document.documentElement.clientWidth"); over > 1 {
					t.Errorf("%s: the page is %.0f wider than its window", where, over)
				}
			}
		}
	}
}
