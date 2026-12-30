// Package config implements the agent's persistent configuration (SPEC
// §5, F0 §2) and its logging setup (F0 §3).
package config

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/veljaos/liro-bridge/internal/platform"
)

// Config is the agent's persistent configuration. Every field has a usable
// zero-value default, so a missing or partial file is never an error.
type Config struct {
	// Locale is the interface language: "sr-Latn", "sr-Cyrl" or "en".
	Locale string `json:"locale"`

	// LogLevel is one of "debug", "info", "warn", "error".
	LogLevel string `json:"logLevel"`

	// PortRangeStart and PortRangeEnd bound the loopback listener search.
	PortRangeStart int `json:"portRangeStart"`
	PortRangeEnd   int `json:"portRangeEnd"`

	// StartWithWindows controls the HKCU autostart registration (F5
	// §3/§7). Defaults on — SPEC's product shape is a background agent
	// that is simply there, not something the user remembers to launch.
	StartWithWindows bool `json:"startWithWindows"`

	// TimestampChoice is which item of Settings' timestamp list was
	// chosen (DECISION 3 of D-519, D-531): one of the Timestamp…
	// constants, or empty when nobody has chosen — a new installation,
	// or a configuration written before the list existed.
	//
	// It decides who is asked: TimestampServer reads it. The fields
	// below keep what the person typed whatever is chosen, so trying
	// FreeTSA for a day does not cost them their contract's credentials
	// — and the credentials go to nobody but the address they were typed
	// beside.
	TimestampChoice string `json:"timestampChoice,omitempty"`

	// TSAURL is the timestamp authority's address as typed (F5 §7). Empty means
	// "none configured" — D-067 (F3) already established that sign
	// fails rather than falling back to a hard-coded default endpoint
	// when a level is requested and no TSA is set; this field is what
	// the settings window writes.
	TSAURL string `json:"tsaURL"`

	// TSAUser and TSAPassword are HTTP Basic credentials for TSAURL
	// (Task 6, F5 review): SPEC §12.7's Pošta test endpoint requires
	// them, and the CLI has carried --tsa-user/--tsa-password since F3
	// — this is that same credential pair, reachable from Settings.
	// Empty means no Basic auth header is sent. Never logged: see
	// tray_windows.go's handleSettingsAction, which only ever logs a
	// save failure's error, not the Config value itself.
	TSAUser     string `json:"tsaUser"`
	TSAPassword string `json:"tsaPassword"`

	// TSAClientCertPath and TSAClientCertPassword configure TLS client
	// certificate authentication (Task 6): a PKCS#12 file and its
	// password, matching the CLI's --tsa-client-cert/
	// --tsa-client-cert-password (SPEC §12.7's second Pošta test
	// endpoint exercises this; production TSAs generally require it).
	// Empty means no client certificate is presented.
	TSAClientCertPath     string `json:"tsaClientCertPath"`
	TSAClientCertPassword string `json:"tsaClientCertPassword"`

	// OutputSuffix is F3 §12.11's default-output-naming suffix, exposed
	// as a setting per F5 §7. "document.pdf" -> "document-signed.pdf".
	OutputSuffix string `json:"outputSuffix"`

	// SignatureLevel is "", "b-b", "b-t" or "b-lt" (SPEC §12.6). Empty,
	// the default, is "the best available": B-LT where the issuer's
	// evidence can be had, B-T where it cannot, with no warning. A level
	// set here was chosen, and is a request: reached, or refused with
	// LEVEL_NOT_REACHED (D-476).
	//
	// "b-b" is a deliberate decision, not a fallback: a user who has
	// settled that they do not want a timestamp has said so once, here,
	// and the consent window then never asks them again (D-105). SPEC
	// §12.6 calls B-B "fallback only, on explicit user choice" — this
	// field is where that explicit choice lives.
	SignatureLevel string `json:"signatureLevel"`

	// SignatureLevelChosen says that SignatureLevel was chosen, as it is
	// after D-476 whenever it is not empty. It exists for one value: a
	// "b-lt" written before D-476 may be the old default or a choice,
	// and cannot say which, so without this mark it is read as the best
	// available (Load). Settings writes it with every level it saves.
	SignatureLevelChosen bool `json:"signatureLevelChosen,omitempty"`

	// VisibleStamp requests the visual signature stamp (SPEC §13) for
	// signatures started from the consent window. On by default: a
	// signature nobody can see reads as a signature that was never
	// applied, which is exactly how the invisible default was first
	// reported (D-103). The command line is unchanged — there, --stamp
	// is still the only thing that draws one.
	VisibleStamp bool `json:"visibleStamp"`

	// StampPosition is one of the four page corners the consent window
	// offers: "bottom-right" (SPEC §13.1's own default),
	// "bottom-left", "top-right", "top-left". A visual placement picker
	// is a later phase (SPEC §13.1).
	StampPosition string `json:"stampPosition"`

	// UpdateCheckEnabled toggles the daily GitHub Releases check (SPEC
	// §6.8/§15.2). On by default; disableable, never silently ignored.
	UpdateCheckEnabled bool `json:"updateCheckEnabled"`

	// StampPage is which page the visible stamp is drawn on (F6 §6):
	// "first", "last", or a positive page number written as a decimal
	// string. A number past the end of a document is clamped to its
	// last page rather than refused — the same reasoning F6 §6 gives
	// for coordinates, that a stamp nudged inside is better than a
	// refusal.
	StampPage string `json:"stampPage"`

	// StampReference is the optional free-text line the stamp carries
	// (SPEC §13.5's "optional identifier line"), previously reachable
	// only as the CLI's --stamp-reference. Empty means no such line.
	StampReference string `json:"stampReference"`

	// StampShowDocumentID adds the signer's identity document number to
	// the stamp. Off by default and deliberately kept that way: SPEC
	// §13.5 calls it personal data appearing on a document that will be
	// sent to third parties, "available as an option, never the
	// default". The national identity number is a different thing again
	// and is unreachable from the stamp entirely (D-054/D-064).
	StampShowDocumentID bool `json:"stampShowDocumentID"`

	// StampX, StampY and StampPlacedPage are the position chosen in the
	// placement window: the stamp's lower-left corner in the page's own
	// coordinates, in points, and the page it was chosen on (F6b §3).
	//
	// They are read only when StampPosition is "custom", and they are
	// the whole of what is remembered. One position rather than a named
	// list of them: the need this answers is a person who signs the
	// same shaped document over and over and wants the stamp under the
	// same printed initials each time, which one position covers
	// completely — see internal/placement.Saved for the rest of that
	// reasoning.
	//
	// A saved page past the end of a particular document falls back to
	// that document's last page, and a position off the edge of a
	// smaller page is brought inside its margin; both are reported
	// afterwards rather than refused.
	StampX          float64 `json:"stampX"`
	StampY          float64 `json:"stampY"`
	StampPlacedPage int     `json:"stampPlacedPage"`

	// OutputFolder is where signed documents are written. Empty — the
	// default — means beside each input, which is F6 §4's own default
	// and the only one that behaves sensibly for a batch gathered from
	// several folders.
	OutputFolder string `json:"outputFolder"`

	// ExplorerMenuEnabled controls the "Potpiši koristeći Liro Bridge"
	// entry on .pdf files (F6 §2). On by default, registered under
	// HKCU so it needs no administrator rights, and removed cleanly
	// when switched off.
	ExplorerMenuEnabled bool `json:"explorerMenuEnabled"`

	// DocumentSigningEnabled controls whether POST /v2/sign/pdf — the
	// path where a program sends a whole document rather than a hash —
	// is served (F7 §6). On by default, because an ERP that cannot
	// build CMS is exactly who the protocol is for.
	//
	// F7 §6 calls it "optional at install time", and the installer that
	// would offer to leave it out is F10's. Until then this setting is
	// the whole of that choice: a deployment that only serves Liro's
	// own applications, which use the hash path, can switch it off and
	// the agent then never receives a document at all.
	//
	// The hash path has no such switch and never will: it is SPEC
	// §4.3's most secure arrangement, and there is nothing to turn off
	// about an endpoint that cannot see a document in the first place.
	DocumentSigningEnabled bool `json:"documentSigningEnabled"`

	// CertificateListingEnabled controls whether GET /v2/certificates —
	// which tells a paired application which certificates this machine
	// can sign with — is served. On by default, because an SDK that
	// cannot enumerate cannot offer the person a choice, and offering
	// the choice is the whole point of the endpoint.
	//
	// It has a switch for one reason, and the reason is SPEC §14.1's
	// bookkeeper: on a machine holding several clients' cards, the
	// listing tells an application paired by one client the names on
	// the other clients' certificates. Nothing in a pairing implies
	// that, so the person at the machine can decline it.
	//
	// Switching it off does not stop anything being signed. A caller on
	// the whole-document path never needed a thumbprint (the agent
	// builds the CMS and the person chooses in the window); a caller on
	// the hash path has already built a CMS around a certificate it
	// therefore already knows.
	CertificateListingEnabled bool `json:"certificateListingEnabled"`

	// PKCS11ModulePath is one extra PKCS#11 module to try, beyond the
	// installation paths this project has measured off real machines.
	//
	// It is F11 §3's escape hatch, for every installation this project
	// did not anticipate: a person whose issuer put its module somewhere
	// unusual has no other way to reach it. Empty is the default and
	// means "the known paths only", which is every machine this project
	// has seen.
	//
	// **From this file and from nowhere else.** A module path supplied
	// over the protocol is arbitrary code execution wearing a
	// configuration field — a calling application that can name a DLL
	// for this agent to load has taken the agent over, and checking the
	// file first changes nothing about that. internal/keysource/pkcs11
	// says the same thing at the other end, and neither place is
	// sufficient on its own.
	//
	// omitempty, unlike every field above it. Those describe how the
	// agent behaves and are worth writing out so a person can see and
	// edit them; this one names a file on disk, is empty on every
	// machine that does not need it, and writing `"pkcs11ModulePath":
	// ""` into everybody's config.json would advertise a place to put a
	// path to a DLL. The escape hatch is documented where escape hatches
	// belong rather than in the file the settings window rewrites.
	PKCS11ModulePath string `json:"pkcs11ModulePath,omitempty"`

	// PreferPKCS11 makes the agent ask the issuer's PKCS#11 module for a
	// signing session before it asks Windows CNG, instead of after.
	//
	// # Why it exists
	//
	// For the person whose minidriver is broken, or whose issuer never
	// shipped one. Without this they have no recourse at all: CNG can
	// see the certificate in the Windows store and still fail to sign
	// with it, and when it fails for any reason other than "no such
	// certificate" the agent stops there rather than trying the module
	// that would have worked. That is the case F12 exists for, on the
	// platform F12 runs on, and it had no way out.
	//
	// It is not a switch for trying things out. The default order is
	// decided and measured, and this reverses it.
	//
	// # What it costs, which is the reason it is a decision
	//
	// **On the CNG path the PIN never enters this program's memory.**
	// Windows collects it, in its own window, through the smart card
	// provider — so SPEC §6.5.1's clauses 2, 3 and 5 are true by
	// construction, with nothing for this program to get right or get
	// wrong.
	//
	// **On the PKCS#11 path the PIN is an argument to C_Login and
	// therefore exists here.** Every one of those clauses goes back to
	// being a property this program has to uphold: the PIN lives for one
	// call and is overwritten through a pinned address, it crosses one
	// inherited pipe whose kernel buffer this program cannot wipe, and
	// nothing may ever retry it. All of that is built, guarded and
	// measured — and it is still a larger promise than not holding the
	// secret at all.
	//
	// Turning this on is choosing the second arrangement over the first,
	// and it should read as a choice.
	//
	// # From this file and from nowhere else
	//
	// Never from the protocol, never from a command line, never from an
	// environment variable. **A caller that can choose which backend
	// signs is a caller that can choose where the PIN goes** — and a
	// calling application able to move a PIN out of the operating
	// system's own dialog and into this program's memory has changed the
	// security of a signature without the person who owns the card
	// deciding anything. The same rule and the same reason as
	// PKCS11ModulePath above, which is about arbitrary code execution
	// where this is about a secret; nothing in internal/keysource reads
	// a request, and nothing above it may pass one through.
	//
	// omitempty for PKCS11ModulePath's reason: off on every machine that
	// does not need it, and a config.json that named it would invite
	// somebody to turn it on without reading any of this.
	PreferPKCS11 bool `json:"preferPKCS11,omitempty"`
}

