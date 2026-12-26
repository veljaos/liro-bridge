package audit

import (
	"bytes"
	"testing"
)

// Every entry on every disk was written without this field, so an entry
// without it is hashed as it always was; with it, the word is part of what
// the chain protects, and is not to be confused with a backend's.
func TestTheTimestampsAuthorityIsHashedAndOldEntriesAreUnchanged(t *testing.T) {
	old := base()
	old.Backend, old.Module = "pkcs11", "x.dll"
	before := old.CanonicalBytes()
	with := old
	with.TimestampTrust = "qualified"
	after := with.CanonicalBytes()
	if !bytes.HasPrefix(after, before) || after[len(before)] != timestampTrustMarker {
		t.Fatal("the field is not appended behind its own marker, so an entry from before it would no longer verify")
	}
	altered := with
	altered.TimestampTrust = "not-qualified"
	if bytes.Equal(altered.ComputeHash(), with.ComputeHash()) {
		t.Fatal("the word can be changed without breaking the chain")
	}
}

func TestTheTimestampsAuthoritySurvivesTheDisk(t *testing.T) {
	s := newTestStore(t)
	e := base()
	e.PrevHash = nil
	e.TimestampTrust = "not-qualified"
	if _, err := s.Append(e); err != nil {
		t.Fatal(err)
	}
	all, err := s.All()
	if err != nil || len(all) != 1 || all[0].TimestampTrust != "not-qualified" {
		t.Fatalf("read back %+v, %v", all, err)
	}
	if _, err := s.Verify(); err != nil {
		t.Fatalf("the chain does not verify: %v", err)
	}
}
