package tsl

import (
	"crypto/x509"
	"encoding/xml"
	"fmt"
	"strings"
	"time"
)

// The second way in for a new Serbian signer (D-542). The Ministry's own
// lists should announce the next one and have never done it, so when it
// changed its certificates in December 2026 the first rule (signers.go)
// would have had nothing to go by. The European Commission publishes a
// list of the lists of countries outside the EU, and that one names
// Serbia's signers. Its own signers are named in the Serbian list, so the
// chain starts, as before, from a list this program already trusts:
//
//	the list in use names an EU signer
//	  → who signed the EU's list
//	    → which names the new Serbian signer
//	      → who signed the new list.
//
// It is asked only when a newer Serbian list arrives, properly signed, by
// a certificate the first rule does not know.

const (
	// EUListURL is the Commission's list of third countries' lists.
	EUListURL = "https://ec.europa.eu/tools/lotl/mra/ades-lotl.xml"

	// euSignersFor is the address under which a national list names the
	// Commission's signers: that of its list of the EU's own lists, which
	// the same people sign.
	euSignersFor = "https://ec.europa.eu/tools/lotl/eu-lotl.xml"

	// serbiaInEUList is the address the EU's list names Serbia's by. The
	// Ministry publishes the same list there with one more signature.
	serbiaInEUList = "https://www.mit.gov.rs/TrustedList/TSL-RS-EC.xml"

	// oldestEUList is the number of the EU list that was verified by hand
	// for D-538. An older one is a replay.
	oldestEUList = 15

	// euListTimeout bounds the one extra request: a person is waiting for
	// their certificates to be listed.
	euListTimeout = 5 * time.Second
)

// euList is an EU list that has been verified, and what it says of Serbia.
type euList struct {
	raw        []byte
	sequence   int
	nextUpdate time.Time
	signers    map[string]bool // Serbia's, by fingerprint
}

type xmlEUList struct {
	XMLName xml.Name `xml:"TrustServiceStatusList"`
	Scheme  struct {
		SequenceNumber int    `xml:"TSLSequenceNumber"`
		Territory      string `xml:"SchemeTerritory"`
		IssueDateTime  string `xml:"ListIssueDateTime"`
		NextUpdate     string `xml:"NextUpdate>dateTime"`
		Pointers       []struct {
			Location     string   `xml:"TSLLocation"`
			Territory    []string `xml:"AdditionalInformation>OtherInformation>SchemeTerritory"`
			Certificates []string `xml:"ServiceDigitalIdentities>ServiceDigitalIdentity>DigitalId>X509Certificate"`
		} `xml:"PointersToOtherTSL>OtherTSLPointer"`
	} `xml:"SchemeInformation"`
}

// readEUList verifies the EU's list by the signers l names for it. now is
// zero when it is read back from this machine's own disk, as in
// vouchesFor.
func (l *List) readEUList(raw []byte, now time.Time) (*euList, error) {
	refuse := func(format string, a ...any) (*euList, error) {
		return nil, fmt.Errorf("%w: the EU's list "+format, append([]any{ErrSignatureInvalid}, a...)...)
	}
	if l == nil {
		return refuse("was not asked for by any list in use")
	}
	named := map[string]bool{}
	for _, c := range l.EUSigners {
		named[fingerprint(c.Raw)] = true
	}
	signer, err := verifySignature(raw, func(fp string) bool { return named[fp] })
	if err != nil {
		return refuse("does not verify by a signer the list in use names: %v", err)
	}
	var doc xmlEUList
	if err := xml.Unmarshal(raw, &doc); err != nil {
		return refuse("cannot be read: %v", err)
	}
	issued, err := parseTime(strings.TrimSpace(doc.Scheme.IssueDateTime))
	if err != nil {
		return refuse("has no readable date: %v", err)
	}
	next, err := parseTime(strings.TrimSpace(doc.Scheme.NextUpdate))
	if err != nil {
		return refuse("has no readable next-update date: %v", err)
	}
	switch {
	case strings.TrimSpace(doc.Scheme.Territory) != "EU":
		return refuse("is somebody else's: it is for %q", doc.Scheme.Territory)
	case doc.Scheme.SequenceNumber < max(oldestEUList, l.euSequence):
		return refuse("is number %d, older than one already seen", doc.Scheme.SequenceNumber)
	case issued.Before(signer.NotBefore) || issued.After(signer.NotAfter):
		return refuse("was signed with a certificate that was not valid that day")
	case l.NextUpdate.IsZero() || issued.After(l.NextUpdate):
		// As for an announcement in vouchesFor: what a list says of others
		// holds while the list does.
		return refuse("was issued when the list in use, which names its signer, was no longer in force")
	case !now.IsZero() && now.After(signer.NotAfter):
		return refuse("was signed with a certificate that has expired")
	case !now.IsZero() && now.After(next): // and where it gives no date at all
		return refuse("is no longer in force")
	}

	eu := &euList{raw: raw, sequence: doc.Scheme.SequenceNumber, nextUpdate: next, signers: map[string]bool{}}
	for _, p := range doc.Scheme.Pointers {
		if !sameAddress(p.Location, serbiaInEUList) && !isThisList(p.Location) {
			continue
		}
		serbia := false
		for _, territory := range p.Territory {
			serbia = serbia || strings.TrimSpace(territory) == "RS"
		}
		if !serbia {
			continue
		}
		for _, c := range parseCertificates(p.Certificates) {
			eu.signers[fingerprint(c.Raw)] = true
		}
	}
	return eu, nil
}

// names reports whether the EU's list names fp as a Serbian signer.
func (e *euList) names(fp string) bool { return e != nil && e.signers[fp] }

// vouchesFor decides whether the EU's list lets next, which follows l, be
// signed with signer.
func (e *euList) vouchesFor(l *List, signer *x509.Certificate, next *List, now time.Time) error {
	refuse := func(why string) error {
		return fmt.Errorf("%w: signer certificate %s %s", ErrSignatureInvalid, next.signer, why)
	}
	switch {
	case !e.names(next.signer):
		return refuse("is not one the EU's list names for Serbia")
	case next.signer == l.signer:
		// l has just refused its own signer, because it names others now.
		// The Serbian list's word on that is newer than the EU's.
		return refuse("is no longer named by the list in use")
	case next.IssuedAt.Before(signer.NotBefore) || next.IssuedAt.After(signer.NotAfter):
		return refuse("was not valid on the day the list was issued")
	case !now.IsZero() && now.After(signer.NotAfter):
		return refuse("has expired")
	case next.Sequence <= l.Sequence:
		return refuse("is named by the EU's list, and this list is not newer than the one in use")
	case next.IssuedAt.After(e.nextUpdate):
		return refuse("is named by an EU list that was no longer in force when this list was issued")
	}
	return nil
}
