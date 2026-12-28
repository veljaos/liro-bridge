// Windows-only, like every caller of it (see ui_assets_windows.go's own
// note on why the filename matters here).

package main

// Builds the JSON payloads pushed to the signing window's pages via
// Window.PostJSON. Every display string is resolved through the
// locale catalogue here, in Go — the page only assembles DOM from
// already-localised strings plus untrusted data inserted via
// textContent (bridge.js's liroSetText), never the reverse (F5 §10:
// "the consent screen's data is computed in Go").
import (
	"fmt"
	"path/filepath"

	"github.com/veljaos/liro-bridge/internal/consent"
	"github.com/veljaos/liro-bridge/internal/i18n"
	"github.com/veljaos/liro-bridge/internal/pades"
	"github.com/veljaos/liro-bridge/internal/pades/verify"
	"github.com/veljaos/liro-bridge/internal/trust/classify"
	"github.com/veljaos/liro-bridge/internal/ui"
)

type jsCertOption struct {
	Thumbprint         string `json:"thumbprint"`
	DisplayName        string `json:"displayName"`
	RoleText           string `json:"roleText"`
	IssuerText         string `json:"issuerText"`
	ThumbprintTail     string `json:"thumbprintTail"`
	Qualified          bool   `json:"qualified"`
	Usable             bool   `json:"usable"`
	DisabledReasonText string `json:"disabledReasonText"`
	IsTestKey          bool   `json:"isTestKey"`
	TestKeyLabel       string `json:"testKeyLabel"`
}

type jsConsentModel struct {
	DocumentCount     int            `json:"documentCount"`
	DocumentCountText string         `json:"documentCountText"`
	ApplicationName   string         `json:"applicationName"`
	Fingerprint       string         `json:"fingerprint"`
	FingerprintShort  string         `json:"fingerprintShort"`
	Files             []string       `json:"files"`
	FilesOverflowText string         `json:"filesOverflowText"`
	Certificates      []jsCertOption `json:"certificates"`

	// CertNoticeText is the sentence that stands where "choose a
	// certificate" would, when there is nothing to choose: the listing
	// is still running, or it finished and offered nothing usable. Empty
	// when at least one certificate on the screen can sign.
	//
	// It is a sentence Go decided rather than a static label the page
	// resolves for itself, because the page cannot tell "no reader" from
	// "no card" from "the Windows service is off" — and the label it
	// used to show unconditionally, "None of the certificates on this
	// card can be used for signing", asserts a card that may not exist
	// (D-236).
	CertNoticeText string `json:"certNoticeText"`

	// PINStaysText is what the PIN goes on allowing, where it does.
	PINStaysText string `json:"pinStaysText"`
}

func roleText(c *i18n.Catalogue, r consent.Role) string {
	switch r {
	case consent.RoleSigning:
		return c.T("consent.role_signing")
	case consent.RoleAuthentication:
		return c.T("consent.role_authentication")
	default:
		return c.T("consent.role_unknown")
	}
}

func applicationDisplayName(c *i18n.Catalogue, name string) string {
	if name == consent.ApplicationLocal {
		return c.T("consent.local_application")
	}
	return name
}

// buildCertOptions converts every consent.CertificateOption in certs
// into its page-ready jsCertOption shape — shared by the consent
// window (buildConsentInit) and the Certificates tray window
// (buildCertificatesInit, certificates_windows.go), so a certificate
// row looks and localises identically in both places.
func buildCertOptions(c *i18n.Catalogue, certs []consent.CertificateOption) []jsCertOption {
	out := make([]jsCertOption, 0, len(certs))
	for _, cert := range certs {
		reasonText := ""
		if !cert.Usable {
			reasonText = c.T(i18n.CodeKey(cert.DisabledReason))
		}
		out = append(out, jsCertOption{
			Thumbprint:         cert.Thumbprint,
			DisplayName:        cert.DisplayName,
			RoleText:           roleText(c, cert.Role),
			IssuerText:         cert.Issuer,
			ThumbprintTail:     cert.ThumbprintTail,
			Qualified:          cert.Qualified,
			Usable:             cert.Usable,
			DisabledReasonText: reasonText,
			IsTestKey:          cert.IsTestKey,
			TestKeyLabel:       c.T("certs.test_key_marker"),
		})
	}
	return out
}

