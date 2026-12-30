package dss

import (
	"context"
	"crypto/x509"
	"crypto/x509/pkix"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// realCRL is FreeTSA's own published root CRL, fetched from
// http://www.freetsa.org/crl/root_ca.crl and committed: a real,
// correctly encoded CRL from a real service, so this guard is not
// measuring a shape this project made up.
func realCRL(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "certs", "freetsa_root.crl"))
	if err != nil {
		t.Fatalf("reading freetsa_root.crl: %v", err)
	}
	if _, err := x509.ParseRevocationList(b); err != nil {
		t.Fatalf("freetsa_root.crl is not a parseable CRL; this guard measures nothing: %v", err)
	}
	return b
}

// certWithCRLAt builds a certificate whose CRL distribution point is
// url. Only the CDP matters here; nothing in this guard verifies a
// signature, because the whole point is that the size check happens
// before anything is parsed.
func certWithCRLAt(t *testing.T, serial int64, url string) *x509.Certificate {
	t.Helper()
	return &x509.Certificate{
		SerialNumber:          big.NewInt(serial),
		Subject:               pkix.Name{CommonName: fmt.Sprintf("subject-%d", serial)},
		CRLDistributionPoints: []string{url},
	}
}

// crlServer serves body at /crl and counts both the requests it received
// and the bytes of body it actually wrote. Bytes written is the
// measurement: a cap check that happens after the download reads
// everything, and one that happens before it reads nothing.
type crlServer struct {
	requests atomic.Int64
	written  atomic.Int64
	srv      *httptest.Server
}

func newCRLServer(body []byte, declaredLength int64) *crlServer {
	s := &crlServer{}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		s.requests.Add(1)
		w.Header().Set("Content-Type", "application/pkix-crl")
		w.Header().Set("Content-Length", fmt.Sprint(declaredLength))
		w.WriteHeader(http.StatusOK)
		// Written in chunks so a client that hangs up early is visible
		// in the count rather than hidden by one big buffered write.
		for sent := int64(0); sent < declaredLength; {
			n := int64(len(body))
			if sent+n > declaredLength {
				n = declaredLength - sent
			}
			k, err := w.Write(body[:n])
			s.written.Add(int64(k))
			if err != nil {
				return
			}
			sent += int64(k)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}
	}))
	return s
}

func (s *crlServer) url() string { return s.srv.URL + "/crl" }
func (s *crlServer) close()      { s.srv.Close() }

// TestACRLOverTheCapIsNotDownloaded is D52's first guard. On the old
// code it is red: the whole CRL is read into memory and only then
// compared with the cap, so a 29.9 MB list the program can never embed
// is transferred in full, once per document — the cost "a person feels"
// (D-493, D-494, D-515: 311 times in one night).
//
// The declared length is MUP's own, measured today against
// http://crl.mup.gov.rs: Content-Length 29522014, Accept-Ranges bytes.
func TestACRLOverTheCapIsNotDownloaded(t *testing.T) {
	const mupDeclaredLength = 29522014 // measured 2026-12-22 by HEAD
	body := realCRL(t)
	srv := newCRLServer(body, mupDeclaredLength)
	defer srv.close()

	mem := NewEndpointMemory()
	cert := certWithCRLAt(t, 1, srv.url())

	const cap5MB = DefaultMaxArtefactSize
	e := fetchCRL(context.Background(), cert, nil, time.Now(), cap5MB, mem)

	if !e.TooLarge {
		t.Fatalf("a CRL declared at %d bytes against a %d-byte cap was not reported TooLarge", mupDeclaredLength, cap5MB)
	}
	if e.SkippedBytes != mupDeclaredLength {
		t.Errorf("SkippedBytes = %d, want the declared %d: the report must still say how large it was", e.SkippedBytes, mupDeclaredLength)
	}
	if got := srv.written.Load(); got > int64(cap5MB) {
		t.Errorf("the server wrote %d bytes for a CRL the cap was always going to reject; "+
			"the size is declared in Content-Length and can be read before the body (D52)", got)
	}
}

// TestTheCapRefusalIsRememberedForTheBatch is D52's second guard: the
// refusal must be remembered, so document 100 does not pay for it again.
// Red on the old code, which deliberately did not remember an over-cap
// endpoint (memory.go's own comment) because TooLarge was computed from
// an actual fetch. Remembering the size as well as the refusal is what
// lets the report stay specific without the fetch.
func TestTheCapRefusalIsRememberedForTheBatch(t *testing.T) {
	const declared = 29522014
	body := realCRL(t)
	srv := newCRLServer(body, declared)
	defer srv.close()

	mem := NewEndpointMemory()
	first := fetchCRL(context.Background(), certWithCRLAt(t, 1, srv.url()), nil, time.Now(), DefaultMaxArtefactSize, mem)
	if !first.TooLarge {
		t.Fatal("the first document did not report TooLarge; this guard measures nothing")
	}
	afterFirst := srv.requests.Load()
	if afterFirst != 1 {
		t.Fatalf("the first document made %d requests, want 1", afterFirst)
	}

	second := fetchCRL(context.Background(), certWithCRLAt(t, 2, srv.url()), nil, time.Now(), DefaultMaxArtefactSize, mem)
	if got := srv.requests.Load(); got != 1 {
		t.Errorf("the second document of the batch made request %d to an endpoint already known to be over the cap (D52)", got)
	}
	if !second.TooLarge {
		t.Error("the second document must still report TooLarge, so its B-T stays honest rather than silent")
	}
	if second.SkippedBytes != declared {
		t.Errorf("the second document's SkippedBytes = %d, want the remembered %d: a remembered refusal must stay as specific as a measured one", second.SkippedBytes, declared)
	}
}

// TestACRLUnderTheCapIsStillFetched is the control. Without it the two
// guards above would pass on a program that had simply stopped fetching
// CRLs.
func TestACRLUnderTheCapIsStillFetched(t *testing.T) {
	body := realCRL(t)
	srv := newCRLServer(body, int64(len(body)))
	defer srv.close()

	mem := NewEndpointMemory()
	cert := certWithCRLAt(t, 1, srv.url())
	e := fetchCRL(context.Background(), cert, nil, time.Now(), DefaultMaxArtefactSize, mem)

	if e.TooLarge {
		t.Fatal("a CRL well under the cap was reported TooLarge")
	}
	if len(e.CRL) != len(body) {
		t.Fatalf("the CRL was not embedded: got %d bytes, want %d", len(e.CRL), len(body))
	}
	if got := srv.written.Load(); got != int64(len(body)) {
		t.Errorf("the server wrote %d bytes, want %d: a CRL inside the cap must still be downloaded whole", got, len(body))
	}
}

// A server that does not say how large its CRL is has it read once in a
// batch, and not once per document (D52).
func TestACRLOfUndeclaredSizeIsReadOnceInABatch(t *testing.T) {
	requests := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
		w.(http.Flusher).Flush() // sent in chunks, with no Content-Length
		_, _ = w.Write(make([]byte, 3000))
	}))
	defer srv.Close()

	mem := NewEndpointMemory()
	for i := int64(1); i <= 3; i++ {
		e := fetchCRL(context.Background(), certWithCRLAt(t, i, srv.URL), nil, time.Now(), 2000, mem)
		if !e.TooLarge || e.SkippedBytes != 3000 {
			t.Errorf("document %d: TooLarge %v, %d bytes; want true and 3000", i, e.TooLarge, e.SkippedBytes)
		}
	}
	if requests != 1 {
		t.Errorf("%d requests for three documents, want 1", requests)
	}
}
