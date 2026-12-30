// Command cloudserver is the test server of the cloud channel (F14 §11: "a
// person, a card and a server — the last can be the test server shipped for
// it"). It runs on this computer, answers only on this computer, and says
// everything it is asked.
//
//	go run ./scripts/cloudserver -dir <folder>
//
// It serves a page of liro-bridge:// links over plain HTTP, so that the
// browser needs to trust nothing, and the jobs themselves over HTTPS, because
// the agent takes nothing else. The agent checks certificates against the
// system's own list with no way around it, so the certificate this makes has
// to be put there by the person, and taken out afterwards. It is for one name,
// cannot issue other certificates, and runs out after fourteen days.
//
// A second HTTPS address stands for another server. The agent must never
// speak to it; if it does, that is in the log too.
package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/veljaos/liro-bridge/internal/pades/verify"
)

//go:embed page.html
var page []byte

const (
	protocol   = "liro-cloud/1"
	maxResult  = 64 << 20
	certFile   = "liro-test-server.cer"
	keyFile    = "liro-test-server.key"
	logFile    = "server-log.txt"
	validFor   = 14 * 24 * time.Hour
	certHolder = "Liro Bridge test server (this computer only)"
)

func main() {
	dir := flag.String("dir", "", "where the certificate, the log and the signed documents go")
	pdf := flag.String("pdf", filepath.Join("testdata", "pdfs", "blank.pdf"), "the document to be signed")
	host := flag.String("host", "localhost", "the server's name")
	port := flag.Int("port", 8443, "the HTTPS port; the next one stands for another server")
	pagePort := flag.Int("page", 8080, "the page's HTTP port")
	certOnly := flag.Bool("cert-only", false, "make the certificate and stop")
	flag.Parse()
	if err := run(*dir, *pdf, *host, *port, *pagePort, *certOnly); err != nil {
		fmt.Fprintln(os.Stderr, "cloudserver:", err)
		os.Exit(1)
	}
}

func run(dir, pdf, host string, port, pagePort int, certOnly bool) error {
	if dir == "" {
		return errors.New("-dir is needed")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	cert, err := certificate(dir, host)
	if err != nil {
		return err
	}
	if certOnly {
		return nil
	}
	document, err := os.ReadFile(pdf)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, logFile), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	origin := fmt.Sprintf("https://%s:%d", host, port)
	other := fmt.Sprintf("https://%s:%d", host, port+1)
	s := newServer(origin, other, dir, document, io.MultiWriter(os.Stdout, f))
	failed := make(chan error, 3)
	listen := func(port int, h http.Handler, secure bool) {
		srv := &http.Server{
			Addr: fmt.Sprintf("127.0.0.1:%d", port), Handler: h, ReadHeaderTimeout: 10 * time.Second,
			TLSConfig: &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12},
		}
		if secure {
			failed <- srv.ListenAndServeTLS("", "")
			return
		}
		failed <- srv.ListenAndServe()
	}
	go listen(port, s.jobs(origin), true)
	go listen(port+1, s.jobs(other), true)
	go listen(pagePort, s.page(), false)
	s.say("the server is %s; open http://127.0.0.1:%d in a browser", origin, pagePort)
	return <-failed
}

// certificate is the one in dir, made if there is none.
func certificate(dir, host string) (tls.Certificate, error) {
	certPath, keyPath := filepath.Join(dir, certFile), filepath.Join(dir, keyFile)
	if der, err := os.ReadFile(certPath); err == nil {
		keyPEM, err := os.ReadFile(keyPath)
		if err != nil {
			return tls.Certificate{}, err
		}
		return tls.X509KeyPair(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), keyPEM)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return tls.Certificate{}, err
	}
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: certHolder},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(validFor),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true, // and IsCA false: it can vouch for nothing but itself
		DNSNames:              []string{host},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return tls.Certificate{}, err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		return tls.Certificate{}, err
	}
	if err := os.WriteFile(certPath, der, 0o600); err != nil {
		return tls.Certificate{}, err
	}
	return tls.X509KeyPair(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), keyPEM)
}

// manyDocuments is how many the "many" link sends in one request.
const manyDocuments = 12

type server struct {
	origin, other string
	dir           string
	document      []byte

	mu       sync.Mutex
	out      io.Writer
	lines    []string
	answered map[string]bool
}

func newServer(origin, other, dir string, document []byte, out io.Writer) *server {
	return &server{origin: origin, other: other, dir: dir, document: document, out: out, answered: map[string]bool{}}
}

func (s *server) say(format string, args ...any) {
	line := time.Now().Format("15:04:05.000 ") + fmt.Sprintf(format, args...)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lines = append(s.lines, line)
	_, _ = fmt.Fprintln(s.out, line)
}

// link is a new request each time: a job is answered once.
func (s *server) link(kind string, n int) (string, error) {
	token := make([]byte, 6)
	if _, err := rand.Read(token); err != nil {
		return "", err
	}
	job := fmt.Sprintf("%s/job/%s-%d-%s", s.origin, kind, n, hex.EncodeToString(token))
	return "liro-bridge://sign?job=" + url.QueryEscape(job), nil
}