// buildConsentInit builds the certificate step's payload. notice is the
// sentence for a screen with nothing to choose from — see
// jsConsentModel.CertNoticeText — and is empty when there is.
//
// pinStays is E11's sentence, or empty where it is not true: see
// pinStaysSentence.
func buildConsentInit(c *i18n.Catalogue, vm consent.ViewModel, notice, pinStays string) map[string]any {
	certs := buildCertOptions(c, vm.Certificates)

	filesOverflow := ""
	if vm.FilesOverflow > 0 {
		filesOverflow = fmt.Sprintf(c.T("consent.files_overflow"), vm.FilesOverflow)
	}

	return map[string]any{
		"type": "init",
		"strings": map[string]string{
			// Static labels the page resolves itself via data-i18n.
			"consent.cancel":                    c.T("consent.cancel"),
			"consent.approve":                   c.T("consent.approve"),
			"consent.application_label":         c.T("consent.application_label"),
			"consent.details_toggle":            c.T("consent.details_toggle"),
			"consent.fingerprint_label":         c.T("consent.fingerprint_label"),
			"consent.files_label":               c.T("consent.files_label"),
			"consent.select_certificate_prompt": c.T("consent.select_certificate_prompt"),
			"consent.copy_fingerprint":          c.T("consent.copy_fingerprint"),
			"consent.files_overflow":            c.T("consent.files_overflow"),
		},
		"model": jsConsentModel{
			DocumentCount:     vm.DocumentCount,
			DocumentCountText: fmt.Sprintf(c.T("consent.document_count"), vm.DocumentCount),
			ApplicationName:   applicationDisplayName(c, vm.ApplicationName),
			Fingerprint:       vm.Fingerprint,
			FingerprintShort:  vm.FingerprintShort,
			Files:             vm.Files,
			FilesOverflowText: filesOverflow,
			Certificates:      certs,
			CertNoticeText:    notice,
			PINStaysText:      pinStays,
		},
	}
}

// pinStaysSentence says what a person's PIN goes on allowing (E11,
// D-536): after the first one the agent signs again without it, until the
// card is out or the agent has gone. Measured through Windows' own
// provider (D-491 to D-495), and said only there: through a PKCS#11
// module this program asks for the PIN for every batch, and a test key
// has none.
func pinStaysSentence(c *i18n.Catalogue, goos string, preferPKCS11 bool, certs []classify.Info) string {
	if goos != "windows" || preferPKCS11 {
		return ""
	}
	for _, cert := range certs {
		if cert.Usable && !cert.IsTestKey {
			return c.T("consent.pin_stays")
		}
	}
	return ""
}

// otherProgramsSentence says that on this desktop other programs can
// press this window's buttons (SPEC §6.5.2). On Linux, everywhere but
// under Wayland; displayServer is empty on the other systems.
func otherProgramsSentence(c *i18n.Catalogue, displayServer string) string {
	if displayServer == "" || displayServer == ui.DisplayWayland {
		return ""
	}
	return c.T("consent.other_programs")
}

// jsAsk is one of the three questions asked between the approval and
// the first signature: the timestamp, an output file that already
// exists, and a failure that stopped the batch before it started.
type jsAsk struct {
	State string `json:"state"`

	// The title and the explanation follow what is offered (D57): the
	// screen was headed "No timestamp" and explained B-B while it was
	// withholding exactly that.
	TSATitleText   string `json:"tsaTitleText"`
	TSAReasonText  string `json:"tsaReasonText"`
	TSAExplainText string `json:"tsaExplainText"`
	// OfferWithoutTimestamp is whether the timestamp question offers
	// "Sign without a timestamp" at all: see offersWithoutTimestamp.
	OfferWithoutTimestamp bool `json:"offerWithoutTimestamp"`

	// Task 4: the existing file's path, and the label of the button
	// that saves under a different name — which names the name it would
	// use, so the choice is made with the answer visible rather than
	// after it.
	OutputExistsPath string `json:"outputExistsPath"`
	OutputRenameText string `json:"outputRenameText"`
	OutputRenamePath string `json:"outputRenamePath"`

	// J-3: how many of the batch's documents already carry the output
	// suffix, said in words, and the two proceeding actions' own labels
	// — which are singular or plural depending on that count, because a
	// button that says "Skip them" for one document reads as though the
	// program has miscounted.
	AlreadySignedText string `json:"alreadySignedText"`
	AlreadySkipText   string `json:"alreadySkipText"`
	AlreadySignText   string `json:"alreadySignText"`

	FailedMessageText string `json:"failedMessageText"`
	FailedDetails     string `json:"failedDetails"`
}

