package cms

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"
)

// mupAIABytes returns MUP's own served bytes for one of its CA
// certificates. These are the files `ca.mup.gov.rs` answers with — it
// 302-redirects to `crl.mup.gov.rs`, which the agent's HTTP client
// follows — and they are PEM where RFC 5280 §4.2.2.1 and RFC 2585 ask
// for DER (D-508, D-514, D60). They are committed rather than fetched
// so this guard runs in CI, and they are MUP's bytes rather than a
// re-encoding of them, because the encoding is the whole defect.
func mupAIABytes(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "certs", name))
	if err != nil {
		t.Fatalf("reading %s: %v", name, err)
	}
	return b
}

// TestAIAAcceptsMUPsPEMEncoding is D60's guard. Before the fix it is red
// on the second assertion: the fetch succeeds, x509.ParseCertificate
// refuses PEM, and fetchIssuerViaAIA returns nil while warning that the
// far end "did not return a parseable certificate" — a false sentence
// about a national CA, written once per document (311 times on
// 2026-11-16, D-514).
func TestAIAAcceptsMUPsPEMEncoding(t *testing.T) {
	root := mupAIABytes(t, "mup_root_ca4.pem")
	intermediate := mupAIABytes(t, "mup_gradjani_ca4.pem")

	// Control: these really are PEM, so a red result is about the
	// encoding and not about a corrupt fixture.
	for name, raw := range map[string][]byte{"root": root, "intermediate": intermediate} {
		if !bytes.HasPrefix(raw, []byte("-----BEGIN CERTIFICATE-----")) {
			t.Fatalf("%s fixture is not PEM; this guard measures nothing", name)
		}
		if _, err := x509.ParseCertificate(raw); err == nil {
			t.Fatalf("%s fixture parses as DER; this guard measures nothing", name)
		}
		blk, _ := pem.Decode(raw)
		if blk == nil {
			t.Fatalf("%s fixture does not pem.Decode", name)
		}
		if _, err := x509.ParseCertificate(blk.Bytes); err != nil {
			t.Fatalf("%s fixture is not a certificate inside its PEM: %v", name, err)
		}
	}

	// The real path, with no synthetic input anywhere in it: MUP's own
	// intermediate is a real certificate carrying a real AIA caIssuers
	// URL (http://ca.mup.gov.rs/MUPRootCA4.crt), and the body served at
	// that URL is MUP's own PEM root. Both are public CA certificates and
	// carry no person's data.
	blk, _ := pem.Decode(intermediate)
	signer, err := x509.ParseCertificate(blk.Bytes)
	if err != nil {
		t.Fatalf("parsing MUP's intermediate: %v", err)
	}
	if len(signer.IssuingCertificateURL) == 0 {
		t.Fatal("MUP's intermediate carries no AIA caIssuers URL; this guard measures nothing")
	}
	if got, want := signer.IssuingCertificateURL[0], "http://ca.mup.gov.rs/MUPRootCA4.crt"; got != want {
		t.Fatalf("AIA URL is %q, want %q — the fixture has changed", got, want)
	}

	fetch := func(_ context.Context, _ string) ([]byte, error) { return root, nil }
	got := fetchIssuerViaAIA(context.Background(), signer, fetch)
	if got == nil {
		t.Fatal("fetchIssuerViaAIA returned nil for MUP's own PEM-encoded root: " +
			"the AIA reader accepts DER only, so a valid CA certificate is refused and the " +
			"warning blames the server for it (D60)")
	}
	if got.Subject.CommonName != "MUP Root CA 4" {
		t.Fatalf("AIA returned %q, want %q", got.Subject.CommonName, "MUP Root CA 4")
	}
}

// TestAIAStillRejectsContentThatIsNotACertificate keeps F3 §11.8's
// Halcom defect closed: caIssuers pointing at a CRL must still be
// refused, so accepting PEM does not become accepting anything.
func TestAIAStillRejectsContentThatIsNotACertificate(t *testing.T) {
	blk, _ := pem.Decode(mupAIABytes(t, "mup_gradjani_ca4.pem"))
	signer, err := x509.ParseCertificate(blk.Bytes)
	if err != nil {
		t.Fatalf("parsing MUP's intermediate: %v", err)
	}
	cases := map[string][]byte{
		"a CRL where a certificate belongs": []byte("\x30\x82\x01\x0a not a certificate"),
		"a PEM block of the wrong type":     []byte("-----BEGIN X509 CRL-----\nTUlJQg==\n-----END X509 CRL-----\n"),
		"PEM whose body is not a cert":      []byte("-----BEGIN CERTIFICATE-----\nTUlJQg==\n-----END CERTIFICATE-----\n"),
		"empty":                             nil,
	}
	for name, body := range cases {
		fetch := func(_ context.Context, _ string) ([]byte, error) { return body, nil }
		if got := fetchIssuerViaAIA(context.Background(), signer, fetch); got != nil {
			t.Errorf("%s: fetchIssuerViaAIA accepted it (%s)", name, got.Subject.CommonName)
		}
	}
}
