package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/veljaos/liro-bridge/internal/config"
	"github.com/veljaos/liro-bridge/internal/consent"
	"github.com/veljaos/liro-bridge/internal/i18n"
	"github.com/veljaos/liro-bridge/internal/pades"
	"github.com/veljaos/liro-bridge/internal/ui"
)

// TestALevelBelowTheOneSetIsNeverShownAsPositive is C26's first fix
// (D-469, the owner: "fix that first"): B-T reached where B-LT was set
// was coloured positive with nothing beside it, which reads as the
// signature asked for. Every Serbian card stops at B-T today (D-466).
func TestALevelBelowTheOneSetIsNeverShownAsPositive(t *testing.T) {
	c := i18n.Load("en")
	bt, blt, bb := string(pades.LevelBT), string(pades.LevelBLT), string(pades.LevelBB)

	if got := achievedLevelIntent(bt, blt); got != string(ui.IntentWarning) {
		t.Errorf("B-T where B-LT was set: intent %q, want the warning", got)
	}
	if got := achievedLevelNote(c, bt, blt); got != c.T("consent.level_blt_short") {
		t.Errorf("B-T where B-LT was set: note %q, want the shortfall said", got)
	}

	// The controls: B-T where B-T was set, and B-LT, are what was asked
	// for and stay positive and silent; B-B keeps its own sentence.
	for _, tc := range []struct{ level, requested string }{{bt, bt}, {blt, blt}} {
		if got := achievedLevelIntent(tc.level, tc.requested); got != string(ui.IntentPositive) {
			t.Errorf("%s where %s was set: intent %q, want positive", tc.level, tc.requested, got)
		}
		if got := achievedLevelNote(c, tc.level, tc.requested); got != "" {
			t.Errorf("%s where %s was set: note %q, want none", tc.level, tc.requested, got)
		}
	}
	if got := achievedLevelNote(c, bb, blt); got != c.T("consent.level_bb") {
		t.Errorf("B-B: note %q, want its own sentence", got)
	}
}

// TestWhenSigningWithoutATimestampIsOffered is C26 (D-469) with
// DECISION 4 (D-519): after a chosen authority has failed the person may
// sign without a timestamp, unless B-LT was asked for; a level a calling
// program named is never theirs to lower. And an answer the page sent
// for a button it was not showing is not a decision.
func TestWhenSigningWithoutATimestampIsOffered(t *testing.T) {
	best := levelAsked{level: pades.LevelBLT}
	bt := levelAsked{level: pades.LevelBT, requested: true}
	blt := levelAsked{level: pades.LevelBLT, requested: true}
	callersBT := levelAsked{level: pades.LevelBT, requested: true, byCaller: true}
	callersBLT := levelAsked{level: pades.LevelBLT, requested: true, byCaller: true}
	for _, tc := range []struct {
		why    string
		reason consent.TSAReason
		asked  levelAsked
		want   bool
	}{
		{"no authority, the best available", consent.TSAReasonNotConfigured, best, true},
		{"no authority, B-T chosen in Settings", consent.TSAReasonNotConfigured, bt, false},
		{"no authority, a caller's B-T", consent.TSAReasonNotConfigured, callersBT, false},
		{"it failed, the best available", consent.TSAReasonUnreachable, best, true},
		{"it failed, B-T chosen in Settings", consent.TSAReasonUnreachable, bt, true},
		{"it failed, B-LT chosen in Settings", consent.TSAReasonUnreachable, blt, false},
		{"it failed, a caller's B-T", consent.TSAReasonUnreachable, callersBT, false},
		{"it failed, a caller's B-LT", consent.TSAReasonUnreachable, callersBLT, false},
	} {
		if got := offersWithoutTimestamp(tc.reason, tc.asked); got != tc.want {
			t.Errorf("%s: offered %v, want %v", tc.why, got, tc.want)
		}
	}

	if got := acceptedTSAChoice("withoutTimestamp", false); got != "" {
		t.Errorf("an answer for a button not on screen was taken as %q", got)
	}
	if got := acceptedTSAChoice("withoutTimestamp", true); got != "withoutTimestamp" {
		t.Errorf("the offered answer was refused: %q", got)
	}
	if got := acceptedTSAChoice("configure", false); got != "configure" {
		t.Errorf("configure was refused: %q", got)
	}
}

// TestALevelSomebodyChoseIsARequest is C26 with D-476 (worklist 0.7):
// a level a calling program named, or a person chose in Settings, is a
// request, reached or refused with LEVEL_NOT_REACHED, and the timestamp
// question does not offer less. Only the best available, the default,
// keeps B-T where B-LT's evidence is missing, and may offer signing
// without a timestamp when no authority is configured. The cfg here is
// the batch's: protocolserver.go has already put a caller's named level
// into it.
func TestALevelSomebodyChoseIsARequest(t *testing.T) {
	for _, tc := range []struct {
		why     string
		level   string
		request bool
	}{
		{"the default, the best available", "", false},
		{"B-LT chosen in Settings, or named by a caller", "b-lt", true},
		{"B-T chosen in Settings, or named by a caller", "b-t", true},
		{"B-B chosen in Settings", "b-b", true},
	} {
		cfg := config.Default()
		cfg.SignatureLevel = tc.level
		if got := levelIsARequest(cfg); got != tc.request {
			t.Errorf("%s: a request %v, want %v", tc.why, got, tc.request)
		}
	}
}

