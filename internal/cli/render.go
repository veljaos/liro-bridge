package cli

import (
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/veljaos/liro-bridge/internal/errs"
	"github.com/veljaos/liro-bridge/internal/i18n"
	"github.com/veljaos/liro-bridge/internal/platform"
	"github.com/veljaos/liro-bridge/internal/trust/classify"
	"github.com/veljaos/liro-bridge/internal/trust/tsl"
)

// staleWarningAge is how long the agent can go without a *successful
// fetch* before a visible warning appears (Task 9), independent of
// whether it still works — it always does, offline or not (SPEC §11.1).
// This is deliberately not measured against the list's own issue date:
// the Ministry only republishes when something changes, so a list issued
// months ago may well still be the current one — its age is not a
// problem. What is a problem is this agent going a long time unable to
// confirm that.
const staleWarningAge = 30 * 24 * time.Hour

// thumbprintSuffixLen is how much of the SHA-1 thumbprint is shown per
// row — the last 8 characters, which is what distinguishes two
// certificates with an identical Subject (SPEC §11.5, F1 §6.2).
const thumbprintSuffixLen = 8

func thumbprintSuffix(tp string) string {
	if len(tp) <= thumbprintSuffixLen {
		return tp
	}
	return "…" + tp[len(tp)-thumbprintSuffixLen:]
}

// fprintf and fprintln discard the write error from every call site
// below. The destination is always the CLI's own stdout-shaped output
// writer; there is no recovery action for a failed terminal write, and
// letting each of the many calls below ignore it individually (rather
// than through one documented pair of helpers) is what errcheck would
// otherwise flag repeatedly for no actionable benefit.
func fprintf(w io.Writer, format string, a ...any) { _, _ = fmt.Fprintf(w, format, a...) }
func fprintln(w io.Writer, a ...any)               { _, _ = fmt.Fprintln(w, a...) }

// RenderText writes the human-readable report described in F1 §6.1. all
// includes rows that are hidden by default (CertRow.Hidden).
func RenderText(w io.Writer, report Report, c *i18n.Catalogue, now time.Time, all bool) {
	renderReaders(w, report.Readers, c)
	if report.CardServiceDown {
		// Under the readers line, because it is why that line says what it
		// says (D-358).
		fprintln(w, c.T(i18n.CodeKey(errs.CodeSmartCardServiceDown)))
	}
	fprintln(w)

	visible := visibleRows(report.Certificates, all)
	fprintf(w, c.T("certs.certificates_heading")+"\n", len(visible))
	if explainsEmptyList && len(visibleRows(report.Certificates, false)) == 0 {
		if reason := report.NothingUsableReason(); reason != "" {
			fprintln(w, c.T(NothingUsableKey(reason)))
		}
	}
	fprintln(w)
	for i, row := range visible {
		renderRow(w, i+1, row, c)
		fprintln(w)
	}

	renderModuleFailures(w, report.ModuleFailures, c)
	renderTSL(w, report.TSL, c, now)
}

// renderModuleFailures says which PKCS#11 modules could not be asked, and
// why. Report.ModuleFailures exists for the person looking at a list that
// does not contain their certificate (F11 §3); until D-355 only the JSON
// renderer printed it, so that person saw "Certificates: 0" and nothing
// else — measured, with SoftHSM refusing every slot on this machine.
//
// The reason is the module's own error, passed through as data (SPEC
// §9.3): it names a PKCS#11 return code that a person can search for or
// quote, and translating it would lose exactly that.
func renderModuleFailures(w io.Writer, failures []ModuleFailure, c *i18n.Catalogue) {
	if len(failures) == 0 {
		return
	}
	fprintf(w, c.T("certs.module_failures_heading")+"\n", len(failures))
	for _, f := range failures {
		fprintf(w, "  %s\n    %s\n", f.Path, moduleFailureReason(f, c))
	}
	fprintln(w)
}

func visibleRows(rows []CertRow, all bool) []CertRow {
	if all {
		return rows
	}
	out := make([]CertRow, 0, len(rows))
	for _, r := range rows {
		if !r.Hidden() {
			out = append(out, r)
		}
	}
	return out
}

