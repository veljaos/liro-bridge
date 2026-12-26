package verify

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"math/big"
	"testing"
	"time"

	"github.com/veljaos/liro-bridge/internal/trust/tsl"
)

// tsaUnit is a made-up timestamping authority: its CA, the unit's own
// certificate — which is what the Trusted List carries — and its key.
type tsaUnit struct {
	ca, cert *x509.Certificate
	key      *rsa.PrivateKey
}

func newTSAUnit(t *testing.T, name string) tsaUnit {
	t.Helper()
	caKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	from, to := time.Now().Add(-48*time.Hour), time.Now().Add(48*time.Hour)
	issue := func(tmpl, parent *x509.Certificate, pub *rsa.PublicKey) *x509.Certificate {
		der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, pub, caKey)
		if err != nil {
			t.Fatal(err)
		}
		c, err := x509.ParseCertificate(der)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	caTmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name + " CA"}, NotBefore: from, NotAfter: to,
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	ca := issue(caTmpl, caTmpl, &caKey.PublicKey)
	cert := issue(&x509.Certificate{SerialNumber: big.NewInt(77), Subject: pkix.Name{CommonName: name}, NotBefore: from, NotAfter: to,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageTimeStamping}}, ca, &key.PublicKey)
	return tsaUnit{ca, cert, key}
}

type tlv = asn1.RawValue

func der(t *testing.T, v any) []byte {
	t.Helper()
	b, err := asn1.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func wrap(t *testing.T, class, tag int, constructed bool, parts ...[]byte) []byte {
	return der(t, tlv{Class: class, Tag: tag, IsCompound: constructed, Bytes: bytes.Join(parts, nil)})
}

func seq(t *testing.T, parts ...[]byte) []byte { return wrap(t, 0, 16, true, parts...) }
func set(t *testing.T, parts ...[]byte) []byte { return wrap(t, 0, 17, true, parts...) }

// token is a timestamp token for sig, signed for real. carried is what the
// token carries as certificates, the last of them last.
func (u tsaUnit) token(t *testing.T, sig []byte, at time.Time, carried ...*x509.Certificate) []byte {
	t.Helper()
	sha := seq(t, der(t, oidSHA256))
	imprint := sha256.Sum256(sig)
	info := seq(t, der(t, 1), der(t, asn1.ObjectIdentifier{1, 2, 3}), seq(t, sha, der(t, imprint[:])), der(t, 5),
		wrap(t, 0, 24, false, []byte(at.UTC().Format("20060102150405Z"))))
	contentDigest := sha256.Sum256(info)
	attrs := seq(t, der(t, oidMessageDigest), set(t, der(t, contentDigest[:])))
	signed := sha256.Sum256(set(t, attrs))
	made, err := rsa.SignPKCS1v15(rand.Reader, u.key, crypto.SHA256, signed[:])
	if err != nil {
		t.Fatal(err)
	}
	signer := seq(t, der(t, 1), seq(t, u.cert.RawIssuer, der(t, u.cert.SerialNumber)), sha,
		wrap(t, 2, 0, true, attrs), seq(t, der(t, asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 1})), der(t, made))
	var certs [][]byte
	for _, c := range carried {
		certs = append(certs, c.Raw)
	}
	data := seq(t, der(t, 3), set(t, sha),
		seq(t, der(t, asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 16, 1, 4}), wrap(t, 2, 0, true, der(t, info))),
		wrap(t, 2, 0, true, certs...), set(t, signer))
	return seq(t, der(t, oidSignedData), wrap(t, 2, 0, true, data))
}

const (
	testQTST      = "http://example.rs/TrstSvc/Svctype/TSA/QTST"
	testGranted   = "http://example.rs/TrstSvc/Svcstatus/granted"
	testWithdrawn = "http://example.rs/TrstSvc/Svcstatus/withdrawn"
)

func listOf(services ...tsl.Service) *tsl.List {
	return &tsl.List{Providers: []tsl.Provider{{Name: "Test", Services: services}}}
}