// The items of Settings' timestamp list, in the order it shows them
// (the owner, 2026-12-26).
const (
	TimestampQualified = "qualified" // a qualified authority; its contract gives the address
	TimestampFree      = "free"      // FreeTSA.org, at FreeTSAURL
	TimestampNone      = "none"      // signed at B-B, and nobody is asked
	TimestampOther     = "other"     // any other RFC 3161 address
)

// FreeTSAURL is the one timestamp address this program knows. It is used
// only when the person chooses it (D-519 replaces D-434's "none is built
// in"); its terms allow it (D-521).
const FreeTSAURL = "https://freetsa.org/tsr"

// FreeTSAInterval keeps this program inside FreeTSA's published limit of
// one request a second from one address (D-521), with room for the clock.
const FreeTSAInterval = 1100 * time.Millisecond

// TimestampServer is the authority to ask, and everything it is sent to
// let us in. An empty URL means nobody is asked.
type TimestampServer struct {
	URL, User, Password                string
	ClientCertPath, ClientCertPassword string
	// MinInterval is the least time between two requests; zero is no limit.
	MinInterval time.Duration
}

// TimestampServer is the only way to the configured authority. Reading
// TSAURL and the credential fields directly would send one authority's
// credentials to another as soon as the choice changed.
func (c Config) TimestampServer() TimestampServer {
	switch c.TimestampChoice {
	case TimestampNone:
		return TimestampServer{}
	case TimestampFree:
		return TimestampServer{URL: FreeTSAURL, MinInterval: FreeTSAInterval}
	default:
		return TimestampServer{
			URL: c.TSAURL, User: c.TSAUser, Password: c.TSAPassword,
			ClientCertPath: c.TSAClientCertPath, ClientCertPassword: c.TSAClientCertPassword,
		}
	}
}

