package tsl

import (
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The second rule (eulist.go), held to what signers_test.go holds the first
// to. Every refusal here is made from the accepted case by changing one
// thing, and is required to give that thing as its reason.

// euTestList is the EU's list of third countries' lists.
type euTestList struct {
	sequence     int
	territory    string // whose list it is; EU when empty
	issued, next time.Time
	at, of       string // the pointer's address and country; Serbia's when empty
	names        []testSigner
	signer       testSigner
	forge        *testSigner // whose key it is really signed with
}

func (l euTestList) xml(t *testing.T) []byte {
	t.Helper()
	or := func(s, d string) string {
		if s == "" {
			return d
		}
		return s
	}
	scheme := "<SchemeTerritory>" + or(l.territory, "EU") + "</SchemeTerritory><PointersToOtherTSL>" +
		pointer(or(l.at, serbiaInEUList), or(l.of, "RS"), l.names) + "</PointersToOtherTSL>"
	if l.forge != nil {
		return signedList(t, l.sequence, scheme, l.issued, l.next, l.signer, l.forge.key)
	}
	return signedList(t, l.sequence, scheme, l.issued, l.next, l.signer, nil)
}

// euWorld is a store holding list 100, which names one EU signer and
// announces nobody, as the Ministry's lists do; the EU's list naming the
// next Serbian signer; and the list that one has signed.
type euWorld struct {
	*signerWorld
	brussels testSigner
	eu       euTestList
	list     testList
}

func newEUWorld(t *testing.T) *euWorld {
	t.Helper()
	w := &euWorld{signerWorld: newSignerWorld(t), brussels: newSigner(t, "Brussels", day(2027, 1, 1), day(2030, 1, 1))}
	first := w.first()
	first.eu = []testSigner{w.brussels}
	w.holds(t, first)
	w.eu = euTestList{sequence: 20, issued: day(2028, 2, 5), next: day(2028, 8, 5), names: []testSigner{w.next, w.spare}, signer: w.brussels}
	w.list = testList{sequence: 101, issued: day(2028, 2, 1), next: day(2028, 8, 1), signer: w.next, eu: []testSigner{w.brussels}}
	return w
}

func TestASignerTheEUNamesIsAccepted(t *testing.T) {
	w := newEUWorld(t)
	w.euServed = w.eu.xml(t)
	w.holds(t, w.list)
	if w.euAsked != 1 {
		t.Errorf("the EU was asked %d times, want 1", w.euAsked)
	}

	// After a restart with no network the proof on disk is verified again,
	// and holds. The EU is not asked at a start, nor for a signer that has
	// been accepted once.
	w.euServed = nil
	if p := w.start(t).provenance; p.Sequence != 101 || p.Source != SourceCache {
		t.Fatalf("after a restart the store holds %+v, want list 101 from the cache", p)
	}
	w.holds(t, w.list)
	w.holds(t, testList{sequence: 102, issued: day(2028, 2, 20), next: day(2028, 8, 20), signer: w.next, eu: []testSigner{w.brussels}})
	if w.euAsked != 1 {
		t.Errorf("the EU was asked %d times in all, want 1", w.euAsked)
	}

	// The next change, on the word of a list accepted this way.
	w.eu.sequence, w.eu.issued = 21, day(2028, 2, 25)
	w.euServed = w.eu.xml(t)
	w.holds(t, testList{sequence: 103, issued: day(2028, 2, 26), next: day(2028, 8, 26), signer: w.spare})
	if p := w.start(t).provenance; p.Sequence != 103 {
		t.Fatalf("after two changes and a restart the store holds list %d, want 103", p.Sequence)
	}
}

// TestTheEUIsAskedOnlyWhenItHasToBe: a request to another address is made
// for one reason only.
func TestTheEUIsAskedOnlyWhenItHasToBe(t *testing.T) {
	w := newEUWorld(t)
	w.euServed = w.eu.xml(t)
	altered := bytes.Replace(w.list.xml(t), []byte(">101<"), []byte(">201<"), 1)
	forged := w.list
	forged.signWith = w.stranger.key
	old := w.list
	old.sequence = 100
	for name, raw := range map[string][]byte{
		"the same list again":           w.served,
		"a newer list, pinned signer":   nil, // below
		"a page instead of a list":      []byte("<html>maintenance</html>"),
		"altered after it was signed":   altered,
		"signed with another key":       forged.xml(t),
		"a new signer, but not a newer": old.xml(t),
	} {
		if raw == nil {
			raw = testList{sequence: 101, issued: day(2028, 2, 1), next: day(2028, 8, 1), signer: w.pinned, eu: []testSigner{w.brussels}}.xml(t)
		}
		w.served = raw
		_ = w.start(t).Refresh(context.Background())
		if w.euAsked != 0 {
			t.Fatalf("%s: the EU was asked", name)
		}
	}
	t.Run("an announced signer", func(t *testing.T) {
		w := newSignerWorld(t)
		l := w.first(w.next)
		l.eu = []testSigner{newSigner(t, "Brussels", day(2027, 1, 1), day(2030, 1, 1))}
		w.holds(t, l)
		w.holds(t, testList{sequence: 101, issued: day(2028, 2, 1), next: day(2028, 8, 1), signer: w.next})
		if w.euAsked != 0 {
			t.Error("the list in use had announced the signer, and the EU was asked all the same")
		}
	})
}

func TestASignerTheEUDoesNotVouchForIsRefused(t *testing.T) {
	old := func(w *euWorld, t *testing.T) testSigner {
		return newSigner(t, "Old", day(2026, 1, 1), day(2028, 2, 10))
	}
	for name, tc := range map[string]struct {
		change func(t *testing.T, w *euWorld)
		why    string
	}{
		"the EU does not answer":          {func(_ *testing.T, w *euWorld) { w.eu.sequence = 0 }, "not a pinned"},
		"unannounced: another is named":   {func(_ *testing.T, w *euWorld) { w.eu.names = []testSigner{w.spare} }, "not a pinned"},
		"named for another country":       {func(_ *testing.T, w *euWorld) { w.eu.of = "ME" }, "not a pinned"},
		"named for another address":       {func(_ *testing.T, w *euWorld) { w.eu.at = "https://tl.gov.me/ME_TL.xml" }, "not a pinned"},
		"another country's list":          {func(_ *testing.T, w *euWorld) { w.eu.territory = "RS" }, "not a pinned"},
		"signed by nobody ours names":     {func(_ *testing.T, w *euWorld) { w.eu.signer = w.stranger }, "not a pinned"},
		"signed by the new signer itself": {func(_ *testing.T, w *euWorld) { w.eu.signer = w.next }, "not a pinned"},
		"signed by the pinned Serbian":    {func(_ *testing.T, w *euWorld) { w.eu.signer = w.pinned }, "not a pinned"},
		"forged with another key":         {func(_ *testing.T, w *euWorld) { w.eu.forge = &w.stranger }, "not a pinned"},
		"older than the one verified by hand": {func(_ *testing.T, w *euWorld) {
			w.eu.sequence = oldestEUList - 1
		}, "not a pinned"},
		"past its own date": {func(_ *testing.T, w *euWorld) { w.now = day(2028, 8, 6) }, "not a pinned"},
		"without a date":    {func(_ *testing.T, w *euWorld) { w.eu.next = time.Time{} }, "not a pinned"},
		"issued after ours stopped being in force": {func(_ *testing.T, w *euWorld) {
			w.eu.issued, w.now = day(2028, 6, 2), day(2028, 6, 3)
		}, "not a pinned"},
		"the new list issued after the EU's stopped": {func(_ *testing.T, w *euWorld) {
			w.eu.next, w.list.issued = day(2028, 3, 2), day(2028, 3, 3)
		}, "no longer in force when this list was issued"},
		"the new signer expired when it signed": {func(t *testing.T, w *euWorld) {
			w.list.signer = old(w, t)
			w.eu.names, w.list.issued = []testSigner{w.list.signer}, day(2028, 2, 11)
		}, "not valid on the day"},
		"the new signer expired since": {func(t *testing.T, w *euWorld) {
			w.list.signer = old(w, t)
			w.eu.names = []testSigner{w.list.signer}
		}, "has expired"},
		"the new signer not valid yet": {func(t *testing.T, w *euWorld) {
			w.list.signer = newSigner(t, "Early", day(2028, 5, 1), day(2031, 1, 1))
			w.eu.names = []testSigner{w.list.signer}
		}, "not valid on the day"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newEUWorld(t)
			tc.change(t, w)
			if w.eu.sequence != 0 {
				w.euServed = w.eu.xml(t)
			}
			w.refuses(t, w.list.xml(t), ErrSignatureInvalid, tc.why)
			if w.euAsked != 1 {
				t.Errorf("the EU was asked %d times, want 1: another check answered", w.euAsked)
			}
		})
	}

	// Two that need the list in use to be another one.
	t.Run("the EU's signer was not valid", func(t *testing.T) {
		for when, signer := range map[string]testSigner{
			"since":         old(nil, t),
			"not valid yet": newSigner(t, "Early", day(2028, 2, 6), day(2031, 1, 1)),
		} {
			w := newEUWorld(t)
			w.cache = filepath.Join(t.TempDir(), "c.xml")
			w.eu.signer = signer
			first := w.first()
			first.eu = []testSigner{w.eu.signer}
			w.holds(t, first)
			w.euServed = w.eu.xml(t)
			w.refuses(t, w.list.xml(t), ErrSignatureInvalid, "not a pinned")
			if w.euAsked != 1 {
				t.Errorf("%s: the EU was asked %d times, want 1", when, w.euAsked)
			}
		}
	})
	t.Run("the list in use names no EU signer", func(t *testing.T) {
		w := newEUWorld(t)
		w.cache = filepath.Join(t.TempDir(), "c.xml")
		w.holds(t, w.first())
		w.euServed = w.eu.xml(t)
		w.refuses(t, w.list.xml(t), ErrSignatureInvalid, "not a pinned")
	})
	t.Run("only the new list names who signed the EU's", func(t *testing.T) {
		w := newEUWorld(t)
		w.eu.signer, w.list.eu = w.stranger, []testSigner{w.stranger}
		w.euServed = w.eu.xml(t)
		w.refuses(t, w.list.xml(t), ErrSignatureInvalid, "not a pinned")
	})
	t.Run("a signer the list in use has retired", func(t *testing.T) {
		w := newEUWorld(t)
		w.euServed = w.eu.xml(t)
		w.holds(t, w.list)
		w.holds(t, testList{sequence: 102, issued: day(2028, 2, 10), next: day(2028, 8, 1), signer: w.next, announces: []testSigner{w.spare}, eu: []testSigner{w.brussels}})
		w.refuses(t, testList{sequence: 103, issued: day(2028, 2, 20), next: day(2028, 8, 1), signer: w.next}.xml(t), ErrSignatureInvalid, "no longer named")
		if w.euAsked != 1 {
			t.Errorf("the EU was asked %d times, want once, for list 101: it has no say over a signer ours has retired", w.euAsked)
		}
	})

	// Refresh does not ask the EU in these two, so they are put to the rule
	// itself: a file planted beside the cache gets this far.
	t.Run("retired, or not newer, with the EU's word at hand", func(t *testing.T) {
		w := newEUWorld(t)
		current := w.start(t).current
		eu, err := current.readEUList(w.eu.xml(t), w.now)
		if err != nil {
			t.Fatal(err)
		}
		w.list.sequence = 100
		if _, err := accept(current, eu, w.list.xml(t), w.now); err == nil || !strings.Contains(err.Error(), "not newer") {
			t.Errorf("a list with the number of the one in use gave %v", err)
		}
		w.list.sequence, w.list.announces = 101, []testSigner{w.spare}
		if current, err = accept(current, eu, w.list.xml(t), w.now); err != nil {
			t.Fatal(err)
		}
		w.list.sequence, w.list.issued = 102, day(2028, 2, 10)
		if _, err := accept(current, eu, w.list.xml(t), w.now); err == nil || !strings.Contains(err.Error(), "no longer named") {
			t.Errorf("a signer the list in use has retired gave %v", err)
		}
	})
}