func renderReaders(w io.Writer, readers []platform.ReaderState, c *i18n.Catalogue) {
	if len(readers) == 0 {
		fprintln(w, c.T("certs.readers_none"))
		return
	}
	fprintf(w, c.T("certs.readers_heading")+"\n", len(readers))
	for _, r := range readers {
		state := c.T("certs.card_absent")
		if r.CardPresent {
			state = c.T("certs.card_present")
		}
		// The reader name is data from the OS, displayed verbatim in
		// whatever script it arrives in (SPEC §9.3) — never localised.
		fprintf(w, "  %s — %s\n", r.Name, state)
	}
}

func renderRow(w io.Writer, index int, row CertRow, c *i18n.Catalogue) {
	status := c.T("certs.not_usable")
	mark := "✗"
	if row.Info.Usable {
		status = c.T("certs.usable")
		mark = "✓"
	}
	// Subject data is displayed in its own script regardless of
	// interface locale (SPEC §9.3) — never passed through T().
	name := row.Info.Subject.DisplayName
	if row.Info.IsTestKey {
		// SPEC §16.6: every soft-token signature is visibly marked as a
		// test signature — this is that mark's first appearance, in the
		// only UI surface F2 has.
		name = name + " " + c.T("certs.test_key_marker")
	}
	fprintf(w, "  [%d] %s %s %s\n", index, name, mark, status)

	field := certFieldFormatter(c)
	field(w, "certs.purpose_label", purposeLabel(row.Info.Purpose, c))
	field(w, "certs.issuer_label", row.Info.IssuerCN)
	field(w, "certs.qualified_label", qualifiedLabel(row.Info, c))
	if !row.Info.Usable && row.Info.NotUsableReason != "" {
		field(w, "certs.reason_label", reasonLabel(row.Info.NotUsableReason, c))
	}
	field(w, "certs.valid_label",
		fmt.Sprintf(c.T("certs.valid_range"), row.Info.NotBefore.Format("2006-01-02"), row.Info.NotAfter.Format("2006-01-02")))
	field(w, "certs.thumbprint_label", thumbprintSuffix(row.Info.Thumbprint))
	field(w, "certs.storage_label", storageLabel(row.OnHardware, c))
}

// certFieldLabels are the seven labels a certificate row can show, in
// the order it shows them. They share one column, so the column has to
// be as wide as the widest of them *in the locale being rendered*.
var certFieldLabels = []string{
	"certs.purpose_label",
	"certs.issuer_label",
	"certs.qualified_label",
	"certs.reason_label",
	"certs.valid_label",
	"certs.thumbprint_label",
	"certs.storage_label",
}

// certFieldFormatter returns a function that writes one label/value
// line with the value column aligned across every row.
//
// The width is computed from the catalogue, not written into the format
// string. It used to be written in: seven literal runs of spaces, each
// the right length for the *English* label beside it, so the listing
// lined up in English and was ragged in both Serbian spellings — the
// listing being, on the command line, the one screen a signer actually
// reads. In sr-Latn the value column started at 12, 16, 16, 13, 12, 9
// and 13 characters for the seven fields.
//
// Rune count is the right measure here and Go's own fmt agrees: every
// character in these labels is a single-width Latin or Cyrillic letter,
// and fmt pads %s by runes rather than by bytes, so "Važi" and "Vazi"
// occupy the same column.
func certFieldFormatter(c *i18n.Catalogue) func(io.Writer, string, string) {
	width := 0
	for _, key := range certFieldLabels {
		if n := utf8.RuneCountInString(c.T(key)); n > width {
			width = n
		}
	}
	// Three spaces between the widest label and the values, which is
	// what the English listing already had between "Thumbprint" and its
	// value — the tightest of the seven, and therefore the one the
	// column width was really set by.
	return func(w io.Writer, key, value string) {
		fprintf(w, "      %-*s   %s\n", width, c.T(key), value)
	}
}

func purposeLabel(p classify.Purpose, c *i18n.Catalogue) string {
	switch p {
	case classify.PurposeSigning:
		return c.T("certs.purpose_signing")
	case classify.PurposeAuthentication:
		return c.T("certs.purpose_authentication")
	default:
		return c.T("certs.purpose_unknown")
	}
}

