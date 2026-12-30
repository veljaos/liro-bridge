//go:build darwin && cgo

package pkcs11

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The five ways a module fails to load, each made to happen on the Mac
// this runs on and read from its own loader (D51). The phrases
// classifyLoadFailure looks for were written down from memory; this is
// where they are measured, and the log keeps what was really said.
func TestDyldItselfSaysWhatTheKindsAreReadFrom(t *testing.T) {
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("no C compiler: ", err)
	}
	compile := func(t *testing.T, dir string, args ...string) {
		t.Helper()
		cmd := exec.Command(cc, args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("cc %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	write := func(t *testing.T, dir, name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	otherArch := map[string]string{"arm64": "x86_64", "amd64": "arm64"}[runtime.GOARCH]

	for _, tc := range []struct {
		name string
		make func(t *testing.T, dir string)
		want LoadFailureKind
		says string
	}{
		{"it needs a library that is not there", func(t *testing.T, dir string) {
			write(t, dir, "old.c", "int old_fn(void){return 1;}\n")
			compile(t, dir, "-dynamiclib", "-install_name", "/nowhere/libcrypto.1.1.dylib", "-o", "libcrypto.1.1.dylib", "old.c")
			write(t, dir, "m.c", "int old_fn(void); int C_GetFunctionList(void){return old_fn();}\n")
			compile(t, dir, "-dynamiclib", "-o", "vendor.dylib", "m.c", "libcrypto.1.1.dylib")
		}, LoadMissingLibrary, "libcrypto.1.1.dylib"},
		{"it needs a function nothing provides", func(t *testing.T, dir string) {
			write(t, dir, "m.c", "int liro_nobody_provides_this(void); int C_GetFunctionList(void){return liro_nobody_provides_this();}\n")
			compile(t, dir, "-dynamiclib", "-undefined", "dynamic_lookup", "-o", "vendor.dylib", "m.c")
		}, LoadMissingFunction, "liro_nobody_provides_this"},
		{"it is for another processor", func(t *testing.T, dir string) {
			write(t, dir, "m.c", "int C_GetFunctionList(void){return 0;}\n")
			compile(t, dir, "-arch", otherArch, "-dynamiclib", "-o", "vendor.dylib", "m.c")
		}, LoadWrongClass, ""},
		{"it is not a library", func(t *testing.T, dir string) {
			write(t, dir, "vendor.dylib", strings.Repeat("a text file with a library's name\n", 200))
		}, LoadNotALibrary, ""},
		{"it is not there", func(*testing.T, string) {}, LoadNoFile, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			tc.make(t, dir)
			_, err := openModule(filepath.Join(dir, "vendor.dylib"))
			if err == nil {
				t.Fatal("it loaded")
			}
			var le *LoadError
			if !errors.As(err, &le) {
				t.Fatalf("dyld's words were not read into any kind: %v", err)
			}
			t.Logf("dyld said: %s", le.Loader)
			if le.Kind != tc.want || !strings.Contains(le.Name, tc.says) {
				t.Errorf("read as kind %v, name %q; want kind %v naming %q", le.Kind, le.Name, tc.want, tc.says)
			}
		})
	}
}
