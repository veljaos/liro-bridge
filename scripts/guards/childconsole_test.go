package guards

// D53: every console window this program's children are given flashes on
// a person's screen. Measured (D-493, D-494): a Windows Terminal window
// for each of them, **six per card preparation** on a machine with three
// PKCS#11 modules — one probe child and one worker child per module —
// and one more at the agent's start.
//
// A child of this program that is this program's own binary is never a
// program a person should see a console for: the probe and the worker
// have no console output a person reads, and the one thing that ever
// travels into a child is a PIN. So the rule is a property of the source
// rather than of anybody's care: any exec.Command or exec.CommandContext
// whose target is this program's own executable must be handed to
// childproc.HideConsole.
//
// It is a source guard rather than a runtime one for the reason D-504
// made plain: the thing being prevented is a window appearing on a
// person's screen, and no test on CI can watch for that. What a test can
// do is make it impossible to add a seventh.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// hideCall is the function every child of our own binary must pass
// through.
const hideCall = "HideConsole"

// selfExecutableHints are the ways a call site names this program's own
// binary. A child started from one of these is ours; a child named by a
// string literal ("explorer.exe", "xdg-open", "/usr/bin/osascript") is
// somebody else's program and is exempt, because hiding another
// program's window is not this guard's business and in two cases the
// window is the point.
var selfExecutableHints = []string{"self", "exe", "os.Executable"}

// TestEveryChildOfOurOwnBinaryHidesItsConsole walks internal/ and cmd/
// and fails on an exec.Command whose target looks like this program's
// own executable and whose enclosing function never calls
// HideChildConsole.
func TestEveryChildOfOurOwnBinaryHidesItsConsole(t *testing.T) {
	// The guard package sits in scripts/guards, so the tree is two up.
	root := filepath.Join("..", "..")
	var offences []string
	var checked int

	for _, dir := range []string{"internal", "cmd"} {
		walkGoFiles(t, filepath.Join(root, dir), func(path string, file *ast.File, fset *token.FileSet) {
			ast.Inspect(file, func(n ast.Node) bool {
				fn, ok := n.(*ast.FuncDecl)
				if !ok || fn.Body == nil {
					return true
				}
				var starts []token.Pos
				var hides bool
				ast.Inspect(fn.Body, func(m ast.Node) bool {
					call, ok := m.(*ast.CallExpr)
					if !ok {
						return true
					}
					sel, ok := call.Fun.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					if sel.Sel.Name == hideCall {
						hides = true
						return true
					}
					pkg, ok := sel.X.(*ast.Ident)
					if !ok || pkg.Name != "exec" {
						return true
					}
					if sel.Sel.Name != "Command" && sel.Sel.Name != "CommandContext" {
						return true
					}
					if namesOurOwnBinary(call) {
						starts = append(starts, call.Pos())
					}
					return true
				})
				checked += len(starts)
				if !hides {
					for _, p := range starts {
						rel, _ := filepath.Rel(root, path)
						offences = append(offences, rel+":"+itoa(fset.Position(p).Line)+
							" starts this program's own binary without childproc."+hideCall)
					}
				}
				return true
			})
		})
	}

	// The control: if the walk found no such call at all, the guard is
	// blind and must not report success.
	if checked == 0 {
		t.Fatal("found no exec.Command that starts this program's own binary; " +
			"the guard is reading nothing and measures nothing")
	}
	for _, o := range offences {
		t.Error(o)
	}
	t.Logf("checked %d child-process call sites that start our own binary", checked)
}

// namesOurOwnBinary reports whether the command's first argument looks
// like this program's own executable rather than a named other program.
func namesOurOwnBinary(call *ast.CallExpr) bool {
	args := call.Args
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "CommandContext" {
		if len(args) < 2 {
			return false
		}
		args = args[1:]
	}
	if len(args) == 0 {
		return false
	}
	switch a := args[0].(type) {
	case *ast.BasicLit:
		// A string literal is another program by name.
		return false
	case *ast.Ident:
		for _, h := range selfExecutableHints {
			if strings.EqualFold(a.Name, h) {
				return true
			}
		}
		return false
	case *ast.CallExpr:
		if sel, ok := a.Fun.(*ast.SelectorExpr); ok {
			if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "os" && sel.Sel.Name == "Executable" {
				return true
			}
		}
		return false
	default:
		_ = a
		return false
	}
}

func walkGoFiles(t *testing.T, dir string, fn func(path string, file *ast.File, fset *token.FileSet)) {
	t.Helper()
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		file, perr := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if perr != nil {
			t.Fatalf("parsing %s: %v", path, perr)
		}
		fn(path, file, fset)
		return nil
	})
	if err != nil {
		t.Fatalf("walking %s: %v", dir, err)
	}
}