// ShownTimestampChoice is the item Settings shows as chosen. B-B is "no
// timestamp" whatever else is saved, because that is what will be signed;
// an address from before the list existed is "other"; and a new
// installation has chosen nothing, which is shown as nothing.
func (c Config) ShownTimestampChoice() string {
	switch {
	case c.SignatureLevel == "b-b":
		return TimestampNone
	case c.TimestampChoice != "":
		return c.TimestampChoice
	case c.TSAURL != "":
		return TimestampOther
	default:
		return ""
	}
}

var validTimestampChoices = map[string]bool{
	"": true, TimestampQualified: true, TimestampFree: true,
	TimestampNone: true, TimestampOther: true,
}

const (
	defaultLocale         = "sr-Latn"
	defaultLogLevel       = "info"
	defaultPortRangeStart = 17580
	defaultPortRangeEnd   = 17590

	minPort = 1024
	maxPort = 65535

	defaultStartWithWindows   = true
	defaultOutputSuffix       = "-signed"
	defaultSignatureLevel     = "" // the best available (D-476)
	defaultUpdateCheckEnabled = true
	defaultVisibleStamp       = true
	defaultStampPosition      = "bottom-right"
	defaultStampPage          = "first"

	// defaultExplorerMenuEnabled is on: F6 §2 asks for the context-menu
	// entry to be registered by default, and a signing agent nobody can
	// reach by right-clicking a document is one people forget they have.
	defaultExplorerMenuEnabled = true

	// defaultDocumentSigningEnabled is on: F7 §6's whole-document path
	// is what an ERP that cannot build CMS needs, which is most of the
	// integrators the protocol exists for. Switching it off is a
	// deliberate narrowing, not a default.
	defaultDocumentSigningEnabled = true

	// defaultCertificateListingEnabled is on: an SDK that cannot
	// enumerate certificates cannot offer the person a choice, which is
	// what the endpoint exists for.
	defaultCertificateListingEnabled = true
)

