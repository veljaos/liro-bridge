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
