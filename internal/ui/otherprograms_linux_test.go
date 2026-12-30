//go:build linux

package ui

import (
	"encoding/json"
	"testing"
)

// The sentence about other programs is on the screen in every language,
// and Approve stays inside the window under it.
func TestTheOtherProgramsSentenceIsOnTheApprovalScreen(t *testing.T) {
	const page = "/pages/consent.html"
	w := openRealPage(t, page, 520, 760)
	const measure = `(function () {
  var p = document.getElementById("other-programs"), b = document.getElementById("approve-btn").getBoundingClientRect();
  var r = p.getBoundingClientRect();
  if (p.hidden) return "hidden " + p.offsetHeight;
  if (r.height < 1 || r.bottom > b.top || b.bottom > document.documentElement.clientHeight) return "badly placed";
  return p.textContent;
})()`
	for _, locale := range []string{"en", "sr-Latn", "sr-Cyrl"} {
		want := catalogueStrings(t, locale, []string{"consent.other_programs"})["consent.other_programs"]
		for _, text := range []string{want, ""} {
			if err := w.PostJSON(map[string]any{
				"type":              "init",
				"strings":           catalogueStrings(t, locale, []string{"consent.cancel", "consent.approve", "consent.details_toggle"}),
				"otherProgramsText": text,
				"model":             map[string]any{"documentCountText": "1", "files": []string{"ugovor.pdf"}, "certificates": []any{}},
			}); err != nil {
				t.Fatal(err)
			}
			raw, err := w.Eval(measure)
			if err != nil {
				t.Fatal(err)
			}
			var got string
			if err := json.Unmarshal([]byte(raw), &got); err != nil {
				t.Fatalf("%s: %v", raw, err)
			}
			expect := text
			if text == "" {
				expect = "hidden 0"
			}
			if got != expect {
				t.Errorf("%s: the screen says %q, want %q", locale, got, expect)
			}
		}
	}
}