func TestAnAlteredEUListIsRefused(t *testing.T) {
	w := newEUWorld(t)
	good := w.eu.xml(t)

	// The name written into a list that was signed without it.
	w.eu.names = []testSigner{w.stranger}
	plain := w.eu.xml(t)
	w.euServed = bytes.Replace(plain, []byte(b64(w.stranger.cert.Raw)), []byte(b64(w.next.cert.Raw)), 1)
	if bytes.Equal(plain, w.euServed) {
		t.Fatal("nothing was altered")
	}
	w.refuses(t, w.list.xml(t), ErrSignatureInvalid, "not a pinned")

	// Its date moved forward.
	w.euServed = bytes.Replace(good, []byte("2028-08-05"), []byte("2029-08-05"), 1)
	w.refuses(t, w.list.xml(t), ErrSignatureInvalid, "not a pinned")

	// Control: the one they were made from is taken.
	w.euServed = good
	w.holds(t, w.list)
}

// TestAnOlderEUListDoesNotComeBack: once list 30 has been used, list 25,
// good and still in force, names nobody.
func TestAnOlderEUListDoesNotComeBack(t *testing.T) {
	w := newEUWorld(t)
	w.eu.sequence = 30
	w.euServed = w.eu.xml(t)
	w.holds(t, w.list)

	replayed := euTestList{sequence: 25, issued: day(2028, 1, 20), next: day(2028, 7, 20), names: []testSigner{w.stranger}, signer: w.brussels}
	w.euServed = replayed.xml(t)
	next := testList{sequence: 102, issued: day(2028, 2, 20), next: day(2028, 8, 1), signer: w.stranger}
	w.refuses(t, next.xml(t), ErrSignatureInvalid, "not a pinned")

	// Control: the same names in a newer one count.
	replayed.sequence = 31
	w.euServed = replayed.xml(t)
	w.holds(t, next)
}

