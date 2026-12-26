# Handover after session 38 (2026-12-22/23)

Four decisions recorded (D-519), four blocks of work done. Entries are
**D-519 to D-526**. Predictions are `docs/s38-predictions.md`, P16–P19,
each committed before the thing it predicts. **19 commits, nothing
pushed, nothing tagged.**

---

## 1. What is the owner's, right now

### 1.1 The 0.9.3 tag — everything else is ready (D-520)

`release/0.9.3` is at **`05b91e8`**, local and remote agree, and
**`05b91e8` has a green CI run** (40097561909, four jobs). The commands
are written out in D-520 and are the owner's to type.

**The two things that were not known before and change what to expect:**

- **The workflow that runs is `v0.9.2`'s, byte for byte** — a tag runs
  the workflow in its own tree, and `release/0.9.3` branched from
  `v0.9.2`. **Two jobs, five assets, no Linux packages, and no
  prerelease branch at all**, so the page becomes `releases/latest` the
  moment `publish` runs. The only key used is
  `LIRO_RELEASE_SIGNING_KEY`; the Authenticode secret does not exist, so
  the Windows artefacts publish unsigned, as the notes already say.
- **The rc is already uninstalled** — the handover's §4.3 is out of date.
  What is installed is the **dev MSI of `67695f6`**, which **already
  carries the callback fix**, so a watch here watches the shipped
  artefact rather than the regression; and the agent reports version
  `dev`, so **this machine will never be offered 0.9.3** by the update
  channel (`update: nothing newer, current=dev, latest=0.9.2`, read at
  21:24). The MSI must go on by hand, and it will: 0.9.3 > 0.0.0 under
  the same UpgradeCode.

### 1.2 D55's acceptance is a keypress (D-524)

The fix is in and guarded three ways, and **the guards cannot prove a
key arrives.** Press **Escape** on the origin window, the consent window
and Settings, with at least one of them never clicked first. That is the
measurement; a green suite failed to predict D-504 and would fail again.

### 1.3 D-525 — the owner's own name is still in the tree, and it needs a yes or no

`scripts/gencerts/main.go:273–277` builds a fixture whose subject is the
name on this account, with `nationalID: "[number removed]"` — **thirteen
digits, the shape SPEC §3 gives a JMBG** — and `[number removed]`. **18 files**
carry one or the other; `testdata/certs/mup_signing.der` is the
committed output. **A36 replaced this class of value in 16 files and
missed the generator**, and D-509's guard skips `_test.go` and only
walks `scripts/`, so it could never have seen it.

**The one question: are those digits real?** If they are, `git log` and
every artefact built from this tree carry them too, which is bigger than
the working tree. **Nothing was changed.**

### 1.4 Two contradictions in SPEC that are rules, not defects (D-523)

- **§12.6 requires the AIA fetch; §18.1 forbids it** as a hard
  prohibition. One of them has to move.
- **§12.7 contradicts §12.6 eleven lines above it** about whether an
  authority is built in. D-522 lists it; nothing was rewritten.

---

## 2. What was measured, in one table

| | |
|---|---|
| **FreeTSA** | Not in Microsoft's 545 roots; `CERT_TRUST_IS_UNTRUSTED_ROOT` on a live token; **0 hits in this Acrobat's own 4 MB trust store against nine controls present**. Its policy states it has no third-party audit. **Commercial use is explicitly permitted**; the real limits are 1 request/second/IP, no SLA, no legal person |
| **Pošta Srbije** | **Also absent from Adobe's list** — no `.rs` host anywhere in it — while its production root **is** in Microsoft's. Halcom's *Slovenian* TSA is in Adobe's; nothing Serbian is |
| **SPEC** | **17 false or unsupported sentences**, read end to end for the first time. §11's ground truth carries none of them; the weight is in §6, §16 and §18 |
| **A batch's log** | **Zero bytes** for a batch that signs two documents. Not "little" |
| **MUP's CRL** | `Content-Length: 29522014`, `Accept-Ranges: bytes` — the size is knowable before the body |
| **MUP's AIA** | `ca.mup.gov.rs` **302s to `crl.mup.gov.rs`**; the root is self-signed and the listed CA is its intermediate (D-038 answered) |
| **Child consoles** | **Three** call sites start our own binary, not six; **none** set a flag |
| **Row 1.7** | Test **0.15 s**, package **1.9 s**, no reader attached. D45's "2.5–5 s" was the package's, so the 10.4 s outlier is **~50×** the test's own time and `10.4 − 0.2 ≈ ProbeTimeout` to 2 % |

---

## 2a. The suite, run whole at the end

`go test ./...` on **go1.27.1**: **one failure in the whole module**, and
it is **A7** — `TestTheCommittedAssetIsWhatThisGeneratorProduces`,
*"icon.ico is 18579 bytes and this generator produces 18880"*, D-308's
message to the byte and exactly what `docs/handover-session-36.md` §4.4
predicts of this toolchain. **Neither `icon.ico` nor `scripts/genicon`
is in this session's diff**, so it is the pre-existing one and not
something introduced here. Three answers were offered in D-308 and none
has been chosen.

Everything else green. `checkdeps` OK (58 packages), `checkcss` OK, and
the new local gate reports **0 issues** in both views.

---

## 3. The first thing next time

**P8's step 3 is still the cheapest thing on the board, and it is still
P15.** Allow a server that does not resolve, then read Settings and the
box: one link and one click closes **row 2.2** and the second half of
**row 2.3**, and needs no card. `cloud-origins.json` is still absent.
**Fold Tab into the same window** — with D55's fix in, whether Tab now
reaches the page is the cheap question that was unmeasurable before —
and let one window sit out its 120-second timeout, which has still never
been watched deliberately.

**Say before any of it appears on the owner's screen.**

---

## 4. What waits on a decision, unchanged

**D61's full treatment, E11, D-025/A38, A7, B12.** D54's fix still needs
the owner's design choice. **Row 1.1 is closed by decision** (D-519) and
must never be counted as measured. **DECISION 3's list is not built**:
D-521 reported what decides how it is written, and the finding moved the
premise, so the list is the owner's to shape first.

---

## 5. The machine, as it was left

- **Tray PID 15428**, parent `explorer.exe`, started 2026-12-22 21:23:17,
  `/v2/health` 200. **Started by the logon, not by me** (D-502's rule,
  read).
- **No smart card reader attached at all** —
  `SCARD_E_NO_READERS_AVAILABLE`. Not "no card": no reader.
- `config.json` **untouched**, 722 bytes, SHA-256 `826F6452…`. Audit
  chain **345**. `cloud-origins.json` absent. `crash.log` 0 bytes.
- **Nothing appeared on the owner's screen.** No window was opened by
  me; the only windows in tonight's log at 23:06–23:07 are the owner's
  own use.
- **Display scale and text size were not read**, because no block needed
  them. The stale `LogPixels=192` trap (D-502) is still assumed armed.
- `go` 1.27.1 with `GOTOOLCHAIN=auto`; `go1.26.5` installed alongside.
  `golangci-lint` 2.13.2. **There is no `pwsh` on this machine** — only
  Windows PowerShell 5.1, which is what the new gate is written for.
- **Nothing is pushed by me, ever.** The owner pushes by hand.
