//go:build windows

package ui

// D55/D-504: Escape reaches none of this program's eight pages on
// Windows, because the page never gets the keyboard. The cause was
// measured rather than guessed: GetGUIThreadInfo named the host
// LiroBridgeWindow as focused and never WebView2's
// Chrome_RenderWidgetHostHWND, and nothing in this package called
// ICoreWebView2Controller::MoveFocus.
//
// **What these guards can and cannot do, said plainly.** They prove the
// window procedure asks for focus to move into the page, and that the
// slot it calls is the one MoveFocus occupies. They cannot prove a key
// arrives: that needs a real WebView2, a real window and a person's
// finger, which is exactly the measurement D-504 was and exactly what a
// green suite failed to predict before it. The acceptance of this fix is
// the owner pressing Escape.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"testing"
)

// TestTheWindowProcedureMovesFocusIntoThePage reads this package's own
// source: the window procedure must handle the focus messages and must
// call controllerMoveFocus when it does.
func TestTheWindowProcedureMovesFocusIntoThePage(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "window_windows.go", nil, parser.ParseComments)
	if err != nil {
		t.Fatalf("parsing window_windows.go: %v", err)
	}

	var proc *ast.FuncDecl
	ast.Inspect(file, func(n ast.Node) bool {
		if fn, ok := n.(*ast.FuncDecl); ok && fn.Name.Name == "wndProc" {
			proc = fn
		}
		return true
	})
	if proc == nil {
		t.Fatal("wndProc not found in window_windows.go; this guard measures nothing")
	}

	var handlesSetFocus, handlesActivate, callsMoveFocus bool
	ast.Inspect(proc.Body, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.CaseClause:
			for _, e := range v.List {
				id, ok := e.(*ast.Ident)
				if !ok {
					continue
				}
				switch id.Name {
				case "wmSetFocus":
					handlesSetFocus = true
				case "wmActivate":
					handlesActivate = true
				}
			}
		case *ast.CallExpr:
			if id, ok := v.Fun.(*ast.Ident); ok && id.Name == "controllerMoveFocus" {
				callsMoveFocus = true
			}
		}
		return true
	})

	if !handlesSetFocus {
		t.Error("wndProc has no WM_SETFOCUS case: focus landing on the host from inside this " +
			"program is one of the two ways D-504 reached a dead Escape")
	}
	if !handlesActivate {
		t.Error("wndProc has no WM_ACTIVATE case: the window coming forward from another " +
			"application is the other way")
	}
	if !callsMoveFocus {
		t.Error("wndProc never calls controllerMoveFocus, so the page still never gets the keyboard (D55)")
	}
}

// TestMoveFocusUsesTheSlotTheIDLGivesIt pins the vtable slot. A wrong
// slot would call some other method of the same interface and either do
// nothing visible or do something else entirely — the kind of mistake
// that looks like "Escape still does not work" rather than like a bug.
func TestMoveFocusUsesTheSlotTheIDLGivesIt(t *testing.T) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "webview2_windows.go", nil, parser.ParseComments)
	if err != nil {
		t.Fatalf("parsing webview2_windows.go: %v", err)
	}

	slots := map[string]string{}
	ast.Inspect(file, func(n ast.Node) bool {
		fn, ok := n.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			return true
		}
		ast.Inspect(fn.Body, func(m ast.Node) bool {
			call, ok := m.(*ast.CallExpr)
			if !ok {
				return true
			}
			id, ok := call.Fun.(*ast.Ident)
			if !ok || id.Name != "comCall" || len(call.Args) < 2 {
				return true
			}
			if lit, ok := call.Args[1].(*ast.BasicLit); ok {
				slots[fn.Name.Name] = lit.Value
			}
			return true
		})
		return true
	})

	// The controls are the two slots this package has already confirmed
	// working against a real WebView2 — if either has moved, the whole
	// numbering has, and MoveFocus's number means nothing.
	for name, want := range map[string]string{
		"controllerClose":           "24",
		"controllerGetCoreWebView2": "25",
		"controllerSetVisible":      "4",
		"controllerSetBounds":       "6",
	} {
		if got := slots[name]; got != want {
			t.Fatalf("%s calls slot %q, want %q — the control slots have moved, so this guard measures nothing", name, got, want)
		}
	}

	if got := slots["controllerMoveFocus"]; got != "12" {
		t.Errorf("controllerMoveFocus calls slot %q, want 12 (ICoreWebView2Controller::MoveFocus)", got)
	}
}

// TestEveryPageThatPromisesEscapeIsNamed keeps the eight pages of
// D-504's finding visible: F5 §5.6 promises Escape cancels on all of
// them, and until this fix it was kept on none.
func TestEveryPageThatPromisesEscapeIsNamed(t *testing.T) {
	pages := []string{
		"origin.js", "pairing.js", "consent.js", "main.js",
		"certificates.js", "auditlog.js", "place.js", "stamp.js",
		"view.js",
	}
	var without []string
	for _, p := range pages {
		b, err := Assets.ReadFile("assets/pages/" + p)
		if err != nil {
			t.Fatalf("reading %s: %v", p, err)
		}
		if !strings.Contains(string(b), "Escape") {
			without = append(without, p)
		}
	}
	if len(without) == len(pages) {
		t.Fatal("no page mentions Escape at all; this guard measures nothing")
	}
	for _, p := range without {
		t.Errorf("%s registers no Escape handler, though F5 §5.6 promises one on every page", p)
	}
}
