// Package update implements SPEC §15.2's update channel: the agent
// checks GitHub Releases once a day, verifies the release's signature
// against a public key it embeds, and asks the person before doing
// anything with what it found. It never installs by itself, and there
// is no flag, configuration key or environment variable that makes it.
//
// Nothing in this package knows what a window is. What it decides —
// whether a check is due, whether a manifest verifies, whether a
// version is newer, which artefact to fetch — is a set of pure
// functions plus one HTTP GET, so all of it is testable with no
// network and no UI (the same split internal/consent has from
// internal/ui, for the same reason: F5 §10).
package update

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Manifest is what a release publishes about itself, as the file
// release.json alongside the artefacts. It is small on purpose: the
// agent verifies it before reading anything else, so everything it
// carries is inside the signature.
//
// It is not the GitHub API's release object. Fetching it as a plain
// release asset (see LatestManifestURL) rather than through the API
// means one unauthenticated GET with no token, no rate limit and no
// JSON shape this project does not own — and, more to the point, no
// query string this project would have to explain under SPEC §6.8.
type Manifest struct {
	// Version is the released version, without a leading "v": the same
	// string `liro-bridge --version` prints for that build.
	Version string `json:"version"`

	// Released is when the release was built, in RFC 3339. Shown to the
	// person beside the version; nothing branches on it.
	Released time.Time `json:"released"`

	// There is deliberately no field here for the release page. What a
	// person is offered when the agent cannot install for them is
	// ReleasesPageURL (check.go), a constant this binary was built
	// with — not a URL read out of a document fetched over the network.
	// A signature says the manifest is ours; it does not make every
	// address inside it safe to send somebody to, which is the same
	// rule downloadBase's own comment states for artefacts. See
	// docs/decisions.md.

	// Artefacts is every file the release published, with the digest
	// the agent checks a download against. A digest that is inside the
	// signed manifest is what makes downloading the MSI safe: the
	// manifest is verified first, so the digest is not something the
	// same server could change independently of it.
	Artefacts []Artefact `json:"artefacts"`
}

// Artefact is one published file.
type Artefact struct {
	// Name is the asset's file name on the release page, which is also
	// the last path segment of its download URL.
	Name string `json:"name"`

	// Kind is "msi" or "exe". The agent installs an "msi" and offers an
	// "exe" only as something to download by hand — an EXE has no
	// uninstall entry to update and no upgrade semantics of its own.
	Kind string `json:"kind"`

	// Scope says who an "msi" installs for: ScopePerUser or
	// ScopePerMachine. Empty for an "exe". Agents up to 0.9.3 do not know
	// this field and ignore it; they take the first "msi" in the list,
	// which is why CheckInstallers fixes which one that is.
	Scope string `json:"scope,omitempty"`

	// SHA256 is the lower-case hex digest of the file's bytes.
	SHA256 string `json:"sha256"`

	// Size is the file's length in bytes. Checked before the digest so
	// that a wrong file is refused without reading all of it.
	Size int64 `json:"size"`
}

// Artefact kinds. Two, because two are what SPEC §15 says a release
// publishes.
const (
	KindMSI = "msi"
	KindEXE = "exe"
)

// Installation scopes, as build.ps1 makes them: one package for one
// person, without administrator rights, and one for everybody on the
// machine. Windows Installer does not replace one with the other.
const (
	ScopePerUser    = "per-user"
	ScopePerMachine = "per-machine"
)

// PerMachineSuffix is how the file name of the package for everybody
// ends. build.ps1 names it.
const PerMachineSuffix = "-per-machine.msi"

// ErrManifestInvalid is returned by ParseManifest for a document that
// is not a manifest this agent can act on. It is deliberately one
// error rather than one per field: a caller can do exactly one thing
// about any of them, which is to leave the release alone and say so.
var ErrManifestInvalid = errors.New("update: the release manifest is not valid")

// maxManifestBytes bounds what ParseManifest will look at. A release
// manifest for two artefacts is a few hundred bytes; 64 KB is four
// orders of magnitude of headroom and still small enough that a server
// answering with something enormous is refused rather than read.
const maxManifestBytes = 64 * 1024

// ParseManifest decodes and checks a manifest's own internal
// consistency. It says nothing about whether the manifest is
// authentic — that is VerifyManifest's question, and a caller must ask
// it first (SPEC §15.2: verify the signature before doing anything
// with what was downloaded).
// A field this build does not know is ignored rather than refused, and
// that is deliberate. It used to be refused, with no comment saying
// why, and the consequence was never written down: a release that
// described itself with one more field than an installed agent knew
// would not merely lose that field, it would make the whole manifest
// unreadable to that agent — so every agent already in the field would
// stop seeing releases, silently, from the day the field was added.
// That is the worst failure an update channel has, and it arrives at
// the moment somebody is trying to ship a fix.
//
// Refusing bought nothing against an attacker either. VerifyManifest
// checks the signature before this runs, so by the time a field can be
// seen here the document is one we signed; an unknown field can only
// have come from this project's own tooling. Catching *that* is the
// release pipeline's job and it still has it — CheckManifestShape
// below, which verifyrelease runs before anything is published.
func ParseManifest(b []byte) (Manifest, error) {
	if len(b) > maxManifestBytes {
		return Manifest{}, fmt.Errorf("%w: %d bytes is larger than a release manifest can be", ErrManifestInvalid, len(b))
	}
	var m Manifest
	if err := json.Unmarshal(b, &m); err != nil {
		return Manifest{}, fmt.Errorf("%w: %v", ErrManifestInvalid, err)
	}
	if _, err := ParseVersion(m.Version); err != nil {
		return Manifest{}, fmt.Errorf("%w: version %q: %v", ErrManifestInvalid, m.Version, err)
	}
	if len(m.Artefacts) == 0 {
		return Manifest{}, fmt.Errorf("%w: it lists no artefacts", ErrManifestInvalid)
	}
	seen := make(map[string]bool, len(m.Artefacts))
	for _, a := range m.Artefacts {
		switch {
		case a.Name == "":
			return Manifest{}, fmt.Errorf("%w: an artefact has no name", ErrManifestInvalid)
		case seen[a.Name]:
			return Manifest{}, fmt.Errorf("%w: %q is listed twice", ErrManifestInvalid, a.Name)
		case a.Kind != KindMSI && a.Kind != KindEXE:
			return Manifest{}, fmt.Errorf("%w: %q has kind %q", ErrManifestInvalid, a.Name, a.Kind)
		case a.Size <= 0:
			return Manifest{}, fmt.Errorf("%w: %q has size %d", ErrManifestInvalid, a.Name, a.Size)
		}
		if err := checkDigest(a.SHA256); err != nil {
			return Manifest{}, fmt.Errorf("%w: %q: %v", ErrManifestInvalid, a.Name, err)
		}
		seen[a.Name] = true
	}
	return m, nil
}

