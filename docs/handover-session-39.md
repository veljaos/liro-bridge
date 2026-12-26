# Handover after session 39 (2026-12-26)

Entries **D-527 to D-536**; predictions `docs/s39-predictions.md`, P20 to
P29. **`v0.9.3` is published. `v0.9.4` is built, tried over running programs in
the sandbox, committed on `release/0.9.4` as `adabe24`, and NOT tagged.**

## 1. What is the owner's

1. **Two pushes**: `release/0.9.4` and this branch.
2. **0.9.4's tag**, after CI on `adabe24` is green. It changes no signing code.
3. **D55: press Escape** (P22), still unread, in the session-39 build that runs on the machine.
4. **Whether the third parties are told.** The record for the owner's file is outside the repository.
5. **PKS and eUprava: where a document is uploaded** (`docs/v1-validators.md`). No page was found.
6. **DigiCert or Sectigo in the list** needs their written yes (D-531).

## 2. What is built and not measured

- **macOS: everything `build/macos/drive.py` does** (P29). It has never run. The first run will mostly find the script's own mistakes; read its table, then its pictures. The `macos` job is red until every required step holds.
- `release-macos` in `release.yml`: only a tag runs it.
- The old update button to 0.9.4 with a real signature: only after the tag, in the sandbox, with 0.9.2 installed.
- An update by an account that is not an administrator.
- The three buttons with a card and an authority that is down, or none set.
- D54 with Windows' own text size turned up; it was measured with the view that leaves.

## 3. The first thing next time

CI on both pushes, to the end. Then 0.9.4's tag commands, its five assets, and
the sandbox run above. Then P29, and P22's readings.

## 4. The machine, as it was left

- Installed and running: the session-39 dev build (`d65655d`), PID 13188 when this was written.
- **Window tests run in Windows Sandbox, not here**: they took the owner's tray icon once (D-536). In the sandbox turn Smart App Control off first (D-535).
- The one red test is A7 (`scripts/genicon`), red before the session.
- `dist/kept-0.9.3/` holds the per-machine package taken off the page.
- pyHanko does not load here without help: Python 3.11 stops on a certificate in the Windows store. `scripts/validators/check.py` gets past it; `testdata/pdfs/made-up/make.py` needs the same line.