// achievedLevelIntent is the intent family that colours the level a
// batch actually reached (Task 1, F5 second-real-run review). B-B — a
// signature with no timestamp, and so no proof of when it was made — is
// the warning family; so is any level below the one the batch was set
// to reach (C26, D-469): B-T where B-LT was set was shown in the
// positive colour, as if it were what had been asked for. B-T reached
// where B-T was set, and B-LT, are positive.
//
// The level is always stated, never inferred from its absence: SPEC
// §18.11 forbids claiming a level that was not reached, and stating
// nothing at all is how a previous build managed to be silent about a
// downgrade it had already performed.
func achievedLevelIntent(level, requested string) string {
	switch pades.Level(level) {
	case pades.LevelBB:
		return string(ui.IntentWarning)
	case pades.LevelBT:
		if pades.Level(requested) == pades.LevelBLT {
			return string(ui.IntentWarning)
		}
		return string(ui.IntentPositive)
	case pades.LevelBLT:
		return string(ui.IntentPositive)
	default:
		return ""
	}
}

// timestampTrustText says whose a batch's timestamps are (D61), empty when
// there are none. timestampTrustIntent colours it and timestampTrustNote
// says what it means for whoever receives the document.
func timestampTrustText(c *i18n.Catalogue, trust string) string {
	switch verify.TimestampTrust(trust) {
	case "":
		return ""
	case verify.TimestampQualified:
		return c.T("timestamp.qualified")
	case verify.TimestampUnchecked:
		return c.T("timestamp.unchecked")
	default:
		return c.T("timestamp.not_qualified")
	}
}

func timestampTrustIntent(trust string) string {
	if trust == "" || trust == string(verify.TimestampQualified) {
		return ""
	}
	return string(ui.IntentWarning)
}

func timestampTrustNote(c *i18n.Catalogue, trust string) string {
	if trust == string(verify.TimestampNotQualified) {
		return c.T("timestamp.not_qualified_note")
	}
	return ""
}

// achievedLevelNote is the sentence a B-B batch gets under its level,
// and nothing at all for the other two. "B-B" is a level to someone who
// knows the profile and a two-letter code to everyone else; what it
// means — a valid signature with no proof of when it was made — is what
// belongs on the screen.
func achievedLevelNote(c *i18n.Catalogue, level, requested string) string {
	switch {
	case pades.Level(level) == pades.LevelBB:
		return c.T("consent.level_bb")
	case pades.Level(level) == pades.LevelBT && pades.Level(requested) == pades.LevelBLT:
		// The shortfall people meet today: every Serbian card stops at
		// B-T (D-466), and the report said so in the positive colour
		// with nothing beside it (C26).
		return c.T("consent.level_blt_short")
	default:
		return ""
	}
}

