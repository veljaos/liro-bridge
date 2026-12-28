//go:build windows || linux

package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/veljaos/liro-bridge/internal/api"
	"github.com/veljaos/liro-bridge/internal/ui"
)

// What the tests that open a real window share between Windows and Linux.

// evalNumber runs script via Window.Eval and decodes its JSON-encoded
// result as a float64.
func evalNumber(t *testing.T, win ui.Window, script string) float64 {
	t.Helper()
	raw, err := win.Eval(script)
	if err != nil {
		t.Fatalf("Eval(%s): %v", script, err)
	}
	var v *float64
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatalf("Eval(%s): decoding result %q: %v", script, raw, err)
	}
	if v == nil {
		t.Fatalf("Eval(%s): returned null", script)
	}
	return *v
}

// evalNumbers evaluates several numeric expressions in one Eval and
// returns their values in order.
//
// One Eval, not one per expression, because every number it returns is
// measured against the same layout at the same moment. Two Evals are
// two round trips, and a page that relaid out between them answers the
// second question about a different page than the first — which is how
// a scrollHeight from one viewport came to be compared against a
// clientHeight from another (D-201).
func evalNumbers(t *testing.T, win ui.Window, exprs ...string) []float64 {
	t.Helper()
	script := "(function(){return [" + strings.Join(exprs, ",") + "]})()"
	raw, err := win.Eval(script)
	if err != nil {
		t.Fatalf("Eval(%s): %v", script, err)
	}
	var v []float64
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		t.Fatalf("Eval(%s): decoding result %q: %v", script, raw, err)
	}
	if len(v) != len(exprs) {
		t.Fatalf("Eval(%s): returned %d values, want %d", script, len(v), len(exprs))
	}
	return v
}

// testPrompt is the prompt these tests render: a real-shaped name, an
// origin whose scheme is the thing a person is meant to be able to
// notice, and a code with a leading zero.
func testPrompt() api.PairingPrompt {
	return api.PairingPrompt{
		RequestID: "0123456789abcdef0123456789abcdef",
		Code:      "042317",
		Name:      "Knjigovodstvo d.o.o. — ERP",
		Origin:    "http://erp.knjigovodstvo.rs:8443/liro/callback",
		ExpiresAt: time.Now().Add(api.PairingCodeTTL),
	}
}

// everyLocale is the three this product ships (SPEC 9.1), always with
// the script subtag.
//
// Measuring only sr-Cyrl was reasonable -- it is usually the longest
// catalogue -- but "usually" is not a property, and FTEST 9 asks for
// every window at every step in all three with realistic content.
// Serbian Latin carries diacritics Cyrillic does not, and English is
// shorter in most places and longer in a few; a layout that holds in one
// is not evidence about the other two. The windows are shared
// (sharedwindow_windows_test.go), so a second and third locale costs one
// PostJSON each, not a second and third WebView2 environment.
var everyLocale = []string{"sr-Latn", "sr-Cyrl", "en"}
