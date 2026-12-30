# Session 38 (Windows, the owner's machine) — predictions, written before each measurement

Each block is committed before the run it predicts, so git dates it. The
least certain prediction of each block is named. Results are not written
here; they are in the decision entries that read the run.

**On the numbering.** `docs/handover-session-36.md` §3 and
`docs/s37-predictions.md` both reserve **P15** for the origin block (allow
a server, then read Settings and the box). That block is not in this
session's work either, so **P15 stays reserved** and this session starts
at **P16**.

---

**Read before any block (2026-12-22 — measurements, not predictions.
Nothing is carried over from session 37; every line was read today.)**

- **The agent: the tray.** PID **15428**, command line
  `"C:\Users\Veljko\AppData\Local\Programs\Liro Bridge\liro-bridge.exe" tray`,
  parent **`explorer.exe`** (PID 2988), itself started **2026-12-22
  21:23:17**. `/v2/health` answers **200**; `bridge.json` names port
  17580, `agentVersion` **`dev`**, written 21:23.
  - **Started by the logon, not by me** — the parent is `explorer.exe`.
    D-502's rule was read, not assumed.
- **What is installed is not the rc.** HKLM's uninstall entry says
  **`Liro Bridge`, DisplayVersion `0.0.0`**, product
  `{54020A12-20FB-4F12-A65F-C2554EB952AD}`, `InstallDate` **20261022**,
  `InstallSource` the scratchpad `art-67695f6\x\`. The binary's
  `FileVersion`/`ProductVersion` are **`dev`**, and `go version -m` reads
  `vcs.revision=67695f68af01…`, `vcs.modified=false`, **go1.26.5**.
  - **This corrects `docs/handover-session-36.md` §4.3**, which says the
    0.9.3 watch "needs the rc uninstalled first". **The rc is already
    gone**: what sits on this machine is the **dev MSI of `67695f6`**
    that D-483 §P1i left for the owner, and it went on 2026-10-22.
- **`config.json`:** 722 bytes, SHA-256
  `826F6452AB118F5723EFC3AEA18631BF39994AF79868B9C8042BB24DFD029396`,
  last written 2026-11-16 02:24. `signatureLevel` `""`,
  `signatureLevelChosen` **absent**, `preferPKCS11` **absent**, `tsaURL`
  `https://test-tsa.ca.posta.rs/timestamp1` with D-045's test credentials.
- **`cloud-origins.json` absent.** Audit chain **345** entries.
  `bridge.log` 820,852 bytes; `crash.log` **0 bytes**.
- **`release/0.9.3` is at `05b91e8`**, and `origin/release/0.9.3` is at
  the same commit. It is checked out in a second worktree,
  `C:\Users\Veljko\s32-rel093`. Tags present: `v0.9.0`, `v0.9.1`,
  `v0.9.2`, `v0.9.9-rc1` — **no `v0.9.3`**.
- **Toolchain:** `go` on PATH **1.27.1** with `GOTOOLCHAIN=auto`;
  `~/go/bin/go1.26.5.exe` present. `golangci-lint` **2.13.2**.
- **Not read today, because no block below needs it yet:** display scale
  and text size. The stale `LogPixels=192` trap (D-502) is still assumed
  armed; it will be read against the ratio, not the registry, before any
  screen block.

---

## P16 — the 0.9.3 release, established; and what a FreeTSA timestamp is worth to the person who opens the document (2026-12-22)

Two short findings, both of which block something of the owner's. The
release half reads the repository and CI's configuration; the FreeTSA
half reads this machine's certificate stores, Adobe's published AATL and
the authorities' own terms of use.

### The release half

