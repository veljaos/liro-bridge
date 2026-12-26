package main

import (
	"strings"
	"testing"

	"github.com/veljaos/liro-bridge/internal/i18n"
	"github.com/veljaos/liro-bridge/internal/trust/classify"
)

// E11: where a person signs, they are told what their PIN goes on
// allowing — and only where it is true.
func TestThePINSentenceIsSaidWhereItIsTrue(t *testing.T) {
	card := classify.Info{Usable: true}
	for _, tc := range []struct {
		name  string
		goos  string
		p11   bool
		certs []classify.Info
		want  bool
	}{
		{"a card through Windows", "windows", false, []classify.Info{card}, true},
		{"a card through its own module", "windows", true, []classify.Info{card}, false},
		{"Linux, which has only the module", "linux", false, []classify.Info{card}, false},
		{"a Mac, which has only the module", "darwin", false, []classify.Info{card}, false},
		{"a test key, which has no PIN", "windows", false, []classify.Info{{Usable: true, IsTestKey: true}}, false},
		{"a card that is out", "windows", false, []classify.Info{{}}, false},
		{"nothing to sign with", "windows", false, nil, false},
	} {
		for locale, words := range map[string][2]string{
			"en":      {"take the card out", "quit the program"},
			"sr-Latn": {"izvadite karticu", "isključite program"},
			"sr-Cyrl": {"извадите картицу", "искључите програм"},
		} {
			got := pinStaysSentence(i18n.Load(locale), tc.goos, tc.p11, tc.certs)
			if (got != "") != tc.want {
				t.Errorf("%s, %s: %q", tc.name, locale, got)
			}
			if tc.want && (!strings.Contains(got, words[0]) || !strings.Contains(got, words[1])) {
				t.Errorf("%s: %q does not say how to end it", locale, got)
			}
		}
	}
}
