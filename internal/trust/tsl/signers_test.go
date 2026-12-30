package tsl

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/veljaos/liro-bridge/internal/trust/tsl/c14n"
)

// The lists here are made up and really signed, in the shape of the
// Ministry's: the same algorithms, the same transforms, the pointers in
// the same place. The first signer is pinned for the length of a test.

type testSigner struct {
	key  *rsa.PrivateKey
	cert *x509.Certificate
}

// testKeys keeps one key for each name: making them is most of the time
// these tests take, and the certificates differ whatever the key.
var testKeys = map[string]*rsa.PrivateKey{}

func day(year int, month time.Month, d int) time.Time {
	return time.Date(year, month, d, 0, 0, 0, 0, time.UTC)
}

func newSigner(t *testing.T, name string, from, to time.Time) testSigner {
	t.Helper()
	key := testKeys[name]
	if key == nil {
		var err error
		if key, err = rsa.GenerateKey(rand.Reader, 2048); err != nil {
			t.Fatal(err)
		}
		testKeys[name] = key
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: name}, NotBefore: from, NotAfter: to}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return testSigner{key, cert}
}

type testList struct {
	sequence     int
	issued, next time.Time
	announces    []testSigner
	pointsTo     string // the pointer's address; this list's own when empty
	signer       testSigner
	signWith     *rsa.PrivateKey // another key than the certificate's, to forge
	eu           []testSigner    // who it says signs the EU's lists
}

func b64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

// pointer is one OtherTSLPointer. territory is left out when empty, as the
// Ministry's own pointers may do; the EU's say whose list each is.
func pointer(at, territory string, signers []testSigner) string {
	certs := ""
	for _, a := range signers {
		certs += "<ServiceDigitalIdentity><DigitalId><X509Certificate>" + b64(a.cert.Raw) + "</X509Certificate></DigitalId></ServiceDigitalIdentity>"
	}
	if territory != "" {
		territory = "<AdditionalInformation><OtherInformation><SchemeTerritory>" + territory + "</SchemeTerritory></OtherInformation></AdditionalInformation>"
	}
	return "<OtherTSLPointer><ServiceDigitalIdentities>" + certs + "</ServiceDigitalIdentities><TSLLocation>" + at + "</TSLLocation>" + territory + "</OtherTSLPointer>"
}

func (l testList) xml(t *testing.T) []byte {
	t.Helper()
	at := l.pointsTo
	if at == "" {
		at = DefaultURL
	}
	pointers := ""
	if len(l.announces) > 0 {
		pointers += pointer(at, "", l.announces)
	}
	if len(l.eu) > 0 {
		pointers += pointer(euSignersFor, "EU", l.eu)
	}
	if pointers != "" {
		pointers = "<PointersToOtherTSL>" + pointers + "</PointersToOtherTSL>"
	}
	return signedList(t, l.sequence, pointers, l.issued, l.next, l.signer, l.signWith)
}

// signedList is a whole list, signed as the real ones are. key is the
// signer's own unless one is given.
func signedList(t *testing.T, sequence int, scheme string, issued, nextUpdate time.Time, signer testSigner, key *rsa.PrivateKey) []byte {
	t.Helper()
	next := ""
	if !nextUpdate.IsZero() {
		next = "<NextUpdate><dateTime>" + nextUpdate.Format(time.RFC3339) + "</dateTime></NextUpdate>"
	}
	doc := fmt.Sprintf(`<TrustServiceStatusList xmlns="http://uri.etsi.org/02231/v2#"><SchemeInformation><TSLSequenceNumber>%d</TSLSequenceNumber>%s<ListIssueDateTime>%s</ListIssueDateTime>%s</SchemeInformation>`+
		`<ds:Signature xmlns:ds="%s"><ds:SignedInfo><ds:CanonicalizationMethod Algorithm="%s"></ds:CanonicalizationMethod><ds:SignatureMethod Algorithm="%s"></ds:SignatureMethod>`+
		`<ds:Reference URI=""><ds:Transforms><ds:Transform Algorithm="%s"></ds:Transform><ds:Transform Algorithm="%s"></ds:Transform></ds:Transforms><ds:DigestMethod Algorithm="%s"></ds:DigestMethod><ds:DigestValue>DIGEST</ds:DigestValue></ds:Reference></ds:SignedInfo>`+
		`<ds:SignatureValue>VALUE</ds:SignatureValue><ds:KeyInfo><ds:X509Data><ds:X509Certificate>%s</ds:X509Certificate></ds:X509Data></ds:KeyInfo></ds:Signature></TrustServiceStatusList>`,
		sequence, scheme, issued.Format(time.RFC3339), next, dsigNS, exclusiveC14NAlgorithm, sigAlgoRSASHA512, envelopedSigTransform, exclusiveC14NAlgorithm, digestAlgoSHA512, b64(signer.cert.Raw))

	parse := func() (root, sig *c14n.Node) {
		root, err := c14n.Parse(strings.NewReader(doc))
		if err != nil {
			t.Fatal(err)
		}
		return root, c14n.Find(root, dsigNS, "Signature")
	}
	root, sig := parse()
	doc = strings.Replace(doc, "DIGEST", b64(digest(crypto.SHA512, c14n.Canonicalize(root, func(n *c14n.Node) bool { return n == sig }))), 1)
	_, sig = parse()
	if key == nil {
		key = signer.key
	}
	value, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA512, digest(crypto.SHA512, c14n.Canonicalize(child(sig, dsigNS, "SignedInfo"), nil)))
	if err != nil {
		t.Fatal(err)
	}
	return []byte(strings.Replace(doc, "VALUE", b64(value), 1))
}

