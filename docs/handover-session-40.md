# Handover after session 40 (2026-12-28)

Entries **D-538 to D-541**; predictions `docs/s40-predictions.md`, P30 to P33.
**`v0.9.4` is published. `release/0.9.5` is prepared and NOT released: the owner
decides.**

## 1. Three branches to push, by the owner

`release/0.9.5`, `s40-master` onto `master`, and this one. The weekly check of
the Trusted List runs only once it is on `master`.

## 2. The first step next time

1. **CI on all three**, the two `macos` jobs above all. The Mac code of this session
   (an Edit menu, windows above the Dock) was never compiled here. `drive.py` now
   presses the signer's row, so its signing steps run for the first time.
2. Then 0.9.5, if the owner says so. It changes no signing code, so the four
   validators are not asked. **It should not wait long: 0.9.4 leaves its old
   process running when it is updated from (D-541), and every version before
   0.9.5 refuses list 38 (D-538).**
3. Actions, *trusted-list*, *Run workflow*: once by hand, to see it green.

## 3. What is built and not measured

- Everything of this session's on macOS.
- The Linux protections at a real login, on Wayland and on Xorg.
- A new signer accepted from a real list: the Ministry's lists announce nobody yet.
- The guide's Mac part, by anybody with a Mac. Its Linux part is from measured
  facts, but nobody has followed it from the first line to the last.

## 4. The machine, as it was left

- Nothing was installed on it, and the program on it was not touched. Its Trusted
  List cache is list 37 until a version that takes list 38 is installed.
- Window tests ran in Windows Sandbox. Linux ran in a separate WSL system made for
  this session and removed after it; the owner's own Ubuntu was only looked at.
- Six tests need Go and so fail in the sandbox; they pass on the machine.
