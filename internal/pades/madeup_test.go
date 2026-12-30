package pades

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/veljaos/liro-bridge/internal/pades/verify"
)

// TestADocumentSignedByAnotherProgramKeepsItsSignatures is
// TestRealFixturesAlreadySignedDocumentBothSignaturesVerify on documents
// with the same shapes and nobody's data, so that CI runs it (D-536).
// They are missing for nobody: a skip here would be the old hole back.
//
// Signed twice more, because the second of ours is appended to a file
// whose newest cross-reference section is our own and whose older ones
// are not.
func TestADocumentSignedByAnotherProgramKeepsItsSignatures(t *testing.T) {
	for name, people := range map[string]int{"tabela.pdf": 1, "hibrid.pdf": 2, "tokovi.pdf": 2} {
		t.Run(name, func(t *testing.T) {
			doc, err := os.ReadFile(filepath.Join("../../testdata/pdfs/made-up", name))
			if err != nil {
				t.Fatal(err)
			}
			if before := countFullyVerifyingSignatures(t, doc); before != people {
				t.Fatalf("%d signatures verify before this program touches it, want %d", before, people)
			}
			for ours := 1; ours <= 2; ours++ {
				result, err := SignDocument(context.Background(), doc, newFakeSession(t), Options{})
				if err != nil {
					t.Fatalf("signing it: %v", err)
				}
				if !bytes.HasPrefix(result.Bytes, doc) {
					t.Fatal("signing did not leave the document's own bytes as they were")
				}
				if after := countFullyVerifyingSignatures(t, result.Bytes); after != people+ours {
					t.Fatalf("%d signatures verify after %d of ours, want %d", after, ours, people+ours)
				}
				slots, err := verify.FindSignatures(result.Bytes)
				if err != nil {
					t.Fatal(err)
				}
				// The document timestamp counts in the slots and not above.
				if want := people + 1 + ours; len(slots) != want {
					t.Fatalf("%d signature fields, want %d", len(slots), want)
				}
				doc = result.Bytes
			}
			if dir := os.Getenv("LIRO_SIGNED_DIR"); dir != "" {
				if err := os.WriteFile(filepath.Join(dir, name), doc, 0o600); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
