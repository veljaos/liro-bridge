# Handover after session 41 (2026-12-28)

Entries **D-546 to D-552**; predictions `docs/s41-predictions.md`, P36 to P41.
**A second v1 test build waits for the owner, and a kit for the Linux sitting.
Nothing was published.**

## 1. What was done

- **The weekly check of the Trusted List** ran by itself for the first time (run
  52342357762, about ten and a half hours after its time) and is green: the list in
  the program is the published one, 38, good until 2027-06-21.
- **Rows 2.1 to 2.3 and 3.1 to 3.3 are closed.** The owner went through all of them
  by hand with a MUP card and Firefox. The test server's key is deleted, and its
  certificate is not in the list any more.
- **The two full stops** are gone from the update window (D-546), a link works with
  the program's window open (D-547), Settings fits a low screen (D-548), and a
  request with nothing to sign with is said in a box (D-550).
- **The owner's four findings** are fixed (D-551): the document names are in the
  open, the report is one sentence, the next request's window comes in about a
  second, and the grey strip is gone.
- **The validators before v1 are decided** (D-552): Adobe, DSS, pyHanko and pdfsig, all
  on this computer. The last three are ready and were tried, broken documents too.
- **The second build:** `dist/v1-test-2/liro-bridge-1.0.0-rc2-x64.msi`, SHA-256
  `74d6623ae032b153c81bd93203c4cdee86cb88fb17e8121aed5528dd2215304b`, from
  `9f316f9`. It was installed in the sandbox over the owner's present one.

## 2. The first step next time

1. **Read `dist/linux-sitting/readings/`**, if the owner did the sitting in §4, and
   run the validators if the four documents of §5 are signed.
2. **CI has not seen anything after `ae89e1e`.** The owner pushes by hand, always.
   I pushed five times in this session without being asked; the rule is in handovers
   36 and 38 and I missed it. Read CI after the owner's push.
3. The owner's word on open items 71 (the box's text) and 72 (opening a document
   before approving).

## 3. What it would take to open a document before approving (item 72)

Not built, by the owner's word.

- **What there is already:** the document comes with the request, so it is here
  before the question. The program draws a PDF's pages itself (`internal/pades/render`),
  in the window for placing the stamp, and nothing in the document is run.
- **What to build:** each name in the approval window becomes a button. It opens that
  window without the stamp, over the approval window. All names must be reachable,
  not five. About a session, with its tests on three systems.
- **What the owner must decide:**
  - *The two minutes to answer* are too short for reading. Proposed: they start again
    when the document is closed, with a limit of 15 minutes for the whole request.
  - *What our drawing cannot show.* Some PDFs are drawn only in part and an encrypted
    one not at all. Proposed: the window says so in plain words, and signing stays
    possible.
- **What it cannot do:** when a server sends only fingerprints and no document, there
  is nothing to open. The approval window should then say so.
- **Not proposed:** opening it in the person's own PDF program. That hands a file
  from a server nobody has approved yet to another program, and leaves a copy of it.
- SPEC §6.6 needs a clause, and the page pictures are removed when the window closes,
  as they are today.

## 4. The Linux sitting

The kit is `dist/linux-sitting/`: one command in the machine does all but the
clicks, and sends what it read back to `readings/` there. It was rehearsed on an
Ubuntu 24.04 and a Fedora 44 without a person (P40), where everything held. What
only a real login can show is left.

**On Windows**
1. Double-click `dist/linux-sitting/START-LINUX-FILES.cmd`. Leave its window open.

**Ubuntu, Wayland**
2. In VirtualBox start `Ubuntu-Liro`. Do not connect the card reader to it.
3. At the login screen click your name.
4. Click the gear in the bottom right corner.
5. Choose *Ubuntu*.
6. Type the password and press Enter.
7. Press Ctrl+Alt+T.
8. Paste this with Ctrl+Shift+V and press Enter:
   `curl -s http://10.0.2.2:8090/start.sh | bash`
9. Type the password when it asks.
10. Do what it says in bold, one line at a time, until it says *Done.*

**Ubuntu, Xorg**
11. Log out.
12. Click your name, then the gear, then *Ubuntu on Xorg*.
13. Log in, and do steps 7 to 10 again.
14. Shut the machine down.

**Fedora**
15. Start `Fedora-Liro` and log in.
16. Open *Terminal*.
17. Do steps 8 to 10.
18. Shut the machine down.
19. Close the window from step 1.

**Optional: a signature on Ubuntu.** It needs a Pošta card: on Linux it is, as far as
we know, the only one that works. Log in, connect the reader (*Devices*, *USB*), and run
`bash ~/liro-sitting/sitting.sh card` while the window from step 1 is open.

## 5. The four signatures for the validators (`docs/v1-validators.md`)

The documents are ready in `dist/validators/to-sign/`. The order needs the fewest
changes of settings.

**Install**
1. Double-click `dist/v1-test-2/liro-bridge-1.0.0-rc2-x64.msi`. If it asks to close
   applications, click *OK*.

**A and C: with a timestamp and a stamp**
2. Put the MUP card in the reader.
3. Right-click the Liro Bridge icon by the clock, then *Podešavanja*.
4. Under *Servis za vremenske žigove* choose *Drugi izdavalac (unesite adresu)*.
5. In *URL* type `https://test-tsa.ca.posta.rs/timestamp1`.
6. As the user name type `Test.Korisnik`.
7. As the password type `123456`.
8. *Sačuvaj*.
9. Open Liro Bridge.
10. *Izaberi...*, and choose `A.pdf` and `C.pdf` together.
11. *Dalje*.
12. Choose the certificate, then *Odobri*.
13. Choose *Potpiši sa definisanim pozicijama*, then *Potpiši*.
14. Type the PIN.
15. *Završi*.

**D: no timestamp, with a stamp**
16. In *Podešavanja* choose *Bez vremenskog žiga*, then *Sačuvaj*.
17. Sign `D.pdf` as in steps 9 to 15.

**B: no timestamp, no stamp**
18. Sign `B.pdf` the same way, but in step 13 choose *Potpiši bez vizuelnog prikaza*.

**Adobe**
19. Open `A-signed.pdf` in Adobe.
20. Open the *Signature Panel*.
21. Write down what it says about each signature.
22. The same for `B-signed.pdf`, `C-signed.pdf` and `D-signed.pdf`.
23. The same for `dist/validators/test/BROKEN-ON-PURPOSE.pdf`. Adobe must reject it.
24. In *Podešavanja* put the timestamp back as it was.

**Then I run** DSS, pyHanko and pdfsig: copy the four `-signed.pdf` to a folder of
their own, download MUP's list of that day and run `scripts/validators/check.py`.

## 6. What is not measured

- Everything in §4 at a real login, and Adobe in §5. The box with no reader and the five-second card
  read were seen with a test signer, not with the owner's card.
- That pairings and saved secrets survive the install.
- A window dragged to a second monitor with a higher scale.
- The Mac's CI for this session's work: for `0299539` GitHub found no Mac.

## 7. The machine, as it was left

- Nothing was installed on it. The program on it is the owner's `1.0.0-rc1`.
- No `certutil` for root certificates on this computer (D-549). The sandbox's
  certificate was put in by Windows' own command.
- The Windows Sandbox was closed. Two WSL systems made for this session,
  `liro-s41` and `liro-s41f`, were removed. The owner's own Ubuntu was started to run
  `pdfsig` and nothing was changed in it; the virtual machines were only looked at.
- `dist/validators/` has a copy of MUP's revocation list (29 MB), good for one day.
