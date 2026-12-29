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
