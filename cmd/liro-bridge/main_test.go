package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/veljaos/liro-bridge/internal/platform"
)

// withIsolatedHome points LOCALAPPDATA/HOME/XDG_CONFIG_HOME at a temp
// directory so config and log writes in this test never touch the real
// user profile (F0 §10 trap).
func withIsolatedHome(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("LOCALAPPDATA", filepath.Join(dir, "AppData", "Local"))
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, "config"))
}

func TestVersionFlag(t *testing.T) {
	withIsolatedHome(t)
	var out bytes.Buffer

	code := run([]string{"--version"}, &out)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if !strings.HasPrefix(out.String(), "liro-bridge dev (commit none, built unknown, ") {
		t.Fatalf("unexpected --version output: %q", out.String())
	}
}

func TestHelpFlag(t *testing.T) {
	withIsolatedHome(t)
	var out bytes.Buffer

	code := run([]string{"--help"}, &out)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if !strings.Contains(out.String(), "Usage: liro-bridge <command> [flags]") {
		t.Fatalf("expected usage text, got %q", out.String())
	}
}

func TestNoArgsPrintsUsageAndExitsZero(t *testing.T) {
	withIsolatedHome(t)
	var out bytes.Buffer

	code := run(nil, &out)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	if !strings.Contains(out.String(), "Usage: liro-bridge <command> [flags]") {
		t.Fatalf("expected usage text, got %q", out.String())
	}
}

func TestOnlyAStartIsLoggedAsAStart(t *testing.T) {
	withIsolatedHome(t)
	for _, args := range [][]string{nil, {"--version"}, {"--help"}} {
		if code := run(args, io.Discard); code != 0 {
			t.Fatalf("%v: exit code = %d, want 0", args, code)
		}
		if startsTheProgram(args) {
			t.Errorf("%v counts as a start", args)
		}
	}
	b, err := os.ReadFile(filepath.Join(platform.DefaultLogDir(), "bridge.log"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if strings.Contains(string(b), "liro-bridge starting") {
		t.Errorf("--version and --help were logged as starts: %q", string(b))
	}
	for _, args := range [][]string{{"tray"}, {"open"}, {"sign", "a.pdf"}, {platform.LinkSubcommand, "x"}} {
		if !startsTheProgram(args) {
			t.Errorf("%v does not count as a start", args)
		}
	}
}
