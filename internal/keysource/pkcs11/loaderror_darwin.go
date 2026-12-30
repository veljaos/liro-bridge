//go:build darwin && cgo

package pkcs11

import (
	"path/filepath"
	"regexp"
	"strings"
)

// classifyLoadFailure reads dyld's dlerror text (F13, [[D-463]]) into the
// same LoadError kinds Linux's glibc text is read into
// (loaderror_linux.go). The wording is what macOS 15's dyld said when
// TestDyldItselfSaysWhatTheKindsAreReadFrom made it fail in each of the
// five ways (D-536). Two of the five had been recalled wrongly: a missing
// function is "symbol not found in flat namespace '_name'" for a library
// linked to look it up at run time, beside the recalled "Symbol not found:
// _name", and a file that is no library is "slice is not valid mach-o
// file" beside "not a mach-o file". Text it does not recognise is nil,
// and the caller says the loader's own words, which is what Linux does
// for text it does not recognise either.
var (
	reDyldLibrary  = regexp.MustCompile(`Library not loaded: (\S+)`)
	reDyldNotMachO = regexp.MustCompile(`not (?:a |a valid |valid )?mach-o file`)
	reDyldSymbol   = regexp.MustCompile(`(?i:symbol not found)(?:: | in flat namespace ')_?([^\s']+)`)
)

func classifyLoadFailure(module, dlerr string) *LoadError {
	e := &LoadError{Module: module, Loader: dlerr}
	switch {
	case reDyldLibrary.MatchString(dlerr):
		lib := filepath.Base(reDyldLibrary.FindStringSubmatch(dlerr)[1])
		e.Kind, e.Name = LoadMissingLibrary, lib
		e.OldOpenSSL = strings.HasPrefix(lib, "libssl") || strings.HasPrefix(lib, "libcrypto")
	case reDyldSymbol.MatchString(dlerr):
		e.Kind, e.Name = LoadMissingFunction, reDyldSymbol.FindStringSubmatch(dlerr)[1]
	case strings.Contains(dlerr, "incompatible architecture"):
		e.Kind = LoadWrongClass
	case reDyldNotMachO.MatchString(dlerr):
		e.Kind = LoadNotALibrary
	case strings.Contains(dlerr, "(no such file)"):
		e.Kind = LoadNoFile
	default:
		return nil
	}
	return e
}
