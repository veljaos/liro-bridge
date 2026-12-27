package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/veljaos/liro-bridge/internal/errs"
	"github.com/veljaos/liro-bridge/internal/i18n"
	"github.com/veljaos/liro-bridge/internal/platform"
	"github.com/veljaos/liro-bridge/internal/trust/classify"
	"github.com/veljaos/liro-bridge/internal/trust/tsl"
)

func sampleReport() Report {
	return Report{
		Readers: []platform.ReaderState{{Name: "Generic Smart Card Reader Interface 0", CardPresent: true}},
		Certificates: []CertRow{
			{
				OnHardware: true,
				Info: classify.Info{
					Thumbprint:    "AABBCCDDEEFF0011223344556677889977777777",
					Subject:       classify.Subject{DisplayName: "МИЉАН ТЕСТОЈЕВИЋ"},
					IssuerCN:      "MUP Gradjani CA 4",
					NotBefore:     time.Date(2021, 9, 23, 0, 0, 0, 0, time.UTC),
					NotAfter:      time.Date(2026, 9, 24, 0, 0, 0, 0, time.UTC),
					Qualification: classify.QualificationQualified,
					Purpose:       classify.PurposeSigning,
					OnQSCD:        true,
					Usable:        true,
				},
			},
			{
				OnHardware: true,
				Info: classify.Info{
					Thumbprint:      "1122334455667788990011223344554F21A0C7",
					Subject:         classify.Subject{DisplayName: "МИЉАН ТЕСТОЈЕВИЋ"},
					IssuerCN:        "MUP Gradjani CA 4",
					NotBefore:       time.Date(2021, 9, 23, 0, 0, 0, 0, time.UTC),
					NotAfter:        time.Date(2026, 9, 24, 0, 0, 0, 0, time.UTC),
					Qualification:   classify.QualificationNotQualified,
					Purpose:         classify.PurposeAuthentication,
					Usable:          false,
					NotUsableReason: errs.CodeCertNotUsable,
				},
			},
			{
				OnHardware: false,
				Info: classify.Info{
					Thumbprint:    "0000000000000000000000000000000000AAAA",
					Subject:       classify.Subject{DisplayName: "{GUID}"},
					Qualification: classify.QualificationNotQualified,
					Purpose:       classify.PurposeUnknown,
					Usable:        false,
				},
			},
		},
		TSL: tsl.Provenance{Source: tsl.SourceCache, Sequence: 36, IssuedAt: time.Date(2026, 5, 20, 0, 0, 0, 0, time.UTC)},
	}
}

func TestRenderTextThumbprintShowsLastEightCharacters(t *testing.T) {
	var buf bytes.Buffer
	RenderText(&buf, sampleReport(), i18n.Load("en"), referenceTime, false)
	if !strings.Contains(buf.String(), "…77777777") {
		t.Fatalf("output missing the 8-character thumbprint suffix: %s", buf.String())
	}
}

func TestRenderTextHidesEverythingThatIsNotASigningCertificate(t *testing.T) {
	var buf bytes.Buffer
	c := i18n.Load("en")
	RenderText(&buf, sampleReport(), c, referenceTime, false)
	if strings.Contains(buf.String(), "{GUID}") {
		t.Fatalf("default view must hide the unknown-purpose, unqualified certificate: %s", buf.String())
	}
	// The authentication certificate carries the same display name as
	// the signing one — which is the whole point (SPEC §11.5) — so what
	// says it is gone is the role line, not the name. The role word is
	// read from the catalogue, and --all's test below shows it can be
	// found: a copy of it here would stop looking the day it was reworded,
	// and pass (D-368).
	if strings.Contains(buf.String(), c.T("certs.purpose_authentication")) {
		t.Fatalf("default view must hide the authentication certificate: %s", buf.String())
	}
	if !strings.Contains(buf.String(), "Certificates: 1") {
		t.Fatalf("expected 1 visible certificate, got: %s", buf.String())
	}
}

