// Package dss embeds revocation evidence into a signed document's
// /DSS dictionary, producing PAdES B-LT from B-T (F3 §7).
package dss

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

// F3 §7.2's explicit numbers.
const (
	ocspTimeout  = 10 * time.Second
	ocspAttempts = 2
	crlTimeout   = 30 * time.Second // CRLs are large
	crlAttempts  = 1

	maxOCSPResponseSize = 64 * 1024
	maxCRLSize          = 64 * 1024 * 1024
)

// DefaultMaxArtefactSize is the largest single OCSP response or CRL this
// package will embed into a document's /DSS dictionary (Task 1b). Zero or
// negative passed to CollectRevocation means "use this".
//
// Measured directly, against a real MUP Gradjani CA 4 certificate: MUP's
// OCSP responder (http://ocsp.mup.gov.rs/MUPGradjaniCAocsp, from the
// certificate's own AIA per SPEC §11.9) does not answer at all — TCP
// connections to ocsp.mup.gov.rs on both port 80 and 443 time out after
// 10-20s, repeatedly, while ca.mup.gov.rs (the CRL host on the same
// domain) accepts a connection immediately. This is the responder being
// unreachable at the network level, not a bug in this project's OCSP
// client — see docs/decisions.md. The code therefore falls back to
// MUPGradjaniCA4.crl: the revocation list for every Serbian identity
// card, which measured exactly 30,136,214 bytes. Embedding that CRL
// produced a 30,813,989-byte PDF that Adobe Acrobat could not open at
// all; the same document signed at B-T (no /DSS) was 673,111 bytes and
// opened normally. 5 MB is comfortably above any OCSP response or any
// CRL scoped to something short of "every card the state has issued",
// and comfortably below the point where embedding one makes a document
// unusable.
const DefaultMaxArtefactSize = 5 * 1024 * 1024

// Entry is one certificate's collected revocation evidence: an OCSP
// response if one could be obtained, else a CRL. All three of
// OCSPResponse, CRL and TooLarge false/empty means collection failed for
// this certificate entirely (no responder answered, no CRL could be
// fetched) — a caller-visible different situation from TooLarge, which
// means evidence *was* obtained but exceeded the size cap and was
// deliberately not embedded (Task 1b/1c).
type Entry struct {
	Certificate  *x509.Certificate
	OCSPResponse []byte // DER
	CRL          []byte // DER

	// TooLarge is true when a CRL or OCSP response was actually fetched
	// and validated but exceeded the configured size cap, so it was
	// discarded rather than embedded. SkippedBytes is that artefact's
	// size — needed by a caller reporting why B-LT was not reached
	// (Task 1c: "Revocation data was too large to embed (32 MB)").
	TooLarge     bool
	SkippedBytes int64

	// Revoked is evidence that says the certificate is revoked, at
	// RevokedAt; the evidence is in OCSPResponse or CRL all the same
	// ([[D-462]]). Stale is evidence no newer than the notBefore the
	// caller asked for, after asking once more. Responder is a delegated
	// OCSP responder's certificate, which needs evidence of its own.
	Revoked   bool
	RevokedAt time.Time
	Stale     bool
	Responder *x509.Certificate
}

// CollectRevocation fetches revocation evidence for every certificate
// in certs (F3 §7.2: read AIA from the certificate being checked, not
// its issuer — MUP's OCSP URL appears only on the end-entity
// certificate). certs must be ordered signer-first with each
// certificate's issuer at the next index (as
// internal/pades/cms.CompleteChain returns); the last certificate's
// issuer is therefore unknown here — it was excluded as the root — so
// it is skipped rather than guessed at.
//
// maxArtefactSize caps how large a single OCSP response or CRL may be
// before this function refuses to hand it back for embedding (Task 1b).
// Zero or negative means DefaultMaxArtefactSize.
//
// mem, when non-nil, is one batch's memory of endpoints that did not
// answer (see EndpointMemory). An endpoint already recorded there is not
// contacted again; one that produces no usable answer here is recorded
// before this function returns. Nil means every endpoint is tried, which
// is what a single-document signature wants.
//
// A certificate with no OCSP responder and no CRL distribution point,
// or one whose endpoints all fail, is not an error: it simply
// contributes no Entry, and the caller (F3 §7.3) reports the resulting
// level as B-T rather than claiming B-LT for a document some of whose
// certificates have no embedded revocation evidence. The same is true,
// with a more specific reason, when evidence exists but is too large
// (Entry.TooLarge).
func CollectRevocation(ctx context.Context, certs []*x509.Certificate, maxArtefactSize int64, mem *EndpointMemory) []Entry {
	if maxArtefactSize <= 0 {
		maxArtefactSize = DefaultMaxArtefactSize
	}
	out := make([]Entry, len(certs))
	for i, cert := range certs {
		out[i] = Entry{Certificate: cert}
		if i+1 >= len(certs) {
			continue // no issuer available (it was the excluded root): leave empty
		}
		issuer := certs[i+1]
		e := collectOne(ctx, cert, issuer, time.Time{}, maxArtefactSize, mem)
		out[i] = Entry{
			Certificate:  cert,
			OCSPResponse: e.OCSPResponse,
			CRL:          e.CRL,
			TooLarge:     e.TooLarge,
			SkippedBytes: e.SkippedBytes,
			Revoked:      e.Revoked,
			RevokedAt:    e.RevokedAt,
			Stale:        e.Stale,
			Responder:    e.Responder,
		}
	}
	return out
}

func postWithTimeout(ctx context.Context, url, contentType string, body []byte, timeout time.Duration, maxResp int64) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", contentType)
	return doAndRead(req, maxResp)
}

// getWithTimeoutCapped is getWithTimeout plus D52's early refusal: when
// embedCap is positive and the server declares a Content-Length larger
// than it, the body is never read and the declared size is returned
// instead.
//
// Why the response headers rather than a HEAD request: a HEAD would
// double the number of requests for every endpoint, including the ones
// that are fine. The Content-Length of the GET's own response arrives
// before any of the body does, which is the same information for one
// request instead of two.
//
// Measured on the endpoint this exists for (2026-12-22): MUP's CRL
// server answers `Content-Length: 29522014` and `Accept-Ranges: bytes`
// for a 5 MB cap. A server that declares nothing is unaffected — the
// body is read and capped by maxResp as before.
func getWithTimeoutCapped(ctx context.Context, url string, timeout time.Duration, maxResp, embedCap int64) (body []byte, declared int64, err error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("dss: %s: HTTP %d", req.URL, resp.StatusCode)
	}
	if embedCap > 0 && resp.ContentLength > embedCap {
		return nil, resp.ContentLength, errArtefactDeclaredTooLarge
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxResp))
	return b, resp.ContentLength, err
}

// errArtefactDeclaredTooLarge is returned when a server declared, in its
// own Content-Length, more bytes than the cap allows to be embedded. It
// is not a failure of the endpoint and must not be remembered as one
// (EndpointMemory.remember); it is remembered as an oversize
// declaration, with its size.
var errArtefactDeclaredTooLarge = errors.New("dss: the server declared more bytes than the embedding cap allows")

func doAndRead(req *http.Request, maxResp int64) ([]byte, error) {
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("dss: %s: HTTP %d", req.URL, resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxResp))
}