// TestTheTimestampQuestionIsTitledForWhatItOffers is D57: the screen was
// headed "No timestamp" and explained B-B while withholding exactly that.
func TestTheTimestampQuestionIsTitledForWhatItOffers(t *testing.T) {
	c := i18n.Load("en")
	offered := askTSAChoicePayload(consent.TSAReasonUnreachable, c, true)["ask"].(jsAsk)
	if offered.TSATitleText != c.T("consent.tsa_choice_title") || offered.TSAExplainText != c.T("consent.tsa_choice_explain") {
		t.Errorf("offered: %q / %q", offered.TSATitleText, offered.TSAExplainText)
	}
	withheld := askTSAChoicePayload(consent.TSAReasonUnreachable, c, false)["ask"].(jsAsk)
	if withheld.TSATitleText != c.T("consent.tsa_needed_title") || withheld.TSAExplainText != c.T("consent.tsa_needed_explain") {
		t.Errorf("withheld: %q / %q", withheld.TSATitleText, withheld.TSAExplainText)
	}
}

// contractSettings is somebody who has a contract: an address, a
// password, and a client certificate file.
func contractSettings() config.Config {
	cfg := config.Default()
	cfg.TSAURL = "https://tsa.contract.example/tsr"
	cfg.TSAUser = "contract-user"
	cfg.TSAPassword = "contract-password"
	return cfg
}

// TestOneAuthoritysCredentialsNeverGoToAnother: the credentials were
// attached to whatever address was configured, so choosing FreeTSA with
// a contract's details saved would have sent them to FreeTSA.
func TestOneAuthoritysCredentialsNeverGoToAnother(t *testing.T) {
	cfg := contractSettings()
	cfg.TimestampChoice = config.TimestampFree
	cfg.TSAClientCertPath = filepath.Join(t.TempDir(), "never-read.p12")
	client, err := buildTSAClient(cfg)
	if err != nil {
		t.Fatalf("the free item read the contract's client certificate: %v", err)
	}
	if client.Endpoint != config.FreeTSAURL {
		t.Errorf("endpoint %q, want %q", client.Endpoint, config.FreeTSAURL)
	}
	if client.Auth.BasicUsername != "" || client.Auth.BasicPassword != "" || client.Auth.ClientCertificate != nil {
		t.Error("a contract's credentials are attached to the free authority")
	}
	if client.MinInterval < time.Second {
		t.Errorf("requests %v apart; FreeTSA's limit is one a second", client.MinInterval)
	}

	cfg = contractSettings()
	cfg.TimestampChoice = config.TimestampNone
	if client, err := buildTSAClient(cfg); err != nil || client != nil {
		t.Errorf("\"no timestamp\" built a client (%v, %v)", client, err)
	}

	for _, choice := range []string{config.TimestampQualified, config.TimestampOther, ""} {
		cfg := contractSettings()
		cfg.TimestampChoice = choice
		client, err := buildTSAClient(cfg)
		if err != nil || client == nil {
			t.Fatalf("%q: %v, %v", choice, client, err)
		}
		if client.Endpoint != cfg.TSAURL || client.Auth.BasicUsername != cfg.TSAUser || client.Auth.BasicPassword != cfg.TSAPassword {
			t.Errorf("%q lost the address or the credentials typed for it", choice)
		}
	}
}

// TestNoTimestampIsBBAndAsksNothing is DECISION 4's first case: chosen
// in Settings, it is B-B, and startSigning asks only above B-B.
func TestNoTimestampIsBBAndAsksNothing(t *testing.T) {
	cfg := contractSettings()
	applyTimestampAndLevel(&cfg, settingsFormState{TimestampChoice: config.TimestampNone, SignatureLevel: "b-lt"})
	if got := interactiveLevel(cfg); got != pades.LevelBB {
		t.Errorf("level %v, want B-B", got)
	}
	if !cfg.SignatureLevelChosen {
		t.Error("the choice is not recorded as one")
	}
	if cfg.TSAUser != "contract-user" {
		t.Error("choosing no timestamp threw the contract's details away")
	}
	if !choseNoTimestamp(cfg, levelAsked{level: pades.LevelBT, requested: true}) {
		t.Error("chosen from inside the question, it did not answer the question")
	}
	if choseNoTimestamp(cfg, levelAsked{level: pades.LevelBT, requested: true, byCaller: true}) {
		t.Error("a calling program's level was lowered from Settings")
	}

	applyTimestampAndLevel(&cfg, settingsFormState{TimestampChoice: config.TimestampFree, SignatureLevel: ""})
	if cfg.SignatureLevel != "" || cfg.SignatureLevelChosen {
		t.Error("choosing an authority again did not put the best available back")
	}
}
