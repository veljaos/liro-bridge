package verify

import (
	"crypto"
	"encoding/asn1"
	"testing"
)

// The digests a timestamp may be made with (D65), and one that it may not.
func TestTimestampImprintAlgorithms(t *testing.T) {
	covered := []byte("signature value")
	for arc, h := range map[int]crypto.Hash{1: crypto.SHA256, 2: crypto.SHA384, 3: crypto.SHA512, 4: 0} {
		oid, err := asn1.Marshal(asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, arc})
		if err != nil {
			t.Fatal(err)
		}
		name, got := imprintOf(oid, covered)
		if h == 0 {
			if got != nil {
				t.Errorf("SHA-224 was accepted as %s", name)
			}
			continue
		}
		w := h.New()
		w.Write(covered)
		if want := w.Sum(nil); string(got) != string(want) || name != h.String() {
			t.Errorf("%v: got %s %x", h, name, got)
		}
	}
	sha1, _ := asn1.Marshal(asn1.ObjectIdentifier{1, 3, 14, 3, 2, 26})
	if _, got := imprintOf(sha1, covered); got != nil {
		t.Error("SHA-1 was accepted")
	}
}
