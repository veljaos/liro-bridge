# The four validators before v1

SPEC §16.7: v1 changes signing, so its output is checked in Adobe Acrobat
Reader, the PKS and Inception validation services, and the eUprava validator
before it is tagged. It has never been done for any release (D-523), so the
first run may find something: it is done on a release candidate, with time left
to fix what it finds.

## What changed in signing since 0.9.2, and so what the documents must show

- a timestamp that fails no longer blocks, and a document can be saved without one;
- validation data that is incomplete is embedded as far as it was gathered (`internal/pades/dss`);
- certificate chains are completed from the issuer's address (`internal/pades/cms/chain.go`);
- on Linux and macOS, and on Windows where it is preferred, the signature comes from the card's PKCS#11 module.

## Prepared: nothing here needs a person

- The documents to sign: `testdata/pdfs/blank.pdf` and `testdata/pdfs/made-up/tokovi.pdf`, which two invented people and a timestamp authority have already signed, with pyHanko.
- `python scripts/validators/check.py <folder>` reads the signed documents with this project's own verifier and with pyHanko, on this machine. If it says something is not whole, nothing is taken to a validator: that is ours to fix first.
- The form at the end of this file.

## What a person does

**1. Sign four documents** with the release candidate, into one new, empty folder.

| | document | card | timestamp | stamp on the page |
|---|---|---|---|---|
| **A** | `blank.pdf` | MUP | yes | yes |
| **B** | `blank.pdf` | MUP | none | none |
| **C** | `tokovi.pdf` | MUP | yes | yes |
| **D** | `blank.pdf` | Pošta | yes | yes |

Rename each to its letter. D is left out if the card's holder does not agree: a
validator is shown the name in the certificate. A second run of D from Linux is
worth having and is not required.

**2. Say they are signed**, and wait for the local check.

**3. Take each to the four validators.**

> **A signature carries its owner's name, and a MUP one their JMBG.** Uploading
> the document gives both to whoever runs the validator. For PKS, Inception and
> eUprava that is what is being tested. The European Commission's demonstration
> is not one of the four and is not given these documents.

| validator | where | known |
|---|---|---|
| Adobe Acrobat Reader | the program, on this computer | free; nothing is uploaded |
| Inception | *eValidacija*, <https://inception.rs/evalidacija-elektronskog-potpisa-cene> | its price page, as a search showed it on 2026-12-26: 60 RSD a report, sold in packages of 600 RSD, VAT not included. An account is probably needed |
| PKS | registered for this service since 24.08.2021; its rules are at <http://v3.pksca.rs/docs/CPS%20PKSCA%20VALIDACIJA.pdf> | **no page for uploading a document was found.** The rules speak of a web service. Ask PKS CA how a single document is checked |
| eUprava | — | **no page was found**, on the portal's signing page or by search. The owner named this validator, so they may know where it is |

If PKS or eUprava turns out to have nothing a person can use, that is the
owner's decision to record: which registered service stands in for it. Telekom
Srbija has been registered for validation since 20.3.2026, by the same register
(<https://www.mit.gov.rs/tekst/sr/583/registar-pruzalaca-kvalifikovanih-usluga-od-poverenja-.php>).

**4. For each, write down the word it gives, and save its report.** The reports
hold names, so they stay out of the repository.

## What is expected

- **Adobe: "identity unknown" on A, B and C.** MUP's authority is not on Adobe's list. It is not a defect. What must be there is that the document has not been modified since it was signed, for every signature, in the Signature Panel. "At least one signature is invalid" or an empty panel is a defect.
- **C shows the two invented people as untrusted everywhere.** Nobody issued their certificates. What is asked of C is that their signatures are *unaltered*, and that ours is good.
- **A timestamp from freetsa.org is not a qualified one**, so A, C and D may be called valid with the time unproven. With a qualified authority set, they should not be.
- **A MUP signature may lack validation data.** MUP's OCSP answers nobody and its revocation list is too large to embed (`docs/open-items.md`, item 52). A validator that reaches the list itself should still say valid; one that cannot may say "indeterminate". Write down which.

## The form

One line a check. The result goes into `docs/decisions.md` with the release's record.

| document | validator | date | its word for our signature | other signatures unaltered | anything unexpected |
|---|---|---|---|---|---|
| A | Adobe | | | — | |
| B | Adobe | | | — | |
| C | Adobe | | | | |
| D | Adobe | | | — | |
| A–D | Inception | | | | |
| A–D | PKS | | | | |
| A–D | eUprava | | | | |