// D61. What the list carries is the unit's own certificate, and a genuine
// timestamp from it was reported as untrusted, because the unit is not its
// own issuer.
func TestATimestampIsMatchedToTheServiceThatSignedIt(t *testing.T) {
	listed, stranger := newTSAUnit(t, "Listed TSA"), newTSAUnit(t, "Free TSA")
	sig, now := []byte("a signature"), time.Now()
	unit := tsl.Service{Type: testQTST, Certificate: listed.cert.Raw, Status: testGranted, StatusStart: now.Add(-24 * time.Hour)}
	with := func(change func(*tsl.Service)) *tsl.List {
		s := unit
		change(&s)
		return listOf(s)
	}
	genuine := listed.token(t, sig, now, listed.cert)

	// A stranger's token that carries the listed unit's certificate too,
	// last, which is the one the verifier used to take for the signer.
	dressedUp := stranger.token(t, sig, now, stranger.cert, listed.cert)
	// And one that names the listed unit as its signer, without its key.
	forger := listed
	forger.key = stranger.key
	forged := forger.token(t, sig, now, listed.cert)
	// A genuine one whose time was changed after it was signed.
	stamp := []byte(now.UTC().Format("20060102150405Z"))
	altered := bytes.Replace(genuine, stamp, []byte(now.UTC().AddDate(-1, 0, 0).Format("20060102150405Z")), 1)

	for _, tc := range []struct {
		name  string
		token []byte
		list  *tsl.List
		want  TimestampTrust
	}{
		{"the listed unit's own", genuine, listOf(unit), TimestampQualified},
		{"a service entered as a CA, which issued the signer", genuine, with(func(s *tsl.Service) { s.Certificate = listed.ca.Raw }), TimestampQualified},
		{"an authority nobody listed", stranger.token(t, sig, now, stranger.cert), listOf(unit), TimestampNotQualified},
		{"a stranger carrying the listed certificate", dressedUp, listOf(unit), TimestampNotQualified},
		{"the listed certificate without its key", forged, listOf(unit), TimestampNotQualified},
		{"a genuine token with its time changed", altered, listOf(unit), TimestampNotQualified},
		{"withdrawn before the time in the token", genuine, with(func(s *tsl.Service) { s.Status = testWithdrawn }), TimestampNotQualified},
		{"granted only after the time in the token", listed.token(t, sig, now.Add(-36*time.Hour), listed.cert), listOf(unit), TimestampNotQualified},
		{"listed for certificates, not for timestamps", genuine, with(func(s *tsl.Service) { s.Type = "http://example.rs/TrstSvc/Svctype/CA/QC" }), TimestampNotQualified},
		{"no list to look in", genuine, nil, TimestampUnchecked},
		{"not a token", []byte{0x30, 0x03, 0x02, 0x01, 0x01}, listOf(unit), TimestampUnchecked},
		{"nothing at all", nil, listOf(unit), TimestampUnchecked},
	} {
		got, _, err := TimestampAuthority(tc.token, tc.list)
		if got != tc.want {
			t.Errorf("%s: %s (%v), want %s", tc.name, got, err, tc.want)
		}
	}
}

// The verifier's own two fields, from a list as the real ones are.
func TestCheckChainTrustSetsBothFields(t *testing.T) {
	ca, leaf := buildTestCAAndLeaf(t, "Chain Test CA")
	u := newTSAUnit(t, "Listed TSA")
	list := listOf(
		tsl.Service{Type: "http://example.rs/TrstSvc/Svctype/CA/QC", Certificate: ca.Raw, Status: testGranted},
		tsl.Service{Type: testQTST, Certificate: u.cert.Raw, Status: testGranted},
	)
	r := &Result{SignerCertificate: leaf, HasTimestamp: true, timestampToken: u.token(t, []byte("s"), time.Now(), u.cert, u.ca)}
	CheckChainTrust(r, list, time.Now())
	if !r.SignerChainTrusted || !r.TimestampChainTrusted {
		t.Errorf("signer %v, timestamp %v; both are on the list", r.SignerChainTrusted, r.TimestampChainTrusted)
	}
	if r.TimestampCertificate == nil || !r.TimestampCertificate.Equal(u.cert) {
		t.Error("the certificate reported is not the one that signed the token")
	}
}
