# Session 39 (Windows, the owner's machine) — predictions, written before each measurement

Each block is committed before the run it predicts, so git dates it. The
least certain prediction of each block is named. Results are not written
here; they are in the decision entries that read the run.

**P15 stays reserved** for the origin block, as sessions 36 to 38 left it.
This session starts at **P20**.

---

## P20 — the 0.9.3 release run (2026-12-26)

Written before the tag exists. The owner types the tag.

| | predicted |
|---|---|
| **P20a** | The run has **two jobs**, `build` and `release`, both `success`, and no Linux job. |
| **P20b** | The page has **exactly five assets**: `liro-bridge-0.9.3-x64.msi`, `liro-bridge-0.9.3-x64-per-machine.msi`, `liro-bridge-0.9.3-x64.exe`, `release.json`, `release.json.sig`. |
| **P20c** | `releases/latest` answers `v0.9.3`, not a draft and not a prerelease. |
| **P20d** | Downloaded from the page, the five files pass **this tree's** `verifyrelease` (the keys an installed agent embeds), every SHA-256 agrees with `release.json`, and `--version` says `liro-bridge 0.9.3` with revision `05b91e8`. |
| **P20e** | All three Windows artefacts are **unsigned** by Authenticode, as the notes say. |
| **P20f** | **Least certain:** that nothing in the run differs because two months have passed since the last release. The workflow is v0.9.2's, but `windows-latest` and the `@v4`/`@v5` actions are not pinned to what ran then. Today's branch run passed the same `build.ps1` on the same image label, which covers `build` and not the `release` job. |

**What would show each false:** the run read job by job and step by step,
and the assets downloaded from the public page and checked, not the run's
own conclusion.

---

## P21 — DECISIONS 3 and 4 in the program (2026-12-26)

Written before the code. No card is used and no document is signed.

| | predicted |
|---|---|
| **P21a** | **As the program stands, choosing FreeTSA by address alone would send it another authority's credentials:** `buildTSAClient` attaches `tsaUser`, `tsaPassword` and the client certificate to whatever address is configured. A test with Pošta's credentials saved and the free item chosen fails until the connection comes from the item. |
| **P21b** | FreeTSA's answer passes our own client: nonce, imprint and time all accepted. D-521's request was `openssl`'s, never ours. |
| **P21c** | Two requests sent back to back through the client built for the free item leave at least one second apart; today they do not. FreeTSA's limit is one a second per address. |
| **P21d** | **Least certain:** that the settings window still has exactly one scrolling region and no sideways overflow in `sr-Cyrl` at the owner's text size with four items and their sentences added. |
| **P21e** | A configuration written before this keeps behaving as it did: an address with no recorded choice is still used, with its credentials, and is shown as *other*. |

**What would show each false:** the named tests, red first; for P21b one
request with a random digest to the live service.

---

## P22 — Escape, pressed by the owner on the build of `d65655d` (2026-12-26)

Written before the build is installed. The owner installs it and presses
the keys; nothing is opened by me. No card is needed and nothing is signed.

| | predicted |
|---|---|
| **P22a** | **Settings**, opened from the tray and **not clicked first**: Escape closes it. The log says `settings: Escape sent cancel`. |
| **P22b** | **The origin window**, raised by a link to `primer.invalid`, not clicked first: Escape refuses. No box follows, and `cloud-origins.json` is not created. |
| **P22c** | **The signing window** at the certificate step: Escape goes back to the documents and the window stays; a second Escape closes it. One *denied* entry is added to the audit chain. |
| **P22d** | **Tab** in Settings moves a visible focus ring. |
| **P22e** | **Least certain:** the *not clicked first* half of P22b. That window opens over other work, Windows may leave the keyboard with whatever was in front, and then no key of ours can arrive however right the page is (D-504 measured it opening without the foreground). If it fails there and works after one click, D55 is fixed and this is a different question. |

**P22, read by the owner's hands on the installed session-39 build, 2026-12-26.** **a was half false:** with the focus in the language list Escape did nothing; after one click on empty space it closed Settings. The rule that spared an *open* list spared a closed one too. Fixed (D-537). b held, and so did e: Escape refused the server at once, **with no click**. c held: the first went back to the documents, the second closed the window, no clicks. The owner did not speak of the audit entry or the log. d: Tab moved the focus to the language list.

---

## P23 — the update button in 0.9.4, and the upgrade in Windows Sandbox (2026-12-26)

Written before the code and before the sandbox is opened. The old programs
are the published 0.9.1, 0.9.2 and 0.9.3 packages. Nothing is installed on
the owner's machine.

