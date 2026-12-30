# Session 42 (Windows, the owner's machine) — predictions, written before each measurement

Each block is committed before the run it predicts, so git dates it. The
least certain prediction of each block is named. **P15 stays reserved.**
This session starts at **P42**.

---

## P42 — a batch that is still being signed at the 30-minute limit (2026-12-29)

520 documents with the test key, each signature made to take 3.6 s so that the
limit falls at about the 500th. The real signing window's own batch, in the
sandbox, in real time. The program as it is, before anything is changed.

| | predicted |
|---|---|
| **P42a** | About 500 documents are signed, and every signed file on the disk is whole and verifies. |
| **P42b** | The batch does not stop at 30 minutes. Each of the remaining documents is tried and fails, at once. |
| **P42c** | The report names every one of them, with the reason "Kartica nije uspela da napravi potpis." That is not true: nothing was wrong with the card. |
| **P42d** | A program or server that sent the batch is told `SIGN_FAILED` for each, which says the same untrue thing. |
| **P42e** | **Least certain:** signed + failed + not tried is 520, so nothing is missing from the count. |

## P43 — rc3 over each published version, and its uninstall (2026-12-30)

The published 0.9.2, 0.9.3, 0.9.4 and 0.9.5, each installed in Windows Sandbox with its
own settings changed and its program running, then rc3 started as their update
button starts it (`msiexec /i … /qb`). Last, rc3 uninstalled while it runs.

| | predicted |
|---|---|
| **P43a** | Each ends with rc3 installed once, and one entry in Windows' list of programs. |
| **P43b** | Exactly one program runs after it, and it is rc3. |
| **P43c** | The settings and the audit log are the same bytes as before. |
| **P43d** | **Least certain:** the two new pictures of the guide are there. They were added to a group of files that the old version also has. |
| **P43e** | After the uninstall no Liro Bridge is running (D64), and the audit log is still there. |

## P44 — rc3 on Linux (2026-12-30)

| | predicted |
|---|---|
| **P44a** | Both packages install on a new Ubuntu 24.04 and Fedora 44, also over 0.9.9-rc1's package. |
| **P44b** | The window tests hold in WebKitGTK, the ones about the new document page too. |
| **P44c** | A document opened on Linux shows its page: the picture is found by the address the page asks for. **Least certain:** nothing has opened that window on Linux before. |

### P43 as read (2026-12-30, Windows Sandbox)

Each version was updated twice: as its button does it, where the old program ends
by itself, and by hand, where Windows asks and *OK* is clicked with the mouse.
**The real button was not pressed**: it takes only what is on the release page.

| | read |
|---|---|
| P43a | held, 8 of 8 |
| P43b | held, 8 of 8. **But the first try by hand could not be finished**: D-558 |
| P43c | held, 8 of 8 for the settings; the audit log was compared in two (0.9.2 by hand, 0.9.4 as by the button) |
| P43d | held |
| P43e | held |

The installers read are those of `ad50262`.

**Two things that were mine and not the program's.** Installing took two minutes in
the sandbox: its Smart App Control asked Defender, which does not run there. And
pressing *OK* through the accessibility interface did nothing; a real click did.

### P44 as read (2026-12-30, two Linux systems made for this in WSL)

| | read |
|---|---|
| P44a | held, over the published 0.9.9-rc1 too, and the settings stayed |
| P44b | the suites pass on Ubuntu, and the kit's tests on Ubuntu (Xorg and Wayland) and Fedora (Wayland). **There is no test of the document page on Linux**: those tests are Windows' own |
| P44c | held, seen in pictures on Ubuntu: a request from the test server, the name clicked, the page drawn, zoomed and closed, then approved and signed; the server's own check says that the new signature holds |

**A link opened in a WSL Linux goes to Windows.** Fedora's `xdg-open` found
Windows and handed the test link over. The owner's program was running; its log has no trace
of the link, no window opened and nothing was changed. The two systems were
then cut off from Windows (`interop` off), and the readings above are from after that.

### P42 as read (2026-12-29 and 2026-12-30, Windows Sandbox, in real time)

| | before D-555 | after D-555 |
|---|---|---|
| signed | 498 | 499 |
| failed | 22, each tried | 1 |
| not tried | 0 | 20 |
| the reason in the report | "Kartica nije uspela da napravi potpis." | the 30 minutes ran out, and every document that was not signed is named |

P42a to P42c and P42e held. P42d was read in the code and by a shorter test, not in the
half-hour run. A batch is now told `SESSION_EXPIRED`.

### The last build, once more (2026-12-30)

rc3 from `4061921` over 0.9.5; v1 built from the clean repository over that rc3; and the
per-machine rc3 over the per-machine 0.9.5: each ends with one program running, the new one.
The per-user package refuses a per-machine install, as it should.