// StampPageFirst and StampPageLast are the two symbolic values
// StampPage accepts alongside a decimal page number (F6 §6).
const (
	StampPageFirst = "first"
	StampPageLast  = "last"
)

// validSignatureLevels are the three levels the settings window offers
// (SPEC §12.6). B-B is included because a user may decide against a
// timestamp deliberately; it is never selected for them.
var validSignatureLevels = map[string]bool{
	"":     true, // the best available, the default (D-476)
	"b-b":  true,
	"b-t":  true,
	"b-lt": true,
}

// StampPositionCustom is the fifth value StampPosition can take: not a
// corner, but the exact place chosen in the placement window and kept
// in StampX, StampY and StampPlacedPage (F6b §3).
const StampPositionCustom = "custom"

// DefaultStampPosition is SPEC §13.1's own default corner. It is
// exported because a caller sometimes has to say "not the remembered
// position, the corner a stamp goes in when nobody has chosen one" —
// and naming it here keeps that answer and Default()'s the same value.
const DefaultStampPosition = defaultStampPosition

// validStampPositions are the four corners SPEC §13.1 names, plus the
// placed position F6b §2 adds. Explicit x/y coordinates are still a
// command-line capability too (--stamp-xy); what is new is that the
// window can now produce them.
var validStampPositions = map[string]bool{
	"bottom-right":      true,
	"bottom-left":       true,
	"top-right":         true,
	"top-left":          true,
	StampPositionCustom: true,
}