| | predicted |
|---|---|
| **P16a** | **The release is tag-triggered.** `.github/workflows` holds a workflow that runs on `push: tags: v*` and builds the Windows artifacts; the owner pushing `v0.9.3` is the whole of it, and no artifact is built by hand on this machine. |
| **P16b** | **The Windows binaries and MSIs are published unsigned**, as they were for the rc (D-439 R1: "both MSIs unsigned (SPEC §15.1)"). **The only signing key in the release path is the Linux package key, `37D3C56D5F26F2C1F887429F0FC7D69CDDDD8D65`**, reached through the `package-signing` environment, whose rule is **Tag** since D-441. There is no Windows Authenticode key in this project. |
| **P16c** | **The release is created by the workflow as a GitHub release** carrying the Windows `.exe`, two MSIs, the Linux `.deb` and `.rpm`, `SHA256SUMS` and its signature, and **it publishes as `latest` at once** unless the workflow marks a prerelease by the tag's shape. `v0.9.3` has no prerelease shape, so **it becomes `releases/latest`, displacing v0.9.2.** |
| **P16d** | **The notes line is still session 33's** — `0df5719`'s text, that the tray agent could stop after about half an hour with the main window open and this release fixes it — **and one line in it is stale**: the `.exe` line still says v0.9.2, left that way deliberately (D41's correction being E8's). |
| **P16e** | **A precondition nobody has written down: `release/0.9.3` has never had a full CI run of its own on the current head.** D-455 records "green on its own Windows CI step" for the code, and `05b91e8` (A36's redaction) came after. **Least certain of the release half:** that `05b91e8` itself has no completed green run. |

### The FreeTSA half

| | predicted |
|---|---|
| **P16f** | **FreeTSA.org's root is NOT in the Windows certificate store** — not in `LocalMachine\Root`, not in `CurrentUser\Root`, not in the AuthRoot list Windows fetches on demand. The owner's reading, and mine. |
| **P16g** | **FreeTSA.org is NOT in Adobe's AATL.** The AATL is a paid, audited programme with an annual fee and a WebTrust-or-equivalent audit; a free volunteer timestamp service has no reason to be in it and almost certainly no audit. |
| **P16h** | **Therefore a FreeTSA timestamp shows in Adobe exactly as Pošta's test one did on 2026-10-22** (D-486: intact, the anchor unknown to both tools) — "signature valid, signer's identity unknown / cannot verify the timestamp's authority". **It buys nothing over no timestamp at all, for the recipient.** |
| **P16i** | **At least one widely trusted free endpoint restricts use to its own customers.** DigiCert's and Sectigo's timestamp endpoints are expected to be reserved, in their own terms, for their code-signing subscribers — so they cannot be proposed as an item however well anchored they are. **Least certain of the whole block, and the one most likely to be wrong in detail:** whether that restriction is written in the terms or only customary, and whether any *audited, generally trusted* authority exists that permits free public use. If one does, DECISION 3's list changes shape. |
| **P16j** | **The consequence for the list:** items 1 and 2 differ in what the recipient sees, not in who runs the service — a qualified authority gives a timestamp a Serbian validator anchors through the Trusted List, and a free one gives a timestamp that reads as unverifiable, which is what B-B reads as. **So the free item cannot be written as "almost as good".** |

**What would show each false:** P16f, the store read on this machine and
Microsoft's own CTL; P16g, Adobe's published AATL list fetched and
searched; P16h follows from f and g and from D-486's reading, and is
false if Adobe anchors the chain some other way; P16i and P16j, the
authorities' own published terms, quoted.

**What this block does not touch:** no card, no window, no screen, no
display change, nothing written to `config.json`, nothing tagged and
nothing pushed.

---

## P17 — E10: the whole SPEC read against the program (2026-12-22)

1,263 lines, 21 sections. Written before reading any of it beyond the
section headings. The spot checks so far have been wrong every time —
§6.5 called itself a measurement on real hardware when no measurement
existed — so the question is **how many more such sentences there are**,
not whether there are any.

| | predicted |
|---|---|
| **P17a** | **Between 8 and 20 sentences are false or unsupported.** Not one or two: the document has never been read end to end against the code, and every section that was read had something. |
| **P17b** | **They cluster in three kinds**, and the kinds matter more than the count: (i) **claims of measurement that never happened** — §6.5's shape, a sentence asserting hardware or a person where only a container ran; (ii) **claims about what the program does that the code contradicts** — a rule stated as implemented where the caller does not exist or the branch is unreachable; (iii) **claims that were true and have been overtaken** by a decision or a measurement since, and never revised. |
| **P17c** | **§11 and §12 (certificate and PAdES "ground truth") carry the most**, because they are the oldest, the most detailed and the furthest from anything a test drives on this machine. |
| **P17d** | **§6.5 is not alone in its own section.** §6's PIN and process-boundary material has moved under D-493 and D-495 and will carry at least one more stale sentence besides the one already found. |
| **P17e** | **At least one prohibition in §18 is not enforced by anything.** §18 reads as a list of rules; a rule with no guard is a wish, and the repository has learned this three times in two days. |
| **P17f** | **The timestamp sentences DECISION 2 asks for are in §12.6 and §1**, and at least one of them says or implies the program ships with a qualified authority or that B-LT is reachable, which the owner's decision now makes false. **This is the overlap with D-522 and is listed there, not here.** |
| **P17g** | **Least certain, and the one most likely to be wrong:** that the count lands in that range *at all*. It could be far higher — a document of this age checked nowhere could be wrong in thirty places — or the earlier failures could have been concentrated in the two sections already read, leaving few. I have no basis for the range beyond the hit rate of the spot checks, and I am naming that weakness rather than dressing it up. |

**What would show each false:** every claim is read against the code or
the record it names, and a sentence is only called false when the thing
it names is read. A sentence I cannot check is recorded as unchecked, not
as true.

**What this block does not touch:** no code is changed by it. If what it
finds changes what block 3's fixes should be, it stops there and says so.

---

## P18 — the six fixes that need no decision (2026-12-22)

Written before any code is changed. Each fix gets a guard that is **seen
red on the old code** before the fix is accepted, and what ran is read
rather than the exit status — three checks in two days passed for the
wrong reason (D-510).

| | predicted |
|---|---|
| **P18a — D60, PEM as well as DER** | Two lines in `chain.go` plus a warning that distinguishes the two cases. The guard is red on the old code with a **real** PEM certificate as the AIA body — MUP's own `MUPRootCA4.crt` bytes, not a made-up one. **I expect the parse to be the only thing wrong**: the fetch, the cap and the timeout are all fine, so nothing else in the path changes. |
| **P18b — D58, the log says what a batch did** | The largest of the six by line count and the smallest by risk. New lines at: batch begin and end with an outcome, the authority that failed, the question asked and the answer given, a refusal's code, and which module asked for a PIN. **I expect the batch-begin/end pair to be awkward** because a batch has two doors (the window and the protocol) and the obvious place to log is in neither. |
| **P18c — D52, stop fetching a CRL the cap will reject** | The cap is known before the fetch only if the server sends `Content-Length`. **Least certain of the block:** that MUP's CRL server sends one. If it does not, the only honest fix is to stop reading at the cap rather than to not start — a different fix with a different guard, and I will say so rather than quietly change what was asked. The refusal must also be remembered per batch, next to `revocationMemory` which already remembers the dead OCSP. |
| **P18d — D56, no destination for a document never written** | One branch in `mainwindow.go:1655–1665`. The row goes away, or says nothing was saved, when the batch wrote nothing. **I expect one caller and one test**; the risk is that the same row serves the local and the protocol door and reads differently in each. |
| **P18e — D55, Escape reaches the page** | The one of the six that **cannot be finished without the owner's screen.** The code change is focus: move focus into the WebView2 controller when the window is activated, or answer the key in the host. A test can show the call is made; **only a person pressing Escape shows it works**, and D-504 is exactly the measurement that a green test did not predict. I will build it, guard what can be guarded, and stop at the screen. |
| **P18f — D53, six Terminal windows per card preparation** | A console given to a child process. `CREATE_NO_WINDOW` on every child this program starts, and a guard that reads the creation flags of every `exec.Command` in the tree. **I expect more than six call sites** and at least one that already has the flag, which is why six and not more appear. |
| **P18g** | **Across the six: I expect at least one guard to go green for the wrong reason on its first writing**, because that has happened three times in two days, and I expect to find it by breaking the thing under test rather than by reading a passing suite. |

**What would show each false:** the guard is run on the unfixed code and
its output read; if it passes there, it measures nothing and is rewritten
before the fix is touched.

**What this block does not touch:** no card is needed for any of the six.
D55's acceptance needs the owner's screen and stops there.

---

## P19 — A37's first step and row 1.7's five runs, read (2026-12-22/23)

| | predicted |
|---|---|
| **P19a** | **The lint-only gate is a script and a document, not a hook.** golangci-lint 2.13.2 is already here (the handover §5), and the two caveats are already written: it must pass `--max-same-issues=0` or it under-reports, and the linux view cannot run whole on this machine. **I expect it to find nothing on a clean tree** — CI is green on HEAD — which makes a planted control the only way to know it ran. |
| **P19b** | **The gate must refuse a planted issue** in both views it can run, and the control must be removed afterwards and the gate seen clean again. Without that it is a script that prints "OK". |
| **P19c** | **Row 1.7: D45 stays inferred and the five runs do not settle it.** D-497 ran `TestSourcesAreOnePerUsableModule` five times with the card in, 0.18–0.21 s, no probe timing out. The row asks for a run in D-455's conditions — card out, whole package — which needs the owner. **What I expect reading the five runs to show is that they measured the fast path and never the slow one**, so the inference is untouched rather than supported. **Least certain of this block:** whether the five runs' log says anything at all about *why* no probe timed out, or only that none did. |

**P19d, added before running anything (2026-12-23, ~00:20).** Read first:
**there is no smart card reader attached at all** — `certutil -scinfo`
answers `SCARD_E_NO_READERS_AVAILABLE`, and tonight's `bridge.log`
carries five `Cannot find a smart card reader` warnings from the owner's
own use at 23:06. That is **neither** D-497's condition (card in, reader
in) **nor** D-455's (card out, reader in): it is a third, and it is the
one this machine is in right now, so it can be read without the owner's
hands.

| | predicted |
|---|---|
| **P19d-i** | **The whole package still passes**, and `TestSourcesAreOnePerUsableModule` still finds the same three modules. A module is a DLL on disk; discovery does not need a reader. |
| **P19d-ii** | **No probe times out**, and each probe is still well under a second. A module with no reader behind it should fail or return nothing *fast* — the 10 s is for a module that hangs, not for one with nothing to talk to. |
| **P19d-iii** | **Least certain, and the interesting one:** whether the package's total time is near D-455's 2.5–5 s or near D-497's fractions of a second. D-455 measured 2.5–5 s for the package with the card out, and if that reproduces here with no reader at all, then the slow number was never about the card and D45's inference loses the condition it rested on. If it is fast, D-455's number came from something else again and I will say I cannot account for it. |
| **P19d-iv** | **The 10.4 s shape cannot recur in this test whatever happens**, because D-458 made it ask one discovery instead of two. That is a reading of the code, not of a run, and it is stated here so the runs are not credited with it. |
