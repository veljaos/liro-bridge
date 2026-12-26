# Handover after session 39 (2026-12-26)

All six blocks done as far as they go without the owner's hands. Entries
**D-527 to D-532**; predictions `docs/s39-predictions.md`, P20 to P22.
**Nothing on the branch since `dd0eb7b` is pushed; `v0.9.3` is tagged and
published by the owner.**

## 1. What is the owner's, in order of urgency

1. **0.9.3's update button installs the wrong package (D-528, D63).**
   Installed 0.9.1 and 0.9.2 do offer 0.9.3, and *Install now* takes the
   per-machine MSI: administrator rights, and by Microsoft's documents a
   second copy beside the first (not measured). Taking
   `liro-bridge-0.9.3-x64-per-machine.msi` off the page makes the button
   fail safely and send the person to the page. The lasting fix is code
   and a 0.9.4; **it is not written.**
2. **A real person's JMBG is in the public history (D-530)**, in every tag
   and on `master`. Gone from this branch's tree only. History, telling
   the person, and the 57 places in dated records are the owner's.
3. **D55: press Escape** (P22). Installer:
   `dist/session-39/liro-bridge-dev-x64.msi`, `d65655d`, Go 1.26.5,
   SHA-256 `cb21359239a6203cbe174c673cbe8c00babe605b19cb8d59e41153f25843f5a0`.
4. **SPEC sentences whose correction changes a promise (D-529)**: seven,
   listed there. §12.8 was one and is now true (D-531).
5. **B-T picked in Settings with no authority chosen** still gets two
   buttons (D-531, consequence 2).
6. **DigiCert or Sectigo in the list** needs their written yes (D-531).

## 2. What is built and not measured

- The three buttons with a card and an authority that is down. Row 1.5
  measured the old two (D-506).
- A FreeTSA timestamp on a signed document. Two bare requests were granted.
- macOS: CI was never given a runner on `dd0eb7b`, twice.

## 3. The first thing next time

**The owner's readings for P22, then D63's code if the owner wants 0.9.4.**
Then P15, still unopened: *allow* a server that does not resolve. P22b
refuses one, which is the other half.

## 4. The machine, as it was left

- Installed: the `67695f6` dev MSI, tray running from it. **The new one is
  not installed**; the owner installs it.
- `config.json` and the audit chain read the same before and after every
  run here. The configured authority is **Pošta's test server**, so the
  new Settings will show *Drugi izdavalac*.
- `go test ./cmd/...` was run here with `LOCALAPPDATA` redirected; it opens
  windows and test PIN dialogs for about 90 seconds. Announce it.
- The one red test is A7 (`scripts/genicon`), red before the session.
