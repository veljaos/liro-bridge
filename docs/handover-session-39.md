# Handover after session 39 (2026-12-26)

Entries **D-527 to D-535**; predictions `docs/s39-predictions.md`, P20 to
P23. The owner decided D-528, D-530 and D-531's open questions in the
session, and what followed is built. **`v0.9.3` is published. `v0.9.4` is
built, tried and NOT tagged.**

## 1. What is the owner's

1. **Four pushes**: `redact/master` to `master`, `redact/0.9.3` to
   `release/0.9.3`, this branch, and `release/0.9.4`. The first three take
   personal data out of the tips (D-533).
2. **0.9.4's tag**, after CI on `release/0.9.4` has been read. The commands
   are not given yet, on purpose: the owner said to stop before the tag.
   The four validators of §16.7 have not been run for it either.
3. **D55: press Escape** (P22), still unread. Installer:
   `dist/session-39/liro-bridge-dev-x64.msi`, `d65655d`.
4. **Seven SPEC sentences whose correction changes a promise (D-529).** §12.8
   is already true.
5. **Whether the third parties are told.** The record for the owner's file is
   outside the repository.
6. **DigiCert or Sectigo in the list** needs their written yes (D-531).

## 2. What is built and not measured

- The old button to 0.9.4 with a real signature: only after the tag. The
  first thing to do then, in the sandbox, with 0.9.2 installed.
- The three buttons with a card and an authority that is down, or none set.
- A FreeTSA timestamp on a signed document.
- macOS: CI was never given a runner on `dd0eb7b`, twice.

## 3. The first thing next time

Read CI on the four pushes, then the tag commands for 0.9.4. After the tag:
its assets, and the sandbox run above. Then P22's readings, then P15, still
unopened: *allow* a server that does not resolve.

## 4. The machine, as it was left

- Installed: the `67695f6` dev MSI, tray running from it. Nothing was
  installed here; the upgrades ran in Windows Sandbox. **In the sandbox turn
  Smart App Control off first** (D-535), or every MSI waits over 90 seconds.
- `config.json`, `Run` and the audit chain read the same before and after
  every run here. The configured authority is **Pošta's test server**, so
  the new Settings will show *Drugi izdavalac*.
- `go test ./cmd/...` opens windows and test PIN dialogs for about 90
  seconds. Announce it.
- The one red test is A7 (`scripts/genicon`), red before the session.
- `dist/kept-0.9.3/` holds the per-machine package taken off the page.
