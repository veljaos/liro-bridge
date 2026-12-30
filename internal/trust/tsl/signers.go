package tsl

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// How the program survives the Ministry changing its signing certificate
// (D-538). The rulebook on the Trusted List (Sl. glasnik RS 4/2019 and
// 79/2026, article 15) has each list carry, under PointersToOtherTSL, the
// certificates the next one may be signed with. So a signer that is not
// pinned is accepted when the list already in use, itself verified, named
// it, or when the EU's list does (eulist.go), and in no other case. The new
// list's own word about its signer is never asked for.

// fingerprint is a certificate's SHA-256 in lowercase hex, the form
// PinnedSigners is written in.
func fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

// isThisList reports whether a pointer's address is this list's own. The
// EU's, Montenegro's and North Macedonia's lists are named in the same
// place, and their signers have no say over this one.
func isThisList(location string) bool { return sameAddress(location, DefaultURL) }

func sameAddress(a, b string) bool {
	bare := func(s string) string {
		s = strings.TrimSpace(s)
		return strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
	}
	return bare(a) == bare(b)
}

// names reports whether l may be followed by a list signed with fp, as
// far as the names go; vouchesFor asks the rest once the list is read.
func (l *List) names(fp string) bool {
	if l == nil {
		return false
	}
	if fp == l.signer {
		return true
	}
	for _, c := range l.NextSigners {
		if fingerprint(c.Raw) == fp {
			return true
		}
	}
	return false
}

// vouchesFor decides whether l, the list in use, lets next be signed with
// a certificate that is not pinned. now is zero when next is read back
// from this machine's own disk, where it was already accepted once.
func (l *List) vouchesFor(signer *x509.Certificate, next *List, now time.Time) error {
	refuse := func(why string) error {
		return fmt.Errorf("%w: signer certificate %s %s", ErrSignatureInvalid, next.signer, why)
	}
	if next.IssuedAt.Before(signer.NotBefore) || next.IssuedAt.After(signer.NotAfter) {
		return refuse("was not valid on the day the list was issued")
	}
	if !now.IsZero() && now.After(signer.NotAfter) {
		return refuse("has expired")
	}

	announced := false
	for _, c := range l.NextSigners {
		announced = announced || fingerprint(c.Raw) == next.signer
	}
	if next.signer == l.signer {
		// The same list again, or a list that says nothing about its
		// successor's signer, which is what every list so far does. One
		// that names others has retired this one.
		if next.Sequence == l.Sequence || len(l.NextSigners) == 0 || announced {
			return nil
		}
		return refuse("is no longer named by the list in use")
	}
	switch {
	case !announced:
		return refuse("is not a pinned Trusted List signer and the list in use did not announce it")
	case next.Sequence <= l.Sequence:
		return refuse("was announced for the next list, and this one is not newer")
	case l.NextUpdate.IsZero() || next.IssuedAt.After(l.NextUpdate):
		// Asked of the day the new list was issued and not of today, so
		// that a computer that was off for a year gives the same answer.
		return refuse("was announced by a list that was no longer in force when this one was issued")
	}
	return nil
}

// accept verifies and reads one list. prev is the list in use, already
// accepted, or nil where only the pinned certificates count. eu is the
// EU's list as prev verified it, or nil where it has not been asked.
func accept(prev *List, eu *euList, raw []byte, now time.Time) (*List, error) {
	signer, err := verifySignature(raw, func(fp string) bool { return PinnedSigners[fp] || prev.names(fp) || eu.names(fp) })
	if err != nil {
		return nil, err
	}
	list, err := Parse(raw)
	if err != nil {
		return nil, err
	}
	list.signer = fingerprint(signer.Raw)
	if prev != nil {
		list.euSequence = prev.euSequence
	}
	if !PinnedSigners[list.signer] {
		if err := prev.vouchesFor(signer, list, now); err != nil {
			if !eu.names(list.signer) {
				return nil, err
			}
			if err := eu.vouchesFor(prev, signer, list, now); err != nil {
				return nil, err
			}
			list.euSequence = eu.sequence
		}
	}
	return list, nil
}

// The lists that prove a signer that is not pinned. The cache holds one
// list, and one signed by an announced certificate cannot be verified on
// its own at the next start. So the list that announced it and the first
// one it signed are kept beside the cache, with the EU's list where that is
// what named it, and are verified again every time: nothing on disk is
// believed, only signatures.
func signersDir(cachePath string) string { return cachePath + ".signers" }

func keepProof(cachePath string, lists map[int][]byte) error {
	for sequence, raw := range lists {
		if err := writeCacheAtomically(filepath.Join(signersDir(cachePath), fmt.Sprintf("%06d.xml", sequence)), raw); err != nil {
			return err
		}
	}
	return nil
}

// euProof is where the EU list that named the signer of a kept list is.
func euProof(cachePath string, sequence int) string {
	return filepath.Join(signersDir(cachePath), fmt.Sprintf("%06d.eu", sequence))
}

// proven walks the kept lists from the oldest, each accepted by the one
// before it, and returns the last that holds. A file that does not hold
// is passed over, and then proves nothing.
func proven(cachePath string) *List {
	names, _ := filepath.Glob(filepath.Join(signersDir(cachePath), "*.xml"))
	sort.Strings(names)
	var last *List
	for _, name := range names {
		raw, err := os.ReadFile(name)
		if err != nil {
			continue
		}
		var eu *euList
		if kept, err := os.ReadFile(strings.TrimSuffix(name, ".xml") + ".eu"); err == nil {
			if eu, err = last.readEUList(kept, time.Time{}); err != nil {
				slog.Warn("tsl: a kept EU list proves nothing", "file", filepath.Base(name), "error", err)
			}
		}
		list, err := accept(last, eu, raw, time.Time{})
		if err != nil || (last != nil && list.Sequence <= last.Sequence) {
			slog.Warn("tsl: a kept list proves nothing and is passed over", "file", filepath.Base(name), "error", err)
			continue
		}
		last = list
	}
	return last
}

// SignerCertificate is the certificate a list says it is signed with. It
// proves nothing by itself; Verify and a Store do. It is for telling a
// person when a signer that was already accepted will expire.
func SignerCertificate(raw []byte) (*x509.Certificate, error) {
	return verifySignature(raw, func(string) bool { return true })
}