// signerWorld is a store that already holds list 100, signed by a pinned
// certificate, on a machine of its own.
type signerWorld struct {
	pinned, next, spare, stranger testSigner
	cache                         string
	served                        []byte
	now                           time.Time

	// The EU's side (eulist_test.go): what its address answers, and how
	// often it was asked. Nothing served there is no answer.
	euServed []byte
	euAsked  int
}

func newSignerWorld(t *testing.T) *signerWorld {
	w := &signerWorld{
		pinned:   newSigner(t, "Pinned", day(2027, 1, 1), day(2030, 1, 1)),
		next:     newSigner(t, "Next", day(2028, 1, 1), day(2031, 1, 1)),
		spare:    newSigner(t, "Spare", day(2028, 1, 1), day(2031, 6, 1)),
		stranger: newSigner(t, "Stranger", day(2028, 1, 1), day(2031, 1, 1)),
		cache:    filepath.Join(t.TempDir(), "tsl-cache.xml"),
		now:      day(2028, 3, 1),
	}
	fp := fingerprint(w.pinned.cert.Raw)
	PinnedSigners[fp] = true
	t.Cleanup(func() { delete(PinnedSigners, fp) })
	return w
}

// first is list 100: signed by the pinned certificate, in force to
// 2028-06-01, announcing whatever it is given.
func (w *signerWorld) first(announces ...testSigner) testList {
	return testList{sequence: 100, issued: day(2028, 1, 10), next: day(2028, 6, 1), signer: w.pinned, announces: announces}
}

