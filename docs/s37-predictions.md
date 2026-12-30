# Session 37 (Windows, the owner's machine) — predictions, written before each measurement

Each block is committed before the run it predicts, so git dates it. The
least certain prediction of each block is named. Results are not written
here; they are in the decision entries that read the run.

**On the numbering.** `docs/handover-session-36.md` §3 reserved **P14** for
the origin block (allow a server, then read Settings and the box). That
block was never written and is not this one. It takes **P15** when it
runs. P14 below is this session's block because it is the next one
written, and nothing of the origin block exists to collide with.

---

**Read before any block (2026-12-20 — measurements, not predictions.
Nothing here is carried over from session 36; every line was read today.)**

- **Display scale 100 %.** DPI-aware before any GDI call (D-501's rule):
  `SetProcessDpiAwareness(PER_MONITOR)` returned `S_OK`,
  `GetDpiForMonitor` (MDT_EFFECTIVE_DPI) **96**, `GetDpiForSystem` **96**,
  aware screen metrics **1920×1080** against WMI's physical **1920×1080** —
  **a ratio of 1.0, which is what makes the 96 trustworthy.**
  - **`HKCU\Control Panel\Desktop\LogPixels` still reads 192**, with
    `Win8DpiScaling` 0 — stale since session 35's 200 % run, through
    sessions 36 and 37. The trap D-502 wrote down is still armed and is
    ignored here, as the owner instructed.
- **Text size 100 %:** `TextScaleFactor = 100` under
  `HKCU\Software\Microsoft\Accessibility`.
- **The agent: the tray.** PID **15724**, command line
  `"C:\Users\Veljko\AppData\Local\Programs\Liro Bridge\liro-bridge.exe" tray`,
  parent **`explorer.exe`** (PID 2180, started 14:47:05), itself started
  **2026-12-20 14:47:19**. It owns the listener on 127.0.0.1:17580,
  `bridge.json` names 17580 and was written by it at 14:47:20, and
  `/v2/health` answers **200**.
  - **This one was started by the logon, not by me** — the parent is
    `explorer.exe`, where session 36 left a tray whose parent was
    `powershell.exe`. D-502's rule was read, not assumed.
  - **It has signed nothing in its life.** Nothing in this session is
    expected to make it sign.

---

## P14 — the night of 2026-11-16, read from the machine (2026-12-20)

311 documents in 12 batches, audit chain 333–344, between 01:06 and
02:25 on 2026-11-16. The owner remembers none of it and has asked that
nothing be established by asking them. Everything below is a prediction
about what the machine will say.

### The timestamps (worklist item 1)

- **P14a — the night's own evidence names Pošta's test timestamp
  authority.** `bridge.log` lines inside 01:06–02:25 will name
  `test-tsa.ca.posta.rs`, so the claim does not rest on the current
  `config.json`. *Reason:* the handover of 2026-10-25 recorded that URL,
  `config.json` still carries it, and no session ran between. **But
  `config.json` was itself rewritten at 02:24:57 that night**, so the
  current file is not evidence for what 01:06 used, and the log must
  carry it.
- **P14b — nothing a person is shown, and nothing written down,
  distinguishes a timestamp from an authority the Trusted List anchors
  from one it does not.** The report screen will say B-T, the log line
  will not name the authority's trust, and the audit entry will carry the
  level and not the anchor. *Reason:* D-484 and D-506 read
  `TimestampChainTrusted false` out of `verifypdf`, which is our own
  second implementation reading the finished PDF — not out of anything
  the signing path shows or records.

### Where the documents are (item 2)

- **P14c — neither `bridge.log` nor the audit entry records any output
  file's name, and no output is under any Liro directory.** *Reason:*
  `outputFolder` is `""`, which the code resolves per input; D56 already
  found the report naming a destination unconditionally.
- **P14d — the audit entry records a count and a hash per document and
  no path.** *Reason:* SPEC §6.7 is a chain over what was signed.

### D60 at scale (item 3)

- **P14e — the AIA warning appears 622 times, not 311: twice per
  document.** *Reason:* D-508 found `ca.mup.gov.rs` serving **both** its
  CA certificates as PEM, and `CompleteChain` walks the AIA of each
  certificate it is given. **This is the least certain prediction of the
  block** — it turns on whether the refusal is logged per AIA URL
  fetched or once per chain completion, which I have not read. If it is
  once per document it is 311.

### The /DSS (item 4)

- **P14f — the 29.9 MB CRL was left out of all 311 documents, once per
  document, with the same warning D-505 read.** *Reason:* the cap is
  5 MB and the CRL is 29,858,766 bytes; nothing between 2026-10-25 and
  the night changed either.

### The real per-document cost (item 5)

- **P14g — gross, the night gives about 15 s per document**
  (79 minutes over 311), **and the marginal cost inside a batch is lower
  than 18.7 s** (D-506) **but not as low as 4 s.** I will put it between
  8 and 15 s. *Reason:* D-506's 18.7 s was a two-document batch on this
  machine; `revocationMemory` remembers the dead OCSP per batch, so a
  batch of 26 amortises the first document's 20 s over 26 rather than 2 —
  but the 29.9 MB CRL is **not** remembered and is fetched per document,
  and that fetch alone cannot be under a second or two on this link.
- **P14h — the 4 s the owner read off the timestamps is the span of a
  batch divided by its documents for one batch only, and will not hold
  across all twelve.**

### The pairings (item 6)

- **P14i — nothing revoked them; the file was rewritten whole with an
  empty list.** *Reason:* `secrets.json` was rewritten 2 ms before
  `pairings.json` (01:06:59.6868 against 01:06:59.6889), both to the
  shortest possible default. A revoke of one pairing leaves the other six
  and does not touch `secrets.json`; losing both together is a writer
  that could not read what was there, or a deliberate reset.
- **P14j — it happened before the first signature, not after the last.**
  01:06:59 is the start of the night, and the chain's first entry is
  expected after it.

### D58 at scale (item 7)

- **P14k — in the night's log lines, no line names a batch, a document
  count, an outcome, or a PIN prompt; and no line names which of the two
  NetSeT modules asked.** *Reason:* D58 was found three times in one day
  on 2026-10-25 and nothing was changed.
