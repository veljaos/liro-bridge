package audit

import (
	"bytes"
	"testing"
)

// An entry without a display server is every entry on every Windows
// machine and every one written before the field: its bytes, and so its
// hash, are what they always were. One with it is stored whole, and
// changing what it says breaks the chain.
func TestTheDisplayServerIsRecordedAndHashed(t *testing.T) {
	old := base()
	e := base()
	e.DisplayServer = "x11"
	if got := e.CanonicalBytes(); !bytes.HasPrefix(got, old.CanonicalBytes()) || got[len(old.CanonicalBytes())] != displayServerMarker {
		t.Fatal("the field is not behind its own marker after the entry as it always was")
	}
	other := e
	other.DisplayServer = "wayland"
	if bytes.Equal(e.ComputeHash(), other.ComputeHash()) {
		t.Error("an Xorg signature hashes like a Wayland one")
	}
	e.Hash = e.ComputeHash()
	back, err := fromJSONEntry(toJSONEntry(e))
	if err != nil {
		t.Fatal(err)
	}
	if back.DisplayServer != "x11" || !bytes.Equal(back.ComputeHash(), e.Hash) {
		t.Errorf("read back as %q, or it no longer hashes to what was written", back.DisplayServer)
	}
}
