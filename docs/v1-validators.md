# The four validators before v1

SPEC §16.7: v1 changes signing, so its output is checked in Adobe Acrobat
Reader, the EU's DSS, pyHanko and Poppler's pdfsig before it is tagged. All four
are free and run on the owner's computer, so **no document, no name and no JMBG
leaves it** (the owner's decision, D-552). PKS (<https://moje.eusluge.rs>) is
optional; Inception and eUprava are not used.

It has never been done for any release (D-523), so the first run may find
something: it is done on a release candidate, with time left to fix what it finds.

## What changed in signing since 0.9.2, and so what the documents must show

- a timestamp that fails no longer blocks, and a document can be saved without one;
- validation data that is incomplete is embedded as far as it was gathered (`internal/pades/dss`);
- certificate chains are completed from the issuer's address (`internal/pades/cms/chain.go`);
- on Linux and macOS, and on Windows where it is preferred, the signature comes from the card's PKCS#11 module.

## What each one can tell

| validator | what it proves | what it cannot |
|---|---|---|
| **Adobe** | what the recipient sees; it is stricter than the specification | it does not know MUP's authority |
| **DSS** | conformance to the EU's own rules, and that the certificate is good by the Serbian Trusted List and MUP's revocation list | — |
| **pyHanko** | every signature, and what was changed after it | it is not asked about trust here |
| **pdfsig** | that what was signed and the signature are unchanged | something added after signing; a timestamp |

None of them is a registered Serbian validation service. PKS is one, which is why
it stays as an option.

## Prepared: nothing here needs a person

`python scripts/validators/check.py <folder>` asks DSS, pyHanko, pdfsig and this
project's own verifier about every document in a folder. It prints no name, and
DSS is given no way to reach the network. With `--crl` it is given the issuer's
revocation list, a public file: MUP's is at <http://crl.mup.gov.rs/MUPGradjaniCA4.crl>,
is good for one day and is downloaded again for each run.

`python scripts/validators/check.py --try` proves the check itself: it signs the
four documents below with a test certificate and breaks each in three ways.
Read on 2026-12-28 (P41): all three accept every good signature, with and without
a timestamp, and reject every changed byte. DSS and pyHanko also reject text
added to the page after signing. pdfsig cannot tell that.

What it needs, once: `mvn package` in `scripts/validators/dss` (Java 17, Maven),
`pip install pyhanko`, and pdfsig, which on Windows is the one in the WSL Ubuntu.

## What the owner does

**1. Sign four documents** with the release candidate and a MUP card. On the owner's
computer they are ready, under these names, in `dist/validators/to-sign/`.

| | document | timestamp | stamp on the page |
|---|---|---|---|
| **A** | `blank.pdf` | Pošta's test service | yes |
| **B** | `blank.pdf` | none | none |
| **C** | `tokovi.pdf` | Pošta's test service | yes |
| **D** | `tokovi.pdf` | none | yes |

`tokovi.pdf` (`testdata/pdfs/made-up`) was already signed by two invented people
and a timestamp authority, with pyHanko.

**2. Open each in Adobe**, and `dist/validators/test/BROKEN-ON-PURPOSE.pdf` too,
which Adobe must reject. It carries only a test certificate.

**3. Optional: PKS.** That does send the document, with the name and the JMBG in it.

### The steps, one action each

Needs the release candidate installed, a MUP card, and Adobe Acrobat Reader.

**A and C: with a timestamp and a stamp**

1. Put the MUP card in the reader.
2. Open Liro Bridge.
3. At the bottom, click *Podešavanja*.
4. Under *Servis za vremenske žigove*, choose *Drugi izdavalac (unesite adresu)*.
5. As the address, type `https://test-tsa.ca.posta.rs/timestamp1`.
6. As the user name, type `Test.Korisnik`.
7. As the password, type `123456`.
8. Click *Sačuvaj*.
9. Click *Izaberi...* and choose `A.pdf` and `C.pdf` together.
10. Click *Dalje*.
11. Click your certificate, then *Odobri*.
12. Choose *Potpiši sa definisanim pozicijama*, then *Potpiši*.
13. Type the PIN.
14. Click *Završi*.

**D: no timestamp, with a stamp**

15. In *Podešavanja*, choose *Bez vremenskog žiga*, then *Sačuvaj*.
16. Sign `D.pdf` as in steps 9 to 14.

**B: no timestamp, no stamp**

17. Sign `B.pdf` the same way, but in step 12 choose *Potpiši bez vizuelnog prikaza*.

**Adobe**

18. Open `A-signed.pdf` in Adobe.
19. Open the *Signature Panel*.
20. Write down what it says about each signature.
21. Do the same with `B-signed.pdf`, `C-signed.pdf` and `D-signed.pdf`.
22. Do the same with `dist/validators/test/BROKEN-ON-PURPOSE.pdf`. Adobe must reject it.
23. In *Podešavanja*, put the timestamp back as it was.

Then say that the four are signed. DSS, pyHanko and pdfsig need nobody:
`python scripts/validators/check.py --crl <MUP's list of that day> <folder with the four>`.

## What is expected

- **Adobe: "identity unknown" everywhere.** MUP's authority is not on Adobe's list. It is not a defect. What must be there is that the document has not been modified since it was signed, for every signature, in the Signature Panel. "At least one signature is invalid" or an empty panel is a defect.
- **DSS: `TOTAL_PASSED` for a MUP signature**, with MUP's list of that day. It said so of the owner's own signature of 2026-12-28. Without the list it says `INDETERMINATE`, which means it could not look.
- **C and D show the two invented people as untrusted everywhere.** Nobody issued their certificates. What is asked is that their signatures are *unaltered*, and that ours is good.
- **Pošta's test timestamp is not a qualified one**, so nobody has to trust the time in A and C.
- **A MUP signature may lack validation data.** MUP's OCSP answers nobody and its revocation list is too large to embed (`docs/open-items.md`, item 52).

## The form

The result goes into `docs/decisions.md` with the release's record.

| document | Adobe | DSS | pyHanko | pdfsig | anything unexpected |
|---|---|---|---|---|---|
| A | | | | | |
| B | | | | | |
| C | | | | | |
| D | | | | | |
| broken on purpose | | rejected | rejected | rejected | |