func qualifiedLabel(info classify.Info, c *i18n.Catalogue) string {
	switch info.Qualification {
	case classify.QualificationQualified:
		if info.OnQSCD {
			return c.T("certs.qualified_yes_qscd")
		}
		return c.T("certs.qualified_yes")
	case classify.QualificationNotQualified:
		return c.T("certs.qualified_no")
	default:
		return c.T("certs.qualified_unknown")
	}
}

func reasonLabel(r errs.Code, c *i18n.Catalogue) string {
	switch r {
	case errs.CodeCertExpired:
		return c.T("certs.reason_expired")
	case errs.CodeCardNotPresent:
		return c.T("certs.reason_card_not_present")
	default:
		return c.T("certs.reason_not_usable")
	}
}

func storageLabel(onHardware bool, c *i18n.Catalogue) string {
	if onHardware {
		return c.T("certs.storage_smart_card")
	}
	return c.T("certs.storage_software")
}

func renderTSL(w io.Writer, prov tsl.Provenance, c *i18n.Catalogue, now time.Time) {
	age := now.Sub(prov.IssuedAt)
	ageDays := int(age.Hours() / 24)

	var source string
	switch prov.Source {
	case tsl.SourceEmbedded:
		source = c.T("certs.tsl_source_embedded")
	case tsl.SourceCache:
		source = c.T("certs.tsl_source_cache")
	case tsl.SourceNetwork:
		source = c.T("certs.tsl_source_network")
	}

	fprintf(w, c.T("certs.tsl_heading")+"\n", prov.Sequence, prov.IssuedAt.Format("2006-01-02"), ageDays, source)
	if key := tslWarningKey(prov, now); key != "" {
		fprintln(w, strings.TrimSpace(c.T(key)))
	}
}

// TrustedListNotice names the sentence a person is told wherever
// certificates are shown, when the list in use cannot know the newest
// issuers: a newer one was refused, or its next-update date has passed.
// Empty otherwise. It is a sentence and never a reason not to sign.
func TrustedListNotice(prov tsl.Provenance, now time.Time) string {
	if prov.Outdated(now) {
		return "certs.tsl_outdated"
	}
	return ""
}

// tslWarningKey names the warning this provenance calls for, or "" for
// a list this agent has confirmed recently enough.
//
// There are two situations, and they need different sentences. A list
// that was refreshed and has since gone stale is the one the 30-day
// wording describes. A list that has never been refreshed at all is
// not 30 days behind anything — it is the seed compiled into the
// binary, and telling that person their list has not been refreshed
// "in the last 30 days" points at the wrong problem and invites them
// to wait it out. Saying so in one sentence made the commoner of the
// two (a fresh install with no network) the one it fitted worst.
func tslWarningKey(prov tsl.Provenance, now time.Time) string {
	if key := TrustedListNotice(prov, now); key != "" {
		return key
	}
	if prov.Source == tsl.SourceEmbedded {
		return "certs.tsl_never_refreshed"
	}
	if now.Sub(prov.FetchedAt) > staleWarningAge {
		return "certs.tsl_stale_warning"
	}
	return ""
}

// moduleFailureReason is the reason a person reads for one module. A module
// that would not load is told in their language, with the loader's own words
// beside it untranslated (D-362): the moment something has gone wrong is the
// worst place to switch language, and the loader's words are what a vendor
// will ask for. Every other failure's reason is a PKCS#11 code and is shown as
// it is (SPEC §9.3).
func moduleFailureReason(f ModuleFailure, c *i18n.Catalogue) string {
	l := f.Load
	if l == nil {
		return f.Reason
	}
	key := "certs.module_load." + l.Kind
	var s string
	switch l.Kind {
	case "missing_version":
		s = fmt.Sprintf(c.T(key), l.Name, l.Library)
	case "missing_library", "missing_function":
		s = fmt.Sprintf(c.T(key), l.Name)
	case "loader_stopped":
		s = fmt.Sprintf(c.T(key), f.Path)
	case "not_a_library", "no_file", "wrong_class":
		s = c.T(key)
	default:
		return f.Reason
	}
	if l.OldOpenSSL {
		s += " " + c.T("certs.module_load.old_openssl")
	}
	if l.Loader != "" {
		s += " " + fmt.Sprintf(c.T("certs.module_load.loader_said"), l.Loader)
	}
	return s
}
