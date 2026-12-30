package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A person reads this picture before signing the document, so whatever the
// renderer leaves out has to be said (D-554). Each case is one thing another
// reader would show.

func notesOf(t *testing.T, data []byte) Result {
	t.Helper()
	doc, err := Open(data)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	res, err := doc.RenderPage(1, 1)
	if err != nil {
		t.Fatalf("RenderPage: %v", err)
	}
	return res
}

func TestWhatIsNotInThePictureIsSaid(t *testing.T) {
	a4 := [4]float64{0, 0, 595, 842}
	const text = "BT /F1 12 Tf 60 700 Td (Iznos: 1.200,00) Tj ET"
	for _, tc := range []struct {
		name string
		page testPage
		want bool
	}{
		{"ordinary text", testPage{box: a4, content: text}, false},
		{"a space has no shape and is not missing", testPage{box: a4, content: "BT /F1 12 Tf (a b\\r) Tj ET"}, false},
		{"text in a font that is not there", testPage{box: a4, content: "BT /F9 12 Tf (Iznos) Tj ET"}, true},
		{"a picture that is not there", testPage{box: a4, content: "/Im1 Do"}, true},
		// Codes with nothing that says which letters they are: neither a
		// font program nor a /ToUnicode map.
		{"characters nobody can name", testPage{box: a4, content: "BT /F2 12 Tf <00410042> Tj ET",
			objects: []string{"<</Type /Font /Subtype /Type0 /BaseFont /Nn /Encoding /Identity-H /DescendantFonts [<</Type /Font /Subtype /CIDFontType0 /BaseFont /Nn>>]>>"},
			extra:   " /Resources <</Font <</F2 4 0 R>>>>"}, true},
		{"a link", testPage{box: a4, content: text,
			extra: " /Annots [<</Type /Annot /Subtype /Link /Rect [10 10 90 40] /A <</S /URI /URI (https://example.com)>>>>]"}, false},
		{"a comment with no picture", testPage{box: a4, content: text,
			extra: " /Annots [<</Type /Annot /Subtype /FreeText /Rect [10 10 90 40] /Contents (Ne vazi)>>]"}, true},
		{"a filled field with no picture", testPage{box: a4, content: text,
			extra: " /Annots [<</Type /Annot /Subtype /Widget /FT /Tx /Rect [10 10 90 40] /V (900.000)>>]"}, true},
		{"an empty field with no picture", testPage{box: a4, content: text,
			extra: " /Annots [<</Type /Annot /Subtype /Widget /FT /Tx /Rect [10 10 90 40]>>]"}, false},
		{"a tick box that is off", testPage{box: a4, content: text,
			extra: " /Annots [<</Type /Annot /Subtype /Widget /FT /Btn /Rect [10 10 90 40] /V /Off /AS /Off>>]"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := notesOf(t, buildTestPDF([]testPage{tc.page}))
			if got := res.Incomplete(); got != tc.want {
				t.Errorf("Incomplete() = %v, want %v; notes %v", got, tc.want, res.Notes)
			}
		})
	}
}

// The two whose fault is the whole document's and not one page's.
func TestADocumentWideGapIsSaidOnEveryPage(t *testing.T) {
	page := testPage{box: [4]float64{0, 0, 595, 842}, content: "BT /F1 12 Tf (Please wait) Tj ET"}
	plain := string(buildTestPDF([]testPage{page}))
	for name, extra := range map[string]string{
		"an XFA form":               "/AcroForm <</XFA (x)>>",
		"a layer that is off":       "/OCProperties <</D <</OFF [3 0 R]>>>>",
		"layers that are off first": "/OCProperties <</D <</BaseState /OFF>>>>",
	} {
		t.Run(name, func(t *testing.T) {
			// The catalog is object 1, and the parser finds objects by the
			// xref, so the entries go where the padding of a comment was.
			withEntry := strings.Replace(plain, "<</Type /Catalog /Pages 2 0 R>>",
				"<</Type /Catalog /Pages 2 0 R "+extra+">>", 1)
			if res := notesOf(t, rebuildXref(t, withEntry)); !res.Incomplete() {
				t.Errorf("nothing was said; notes %v", res.Notes)
			}
		})
	}
	if res := notesOf(t, []byte(plain)); res.Incomplete() {
		t.Errorf("the control says something is missing: %v", res.Notes)
	}
}

// rebuildXref corrects the offsets of a document that was edited as text.
func rebuildXref(t *testing.T, s string) []byte {
	t.Helper()
	body, rest, ok := strings.Cut(s, "xref\n")
	if !ok {
		t.Fatal("no xref table")
	}
	var b strings.Builder
	b.WriteString(body)
	at := b.Len()
	lines := strings.Split(rest, "\n")
	b.WriteString("xref\n" + lines[0] + "\n" + lines[1] + "\n")
	i := 2
	for ; i < len(lines) && strings.HasSuffix(strings.TrimRight(lines[i], " "), "n"); i++ {
		n := i - 1
		off := strings.LastIndex(body, "\n"+itoa(n)+" 0 obj\n") + 1
		b.WriteString(pad10(off) + " 00000 n \n")
	}
	tail := strings.Join(lines[i:], "\n")
	head, _, _ := strings.Cut(tail, "startxref\n")
	b.WriteString(head + "startxref\n" + itoa(at) + "\n%%EOF\n")
	return []byte(b.String())
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var d []byte
	for ; n > 0; n /= 10 {
		d = append([]byte{byte('0' + n%10)}, d...)
	}
	return string(d)
}

func pad10(n int) string {
	s := itoa(n)
	return strings.Repeat("0", 10-len(s)) + s
}

// Ordinary documents must not carry the sentence, or nobody would read it.
func TestTheCommittedDocumentsAreDrawnWhole(t *testing.T) {
	files, err := filepath.Glob("../../../testdata/pdfs/*/*.pdf")
	if err != nil {
		t.Fatal(err)
	}
	blank, _ := filepath.Glob("../../../testdata/pdfs/*.pdf")
	for _, path := range append(files, blank...) {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := Open(data)
		if err != nil {
			t.Errorf("%s: %v", filepath.Base(path), err)
			continue
		}
		for n := 1; n <= doc.PageCount(); n++ {
			res, err := doc.RenderPage(n, 1)
			if err != nil {
				t.Errorf("%s page %d: %v", filepath.Base(path), n, err)
				continue
			}
			t.Logf("%s page %d: %v", filepath.Base(path), n, res.Notes)
			if res.Incomplete() {
				t.Errorf("%s page %d is said to be incomplete: %v", filepath.Base(path), n, res.Notes)
			}
		}
	}
}
