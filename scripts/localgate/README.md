# The lint-only local gate (A37, first step)

```
powershell -NoProfile -File scripts\localgate\gate.ps1
powershell -NoProfile -File scripts\localgate\gate.ps1 -SelfTest
```

**What it is.** The part of CI a developer can run on this Windows
machine without a card, without opening a window, without touching the
registry and without running a test. A37's blockers are all about tests
that open windows on the owner's desktop (D10, D42) and about the
registry; linting runs none of that. It needs nothing A37 is waiting
for, which is why it is A37's first step and could be done today.

**What it runs.** `golangci-lint` **v2.13.2**, the version both CI jobs
pin, in both views CI lints:

| view | over |
|---|---|
| `GOOS=windows` | the whole module, exactly as CI's `ci` job runs it |
| `GOOS=linux` | every package that does not need a C toolchain |

Always with **`--max-same-issues=0 --max-issues-per-linter=0`**. That is
not a preference: D-510 measured golangci-lint reporting **seven**
errcheck issues as **three**, the three were fixed, the four that were
never printed kept both CI jobs red, and the fix had to be made twice.

**It refuses to run on the wrong version.** A gate that lints with a
version CI does not use can be green on code CI refuses, which is worse
than no gate.

## What it does not look at, and this is the point of saying so

The `GOOS=linux` view **cannot** load these on this machine, because
they need a C toolchain it has not got:

```
./internal/ui
./internal/pinscreen
./cmd/liro-bridge
./internal/keysource/pkcs11
./internal/keysource/pkcs11/worker
```

The script prints that list every time it runs. **A37's own caveat said
"the linux view cannot run whole here" and named the GTK stack; measured
2026-12-22, it is bigger than that** — the PKCS#11 binding is cgo as
well (`sign.go:37: undefined: module`, and nine more), and the worker
package that imports it goes with it. CI's `linux-gui` job, on a real
Linux, is the only place those five are linted from the Linux side.

**No test runs. No window opens. No registry key is read or written.**

## The self-test, and why it exists

`-SelfTest` plants one deliberately broken file, requires the gate to
**refuse** it, removes it, and requires the gate to **pass** again. It
refuses to draw any conclusion if the tree does not pass before the
control is planted, because a refusal then would not be the control's
doing.

Run on 2026-12-22 it reported, in order: clean; then **3 issues —
errcheck 1, gofmt 1, unused 1** from the planted file; then clean again.
Without it this is a script that prints `OK`: on a green tree both views
report `0 issues`, which is exactly what a gate that reads nothing at all
would also report.

## Two bugs this script had, written down rather than quietly fixed

Both are the shape of thing it exists to catch elsewhere.

1. **It passed import paths to a tool that wants directories.** `go list`
   prints `github.com/veljaos/liro-bridge/...`; `golangci-lint` resolved
   that against the repository root and reported
   `directory not found` for every package.
2. **`Write-Output` inside a function merges into that function's return
   value**, so `if ((Invoke-LintView ...) -ne 0)` compared an *array of
   every printed line* against `0` and was always true. The gate
   reported failure with nothing visible to explain it. Everything
   human-readable now goes through `Say`, which writes to the console
   rather than to the pipeline.

## What is still A37's, and is not this

A local gate that runs **tests** is the rest of A37 and is blocked by
what A37 says it is blocked by: `cmd/liro-bridge`'s PIN-dialog tests open
windows on the owner's desktop, and D10's registry half leaves `Run`
pointing at a deleted test binary when autostart is off. Neither is
touched here.