// Default returns the configuration used when no file exists and when a
// field is missing or invalid.
func Default() Config {
	return Config{
		Locale:             defaultLocale,
		LogLevel:           defaultLogLevel,
		PortRangeStart:     defaultPortRangeStart,
		PortRangeEnd:       defaultPortRangeEnd,
		StartWithWindows:   defaultStartWithWindows,
		OutputSuffix:       defaultOutputSuffix,
		SignatureLevel:     defaultSignatureLevel,
		UpdateCheckEnabled: defaultUpdateCheckEnabled,
		VisibleStamp:       defaultVisibleStamp,
		StampPosition:      defaultStampPosition,

		StampPage:                 defaultStampPage,
		ExplorerMenuEnabled:       defaultExplorerMenuEnabled,
		DocumentSigningEnabled:    defaultDocumentSigningEnabled,
		CertificateListingEnabled: defaultCertificateListingEnabled,
	}
}

// ValidStampPage reports whether s is a page selection this project
// accepts: "first", "last", or a positive decimal page number. Anything
// else — a zero, a negative, a word — is not a page and is replaced
// with the default rather than guessed at.
func ValidStampPage(s string) bool {
	if s == StampPageFirst || s == StampPageLast {
		return true
	}
	n, err := strconv.Atoi(s)
	return err == nil && n >= 1
}

// validLocales are the only three locales the agent recognises (SPEC §9.1).
// A bare "sr" is deliberately absent: in CLDR it resolves to Cyrillic,
// which would silently give the wrong script to users who expect Latin.
var validLocales = map[string]bool{
	"sr-Latn": true,
	"sr-Cyrl": true,
	"en":      true,
}

var validLogLevels = map[string]bool{
	"debug": true,
	"info":  true,
	"warn":  true,
	"error": true,
}

// Load reads the config file at path, fills any missing or invalid field
// with its default, and returns the result.
//
// A missing file is not an error: it returns Default(). A malformed file
// is a recoverable error: Load logs a warning, returns Default(), and
// never overwrites the file — replacing a file the user hand-edited would
// be hostile. An invalid value in an otherwise well-formed file (a bare
// "sr", a port outside 1024-65535) is replaced with its default and a
// warning is logged for that field alone.
func Load(path string) (Config, error) {
	cfg := Default()

	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, err
	}

	// A UTF-8 byte-order mark is transfer encoding, not content, and
	// encoding/json rejects it as a syntax error at offset 1. Every
	// ordinary way of editing this file on Windows writes one:
	// PowerShell's `Set-Content -Encoding utf8` does, and Notepad's
	// "UTF-8 with BOM" is one entry in a dropdown. Without this, a
	// hand-edited configuration is silently replaced by the defaults —
	// the locale reverts, the signature level reverts, the remembered
	// stamp position is lost — with nothing but a line in a log file to
	// say so. Measured during FTEST, and D-134 already recorded running
	// into it once. This project already strips a BOM from the one other
	// text file it reads from outside itself (the Trusted List seed,
	// D-018/D-107); the same rule belongs here.
	b = bytes.TrimPrefix(b, []byte{0xEF, 0xBB, 0xBF})

	if err := json.Unmarshal(b, &cfg); err != nil {
		slog.Warn("config: file is not valid JSON, using defaults", "path", path, "error", err)
		return Default(), err
	}

	validate(&cfg)
	readLevelFromBeforeTheBestAvailable(&cfg)
	return cfg, nil
}

