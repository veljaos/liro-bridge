# A37, first step: the lint-only local gate.
#
# What it is, and deliberately all it is: the part of CI a developer can
# run on this Windows machine without a card, without opening a window,
# without touching the registry and without running a test. A37's
# blockers are all about tests that open windows on the owner's desktop
# (D10, D42) and about the registry; linting runs none of that.
#
# Two caveats are written into A37 and both are honoured here:
#
#   1. --max-same-issues=0, or it under-reports. D-510 is the measurement:
#      seven errcheck issues were reported as three, and the three were
#      fixed while four stayed and kept CI red.
#   2. The GOOS=linux view cannot run whole on this machine: golangci-lint
#      loads every package it is pointed at and internal/ui's GTK4 host
#      needs a GTK stack this machine has not got. So the linux view is
#      run over the packages that do not link GTK, and the script SAYS
#      which packages it could not read rather than reporting a pass over
#      a module it only partly looked at.
#
# It gates nothing by itself. It is a script a person runs, and its exit
# code is what a hook or a pre-push would read later.
#
#   powershell -NoProfile -File scripts\localgate\gate.ps1
#   powershell -NoProfile -File scripts\localgate\gate.ps1 -SelfTest
#
# Windows PowerShell 5.1, which is what this machine has; there is no
# pwsh here, and the script is written to 5.1 for that reason.

[CmdletBinding()]
param(
    # Plants a deliberate lint issue, requires the gate to refuse it,
    # removes it, and requires the gate to pass again. Without this the
    # gate is a script that prints OK.
    [switch] $SelfTest
)

# Windows PowerShell 5.1 wraps a native program's stderr in an
# ErrorRecord and sets $? to false even on exit code 0, so stderr is
# never redirected here and $ErrorActionPreference stays Continue around
# the native calls. The exit code is what this script reads.
$ErrorActionPreference = 'Continue'
# Join-Path in Windows PowerShell 5.1 takes one child path at a time,
# and 5.1 is what is on this machine (there is no pwsh here), so this is
# nested rather than written as one call.
$repo = (Resolve-Path (Join-Path (Join-Path $PSScriptRoot '..') '..')).Path
Set-Location $repo

$pinned = 'v2.13.2'

# Say writes to the console's own output stream rather than to the
# pipeline.
#
# Write-Output inside a function merges into that function's return
# value, so `if ((Invoke-LintView ...) -ne 0)` compared an ARRAY of every
# printed line against 0 and was always true — the gate reported failure
# with no visible reason. Measured the first time it ran end to end, and
# written down because it is the exact shape of bug this gate exists to
# catch in other people's code.
function Say($text) { [Console]::Out.WriteLine([string]$text) }

function Write-Head($text) { Say ''; Say "== $text" }

function Test-LintVersion {
    Write-Head 'golangci-lint version'
    $v = (& golangci-lint --version | Out-String).Trim()
    Say "  $v"
    # CI pins v2.13.2 and the pin is the point: a gate that lints with a
    # different version than CI can be green on code CI refuses, which is
    # worse than no gate.
    if ($v -notmatch [regex]::Escape($pinned.TrimStart('v'))) {
        Say "  REFUSED: CI pins $pinned and this is not it. A local gate on another version proves nothing about CI."
        return $false
    }
    return $true
}

function Invoke-LintView($goos, $packages) {
    Write-Head "golangci-lint (GOOS=$goos)"
    $env:GOOS = $goos
    $env:GOARCH = 'amd64'
    try {
        if ($packages) {
            Say "  over: $($packages.Count) packages"
            $out = & golangci-lint run --max-same-issues=0 --max-issues-per-linter=0 @packages
        } else {
            $out = & golangci-lint run --max-same-issues=0 --max-issues-per-linter=0
        }
        $code = $LASTEXITCODE
    } finally {
        Remove-Item Env:GOOS -ErrorAction SilentlyContinue
        Remove-Item Env:GOARCH -ErrorAction SilentlyContinue
    }
    $out | ForEach-Object { Say "  $_" }
    return $code
}

