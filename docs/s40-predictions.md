# Session 40 (Windows, the owner's machine) — predictions, written before each measurement

Each block is committed before the run it predicts, so git dates it. The
least certain prediction of each block is named. **P15 stays reserved.**
This session starts at **P30**.

---

## P30 — the whole way from an installed old version to the signed 0.9.4 (2026-12-28)

In Windows Sandbox, with the packages published on the releases page and the
page itself. The old program finds the release by its own check, its own
*Instaliraj sada* is pressed, and nothing is given to it by hand.

| | predicted |
|---|---|
| **P30a** | **Per-user 0.9.2:** the window offers 0.9.4 within a minute; after the button there is one product, 0.9.4, one process, the new file's, with `Run` set and its icon registered. |
| **P30b** | **Per-user 0.9.3:** the same. |
| **P30c** | **Per-machine 0.9.2:** it is refused with the installer's message about the administrator, and 0.9.2 stays installed and whole. Its agent is gone until it is opened again. |
| **P30d** | The file the old program downloaded is, by its SHA-256, the published per-user package. |
| **P30e** | **Least certain:** that the old program's 20-second limit on the download is not reached here. On a slower line it would be, and then nothing is installed and the window vanishes (D-535). |

**What would show each false:** the registry, the products, the file's
version and hash, the processes and the program's own log, read inside the
sandbox after each case.

### P30 as read (2026-12-28)

All five held.

| | read |
|---|---|
| P30a | offered after 47 s; after the button one product, 0.9.4, one new process, icon registered, `Run` present |
| P30b | offered after 46 s; the same |
| P30c | refused with the installer's message about the administrator; 0.9.2 whole; its agent gone until opened again |
| P30d | the downloaded file's SHA-256 is the published per-user package's |
| P30e | the 20-second limit was not reached here. **That says nothing about a slower line**, where 0.9.2 and 0.9.3 still have it |

---

## P31 — 0.9.5 over the published 0.9.4 (2026-12-28)

In Windows Sandbox, the published per-user 0.9.4 with list 37 in its cache,
then a 0.9.5 built here from `release/0.9.5`, installed over it while it runs.

| | predicted |
|---|---|
| **P31a** | 0.9.4 refuses list 38 and says so in its log; its cache stays at list 37. |
| **P31b** | After the install there is one product, 0.9.5, and one process, the new file's. |
| **P31c** | 0.9.5 with that same cache ends with list 38, and its log has no refusal and no word of an outdated list. |
| **P31d** | **Least certain:** a 0.9.5 whose network is off and whose cache is list 37 uses the bundled list 38. |

## P32 — the three Linux window protections (2026-12-28)

Ubuntu 24.04, GTK 4.14, an Xvfb server and a headless Weston beside each
other. No desktop, no person.

| | predicted |
|---|---|
| **P32a** | With the X server there and a Wayland session whose socket does not answer, the program before this change opens on X11, and after it opens nothing. |
| **P32b** | `GDK_BACKEND=x11` does not get round it. |
| **P32c** | In an Xorg session the windows are on X11, the sentence is on the approval screen in three languages, and Approve stays inside the window. |
| **P32d** | **Least certain:** with Weston answering, the display is named `wayland` with nothing linked beyond what the program links already. |

### P31 as read, and P33 (2026-12-28)

P31a, P31c and P31d held. **P31b was false, twice:** after 0.9.5 was installed
over a running 0.9.4 there were two processes, and still two after 20 seconds.
The old one had no tray window left. Windows Installer had closed that window,
which since 0.9.4 is one it can reach, and closing it did not end the agent. The
new version looks for older ones by their windows and found none.

**P33**, written before the corrected build is tried the same way:

| | predicted |
|---|---|
| **P33a** | The corrected 0.9.5 over the published 0.9.4: one process, the new one's, within about 10 seconds of the install, and the log says that one was ended. |
| **P33b** | A later version over the corrected 0.9.5: the old one ends by itself, before the new one looks. |
| **P33c** | **Least certain:** the same with 0.9.4's main window open. |

