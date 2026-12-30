package verify

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/rsa"
	_ "crypto/sha256" // the digests signedWith names, for crypto.Hash.New
	_ "crypto/sha512"
	"crypto/x509"
	"encoding/asn1"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/veljaos/liro-bridge/internal/trust/tsl"
)

// TimestampTrust says who a timestamp comes from, against the Trusted List.
type TimestampTrust string

const (
	// TimestampQualified: the token is signed by a timestamping service
	// that the list held as granted at the time the token gives.
	TimestampQualified TimestampTrust = "qualified"
	// TimestampNotQualified: the list was read and it names nobody who
	// could have signed this token. The token may be perfectly good; a
	// reader that trusts only the list will not say so.
	TimestampNotQualified TimestampTrust = "not-qualified"
	// TimestampUnchecked: it could not be told — there was no list, or
	// the token is signed in a way this package cannot check.
	TimestampUnchecked TimestampTrust = "unchecked"
)

// TimestampAuthority tells who signed a timestamp token, and whether the
// Trusted List holds them for a qualified timestamping service (D61).
//
// The list is matched by certificate and not by name. What it carries for
// a TSA/QTST service is the certificate of the timestamping unit itself:
// every one of the entries in the Serbian and EU lists is. Comparing the
// service's subject with the signer's issuer, as for a CA, made a genuine
// Pošta timestamp look untrusted. A service that is entered as a CA is
// matched by the signature it made on the signer's certificate.
//
// And the token's own signature is checked first: a certificate placed in
// a token proves nothing about who made it.
func TimestampAuthority(tokenDER []byte, list *tsl.List) (TimestampTrust, *x509.Certificate, error) {
	signer, at, checkable, err := timestampSigner(tokenDER)
	if err != nil {
		if !checkable {
			return TimestampUnchecked, signer, err
		}
		return TimestampNotQualified, signer, err
	}
	if list == nil {
		return TimestampUnchecked, signer, fmt.Errorf("no Trusted List")
	}
	for _, p := range list.Providers {
		for _, svc := range p.Services {
			if !strings.HasSuffix(svc.Type, tsaQTSTTypeSuffix) || len(svc.Certificate) == 0 {
				continue
			}
			if !tsl.StatusIsGranted(svc.StatusAt(at)) {
				continue
			}
			if bytes.Equal(svc.Certificate, signer.Raw) {
				return TimestampQualified, signer, nil
			}
			if ca, err := x509.ParseCertificate(svc.Certificate); err == nil && ca.IsCA &&
				slices.Contains(signer.ExtKeyUsage, x509.ExtKeyUsageTimeStamping) && signer.CheckSignatureFrom(ca) == nil {
				return TimestampQualified, signer, nil
			}
		}
	}
	return TimestampNotQualified, signer, nil
}

// timestampSigner reads a token and checks that the certificate it returns
// is the one that signed it. checkable is false when the reason it could
// not be shown is this package's rather than the token's.
func timestampSigner(tokenDER []byte) (cert *x509.Certificate, at time.Time, checkable bool, err error) {
	ci, err := parseCMS(tokenDER)
	if err != nil {
		return nil, at, false, fmt.Errorf("reading the token: %w", err)
	}
	cert, err = findCertificate(ci.certificates, ci.issuer, ci.serialNumber)
	if err != nil {
		return nil, at, false, fmt.Errorf("the token does not carry its signer's certificate: %w", err)
	}
	content, genTime, err := timestampContent(tokenDER)
	if err != nil {
		return cert, at, false, err
	}
	hash, algorithm, ok := signedWith(ci, cert)
	if !ok {
		return cert, genTime, false, fmt.Errorf("the token is signed with an algorithm this program does not check")
	}
	h := hash.New()
	h.Write(content)
	if !bytes.Equal(h.Sum(nil), ci.messageDigest) {
		return cert, genTime, true, fmt.Errorf("the token's signature is over other content than the token's")
	}
	if len(ci.signedAttrsRaw) == 0 {
		return cert, genTime, false, fmt.Errorf("the token has no signed attributes")
	}
	// RFC 5652 §5.4, as in VerifySignature.
	signed := append([]byte{}, ci.signedAttrsRaw...)
	signed[0] = 0x31
	if err := cert.CheckSignature(algorithm, signed, ci.signature); err != nil {
		return cert, genTime, true, fmt.Errorf("the token's signature does not verify: %w", err)
	}
	return cert, genTime, true, nil
}

// timestampContent is a token's TSTInfo and the time in it.
func timestampContent(tokenDER []byte) ([]byte, time.Time, error) {
	bad := func(what string) ([]byte, time.Time, error) {
		return nil, time.Time{}, fmt.Errorf("the token's %s cannot be read", what)
	}
	root, _, err := readDER(tokenDER)
	if err != nil {
		return bad("outer structure")
	}
	// ContentInfo, [0], SignedData, encapContentInfo, [0], the content.
	node := root
	for _, step := range []int{1, 0, 2, 1, 0} {
		parts, err := node.sequence()
		if err != nil || len(parts) <= step {
			return bad("content")
		}
		node = parts[step]
	}
	content, err := node.octetStringValue()
	if err != nil {
		return bad("content")
	}
	info, _, err := readDER(content)
	if err != nil {
		return bad("TSTInfo")
	}
	fields, err := info.sequence()
	if err != nil || len(fields) < 5 {
		return bad("TSTInfo")
	}
	at, err := parseGeneralizedTime(fields[4].content)
	if err != nil {
		return bad("time")
	}
	return content, at, nil
}

var (
	oidSHA256 = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 1}
	oidSHA384 = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 2}
	oidSHA512 = asn1.ObjectIdentifier{2, 16, 840, 1, 101, 3, 4, 2, 3}
	oidRSAPSS = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 1, 10}
)

// signedWith is the digest and the signature algorithm a token was signed
// with, of the ones this program checks: SHA-2 with RSA or ECDSA.
func signedWith(ci *parsedCMS, cert *x509.Certificate) (crypto.Hash, x509.SignatureAlgorithm, bool) {
	type pair struct{ rsa, pss, ecdsa x509.SignatureAlgorithm }
	var hash crypto.Hash
	var p pair
	switch {
	case ci.digestAlgorithm.Equal(oidSHA256):
		hash, p = crypto.SHA256, pair{x509.SHA256WithRSA, x509.SHA256WithRSAPSS, x509.ECDSAWithSHA256}
	case ci.digestAlgorithm.Equal(oidSHA384):
		hash, p = crypto.SHA384, pair{x509.SHA384WithRSA, x509.SHA384WithRSAPSS, x509.ECDSAWithSHA384}
	case ci.digestAlgorithm.Equal(oidSHA512):
		hash, p = crypto.SHA512, pair{x509.SHA512WithRSA, x509.SHA512WithRSAPSS, x509.ECDSAWithSHA512}
	default:
		return 0, 0, false
	}
	switch cert.PublicKey.(type) {
	case *rsa.PublicKey:
		if ci.signatureAlgorithm.Equal(oidRSAPSS) {
			return hash, p.pss, true
		}
		return hash, p.rsa, true
	case *ecdsa.PublicKey:
		return hash, p.ecdsa, true
	}
	return 0, 0, false
}