| | predicted |
|---|---|
| **P23a** | Given a 0.9.4 manifest, the **unmodified** picker of v0.9.1, v0.9.2 and v0.9.3 takes the per-user package, and all three parse a manifest with one field they do not know. |
| **P23b** | **A per-user 0.9.1, 0.9.2 and 0.9.3** given the per-user 0.9.4 as the old button gives it (`msiexec /i … /qb`): each is replaced, one product is left, the file is 0.9.4's, and the autostart entry is not left pointing at nothing. |
| **P23c** | **A per-machine 0.9.2** given the per-user 0.9.4 by the old button: with no new rule in the package it installs a second copy beside the first. **With the rule: it refuses with a message, and the installed 0.9.2 is untouched.** |
| **P23d** | A per-machine 0.9.2 given the per-machine 0.9.4 is replaced. |
| **P23e** | **D-528's documented and unmeasured half:** the per-machine 0.9.3 given to a per-user 0.9.2 leaves two copies. |
| **P23f** | 0.9.4's own choice, run from each installed place: per-user from the profile, per-machine from Program Files. |
| **P23g** | **Least certain:** whether the agent is running after the update. The old agent stops itself and nothing in the package starts the new one, so I expect **no agent until the next sign-in**, as in every release so far. |

**What would show each false:** the registry, the file's version and hash
and the installer's own log, read inside the sandbox after each step.

---

## P24 — the timestamp's authority, read against the Trusted List (D61, 2026-12-26)

Written after one reading and before any code. **The reading:** every
`TSA/QTST` service in the bundled list carries the certificate of one
timestamp unit; none carries a CA. `verify.ChainTrusted` looks for a service
whose *subject* is the certificate's *issuer*.

| | predicted |
|---|---|
| **P24a** | **Today's verifier calls a timestamp from a listed unit untrusted**, always: a list holding the unit's own certificate, granted, gives `TimestampChainTrusted` false. |
| **P24b** | **Today's verifier can be told the wrong certificate:** a token that carries the unit's certificate and its issuer's gives whichever comes last, not the one that signed. |
| **P24c** | A token that merely *carries* a listed unit's certificate, signed by another key, must not be called trusted. Nothing checks the token's own signature today, in the client or in the verifier. |
| **P24d** | The 30-odd timestamps in the three real documents on this machine are not needed: made-up units and a made-up list decide all of it. |
| **P24e** | An audit log written before the new field verifies unchanged, and an entry whose field is altered does not. |
| **P24f** | **Least certain:** that FreeTSA's real token passes the new signature check and is reported *not on the list*, rather than *could not be checked* because of a shape the parser does not read. |

**P24, read.** a held: the old check called all seven timestamps in the real documents here untrusted, and five of them are Pošta's own, on the list. b, c and e held, by tests that were red first. d held for deciding the rule; the real documents are what showed the size of it. **f held:** the two real FreeTSA tokens pass the signature check and are *not on the list*; the five from `RS-GOV TSA` are qualified.

## P25 — the server question at any text size (D54, 2026-12-26)

The page is laid out in a small window to stand for a large text size:
WebView2 applies Windows' text size as a zoom of the whole layout (D-502), so
150 % is a 280×270 view of a 420×406 page and 225 % is 187×180.

| | predicted |
|---|---|
| **P25a** | On today's page, at 280×270 and 187×180, the origin's visible height is **zero or less than one line**, for an ordinary address and for one of 255 characters. |
| **P25b** | **The pairing window has the same defect**: the same region, the same rule, and the application's name in it. |
| **P25c** | With the window grown by what the page says it needs, the whole of both fits at 150 % on this machine's screen; at 225 % the 255-character one does not fit any window, and the page says so and does not offer *Allow* until the end of it has been on screen. |
| **P25d** | **Least certain:** that the ratio a page can measure (its own view against what was asked for) is the ratio the window has to grow by, once the window's frame and rounding are in it. |

**P25, read.** a and b held: the old pages gave 51 failures at the small sizes, the pairing window's among them. c held, in the sandbox, at sizes standing for 150 % and 225 %. d held. **Not measured with Windows' own text-size setting turned up**, only with the view it leaves.

## P26 — `dlerror` on another thread (D51, 2026-12-26)

| | predicted |
|---|---|
| **P26a** | On Linux too, with other goroutines keeping the scheduler busy, some of a few thousand failed loads come back with **no words** from the two-call code. |
| **P26b** | With both calls made inside one C function, none does. |
| **P26c** | dyld's words for a missing library, a missing symbol, the wrong architecture and a file that is not a library, produced for real on CI's Mac, match four of the four recalled patterns. **Least certain:** the last two. |