// start is the program starting: a new store over the same files.
func (w *signerWorld) start(t *testing.T) *FileStore {
	t.Helper()
	s, err := NewFileStore(w.cache, DefaultURL, func(_ context.Context, url string) ([]byte, error) {
		if url != EUListURL {
			return w.served, nil
		}
		w.euAsked++
		if w.euServed == nil {
			return nil, errors.New("no answer")
		}
		return w.euServed, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return w.now }
	return s
}

// holds serves one list to a fresh start and requires it to be taken.
func (w *signerWorld) holds(t *testing.T, l testList) {
	t.Helper()
	w.served = l.xml(t)
	s := w.start(t)
	if err := s.Refresh(context.Background()); err != nil {
		t.Fatalf("list %d was refused: %v", l.sequence, err)
	}
	if _, p, _ := s.Current(context.Background()); p.Sequence != l.sequence || p.Refused {
		t.Fatalf("after list %d the store holds %+v", l.sequence, p)
	}
}

// refuses serves one list and requires that nothing changed but the word
// that it was refused, now and after a restart.
func (w *signerWorld) refuses(t *testing.T, raw []byte, want error, why string) {
	t.Helper()
	before := w.start(t).provenance.Sequence
	w.served = raw
	s := w.start(t)
	err := s.Refresh(context.Background())
	if !errors.Is(err, want) || !strings.Contains(err.Error(), why) {
		t.Fatalf("Refresh = %v, want %v saying %q", err, want, why)
	}
	_, p, _ := s.Current(context.Background())
	if p.Sequence != before || !p.Refused || !p.Outdated(w.now) {
		t.Errorf("after the refusal the store says %+v, want list %d and Refused", p, before)
	}
	if got := w.start(t).provenance; got.Sequence != before {
		t.Errorf("after a restart the store holds list %d, want %d", got.Sequence, before)
	}
}

func TestAnAnnouncedSignerIsAccepted(t *testing.T) {
	w := newSignerWorld(t)
	w.holds(t, w.first(w.next, w.spare))
	second := testList{sequence: 101, issued: day(2028, 2, 1), next: day(2028, 8, 1), signer: w.next}
	w.holds(t, second)

	// After a restart with no network the new list is still the one in
	// use: its proof is on disk, and is verified and not believed.
	if p := w.start(t).provenance; p.Sequence != 101 || p.Source != SourceCache {
		t.Fatalf("after a restart the store holds %+v, want list 101 from the cache", p)
	}
	// The same list every day is not a refusal, and the lists that follow
	// it are taken though it named nobody, as the Ministry's do not.
	w.holds(t, second)
	w.holds(t, testList{sequence: 102, issued: day(2028, 7, 20), next: day(2029, 1, 20), signer: w.next, announces: []testSigner{w.spare}})
	w.now = day(2029, 1, 10)
	w.holds(t, testList{sequence: 104, issued: day(2029, 1, 5), next: day(2029, 7, 5), signer: w.spare})
	if p := w.start(t).provenance; p.Sequence != 104 {
		t.Fatalf("after two changes of signer and a restart the store holds list %d, want 104", p.Sequence)
	}
}

func TestAnUnannouncedSignerIsRefused(t *testing.T) {
	w := newSignerWorld(t)
	w.holds(t, w.first(w.next))
	unannounced := testList{sequence: 101, issued: day(2028, 2, 1), next: day(2028, 8, 1), signer: w.stranger}
	w.refuses(t, unannounced.xml(t), ErrSignatureInvalid, "not a pinned")

	t.Run("the new list announcing its own signer", func(t *testing.T) {
		unannounced.announces = []testSigner{w.stranger}
		w.refuses(t, unannounced.xml(t), ErrSignatureInvalid, "not a pinned")
	})
	t.Run("announced for somebody else's list", func(t *testing.T) {
		w := newSignerWorld(t)
		l := w.first(w.next)
		l.pointsTo = "https://ec.europa.eu/tools/lotl/eu-lotl.xml"
		w.holds(t, l)
		w.refuses(t, testList{sequence: 101, issued: day(2028, 2, 1), next: day(2028, 8, 1), signer: w.next}.xml(t), ErrSignatureInvalid, "not a pinned")
	})
	t.Run("announced only by a list that was itself refused", func(t *testing.T) {
		w := newSignerWorld(t)
		w.holds(t, w.first())
		w.refuses(t, testList{sequence: 101, issued: day(2028, 2, 1), next: day(2028, 8, 1), signer: w.stranger, announces: []testSigner{w.next}}.xml(t), ErrSignatureInvalid, "not a pinned")
		w.refuses(t, testList{sequence: 102, issued: day(2028, 2, 2), next: day(2028, 8, 1), signer: w.next}.xml(t), ErrSignatureInvalid, "not a pinned")
	})
	t.Run("a signer the list in use has retired", func(t *testing.T) {
		w := newSignerWorld(t)
		w.holds(t, w.first(w.next))
		w.holds(t, testList{sequence: 101, issued: day(2028, 2, 1), next: day(2028, 8, 1), signer: w.next, announces: []testSigner{w.spare}})
		w.refuses(t, testList{sequence: 102, issued: day(2028, 2, 20), next: day(2028, 8, 1), signer: w.next}.xml(t), ErrSignatureInvalid, "no longer named")
	})
}

func TestAForgedListIsRefused(t *testing.T) {
	w := newSignerWorld(t)
	w.holds(t, w.first(w.next))

	// The announced certificate shown, another key used.
	forged := testList{sequence: 101, issued: day(2028, 2, 1), next: day(2028, 8, 1), signer: w.next, signWith: w.stranger.key}
	w.refuses(t, forged.xml(t), ErrSignatureInvalid, "did not verify")

	// A good list from the announced signer, altered after signing.
	good := testList{sequence: 101, issued: day(2028, 2, 1), next: day(2028, 8, 1), signer: w.next}.xml(t)
	w.refuses(t, bytes.Replace(good, []byte(">101<"), []byte(">201<"), 1), ErrSignatureInvalid, "digest does not match")

	// An announcement written into a list that was signed without it.
	named := testList{sequence: 100, issued: day(2028, 1, 10), next: day(2028, 6, 1), signer: w.pinned, announces: []testSigner{w.stranger}}.xml(t)
	from, to := bytes.Index(named, []byte("<PointersToOtherTSL>")), bytes.Index(named, []byte("<ListIssueDateTime>"))
	plain := testList{sequence: 102, issued: day(2028, 2, 1), next: day(2028, 8, 1), signer: w.pinned}.xml(t)
	w.refuses(t, bytes.Replace(plain, []byte("<ListIssueDateTime>"), append(append([]byte{}, named[from:to]...), "<ListIssueDateTime>"...), 1), ErrSignatureInvalid, "digest does not match")

	// Control: the good one is taken.
	w.served = good
	if err := w.start(t).Refresh(context.Background()); err != nil {
		t.Fatalf("the list the forgeries were made from was refused: %v", err)
	}
}

func TestAnExpiredSignerOrAnnouncementIsRefused(t *testing.T) {
	t.Run("the certificate had expired when the list was issued", func(t *testing.T) {
		w := newSignerWorld(t)
		old := newSigner(t, "Old", day(2026, 1, 1), day(2028, 1, 31))
		w.holds(t, w.first(old))
		w.refuses(t, testList{sequence: 101, issued: day(2028, 2, 1), next: day(2028, 8, 1), signer: old}.xml(t), ErrSignatureInvalid, "not valid on the day")
	})
	t.Run("the certificate has expired since, and the date is written back", func(t *testing.T) {
		w := newSignerWorld(t)
		old := newSigner(t, "Old", day(2026, 1, 1), day(2028, 1, 31))
		w.holds(t, w.first(old))
		w.refuses(t, testList{sequence: 101, issued: day(2028, 1, 20), next: day(2028, 8, 1), signer: old}.xml(t), ErrSignatureInvalid, "has expired")
	})
	t.Run("the certificate was not valid yet", func(t *testing.T) {
		w := newSignerWorld(t)
		early := newSigner(t, "Early", day(2028, 5, 1), day(2031, 1, 1))
		w.holds(t, w.first(early))
		w.refuses(t, testList{sequence: 101, issued: day(2028, 2, 1), next: day(2028, 8, 1), signer: early}.xml(t), ErrSignatureInvalid, "not valid on the day")
	})
	t.Run("the announcing list was no longer in force", func(t *testing.T) {
		w := newSignerWorld(t)
		w.holds(t, w.first(w.next))
		w.now = day(2028, 9, 1)
		w.refuses(t, testList{sequence: 103, issued: day(2028, 6, 2), next: day(2028, 12, 1), signer: w.next}.xml(t), ErrSignatureInvalid, "no longer in force")
	})
	t.Run("the announcing list gave no date", func(t *testing.T) {
		w := newSignerWorld(t)
		l := w.first(w.next)
		l.next = time.Time{}
		w.holds(t, l)
		w.refuses(t, testList{sequence: 101, issued: day(2028, 2, 1), next: day(2028, 8, 1), signer: w.next}.xml(t), ErrSignatureInvalid, "no longer in force")
	})
	t.Run("a computer that was off meanwhile takes a list issued in time", func(t *testing.T) {
		w := newSignerWorld(t)
		w.holds(t, w.first(w.next))
		w.now = day(2029, 6, 1)
		w.holds(t, testList{sequence: 101, issued: day(2028, 2, 1), next: day(2028, 8, 1), signer: w.next})
		// Its own date has passed, and that is said.
		if p := w.start(t).provenance; p.Sequence != 101 || !p.Outdated(w.now) || p.Outdated(day(2028, 7, 1)) {
			t.Errorf("the store holds %+v; it is past its date in 2029 and was not in July 2028", p)
		}
	})
}

func TestAReplayedListIsRefused(t *testing.T) {
	w := newSignerWorld(t)
	zero := testList{sequence: 99, issued: day(2027, 12, 1), next: day(2028, 5, 1), signer: w.pinned, announces: []testSigner{w.stranger}}
	w.holds(t, w.first(w.next))
	w.holds(t, testList{sequence: 101, issued: day(2028, 2, 1), next: day(2028, 8, 1), signer: w.next})

	// The older list is good, and pinned. It must not come back, and what
	// it announced must not count.
	w.refuses(t, zero.xml(t), ErrRollback, "backwards")
	w.refuses(t, testList{sequence: 102, issued: day(2028, 2, 10), next: day(2028, 8, 1), signer: w.stranger}.xml(t), ErrSignatureInvalid, "not a pinned")

	t.Run("an announced signer for a number not newer", func(t *testing.T) {
		w := newSignerWorld(t)
		w.holds(t, w.first(w.next))
		for _, sequence := range []int{100, 98} {
			w.refuses(t, testList{sequence: sequence, issued: day(2028, 2, 1), next: day(2028, 8, 1), signer: w.next}.xml(t), ErrSignatureInvalid, "not newer")
		}
	})
}

// TestNothingOnDiskIsBelieved: somebody who can write the program's files
// but has no key cannot make it take a signer.
func TestNothingOnDiskIsBelieved(t *testing.T) {
	w := newSignerWorld(t)
	w.holds(t, w.first(w.next))
	w.holds(t, testList{sequence: 101, issued: day(2028, 2, 1), next: day(2028, 8, 1), signer: w.next})

	proof := filepath.Join(signersDir(w.cache), "000100.xml")
	raw, err := os.ReadFile(proof)
	if err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string][]byte{
		"altered": bytes.Replace(raw, []byte(">100<"), []byte(">090<"), 1),
		"signed by a stranger": testList{sequence: 100, issued: day(2028, 1, 10), next: day(2028, 6, 1),
			signer: w.stranger, announces: []testSigner{w.next}}.xml(t),
		"empty": nil,
	} {
		if err := os.WriteFile(proof, bad, 0o600); err != nil {
			t.Fatal(err)
		}
		if p := w.start(t).provenance; p.Source != SourceEmbedded {
			t.Errorf("with the proof %s the store holds %+v, want the bundled list", name, p)
		}
	}
	if err := os.WriteFile(proof, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if p := w.start(t).provenance; p.Sequence != 101 {
		t.Errorf("control: with the proof as it was the store holds list %d, want 101", p.Sequence)
	}
}

// TestTheRealListsAnnounceNobody says what the Ministry does today: the
// rule above is ready for a list that follows article 15, and the one
// bundled here does not name its own signers. It also proves the EU's
// signers in it are not taken for them.
func TestTheRealListsAnnounceNobody(t *testing.T) {
	list, err := accept(nil, nil, seedXML, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(seedXML, []byte("OtherTSLPointer")) {
		t.Fatal("the bundled list has no pointers at all, so this test proves nothing")
	}
	if n := len(list.NextSigners); n != 0 {
		t.Errorf("the bundled list announces %d signers; that is new, and docs/decisions.md D-538 should say so", n)
	}
	if want := time.Date(2027, 6, 21, 0, 0, 0, 0, time.UTC); !list.NextUpdate.Equal(want) {
		t.Errorf("NextUpdate = %v, want %v", list.NextUpdate, want)
	}
}

func TestAListOlderThanTheBundledOneIsNotUsed(t *testing.T) {
	w := newSignerWorld(t)
	old := testList{sequence: seedSequence - 1, issued: day(2028, 1, 1), next: day(2028, 6, 1), signer: w.pinned}
	if err := os.WriteFile(w.cache, old.xml(t), 0o600); err != nil {
		t.Fatal(err)
	}
	if p := w.start(t).provenance; p.Source != SourceEmbedded || p.Sequence != seedSequence {
		t.Errorf("a program newer than its cache holds %+v, want the bundled list", p)
	}
}

func TestANetworkFailureIsNotARefusal(t *testing.T) {
	s, err := NewFileStore(filepath.Join(t.TempDir(), "c.xml"), DefaultURL, fixedFetcher(nil, errors.New("no network")))
	if err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return day(2027, 1, 1) }
	_ = s.Refresh(context.Background())
	if _, p, _ := s.Current(context.Background()); p.Refused || p.Outdated(day(2027, 1, 1)) || !p.Outdated(day(2027, 7, 1)) {
		t.Errorf("without a network the store says %+v; the list is good until June 2027 and nothing was refused", p)
	}
}
