package pdf

import (
	"os"
	"testing"
)

// A hybrid file's table calls the objects kept in object streams free, and
// its /XRefStm says where they are. Read table first and nothing else, the
// page's font is missing and its text is not drawn (found by the document
// viewer, D-554). The file has been signed three times since, so the hybrid
// section is reached through /Prev, as it is in practice.
func TestTheObjectsAHybridTableHidesAreFound(t *testing.T) {
	data, err := os.ReadFile("../../../testdata/pdfs/made-up/hibrid.pdf")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	font, ok := doc.ResolveDict(Reference{Num: 4})
	if !ok || font.GetName(Name("Type")) != "Font" {
		t.Fatalf("object 4 is %v, want the font the object stream holds", doc.Get(4))
	}
}

// And the other way round: an object a newer revision deleted stays deleted,
// whatever an older hybrid section says about it.
func TestAnObjectDeletedLaterStaysDeleted(t *testing.T) {
	entries := map[int]xrefEntry{4: {typ: xrefFree}}
	mergeEntries(entries, map[int]xrefEntry{4: {typ: xrefInStream, offset: 6}})
	if entries[4].typ != xrefFree {
		t.Fatal("an older section brought a deleted object back")
	}
}
