# Handover after session 40 (2026-12-28)

Entries **D-538 to D-545**; predictions `docs/s40-predictions.md`, P30 to P35.
**`v0.9.4` and `v0.9.5` are published and verified. 0.9.5 is the latest. Nothing
waits to be released.**

## 1. Where the branches are

- `master` at `5a62ae5` and `release/0.9.5` at `fb4322f`: green, nothing to push.
- **This branch, for v1:** green at `6242a3a` in both runs (52198566608 and
  52198562110), all 21 steps of the Mac's check held. After it there are only
  commits to `docs/`: the predictions, the record of 0.9.5 and this handover.
- Run 52194109062 stays red on GitHub: it got no Mac for 15 minutes. Nothing in it
  failed, and the same commit is green in 52194114265.

## 2. The first step next time

1. **The weekly check of the Trusted List** was due for its first run on Monday
   2026-12-28 at 06:23 UTC. Read it under Actions, *trusted-list*. If GitHub did
   not start it, *Run workflow* once by hand.
2. Then what stands before v1: `docs/open-items.md`. From this session, items 64
   (the program runs on after an uninstall) and 69 (CI skips every Linux window
   test, the proof of D-543 among them).
3. The rule about the EU's list (D-542) is on this branch only, by the owner's
   decision. 0.9.5 and `master` do not have it, so another change of the
   Ministry's certificates before v1 needs a release, unless a list announced it
   first. The weekly check says so.

## 3. What is built and not measured

- macOS on a person's own Mac, with a real card. On CI's Mac this session's work is
  measured, with a made-up signer.
- What an ordinary, non-administrator account is asked when the per-machine
  package updates itself (P35f).
- The Linux protections at a real login, on Wayland and on Xorg.
- A new signer accepted because the Ministry announced it: its lists announce
  nobody yet. Accepted because the EU's list names it: done, with the real lists
  and the live servers (D-542).
- The guide's Mac part, by anybody with a Mac. Its Linux part is from measured
  facts, but nobody has followed it from the first line to the last.

## 4. The machine, as it was left

- Nothing was installed on it, and the program on it was not touched. Its Trusted
  List cache is list 37 until a version that takes list 38 is installed.
- Window tests ran in Windows Sandbox. Linux ran in a separate WSL system made for
  this session and removed after it; the owner's own Ubuntu was only looked at.
- Six tests need Go and so fail in the sandbox; they pass on the machine.
