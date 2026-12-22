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