func (s *server) page() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("GET /links", func(w http.ResponseWriter, _ *http.Request) {
		links := map[string][]string{}
		for kind, count := range map[string]int{"one": 2, "many": 1, "elsewhere": 1, "eight": 9} {
			for n := 1; n <= count; n++ {
				l, err := s.link(kind, n)
				if err != nil {
					http.Error(w, err.Error(), http.StatusInternalServerError)
					return
				}
				links[kind] = append(links[kind], l)
			}
		}
		writeJSON(w, links)
	})
	mux.HandleFunc("GET /log", func(w http.ResponseWriter, _ *http.Request) {
		s.mu.Lock()
		lines := append([]string{}, s.lines...)
		s.mu.Unlock()
		writeJSON(w, lines)
	})
	return mux
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

// jobs is what the agent speaks to at one address. Every request is said
// before it is answered, whatever it is.
func (s *server) jobs(at string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /job/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		s.mu.Lock()
		gone := s.answered[id]
		s.mu.Unlock()
		if gone {
			w.WriteHeader(http.StatusGone)
			return
		}
		kind, rest, _ := strings.Cut(id, "-")
		number, _, _ := strings.Cut(rest, "-")
		to := s.origin
		if kind == "elsewhere" {
			to = s.other
		}
		content := base64.StdEncoding.EncodeToString(s.document)
		documents := []map[string]string{{"name": "Test " + number + ".pdf", "content": content}}
		if kind == "many" {
			documents = nil
			for i := range manyDocuments {
				documents = append(documents, map[string]string{"name": fmt.Sprintf("Ugovor %d.pdf", i+1), "content": content})
			}
		}
		writeJSON(w, map[string]any{
			"protocol":  protocol,
			"kind":      "documents",
			"documents": documents,
			"resultUrl": to + "/result/" + id,
		})
	})
	mux.HandleFunc("POST /result/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		body, err := io.ReadAll(io.LimitReader(r.Body, maxResult))
		if err != nil {
			http.Error(w, "unreadable", http.StatusBadRequest)
			return
		}
		s.mu.Lock()
		s.answered[id] = true
		s.mu.Unlock()
		s.say("ANSWER to %s: %s", short(id), s.read(id, body))
		w.WriteHeader(http.StatusNoContent)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		where := "asked"
		if at == s.other {
			where = "WRONG: THE OTHER SERVER was asked"
		}
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		s.say("%s: %s %s (from %s, %s)", where, r.Method, short(r.URL.Path), host, r.UserAgent())
		mux.ServeHTTP(w, r)
	})
}

// short is an id or a path without its random end.
func short(id string) string {
	if i := strings.LastIndex(id, "-"); i > 0 {
		return id[:i]
	}
	return id
}

// read says what an answer holds. Nothing of the signer's is said: only
// whether the signature is over the document that was sent and holds.
func (s *server) read(id string, body []byte) string {
	var answer struct {
		Code        string `json:"code"`
		Fingerprint string `json:"batchFingerprint"`
		Documents   []struct {
			Content       string `json:"content"`
			AchievedLevel string `json:"achievedLevel"`
		} `json:"documents"`
	}
	if err := json.Unmarshal(body, &answer); err != nil {
		return "not JSON"
	}
	if answer.Code != "" {
		return "nothing signed, " + answer.Code
	}
	if len(answer.Documents) == 0 {
		return "no document and no code"
	}
	var parts []string
	for i, d := range answer.Documents {
		signed, err := base64.StdEncoding.DecodeString(d.Content)
		if err != nil {
			parts = append(parts, "a document that is not base64")
			continue
		}
		name := fmt.Sprintf("signed-%s-%d.pdf", filepath.Base(short(id)), i+1)
		if err := os.WriteFile(filepath.Join(s.dir, name), signed, 0o600); err != nil {
			s.say("could not keep %s: %v", name, err)
		}
		parts = append(parts, fmt.Sprintf("%s, level %s, %s", name, d.AchievedLevel, holds(s.document, signed)))
	}
	return strings.Join(parts, "; ")
}

func holds(sent, signed []byte) string {
	if !strings.HasPrefix(string(signed), string(sent)) {
		return "THIS IS NOT THE DOCUMENT THAT WAS SENT"
	}
	slots, err := verify.FindSignatures(signed)
	if err != nil || len(slots) == 0 {
		return "NO SIGNATURE IN IT"
	}
	// Only what was added: the document may have been signed before it was
	// sent, and may carry a timestamp of its own, which is not a signature.
	before, _ := verify.FindSignatures(sent)
	if len(slots) <= len(before) {
		return "NO SIGNATURE WAS ADDED"
	}
	for _, slot := range slots[len(before):] {
		r := verify.VerifySignature(signed, slot)
		if !r.ByteRangeDigestOK || !r.SignatureOK || !r.SigningCertificateOK {
			return "THE SIGNATURE DOES NOT HOLD"
		}
	}
	return "the signature holds"
}