// readLevelFromBeforeTheBestAvailable is D-476's rule for a
// configuration written before it. Until then the default was "b-lt"
// and Settings wrote whichever radio was selected, so a "b-lt" with no
// mark may be a choice or may be the default, and is read as the best
// available: reading it as a request would refuse every MUP holder who
// ever pressed Save. A "b-t" or "b-b" was never a default, so it was a
// choice. After this, a level that is set is a chosen one.
func readLevelFromBeforeTheBestAvailable(cfg *Config) {
	if cfg.SignatureLevel == "b-lt" && !cfg.SignatureLevelChosen {
		slog.Info("config: a b-lt from before the best available cannot say whether it was chosen; read as the best available (D-476)")
		cfg.SignatureLevel = ""
	}
	cfg.SignatureLevelChosen = cfg.SignatureLevel != ""
}

// validate replaces any invalid field with its default, logging a warning
// naming the field that was rejected.
func validate(cfg *Config) {
	if !validLocales[cfg.Locale] {
		slog.Warn("config: invalid locale, using default", "value", cfg.Locale, "default", defaultLocale)
		cfg.Locale = defaultLocale
	}
	if !validLogLevels[cfg.LogLevel] {
		slog.Warn("config: invalid logLevel, using default", "value", cfg.LogLevel, "default", defaultLogLevel)
		cfg.LogLevel = defaultLogLevel
	}
	if cfg.PortRangeStart < minPort || cfg.PortRangeStart > maxPort {
		slog.Warn("config: portRangeStart out of range, using default", "value", cfg.PortRangeStart, "default", defaultPortRangeStart)
		cfg.PortRangeStart = defaultPortRangeStart
	}
	if cfg.PortRangeEnd < minPort || cfg.PortRangeEnd > maxPort {
		slog.Warn("config: portRangeEnd out of range, using default", "value", cfg.PortRangeEnd, "default", defaultPortRangeEnd)
		cfg.PortRangeEnd = defaultPortRangeEnd
	}
	if !validSignatureLevels[cfg.SignatureLevel] {
		slog.Warn("config: invalid signatureLevel, using default", "value", cfg.SignatureLevel, "default", defaultSignatureLevel)
		cfg.SignatureLevel = defaultSignatureLevel
	}
	if !validTimestampChoices[cfg.TimestampChoice] {
		slog.Warn("config: invalid timestampChoice, read as not chosen", "value", cfg.TimestampChoice)
		cfg.TimestampChoice = ""
	}
	if cfg.TimestampChoice == TimestampNone {
		// "No timestamp" is B-B. Settings writes the two together; a file
		// edited by hand may not.
		cfg.SignatureLevel = "b-b"
	}
	if !validStampPositions[cfg.StampPosition] {
		slog.Warn("config: invalid stampPosition, using default", "value", cfg.StampPosition, "default", defaultStampPosition)
		cfg.StampPosition = defaultStampPosition
	}
	if cfg.StampPosition == StampPositionCustom && cfg.StampPlacedPage < 1 {
		// "custom" with nothing placed is not a position; it is a
		// half-written configuration, and the corner it falls back to
		// is the one a stamp gets when nobody has said otherwise.
		slog.Warn("config: stampPosition is custom but no position is stored, using default",
			"default", defaultStampPosition)
		cfg.StampPosition = defaultStampPosition
	}
	if cfg.StampPlacedPage < 0 {
		cfg.StampPlacedPage = 0
	}
	if cfg.OutputSuffix == "" {
		cfg.OutputSuffix = defaultOutputSuffix
	}
	if !ValidStampPage(cfg.StampPage) {
		slog.Warn("config: invalid stampPage, using default", "value", cfg.StampPage, "default", defaultStampPage)
		cfg.StampPage = defaultStampPage
	}
}

// Save writes cfg to path atomically: it writes to a temporary file in the
// same directory, then renames it into place, so a crash mid-write never
// leaves a truncated config behind.
func Save(path string, cfg Config) error {
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, ".config-*.json.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }() // no-op once the rename below succeeds

	if _, err := tmp.Write(b); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}

	return os.Rename(tmpPath, path)
}

// DefaultPath returns the config.json path for the running platform.
func DefaultPath() string {
	return platform.DefaultConfigFile()
}
