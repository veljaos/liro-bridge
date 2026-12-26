//go:build windows

package main

import (
	"strings"
	"testing"

	"github.com/veljaos/liro-bridge/internal/audit"
	"github.com/veljaos/liro-bridge/internal/config"
	"github.com/veljaos/liro-bridge/internal/i18n"
	"github.com/veljaos/liro-bridge/internal/jobs"
	"github.com/veljaos/liro-bridge/internal/pades/verify"
)

// D61: the report says whose the timestamp is, in every language, and says
// what it means only where it means something; a batch with no timestamp
// says nothing about one. And so do the saved report and the audit window.
func TestAPersonIsToldWhoseTheTimestampIs(t *testing.T) {
	for _, locale := range everyLocale {
		c := i18n.Load(locale)
		m, _ := testMainWindow(t, locale, config.Default(), nil)
		for _, tc := range []struct {
			trust, text string
			note        bool
		}{
			{"", "", false},
			{string(verify.TimestampQualified), c.T("timestamp.qualified"), false},
			{string(verify.TimestampNotQualified), c.T("timestamp.not_qualified"), true},
			{string(verify.TimestampUnchecked), c.T("timestamp.unchecked"), false},
		} {
			r := jobs.Report{Succeeded: 1, OutputDir: longOutputDir, AchievedLevel: "B-T", TimestampTrust: tc.trust}
			m.postReport(r)
			if got := evalString(t, m.win, "(function(e){return e.hidden?'':e.innerText})(document.getElementById('report-timestamp-row'))"); (tc.text == "") != (got == "") ||
				!strings.Contains(got, tc.text) || (tc.text != "" && !strings.Contains(got, c.T("main.report_timestamp_label"))) {
				t.Errorf("%s, %q: the report says %q", locale, tc.trust, got)
			}
			if got := evalString(t, m.win, "(function(e){return e.hidden?'':e.innerText})(document.getElementById('report-timestamp-note'))"); (got != "") != tc.note {
				t.Errorf("%s, %q: the note says %q", locale, tc.trust, got)
			}
			assertPageDoesNotScroll(t, m.win, "report ("+locale+", "+tc.trust+")", ".liro-scroll-region")
			assertButtonsVisible(t, m.win, "report ("+locale+", "+tc.trust+")", ".liro-scroll-region")
			if saved := m.reportText(r); (tc.text != "") != strings.Contains(saved, c.T("main.report_timestamp_label")) || !strings.Contains(saved, tc.text) {
				t.Errorf("%s, %q: the saved report says %q", locale, tc.trust, saved)
			}
			entry := buildAuditLogInit(c, []audit.Entry{{TimestampTrust: tc.trust}})["model"].(map[string]any)["entries"].([]jsAuditEntry)[0]
			if (tc.text != "") != strings.HasSuffix(entry.StampedByText, tc.text) && entry.StampedByText != "" {
				t.Errorf("%s, %q: the audit window says %q", locale, tc.trust, entry.StampedByText)
			}
			if tc.text != "" && entry.StampedByText == "" {
				t.Errorf("%s, %q: the audit window says nothing", locale, tc.trust)
			}
		}
	}
}