func TestRenderTextAllShowsHiddenCertificate(t *testing.T) {
	var buf bytes.Buffer
	RenderText(&buf, sampleReport(), i18n.Load("en"), referenceTime, true)
	if !strings.Contains(buf.String(), "{GUID}") {
		t.Fatalf("--all must show the hidden certificate: %s", buf.String())
	}
	if !strings.Contains(buf.String(), "Certificates: 3") {
		t.Fatalf("expected 3 certificates with --all, got: %s", buf.String())
	}
	if role := i18n.Load("en").T("certs.purpose_authentication"); !strings.Contains(buf.String(), role) {
		t.Fatalf("--all must show the authentication certificate's role %q: %s", role, buf.String())
	}
}

func TestRenderTextNoReaderIsCalmNotAnError(t *testing.T) {
	report := sampleReport()
	report.Readers = nil
	var buf bytes.Buffer
	c := i18n.Load("en")
	RenderText(&buf, report, c, referenceTime, false)
	out := buf.String()
	// The catalogue's own sentence rather than a literal: on Linux it is a
	// different one, because nothing there lists readers (D-358).
	if !strings.Contains(out, c.T("certs.readers_none")) {
		t.Fatalf("expected the calm no-reader message, got: %s", out)
	}
	if strings.Contains(strings.ToLower(out), "error") {
		t.Fatalf("no-reader output must not read as an error: %s", out)
	}
}

// TestRenderTextStaleWarningPastThirtyDays and its sibling below are
// Task 9: the warning measures how long the agent has gone without a
// *successful fetch*, via Provenance.FetchedAt — never the published
// list's own IssuedAt, which sampleReport() deliberately leaves fixed
// and old (2026-05-20) in every one of these cases to prove IssuedAt
// alone drives nothing.
func TestRenderTextStaleWarningPastThirtyDays(t *testing.T) {
	report := sampleReport()
	report.TSL.FetchedAt = referenceTime.AddDate(0, 0, -31)
	var buf bytes.Buffer
	c := i18n.Load("en")
	RenderText(&buf, report, c, referenceTime, false)
	// The *stale* sentence specifically, not merely "a warning": the
	// two situations have two sentences, and a test that accepts
	// either would pass with them the wrong way round.
	if !strings.Contains(buf.String(), strings.TrimSpace(c.T("certs.tsl_stale_warning"))) {
		t.Fatalf("expected the staleness warning when the last successful fetch is more than 30 days old, got: %s", buf.String())
	}
	if strings.Contains(buf.String(), strings.TrimSpace(c.T("certs.tsl_never_refreshed"))) {
		t.Fatalf("a list that was fetched 31 days ago has been refreshed; it must not say it never was: %s", buf.String())
	}
}

func TestRenderTextNoStaleWarningWithinThirtyDays(t *testing.T) {
	report := sampleReport()
	report.TSL.FetchedAt = referenceTime.AddDate(0, 0, -5)
	var buf bytes.Buffer
	RenderText(&buf, report, i18n.Load("en"), referenceTime, false)
	if strings.Contains(buf.String(), "warning") {
		t.Fatalf("must not warn when the last successful fetch was recent, got: %s", buf.String())
	}
}

// TestRenderTextNoStaleWarningWhenRecentlyFetchedDespiteOldIssueDate is
// the exact contradiction Task 9 reports: "issued 104 days ago, just
// refreshed" followed by a stale-list warning. The Ministry only
// republishes when something changes, so an old issue date on a list
// that was fetched moments ago is not a problem and must not warn.
func TestRenderTextNoStaleWarningWhenRecentlyFetchedDespiteOldIssueDate(t *testing.T) {
	report := sampleReport()
	report.TSL.Source = tsl.SourceNetwork
	report.TSL.IssuedAt = referenceTime.AddDate(0, 0, -104) // matches the task's own reported example
	report.TSL.FetchedAt = referenceTime
	var buf bytes.Buffer
	RenderText(&buf, report, i18n.Load("en"), referenceTime, false)
	if strings.Contains(buf.String(), "warning") {
		t.Fatalf("must not warn about an old issue date when the refresh just succeeded, got: %s", buf.String())
	}
}