func TestTheEUProofOnDiskIsNotBelieved(t *testing.T) {
	w := newEUWorld(t)
	w.euServed = w.eu.xml(t)
	w.holds(t, w.list)
	proof := euProof(w.cache, 101)
	raw, err := os.ReadFile(proof)
	if err != nil {
		t.Fatal(err)
	}
	byStranger := w.eu
	byStranger.signer = w.stranger
	for name, bad := range map[string][]byte{
		"altered":              bytes.Replace(raw, []byte(">20<"), []byte(">21<"), 1),
		"signed by a stranger": byStranger.xml(t),
		"empty":                nil,
	} {
		if err := os.WriteFile(proof, bad, 0o600); err != nil {
			t.Fatal(err)
		}
		if p := w.start(t).provenance; p.Source != SourceEmbedded {
			t.Errorf("with the EU's list %s the store holds %+v, want the bundled list", name, p)
		}
	}
	if err := os.WriteFile(proof, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if p := w.start(t).provenance; p.Sequence != 101 {
		t.Errorf("control: with the proof as it was the store holds list %d, want 101", p.Sequence)
	}
}

// TestDecember2026 is what this rule is for, with the three real documents:
// a program that holds list 37 and has never heard of the certificates the
// Ministry changed to is served list 38, and asks the EU.
func TestDecember2026(t *testing.T) {
	read := func(name string) []byte {
		t.Helper()
		f, err := os.Open(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		z, err := gzip.NewReader(f)
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(z)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	list37, eu15, list38 := read("TSL-RS-37.xml.gz"), read("ades-lotl-15.xml.gz"), seedXML
	for _, fp := range []string{
		"8ba4e8ba84d152c815bbec39c5c81bdb1987f30a82e743d31a7e8fc240371cc0",
		"36ed13f8421f4755b6eb94ef467d80296f80ab41ae3cb8ff7aa8057f712b94d6",
	} {
		if !PinnedSigners[fp] {
			t.Fatalf("%s is not pinned, so taking it out proves nothing", fp)
		}
		delete(PinnedSigners, fp)
		t.Cleanup(func() { PinnedSigners[fp] = true })
	}
	now := day(2026, 12, 28)
	current, err := accept(nil, nil, list37, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := accept(current, nil, list38, now); err == nil || !strings.Contains(err.Error(), "not a pinned") {
		t.Fatalf("without the EU list 38 gave %v; the premise is that it was refused", err)
	}
	eu, err := current.readEUList(eu15, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(eu.signers) != 2 {
		t.Errorf("the EU's list names %d Serbian signers, want 2", len(eu.signers))
	}
	list, err := accept(current, eu, list38, now)
	if err != nil {
		t.Fatalf("with the EU's list, list 38 was refused: %v", err)
	}
	if list.Sequence != 38 || len(list.EUSigners) == 0 {
		t.Errorf("accepted list %d naming %d EU signers", list.Sequence, len(list.EUSigners))
	}
}
