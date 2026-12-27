# Bundled Trusted List seed

`TSL-RS.xml` is the Republic of Serbia's ETSI TS 119 612 Trusted List,
fetched from `https://www.mit.gov.rs/TrustedList/TSL-RS.xml` (the
Ministry of Information and Telecommunications' own publication
endpoint) on 2026-12-28.

It is sequence 38, issued 2026-12-21T02:00:00Z. Its SHA-256, after
stripping the UTF-8 byte-order mark the server sends before `<?xml`, is:

```
18c2e7ccd10a0135d7264a21dd06cf9571872d24bb52c385d94f1d2e6dd974d6
```

This is the digest the Ministry publishes beside it, in `TSL-RS.sha2`.
The list before it here was sequence 36, the one F1 §4.7 names.

Do not hand-edit this file: `internal/trust/tsl.TestSeedDigestMatchesExpected`
checks its digest at build time, and `internal/trust/tsl/c14n` /
`internal/trust/tsl.Verify` are tested against its real XAdES-BES
signature (RSA-SHA512 over exclusive-C14N-canonicalised content). A
hand-edit would break both.

To refresh this seed for a later phase, fetch the URL above, strip the
leading BOM if present, and update `seedSHA256` in `seed.go` together
with this file.