// TestRenderTextStaleWarningOnEmbeddedSeedRegardlessOfIssueDate is Task
// 9's other required case: running on the embedded seed means no fetch
// has ever succeeded, which always warrants a warning — independent of
// how recent the embedded list's own issue date happens to be.
//
// It asserts the sentence written for *that* situation. Both cases used
// to share one, and "not refreshed in the last 30 days" is untrue of a
// fresh install that has never refreshed at all: it names a number to
// wait out where the real answer is that the machine has never reached
// the network.
func TestRenderTextStaleWarningOnEmbeddedSeedRegardlessOfIssueDate(t *testing.T) {
	report := sampleReport()
	report.TSL.Source = tsl.SourceEmbedded
	report.TSL.FetchedAt = time.Time{}
	var buf bytes.Buffer
	c := i18n.Load("en")
	RenderText(&buf, report, c, referenceTime, false)
	if !strings.Contains(buf.String(), strings.TrimSpace(c.T("certs.tsl_never_refreshed"))) {
		t.Fatalf("expected the never-refreshed warning when running on the embedded seed, got: %s", buf.String())
	}
	if strings.Contains(buf.String(), strings.TrimSpace(c.T("certs.tsl_stale_warning"))) {
		t.Fatalf("a seed that has never been refreshed must not be reported as 30 days behind: %s", buf.String())
	}
}

func TestRenderTextSubjectDisplayedInOwnScript(t *testing.T) {
	// SPEC §9.3: certificate subject data is data, not UI text — a
	// Cyrillic name must render in Cyrillic even when the interface
	// locale is English.
	var buf bytes.Buffer
	RenderText(&buf, sampleReport(), i18n.Load("en"), referenceTime, false)
	if !strings.Contains(buf.String(), "МИЉАН ТЕСТОЈЕВИЋ") {
		t.Fatalf("Cyrillic subject name did not survive into English-locale output: %s", buf.String())
	}
}

func TestRenderTextAllThreeLocalesProduceOutput(t *testing.T) {
	for _, locale := range []string{"sr-Latn", "sr-Cyrl", "en"} {
		var buf bytes.Buffer
		RenderText(&buf, sampleReport(), i18n.Load(locale), referenceTime, false)
		if buf.Len() == 0 {
			t.Errorf("locale %s produced no output", locale)
		}
	}
}

func TestRenderJSONStructure(t *testing.T) {
	var buf bytes.Buffer
	if err := RenderJSON(&buf, sampleReport(), referenceTime); err != nil {
		t.Fatalf("RenderJSON: %v", err)
	}

	var decoded struct {
		Readers []struct {
			Name        string `json:"name"`
			CardPresent bool   `json:"cardPresent"`
		} `json:"readers"`
		Certificates []struct {
			Qualification string `json:"qualification"`
			Purpose       string `json:"purpose"`
			Hidden        bool   `json:"hidden"`
			Thumbprint    string `json:"thumbprint"`
		} `json:"certificates"`
		TrustedList struct {
			Sequence int  `json:"sequence"`
			Stale    bool `json:"stale"`
		} `json:"trustedList"`
	}
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, buf.String())
	}

	if len(decoded.Certificates) != 3 {
		t.Fatalf("--json must always report every certificate regardless of the default hiding rule: got %d", len(decoded.Certificates))
	}
	if !decoded.Certificates[2].Hidden {
		t.Fatal("the unknown-purpose, unqualified certificate must have hidden=true")
	}
	if decoded.Certificates[0].Qualification != "qualified" {
		t.Fatalf("Qualification = %q, want %q", decoded.Certificates[0].Qualification, "qualified")
	}
	if decoded.TrustedList.Sequence != 36 {
		t.Fatalf("TrustedList.Sequence = %d, want 36", decoded.TrustedList.Sequence)
	}
}

