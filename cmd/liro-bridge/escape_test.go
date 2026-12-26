package main

import (
	"io/fs"
	"path"
	"strings"
	"testing"
)

// TestEveryPageAnswersEscape is F5 §5.6 on every window there is. Eight
// pages had the listener and Settings did not, and nobody noticed for as
// long as no page on Windows received a key at all (D55, D-532).
//
// It reads the pages; that a key arrives at one is a person's to see.
func TestEveryPageAnswersEscape(t *testing.T) {
	scripts, err := fs.Glob(assetsFS, "pages/*.js")
	if err != nil {
		t.Fatal(err)
	}
	if len(scripts) < 10 {
		t.Fatalf("found %d pages, want at least the ten there are", len(scripts))
	}
	for _, name := range scripts {
		b, err := fs.ReadFile(assetsFS, name)
		if err != nil {
			t.Fatal(err)
		}
		js := string(b)
		if !strings.Contains(js, `addEventListener("keydown"`) || !strings.Contains(js, `=== "Escape"`) {
			t.Errorf("%s does not answer Escape", path.Base(name))
		}
	}
}