// CheckManifestShape is the release pipeline's own, stricter question,
// and the only place strictness belongs: is this manifest exactly the
// shape this project's tooling produces, with no field in it that this
// build does not know?
//
// It exists because ParseManifest deliberately stopped asking (see its
// comment). The difference is who is being protected. An installed
// agent meeting an unfamiliar field should carry on — the alternative
// is that it stops seeing releases altogether. The build that is about
// to *publish* a manifest should stop dead, because a field this build
// does not know, in a document this build just wrote, is a mistake in
// the tooling and there is still time to fix it.
//
// verifyrelease runs this before anything reaches a release page.
func CheckManifestShape(b []byte) error {
	if len(b) > maxManifestBytes {
		return fmt.Errorf("%w: %d bytes is larger than a release manifest can be", ErrManifestInvalid, len(b))
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var m Manifest
	if err := dec.Decode(&m); err != nil {
		return fmt.Errorf("%w: %v", ErrManifestInvalid, err)
	}
	return nil
}

// checkDigest rejects anything that is not 64 lower-case hex
// characters. Lower-case specifically: this project writes digests one
// way, and a manifest whose digests were spelled in the other would
// compare unequal against a freshly computed one for a file that is
// perfectly correct — a failure whose cause is invisible in a log.
func checkDigest(s string) error {
	if len(s) != 2*sha256Len {
		return fmt.Errorf("sha256 %q is %d characters, want %d", s, len(s), 2*sha256Len)
	}
	if _, err := hex.DecodeString(s); err != nil {
		return fmt.Errorf("sha256 %q is not hexadecimal", s)
	}
	for _, r := range s {
		if r >= 'A' && r <= 'F' {
			return fmt.Errorf("sha256 %q is upper-case; digests are written in lower case", s)
		}
	}
	return nil
}

// sha256Len is the digest length in bytes.
const sha256Len = 32

// Installer returns the MSI for one installation scope. A release that
// does not say which package is which has none: taking the first was how
// a per-user installation was given the per-machine package (D63).
func (m Manifest) Installer(scope string) (Artefact, bool) {
	for _, a := range m.Artefacts {
		if a.Kind == KindMSI && a.Scope == scope && scope != "" {
			return a, true
		}
	}
	return Artefact{}, false
}

// CheckInstallers is the release pipeline's question, beside
// CheckManifestShape: will every installed agent take the right package
// from this release?
//
// The agents up to 0.9.3 cannot be changed. They take the first MSI, so
// the first is the per-user one, which most people have. A per-machine
// installation of those versions is then given it too, and the package
// itself refuses there (liro-bridge.wxs, LIROPERMACHINE).
func CheckInstallers(m Manifest) error {
	count := map[string]int{}
	for _, a := range m.Artefacts {
		if a.Kind != KindMSI {
			if a.Scope != "" {
				return fmt.Errorf("%w: %q is not an installer and has scope %q", ErrManifestInvalid, a.Name, a.Scope)
			}
			continue
		}
		want := ScopePerUser
		if strings.HasSuffix(a.Name, PerMachineSuffix) {
			want = ScopePerMachine
		}
		if a.Scope != want {
			return fmt.Errorf("%w: %q has scope %q, want %q", ErrManifestInvalid, a.Name, a.Scope, want)
		}
		count[a.Scope]++
	}
	if count[ScopePerUser] != 1 || count[ScopePerMachine] != 1 {
		return fmt.Errorf("%w: %d per-user and %d per-machine installers, want one of each", ErrManifestInvalid, count[ScopePerUser], count[ScopePerMachine])
	}
	if first, _ := m.Artefact(KindMSI); first.Scope != ScopePerUser {
		return fmt.Errorf("%w: %q is the first installer, and agents up to 0.9.3 install the first", ErrManifestInvalid, first.Name)
	}
	return nil
}

// Artefact returns the first artefact of the given kind, and whether the
// manifest carries one at all. It is what agents up to 0.9.3 install by. A release with no MSI is a release this
// agent can tell somebody about and cannot install.
func (m Manifest) Artefact(kind string) (Artefact, bool) {
	for _, a := range m.Artefacts {
		if a.Kind == kind {
			return a, true
		}
	}
	return Artefact{}, false
}