### P32 and P33 as read (2026-12-28)

All of P32 held: with the request taken out on a copy, all four Wayland cases
opened on X11, `GDK_BACKEND=x11` among them; with it, none opened.

**P33a was false once, then held.** The first correction looked for a process of
the same file, and Windows Installer had renamed the file under it, to
`C:\Config.Msi\16b05f.rbf`. With the process known by the name it was started
by, one process is left 6 seconds after the installer ends. P33b held: the old
one was gone before the new one looked. P33c held.

---

## P34 — the server question in a wide font, as the program opens it (2026-12-28)

Open item 68 was read from a test that opens the page at 420 by 406 and measures
it there. The program does one thing more: it makes the window as tall as the page
needs (`fitWindow`, D54). That step has never been measured on Linux.

Ubuntu 24.04 with DejaVu only, Xvfb and headless Weston, the two windows that ask
about somebody by name, a 255-character address, three languages.

| | predicted |
|---|---|
| **P34a** | At 420 by 406, without the growing, the old result comes back: 9 points over in Latin script, 45 in Cyrillic. |
| **P34b** | With it, the window ends tall enough: the whole address and both buttons on screen, nothing to scroll. |
| **P34c** | On a screen too small for that, the button that allows is not on screen before all of the address has been. |
| **P34d** | **Least certain:** P34b on Wayland as on X11. GTK may take the new size later than the program waits for it. |

### P34 as read (2026-12-28)

All of it held. With DejaVu the page needs 415 points in Latin script and 451 in
Cyrillic, the window opens at 406, and it ends at 415 and 451: on X11 and on
Wayland, with nothing to scroll. The pairing window grows from 369 to 452. With
the growing taken out on a copy, the test fails on all four desktops.

The first reading said 429 in Cyrillic. The font file for that run left out the
system's own font rules; with them back it was the 451 of item 68.

---

## P35 — the published 0.9.4 to the published 0.9.5, by its own button (2026-12-28)

Windows Sandbox. The files are the ones on the release page. 0.9.4 starts with
list 37 in its cache, as on a machine that had it before 21 December.

| | predicted |
|---|---|
| **P35a** | 0.9.4 offers 0.9.5 within a minute. After *Install now* there is one product, 0.9.5, one process, the new one's, with its icon, and its log says that an older process was ended (D-541). |
| **P35b** | The same with 0.9.4's main window open. |
| **P35c** | The file 0.9.4 downloads has the published per-user package's SHA-256. |
| **P35d** | 0.9.4 refuses list 38 before the update. 0.9.5 takes it after, and its cache holds 38. |
| **P35e** | 0.9.3, which most people may still have, goes to 0.9.5 the same way, through the older button. |
| **P35f** | **Least certain:** a per-machine 0.9.4 is offered the per-machine package, and either it asks for the administrator and replaces itself, or it is refused and stays whole. |

### P35 as read (2026-12-28)

| | read |
|---|---|
| P35a | held, twice: offered after 44 to 45 s; one product, one process, its icon and its `Run` entry. **False in one part:** the log says nothing about an older process ended, because there was none. 0.9.4 stops itself when its own button is used; D-541's fault is for a package opened by hand. |
| P35b | held |
| P35c | held; the installed program's SHA-256 is also the published `.exe`'s |
| P35d | the refusal by 0.9.4 was read in P31, and here its cache stayed at 37. 0.9.5 took list 38, not always at the first try: see below |
| P35e | held |
| P35f | it replaced itself, with the per-machine package and no question. The sandbox's user is an administrator, so **this says nothing about what an ordinary person is asked** |

**The list stayed at 37 in two of the four cases** when the new program asked for it
seconds after the update. Repeated with the log in view: `lookup www.mit.gov.rs: no
such host`, once, and list 38 a second later. The published 0.9.5 on its own took
it in five tries of five. In the first two cases the log was not kept, so that
they had the same cause is likely and not seen. Nobody is worse off meanwhile:
0.9.5 uses the list 38 it brought.