# The packages the GOOS=linux view cannot load on a Windows machine with
# no C toolchain. Named rather than discovered, so the list is a thing a
# person can read and argue with.
#
# A37's caveat said "the linux view cannot run whole here" and named the
# GTK stack. **Measured 2026-12-22, it is bigger than that**: the PKCS#11
# binding is cgo too, and under GOOS=linux with no C toolchain its own
# symbols are undefined (internal/keysource/pkcs11/sign.go:37 "undefined:
# module", and nine more) — and the worker package that imports it goes
# with it. So the local gate's linux blind spot is the
# GTK host *and* the card binding — which between them are most of what
# only Linux compiles. That is stated rather than quietly worked around.
$noLinuxViewPackages = @(
    './internal/ui/...',
    './internal/pinscreen/...',
    './cmd/liro-bridge/...',
    './scripts/pinmem/...',
    './scripts/d32probe/...',
    './internal/keysource/pkcs11/...'
)

function Invoke-Gate {
    if (-not (Test-LintVersion)) { return 1 }

    $failed = 0

    $module = (& go list -m | Out-String).Trim()

    # The windows view: the whole module, exactly as CI runs it.
    if ((Invoke-LintView 'windows' $null) -ne 0) { $failed = 1 }

    # The linux view: everything except the GTK-linking packages.
    # Directory patterns, not import paths: golangci-lint resolves what
    # it is given against the filesystem, and `go list` prints
    # github.com/veljaos/... which it then looks for as a directory under
    # the repository root and does not find. Measured, the first time
    # this script ran.
    $all = @(& go list ./... | ForEach-Object { './' + $_.Substring($module.Length).TrimStart('/') } | ForEach-Object { if ($_ -eq './') { '.' } else { $_ } })
    $gtkResolved = @()
    foreach ($p in $noLinuxViewPackages) {
        # A pattern that matches nothing in this view is not an error:
        # scripts/pinmem is Linux-only and go says so on stderr, which
        # 5.1 would turn into a terminating-looking failure if it were
        # redirected. The exit code is read instead.
        $found = @(& go list $p | ForEach-Object { './' + $_.Substring($module.Length).TrimStart('/') } | ForEach-Object { if ($_ -eq './') { '.' } else { $_ } })
        if ($LASTEXITCODE -eq 0) { $gtkResolved += $found }
    }
    $linuxPkgs = $all | Where-Object { $gtkResolved -notcontains $_ }
    if ((Invoke-LintView 'linux' $linuxPkgs) -ne 0) { $failed = 1 }

    Write-Head 'what this gate did NOT look at'
    Say '  The GOOS=linux view of these packages, because they need a C'
    Say '  toolchain this machine has not got (the GTK host, and the PKCS#11'
    Say '  binding, which is cgo as well):'
    foreach ($p in $gtkResolved) { Say "    $p" }
    Say '  CI''s linux-gui job is the only place those are linted from the Linux side.'
    Say '  No test ran. No window opened. No registry key was read or written.'

    return $failed
}

if (-not $SelfTest) {
    exit (Invoke-Gate)
}

# ---- the self-test -------------------------------------------------
#
# A gate nobody has seen refuse anything is a gate nobody should trust.
# This plants one issue of a kind both views see, requires a refusal,
# removes it, and requires a pass.

$control = Join-Path $repo 'internal\config\zz_localgate_control.go'
if (Test-Path $control) { Remove-Item $control -Force }

Write-Head 'SELF-TEST: the tree as it stands must pass'
$before = Invoke-Gate
if ($before -ne 0) {
    Say ''
    Say 'SELF-TEST INCONCLUSIVE: the tree does not pass before the control was planted.'
    Say 'Fix the tree first; a refusal now would not be the control''s doing.'
    exit 2
}

Write-Head 'SELF-TEST: planting one unchecked error, which errcheck must refuse'
@'
package config

// Planted by scripts/localgate/gate.ps1 -SelfTest. If this file is in a
// commit, the self-test did not clean up and the gate is reporting on a
// tree nobody meant to have.
import "os"

func zzLocalGateControl() {
	f, _ := os.Open("zz")
	f.Close()
}
'@ | Set-Content -Path $control -Encoding utf8

try {
    $during = Invoke-Gate
} finally {
    Remove-Item $control -Force
}

if ($during -eq 0) {
    Say ''
    Say 'SELF-TEST FAILED: the gate PASSED a tree with a planted unchecked error in it.'
    Say 'It is reading something other than what it claims to read. Do not rely on it.'
    exit 1
}

Write-Head 'SELF-TEST: the control is removed; the tree must pass again'
$after = Invoke-Gate
if ($after -ne 0) {
    Say ''
    Say 'SELF-TEST FAILED: the tree does not pass after the control was removed.'
    Say 'The control was not cleaned up, or the gate is not deterministic.'
    exit 1
}

Say ''
Say 'SELF-TEST PASSED: clean, then refused a planted issue, then clean again.'
exit 0