// askTSAChoicePayload puts the window into SPEC §12.8's choice (Task
// 1): sign without a timestamp, configure a timestamp authority, or
// cancel. reason decides only which sentence explains why the choice is
// being offered; the three actions are the same in both cases.
//
// The three "ask" payloads all render on the page that carries the
// progress and the report, because that is where the flow is by the
// time they are asked — after the approval, before the card.
func askTSAChoicePayload(reason consent.TSAReason, c *i18n.Catalogue, offerWithoutTimestamp bool) map[string]any {
	key := "consent.tsa_reason_unreachable"
	if reason == consent.TSAReasonNotConfigured {
		key = "consent.tsa_reason_not_configured"
	}
	title, explain := "consent.tsa_needed_title", "consent.tsa_needed_explain"
	if offerWithoutTimestamp {
		title, explain = "consent.tsa_choice_title", "consent.tsa_choice_explain"
	}
	return map[string]any{"type": "ask", "ask": jsAsk{
		State:                 string(consent.StateTSAChoice),
		TSATitleText:          c.T(title),
		TSAReasonText:         c.T(key),
		TSAExplainText:        c.T(explain),
		OfferWithoutTimestamp: offerWithoutTimestamp,
	}}
}

// offersWithoutTimestamp is when the timestamp question may offer
// "Sign without a timestamp".
//
// Never for a level a calling program named (C26, D-469): it asked for
// that level, and the person at the window cannot take less for it.
//
// Otherwise yes, except for B-LT that somebody asked for, which still
// refuses and saves nothing. **Why there is no timestamp does not matter**:
// an authority that failed and none chosen at all are the same rule
// (DECISION 4 in D-519, and the owner's word in session 39, D-534).
func offersWithoutTimestamp(asked levelAsked) bool {
	return !asked.byCaller && (!asked.requested || asked.level != pades.LevelBLT)
}

// acceptedTSAChoice is the page's recorded answer, or "" for one the
// question did not offer: a page that sent "withoutTimestamp" where it
// was not on screen is not a decision.
func acceptedTSAChoice(choice string, offeredWithoutTimestamp bool) string {
	if choice == "withoutTimestamp" && !offeredWithoutTimestamp {
		return ""
	}
	return choice
}

// askOutputExistsPayload puts the window into Task 4's choice:
// overwrite the existing file, save the signed document under
// renamePath instead, or cancel. Both paths are shown in full —
// nothing here decides for the user, and SPEC §12.11's rule that a file
// is never silently replaced is upheld by asking, not by refusing.
func askOutputExistsPayload(existingPath, renamePath string, c *i18n.Catalogue) map[string]any {
	return map[string]any{"type": "ask", "ask": jsAsk{
		State:            string(consent.StateOutputExists),
		OutputExistsPath: existingPath,
		OutputRenameText: fmt.Sprintf(c.T("consent.output_exists_rename"), filepath.Base(renamePath)),
		OutputRenamePath: renamePath,
	}}
}

// askAlreadySignedPayload puts the window into J-3's choice: skip the
// documents whose names already end in the output suffix, sign them too,
// or cancel.
//
// Skipping is the primary action because it is the one that matches what
// a second run of the same folder almost always means. It is offered,
// not applied: someone signing a "ugovor-signed.pdf" that arrived from
// elsewhere is counter-signing, which is ordinary, and this program does
// not know which of the two it is looking at. So it says how many and
// what would happen, and lets the person decide — for the whole batch,
// once, exactly as the output-file choice does.
func askAlreadySignedPayload(n int, suffix string, c *i18n.Catalogue) map[string]any {
	explain := fmt.Sprintf(c.T("consent.already_signed_explain_many"), n, suffix)
	skip := c.T("consent.already_signed_skip_many")
	sign := c.T("consent.already_signed_sign_many")
	if n == 1 {
		explain = fmt.Sprintf(c.T("consent.already_signed_explain_one"), suffix)
		skip = c.T("consent.already_signed_skip_one")
		sign = c.T("consent.already_signed_sign_one")
	}
	return map[string]any{"type": "ask", "ask": jsAsk{
		State:             string(consent.StateAlreadySigned),
		AlreadySignedText: explain,
		AlreadySkipText:   skip,
		AlreadySignText:   sign,
	}}
}

// askFailedPayload is the screen for something that stopped the batch
// before a single document could be signed.
func askFailedPayload(message string, err error, c *i18n.Catalogue) map[string]any {
	_ = c
	details := ""
	if err != nil {
		details = err.Error()
	}
	return map[string]any{"type": "ask", "ask": jsAsk{
		State:             string(consent.StateFailed),
		FailedMessageText: message,
		FailedDetails:     details,
	}}
}
