package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/veljaos/liro-bridge/internal/update"
)

// The directory the build leaves, described. Name order puts the
// per-machine package first, which is what an old agent then installed.
func TestTheDescribedReleaseIsOneAnOldAgentReadsRightly(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"liro-bridge-1.2.3-x64-per-machine.msi", "liro-bridge-1.2.3-x64.exe", "liro-bridge-1.2.3-x64.msi", "checksums.txt"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(n), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	as, err := describe(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(as) != 3 {
		t.Fatalf("%d artefacts described, want 3", len(as))
	}
	if as[0].Name != "liro-bridge-1.2.3-x64.msi" {
		t.Errorf("the first is %q: agents up to 0.9.3 install the first msi", as[0].Name)
	}
	if err := update.CheckInstallers(update.Manifest{Version: "1.2.3", Artefacts: as}); err != nil {
		t.Errorf("what this tool describes is not a release it would publish: %v", err)
	}
}
