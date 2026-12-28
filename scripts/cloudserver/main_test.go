package main

import (
	"bytes"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/veljaos/liro-bridge/internal/api"
	"github.com/veljaos/liro-bridge/internal/cloud"
)

func testServer(t *testing.T) (*server, *bytes.Buffer) {
	t.Helper()
	document, err := os.ReadFile(filepath.Join("..", "..", "testdata", "pdfs", "blank.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	var said bytes.Buffer
	return newServer("https://localhost:8443", "https://localhost:8444", t.TempDir(), document, &said), &said
}

func ask(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	return w
}

// The links and the jobs are read by the agent's own rules, so a page that
// the agent would refuse is caught here and not in front of a person.
func TestTheAgentTakesTheLinksAndTheJobs(t *testing.T) {
	s, _ := testServer(t)
	for kind, sameOrigin := range map[string]bool{"one": true, "many": true, "eight": true, "elsewhere": false} {
		raw, err := s.link(kind, 1)
		if err != nil {
			t.Fatal(err)
		}
		link, err := cloud.ParseLink(raw)
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if link.Origin != s.origin {
			t.Errorf("%s: the link is on %s", kind, link.Origin)
		}
		job, e := api.ParseCloudJob(ask(t, s.jobs(s.origin), http.MethodGet, link.JobURL.Path, "").Body.Bytes(), link.Origin, true)
		if e != nil {
			t.Fatalf("%s: %v", kind, e)
		}
		if want := map[string]int{"many": manyDocuments}[kind]; len(job.Request.Documents) != max(1, want) {
			t.Errorf("%s: %d documents in one request", kind, len(job.Request.Documents))
		}
		if _, same := cloud.SameOrigin(job.ResultURL, link.Origin); same != sameOrigin {
			t.Errorf("%s: the answer goes to %s", kind, job.ResultURL)
		}
	}
}

func TestAnAnswerIsSaidAndTheJobIsGoneAfterIt(t *testing.T) {
	s, said := testServer(t)
	h := s.jobs(s.origin)
	ask(t, h, http.MethodPost, "/result/one-1-abc", `{"protocol":"liro-cloud/1","code":"CONSENT_DENIED"}`)
	if !strings.Contains(said.String(), "ANSWER to one-1: nothing signed, CONSENT_DENIED") {
		t.Errorf("a refusal was said as %q", said)
	}
	if code := ask(t, h, http.MethodGet, "/job/one-1-abc", "").Code; code != http.StatusGone {
		t.Errorf("an answered job was served again, with %d", code)
	}
	ask(t, s.jobs(s.other), http.MethodPost, "/result/elsewhere-1-abc", `{}`)
	if !strings.Contains(said.String(), "WRONG: THE OTHER SERVER was asked: POST") {
		t.Error("a request to the other server was not said")
	}
}

// What is not a signature over the document sent must never read as one.
func TestADocumentThatDoesNotHoldIsNotSaidToHold(t *testing.T) {
	s, _ := testServer(t)
	for name, content := range map[string][]byte{
		"NO SIGNATURE IN IT":                     s.document,
		"THIS IS NOT THE DOCUMENT THAT WAS SENT": []byte("%PDF-1.7 something else"),
	} {
		body, err := json.Marshal(map[string]any{"documents": []map[string]string{{"content": base64.StdEncoding.EncodeToString(content), "achievedLevel": "B-T"}}})
		if err != nil {
			t.Fatal(err)
		}
		if got := s.read("one-1-abc", body); !strings.Contains(got, name) {
			t.Errorf("said %q, want %q", got, name)
		}
	}
}

// The certificate goes into the computer's own list of trusted ones, so it
// must be good for this one name and unable to vouch for anything else.
func TestTheCertificateVouchesForOneNameOnly(t *testing.T) {
	dir := t.TempDir()
	first, err := certificate(dir, "localhost")
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(first.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	if cert.IsCA || cert.KeyUsage&x509.KeyUsageCertSign != 0 {
		t.Error("the certificate can issue others")
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	if _, err := cert.Verify(x509.VerifyOptions{DNSName: "localhost", Roots: roots}); err != nil {
		t.Errorf("not good for localhost: %v", err)
	}
	if _, err := cert.Verify(x509.VerifyOptions{DNSName: "example.com", Roots: roots}); err == nil {
		t.Error("good for another name")
	}
	second, err := certificate(dir, "localhost")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first.Certificate[0], second.Certificate[0]) {
		t.Error("a second start made another certificate")
	}
}

func TestThePageIsServed(t *testing.T) {
	s, _ := testServer(t)
	h := s.page()
	b, err := io.ReadAll(ask(t, h, http.MethodGet, "/", "").Body)
	if err != nil || !strings.Contains(string(b), "Liro Bridge test server") {
		t.Fatalf("the page: %v", err)
	}
	var links map[string][]string
	if err := json.Unmarshal(ask(t, h, http.MethodGet, "/links", "").Body.Bytes(), &links); err != nil {
		t.Fatal(err)
	}
	if len(links["eight"]) != 9 || len(links["one"]) != 2 || len(links["many"]) != 1 || len(links["elsewhere"]) != 1 {
		t.Errorf("the page has %d, %d and %d links", len(links["eight"]), len(links["one"]), len(links["elsewhere"]))
	}
}
