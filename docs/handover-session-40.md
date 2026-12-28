# Handover after session 40 (2026-12-28)

Entries **D-538 to D-544**; predictions `docs/s40-predictions.md`, P30 to P34.
**`v0.9.4` is published. `release/0.9.5` at `fb4322f` is green on CI, and the owner
releases it, typing the tag commands.**

## 1. CI, read on 2026-12-28

All three branches were pushed and are green: `master` (run 52194076914),
`release/0.9.5` (52194089661) and this one (52194114265). **For the first time the
Mac job signed a document from the first window to the report**, with Cmd+V in
Settings and no window under the Dock.

This branch has two runs for one push. The other, 52194109062, is marked failed
because GitHub had no Mac to give it for 15 minutes. Nothing in it failed.

## 2. The first step next time

1. **Is `v0.9.5` tagged?** Then read its release run to the end and verify the
   published files, as was done for 0.9.4. 0.9.4 updated to the published 0.9.5
   by its own button has not been tried: until then there is nothing to try.
2. This branch has commits after the push: the EU's list (D-542), the test of the
   server question (D-543), the guide (D-544). Read their CI, the Mac first.
3. Actions, *trusted-list*, *Run workflow*: once by hand, to see it green.

## 3. What is built and not measured

- Everything of this session's on macOS.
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
