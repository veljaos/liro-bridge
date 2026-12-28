# Session 41 (Windows, the owner's machine) — predictions, written before each measurement

Each block is committed before the run it predicts, so git dates it. The
least certain prediction of each block is named. **P15 stays reserved.**
This session starts at **P36**.

---

## P36 — the v1 test build over the dev build on this computer (2026-12-28)

In Windows Sandbox, with the very package this computer was installed from
(`dist/session-39/liro-bridge-dev-x64.msi`, whose program has the installed
one's SHA-256), and the test build, `1.0.0-rc1`, installed over it by what a
double-click runs.

| | predicted |
|---|---|
| **P36a** | With the dev program running and its window closed: one product, 1.0.0, one process, the new one's, reporting `1.0.0-rc1`, with its icon and its `Run` entry. |
| **P36b** | The same with its main window open. |
| **P36c** | What a person has survives: the settings, the pairings, the audit log and the saved secrets have the same bytes after the install. |
| **P36d** | The test build is told of no update, since 0.9.5 is older. |
| **P36e** | The test build can be replaced by itself, as it will be by 1.0.0, whose number Windows sees as the same. |
| **P36f** | **Least certain:** going back. The published 0.9.5 over the test build is refused with the message about a newer version and changes nothing, so going back means uninstalling first. |

## P37 — rows 2.1 to 2.3 in WebView2 (2026-12-28)

In the sandbox. The program is the test build, except where a window needs a
certificate: there it is the same source with the software token, because the
sandbox has no card.

| | predicted |
|---|---|
| **P37a** | The server question at Windows' own text size of 225 %, with a server's ordinary address and with a very long one: the window grows, the address is whole and both buttons can be reached. |
| **P37b** | Left alone, the question closes by itself after 120 s, and the server is asked nothing. |
| **P37c** | Tab goes from *Ne dozvoli* to *Dozvoli* and back, with no click first. |
| **P37d** | The approval window with a server's address at the longest a real server can have: the address whole, the buttons on screen, the page not scrolling. |
| **P37e** | Settings with one, three and twenty servers in the list: the buttons stay on screen, the form scrolls, and *Ukloni* takes one server away, on screen and in the file, after which it is asked about again. |
| **P37f** | A server that does not answer is said in a box with the server's address. |
| **P37g** | **Least certain:** that Windows' text size, changed inside the sandbox, reaches a program started after it. |

## P38 — rows 3.1 to 3.3 on Windows, against `scripts/cloudserver` (2026-12-28)

In the sandbox, in Edge, with the same two programs.

| | predicted |
|---|---|
| **P38a** | A link clicked in Edge, with the program running: its question appears and there is still one program. |
| **P38b** | The same with the program not running: it starts, asks, and there is one. |
| **P38c** | The server is asked about once. *Ne dozvoli* sends it nothing at all. A refusal in the approval window reaches it as `CONSENT_DENIED`. |
| **P38d** | A signature reaches it, over the document it sent, and holds. |
| **P38e** | A job that wants its answer sent to another server is refused, and neither server is sent anything. |
| **P38f** | Eight links in a row are asked about one at a time, in the order they were clicked. A ninth, sent while eight wait, is said in a box. |
| **P38g** | **Least certain:** that a certificate which is not an authority, put in Windows' list of trusted ones, is enough for the program. |

**What none of it shows:** a real card and its PIN, Firefox, and the owner's
own computer. Those are the owner's.

---

## As read (2026-12-28)

The first run used a build of `7d710f8`. It found the two faults of D-547 and
D-548. The build for the owner is of `b8e7775`; what was repeated on it, or on
the same source with the software token, is marked **final**.

### P36

| | read |
|---|---|
| a | **Held, final.** The installer asks to close the program first; after *OK* one product, one process, the icon and the `Run` entry. |
| b | **Held, final.** 37 s, about 30 of them Windows waiting. |
| c | **Held, final, for the settings, the allowed servers and the audit log.** Pairings and saved secrets were not in the sandbox, so for them it was **not measured**. |
| d | **Held** on the first build. |
| e | **Held, final**, with an `rc2` made for it, in both directions. |
| f | **Held, final:** refused, nothing changed, the program still running. |

### P37

| | read |
|---|---|
| a | **Held, final**, with 21 and with 255 characters, at 100 % and at 225 %. |
| b | **Held, final:** closed after 120 s, the server asked nothing. A first run measured nothing, because the program was not installed at the time. |
| c | **Held, final.** Escape refuses. |
| d | **Held, final**, with the software token. |
| e | **False, then held, final.** Settings opened taller than the sandbox's screen and *Sačuvaj* was below its edge (D-548). That a removed server is asked about again was seen only after deleting the file, not after *Ukloni*. |
| f | **Held, final**, after 0.5 s. |
| g | **Held.** |

### P38

| | read |
|---|---|
| a | **Held, final.** Edge asks first whether to open Liro Bridge. |
| b | **Held, final.** |
| c | **Held, final.** |
| d | **Held, final:** level B-B, with the software token. |
| e | **Held, final.** |
| f | **Held, final, but the count was wrong.** One is in hand and eight wait, so it is the tenth that is dropped and said in a box, not the ninth. |
| g | **Held.** |

**Not predicted, and false:** with the program's main window open, a clicked link
did nothing until that window was closed (D-547).

---

## P39 — the second test build, before it is measured (2026-12-28)

In the sandbox, with the software token except where there must be no card.

| | predicted |
|---|---|
| **P39a** | With no reader, a link brings the approval window for a moment and then the box that says there is no reader. The server is told `CERT_NOT_FOUND`. |
| **P39b** | With one document its name is in sight before *Odobri*, and *Detalji* does not repeat it. With twelve, five names and "...i još 7". |
| **P39c** | The report of a server's request says "Rezultat je vraćen serveru https://localhost:8443." with nothing before it. |
| **P39d** | With the card read made to take five seconds, as on the owner's computer, the next request's window is on screen within two seconds of the last one's going, and says that it is looking for the certificate. |
| **P39e** | The server question has no strip: every point of it that is not text or a button is the window's white. |
| **P39f** | The build installs over the owner's present one, `1.0.0-rc1` from `b8e7775`, with everything kept. |
| **P39g** | **Least certain:** that a window which opens before its certificates still fits when they arrive, with long names and six of them. |

### P39 as read (2026-12-28, Windows Sandbox)

The package measured is the one the owner gets, from `9f316f9`. The approval and
report windows were seen in a build of the same source with the software token.

| | read |
|---|---|
| **P39a** | **Half held.** The window comes, goes, and the box says "Čitač kartica nije pronađen. Priključite čitač i pokušajte ponovo." The code told to the server was not read in this case. With the real package and no card service: the service's sentence, and `SMART_CARD_SERVICE_DOWN`. |
| **P39b** | **Held.** "Test 2.pdf" in sight; with twelve, "Ugovor 1.pdf" to "Ugovor 5.pdf" and "...i još 7". |
| **P39c** | **Held**, word for word. |
| **P39d** | **Held.** With a five-second card read the next window came 0.7 s after *Završi* and 1.2 s after *Otkaži*, and said "Tražim vaš sertifikat..." until the certificate came. |
| **P39e** | **Held**, by the picture and by `TestTheAskWindowsHaveNoStrips`. |
| **P39f** | **Held**, with the window closed and open. All five files kept were the same afterwards. |
| **P39g** | **False on the first build**, in a case the prediction did not name: forty very long names with *Detalji* open put *Odobri* under the window's edge (735 to 778 of 736). Fixed in `9f316f9`: as many names stay as leave the page within its window. |

The whole `cmd/liro-bridge` suite: 350 passed in the sandbox; the five that failed
there need Go, and pass on this computer. `internal/ui`: 67 passed, none failed.

## P40 — the kit for the Linux sitting, rehearsed before the owner gets it (2026-12-28)

On an Ubuntu 24.04 and a Fedora 44 made for this and removed after, with an Xvfb
and a headless Weston and no person. The packages installed as a person installs
them, and WebKit's own sandbox on.

| | predicted |
|---|---|
| **P40a** | Both packages install, and the desktop names `liro-bridge-open-link.desktop` for `liro-bridge://`. |
| **P40b** | **No `xdg-dbus-proxy` is left** after eleven windows, on either. |
| **P40c** | The log names `x11` under Xvfb and `wayland` under Weston. |
| **P40d** | `TestTheAskWindowsHaveNoStrips` holds in WebKitGTK as it did in WebView2. |
| **P40e** | **Least certain:** that a link opened with `xdg-open` reaches the program where there is no desktop to ask. |

## P41 — the validators on this computer, tried with the test certificate (2026-12-28)

Four documents as the owner will sign them, two with the timestamp of Pošta's test
service and two with none, signed by this program with the software token.

| | predicted |
|---|---|
| **P41a** | DSS, pyHanko and pdfsig call every signature whole in all four, the two invented people's in C and D among them. |
| **P41b** | One byte changed in what was signed, and one changed in the signature: all three reject both, in all four. |
| **P41c** | Text added to the page after signing: DSS and pyHanko reject it. **pdfsig does not**: it says "Not total document signed", which it also says of an honest earlier signature. |
| **P41d** | DSS's own word is `INDETERMINATE` for all: nobody issued the test certificate. |

### P40 as read (2026-12-28)

| | read |
|---|---|
| **P40a** | **Held**, on both. |
| **P40b** | **Held**: none before, none after, on Ubuntu (Xorg and Wayland) and Fedora (Wayland). |
| **P40c** | **Held**, in the log on both, and in the audit entry of a refusal on Xorg. |
| **P40d** | **Held**, on both. |
| **P40e** | **Held.** |

**What the rehearsal found was all in the kit**, and is fixed: it counted a window
nobody had answered as one left behind; it opened a document with a command that
does not exist; Fedora does not take a server's own certificate as an authority's;
and it did not find a program that ran since login.

### P41 as read (2026-12-28)

**All four held.** Not predicted: the older documents in `testdata/pdfs/local` have
timestamps our own verifier and pyHanko do not judge, for their digest (item 65)
and for how they are labelled. DSS judges the signatures whole.