**P26, read.** a held, and it was not "some": 147, 172 and 235 of 19,200 failed loads had no words. b held: none in 15 runs. **c was false for two of the five phrases**, one of them one of the last two: read on CI's Mac (run 51974743054), and corrected (D-537).

## P27 — the missing tray icon, and an install over a running agent (2026-12-26)

The owner's finding on this machine. Read before this was written: PID 13640
started at 12:54:03 and logs commit `67695f6`, so it is the program from
**before** the 16:06 install; Restart Manager's events 10006 say it "could not
be shut down"; the new agent "handed it the request and stopped"; `HKCU\…\Run`
had `LiroBridge` at 15:37 and has none now; Explorer's record of our icon's
GUID was written at 15:40:56, during my window tests, and names a test's
temporary `shared.exe`. **To be reproduced in Windows Sandbox with the
published 0.9.2 and the built 0.9.4, unmodified:**

| | predicted |
|---|---|
| **P27a** | A second agent process that does not see the first (another data folder) **takes the first one's icon away**: its `NIM_ADD` is refused because the GUID is in use, and our recovery deletes it. The first one's icon does not come back when the second ends. |
| **P27b** | With the GUID now recorded for the other path, an agent started from the installed path gets its icon back or fails to start. **Least certain which**; Microsoft documents that a GUID is bound to its file's path. |
| **P27c** | **0.9.4 installed over a running 0.9.2 by hand** (no update button) leaves the old one running, the new one gone, and no `Run` entry: no agent after the next sign-in, and the old code until then. |
| **P27d** | The same with `/qn` leaves no `Run` entry either. |
| **P27e** | After Explorer is restarted the agent has no icon: its window is message-only, and `TaskbarCreated` is a broadcast, which such a window does not receive. |

**P27, read in Windows Sandbox (build 26100) with the unmodified programs.** a held: the first icon went and did not come back. b: the icon **comes back** when the agent is started from its own place. **c was false, and worse than predicted:** 0.9.4 has no single-agent rule (D-344 is on this branch only), so **both ran**, the old one on port 17580 and the new one on 17581, and `Run` was there because the new one wrote it. What the owner's machine showed, the new one leaving and no `Run`, is the same install with a build that has the rule. d held. e held. **Why nothing closed it:** Restart Manager records the application as type 5, console, status 17, error on stop.

## P28 — the same installs with the fix (2026-12-26)

Written before they are run. Through the installer's normal windows, its
question answered by its own OK button, for each of its two answers.

| | predicted |
|---|---|
| **P28a** | 0.9.1, 0.9.2 and 0.9.3 running, main window closed: 0.9.4 installed by double-click's command leaves **one** process, the new file's, with `Run` set and the icon registered. |
| **P28b** | The same with the agent's **main window open**, and with a second process holding a window (the desktop shortcut's). Nothing old is left. |
| **P28c** | The answer *do not close applications* ends the same way. |
| **P28d** | 0.9.4 to a later version: the same. |
| **P28e** | `/qn` over a running 0.9.2: the old one runs on until the next sign-in, `Run` stays, and nothing else is lost. |
| **P28f** | After Explorer is restarted the icon is back within a second, and an icon taken by an old version's second copy is back within 15 seconds. |
| **P28g** | An uninstall still removes `Run`. |
| **P28h** | **Least certain:** that with Restart Manager turned off for this package the question does not appear at all and nothing asks for a restart. If so it is the better installer. |

**P28, read in Windows Sandbox, through the installer's own windows.** a, b, c, d, e, f and g held; an icon taken by an old copy was back 4 s after that copy ended. **h was false:** with Restart Manager turned off the installer still asks, and with a window open it asks behind that window, where nobody sees it. So Restart Manager stays on, and an install over an open window takes 35 to 40 s, 30 of which are Windows waiting.

## P29 — the packaged application on CI's Mac (2026-12-26)

Written before `build/macos/drive.py` has ever run. Nothing in it has been
tried: it was written on Windows.

| | predicted |
|---|---|
| **P29a** | The runner lets the script press buttons and take pictures. |
| **P29b** | The bundle, sealed, installs, launches, answers, shows its icon and its menu, and quits. |
| **P29c** | The LaunchAgent, given to launchd, starts the agent. |
| **P29d** | A `liro-bridge://` link reaches the running agent and starts no second one. |
| **P29e** | **Cmd+V does not paste** into a field of a page: the application has no Edit menu. |
| **P29f** | A document chosen in the file picker is signed with SoftHSM's key, through the approval and the PIN dialog, and our verifier reads it as whole. |
| **P29g** | **Least certain:** that the script finds every button by its name at the first attempt. Its own mistakes will be more than the program's. |