// TestCertificateFieldsLineUpInEveryLocale is FTEST §9's "anything that
// behaves differently in one of the three languages", found by looking
// at `liro-bridge certs` in each of them rather than at the payload
// behind it.
//
// The seven label/value lines used to be written with seven literal runs
// of spaces, each the right length for the *English* label beside it. In
// English the values lined up at column 13. Measured in sr-Latn, they
// started at 12, 16, 16, 13, 12, 9 and 13 — on the one screen the
// command line actually shows a signer, in the two languages almost all
// of them read.
//
// This asserts the property rather than the numbers: whatever the
// catalogue holds, every value in a certificate's block starts at the
// same column, and there is at least one space of gap.
func TestCertificateFieldsLineUpInEveryLocale(t *testing.T) {
	for _, locale := range []string{"sr-Latn", "sr-Cyrl", "en"} {
		t.Run(locale, func(t *testing.T) {
			c := i18n.Load(locale)
			var buf bytes.Buffer
			// --all, so the row carrying a "Reason" line is rendered too;
			// that is the seventh label and one of the two long ones.
			RenderText(&buf, sampleReport(), c, referenceTime, true)

			labels := map[string]bool{}
			for _, key := range certFieldLabels {
				labels[c.T(key)] = true
			}

			column := -1
			first := ""
			seen := 0
			for _, line := range strings.Split(buf.String(), "\n") {
				trimmed := strings.TrimLeft(line, " ")
				if len(trimmed) == len(line) {
					continue // not one of the indented field lines
				}
				fields := strings.SplitN(trimmed, " ", 2)
				if len(fields) != 2 || !labels[fields[0]] {
					continue
				}
				value := strings.TrimLeft(fields[1], " ")
				if value == "" {
					// The fixture deliberately carries a certificate with
					// no issuer CN; a blank value says nothing about the
					// column it would have started in.
					continue
				}
				at := len([]rune(line)) - len([]rune(value))
				seen++
				if column == -1 {
					column, first = at, line
					continue
				}
				if at != column {
					t.Errorf("values do not line up:\n  %q starts its value at column %d\n  %q starts its value at column %d",
						first, column, line, at)
				}
			}
			if seen < len(certFieldLabels) {
				t.Fatalf("only %d of %d field lines were found; this test is not reading the listing",
					seen, len(certFieldLabels))
			}

			// And the gap is real: the widest label is followed by at
			// least one space, never butted against its value.
			widest := 0
			for l := range labels {
				if n := len([]rune(l)); n > widest {
					widest = n
				}
			}
			if column <= widest+6 {
				t.Errorf("the value column is at %d for a widest label of %d runes (plus 6 of indent) — no gap",
					column, widest)
			}
		})
	}
}

// TestRenderTextNamesAModuleThatCouldNotBeAsked is D-355's: SoftHSM refused
// every slot and the text report said "Certificates: 0" and nothing else,
// while the JSON beside it carried the module and the reason.
func TestRenderTextNamesAModuleThatCouldNotBeAsked(t *testing.T) {
	report := sampleReport()
	report.ModuleFailures = []ModuleFailure{{
		Path:   "/usr/lib/x86_64-linux-gnu/softhsm/libsofthsm2.so",
		Origin: "known path",
		Reason: "C_OpenSession: CKR_TOKEN_NOT_RECOGNIZED (0xE1)",
	}}
	var buf bytes.Buffer
	RenderText(&buf, report, i18n.Load("en"), referenceTime, false)
	out := buf.String()
	for _, want := range []string{"could not be asked: 1", "libsofthsm2.so", "CKR_TOKEN_NOT_RECOGNIZED"} {
		if !strings.Contains(out, want) {
			t.Errorf("the text report does not contain %q:\n%s", want, out)
		}
	}

	// The control: with every module answering, the section is absent.
	buf.Reset()
	RenderText(&buf, sampleReport(), i18n.Load("en"), referenceTime, false)
	if strings.Contains(buf.String(), "could not be asked") {
		t.Error("a report with no module failures still printed the section")
	}
}

// TestAnOutdatedListIsSaidInOneSentence: refused, or past its date, and
// in front of the other two warnings; nothing for a good one.
func TestAnOutdatedListIsSaidInOneSentence(t *testing.T) {
	now := time.Date(2027, 7, 1, 0, 0, 0, 0, time.UTC)
	fresh := tsl.Provenance{Source: tsl.SourceNetwork, FetchedAt: now, NextUpdate: now.AddDate(0, 1, 0)}
	refused, past := fresh, fresh
	refused.Refused = true
	past.NextUpdate = now.AddDate(0, 0, -1)
	for name, tc := range map[string]struct {
		prov tsl.Provenance
		want string
	}{"good": {fresh, ""}, "refused": {refused, "certs.tsl_outdated"}, "past its date": {past, "certs.tsl_outdated"}} {
		if got := tslWarningKey(tc.prov, now); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}
