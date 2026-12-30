# Handover after session 39 (2026-12-26)

Entries **D-527 to D-537**; predictions `docs/s39-predictions.md`, P20 to
P29. **`v0.9.3` is published. `v0.9.4` is ready: pushed as `adabe24`, CI green
in all four jobs (run 51974724673), an update over a running program tried in
the sandbox through the installer's normal windows. It is NOT tagged.**

## 1. The first step next time: tag 0.9.4

The owner types these in PowerShell, one at a time, and stops at any
difference. It changes no signing code, so the four validators are not asked.

1. `cd C:\Users\Veljko\Desktop\liro-bridge`
2. `git ls-remote origin refs/heads/release/0.9.4`
   must say `adabe24ee4b1d968c39bdc6cd87fb218fc864dc7`
3. `git -c user.name=Unusual312 tag -a v0.9.4 adabe24ee4b1d968c39bdc6cd87fb218fc864dc7 -m "Liro Bridge 0.9.4"`
   says nothing
4. `git rev-parse "v0.9.4^{commit}"`
   must say `adabe24ee4b1d968c39bdc6cd87fb218fc864dc7`
5. `git tag -l --format="%(objecttype) %(taggername) %(contents:subject)" v0.9.4`
   must say `tag Unusual312 Liro Bridge 0.9.4`
   (if 4 or 5 is wrong: `git tag -d v0.9.4`, and nothing has left the machine)
6. `git push origin v0.9.4`, which cannot be fully undone
   ends with `* [new tag]  v0.9.4 -> v0.9.4`

Then, not the owner's: the run to its end, the published assets verified, and
in the sandbox an installed 0.9.2's own update button to the signed 0.9.4,
which could not be tried before.

## 2. After that, in this order

1. **CI's Mac, on this branch's last push.** The first run ever to start
   (51974743054) failed in the unit tests: two of dyld's phrases, corrected
   (D-537). So **`build/macos/drive.py` has still never run** (P29). Its first
   run will mostly find its own mistakes: read its table, then its pictures.
2. **One key from the owner**, in the next build they install: Settings, Tab
   to the language list, Escape. It should close. It is not in 0.9.4: Escape
   in Settings is on this branch only.
3. v1's four validators, when there is a v1 test build
   (`docs/v1-validators.md`). Where PKS and eUprava take a document is asked
   then and not before.

The owner answers for the three people themselves.

## 3. What is built and not measured

- An update by an account that is not an administrator.
- The three buttons with a card and an authority that is down, or none set.
- D54 with Windows' own text size turned up; it was measured with the view that leaves.
- `release-macos` in `release.yml`: only a tag of this branch's line runs it.

## 4. The machine, as it was left

- Installed: the session-39 dev build (`d65655d`). The computer was shut down after this.
- **Window tests run in Windows Sandbox, not here**: they took the owner's tray icon once (D-536). In a new sandbox turn Smart App Control off first (D-535).
- The whole suite last ran on `3ef6a4f`, all green but A7 (`scripts/genicon`), red before the session. After D-537 only what it touches was run: the Settings, stamp and Escape windows, `pkcs11`, guards, lint.
- pyHanko does not load here without help: `scripts/validators/check.py` gets past it; `testdata/pdfs/made-up/make.py` needs the same line.
