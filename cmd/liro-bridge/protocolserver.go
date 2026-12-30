package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"

	"github.com/veljaos/liro-bridge/internal/api"
	"github.com/veljaos/liro-bridge/internal/config"
	"github.com/veljaos/liro-bridge/internal/errs"
	"github.com/veljaos/liro-bridge/internal/jobs"
	"github.com/veljaos/liro-bridge/internal/trust/classify"
)

// The protocol server's half of the flow: what turns an HTTP request
// into the same window a person drives by hand.
//
// It is split from protocolflow.go because that file holds two things
// with different reaches. The remote *batch* — what a request looks
// like to the window, and the methods the window's own loop calls on it
// — is part of the window and compiles wherever the window does. The
// driver below is reached only from `tray`, which is the agent mode,
// and the agent mode is F12 §6's decision on this platform: a stock
// GNOME desktop has no tray, and what the agent does there is not yet
// decided. Until it is, this half has no caller on Linux, and the
// project's own rule for code whose callers are one platform's is the
// filename suffix rather than a lint exception.

// result is what the caller is told, once the window is done with.
func (b *remoteBatch) result() api.SignResult {
	return api.SignResult{Outcomes: b.outcomes, Code: b.code, NotShown: b.notShown}
}

// runProtocolFlow shows the agent's own window for one accepted job and
// returns what came of it, and a channel closed when the window has gone.
//
// It runs on its own goroutine, one at a time (protocolSigner
// serialises them), because the agent shows one consent window at a
// time and a second request arriving mid-decision must wait rather than
// stack a window on top of the one a person is reading.
//
// **The result is returned when the run ends, not when the window
// closes** (D33, the owner's ruling): the signatures exist the moment
// they are made and written to the audit log, and everything after that
// is showing them to a person. The report stays on screen and Završi or
// the corner X only close it. The window itself runs on a goroutine of
// its own so that this function can return while it is still up; a
// window that ends without a run — refused, expired, closed — answers
// when it closes, as before.
func runProtocolFlow(ctx context.Context, cfg config.Config, locale string, req api.SignRequest, job *jobs.Job) (api.SignResult, <-chan struct{}) {
	m := newProtocolWindow(cfg, locale, req, job)
	gone := make(chan struct{})

	if req.FromServer {
		// The person clicked a link and is waiting for something to
		// happen. Reading the card took five seconds on the owner's
		// computer (session 41), with nothing on screen, so here the window
		// comes first and the certificates arrive into it. Where there turn
		// out to be none it closes, and the person is told why (D-551).
		m.startListing(ctx)
	} else {
		listErr := m.gatherCertificatesBeforeOpening(ctx)
		// Nothing to offer means nothing to ask about. Opening a window
		// on an empty list would be asking a person to approve a batch
		// no certificate on this machine can sign.
		if code, why := m.narrowToRequest(listErr); code != "" {
			close(gone)
			return api.SignResult{Code: code, NotShown: why}, gone
		}
	}

	// A panic in the window used to reach runJob's recover on this
	// goroutine and fail the job INTERNAL. On a goroutine of its own it
	// would end the agent instead, so it is caught here and answered the
	// same way — unless the run had already ended, in which case the
	// caller has its answer and the report is all that was lost.
	var panicked any
	go func() {
		defer close(gone)
		defer func() {
			if p := recover(); p != nil {
				slog.Error("protocol: the signing window panicked", "jobId", job.ID, "panic", p)
				panicked = p
			}
		}()
		m.open(ctx, nil, stepCertificate)
	}()

	select {
	case <-m.remote.delivered:
		slog.Info("protocol: the run ended, so the caller has its result; the report stays on screen",
			"jobId", job.ID)
		return m.remote.final, gone
	case <-gone:
		select {
		case <-m.remote.delivered:
			return m.remote.final, gone
		default:
		}
		if panicked != nil {
			return api.SignResult{Code: errs.CodeInternal}, gone
		}
		return m.remote.result(), gone
	}
}

// protocolFlow is runProtocolFlow, as Sign reaches it. A variable for the
// same reason newUIWindow is one: so that a test can stand in for the
// window and ask what Sign does around it.
var protocolFlow = runProtocolFlow

// newProtocolWindow builds the flow for one protocol request: what the
// batch is made of, and every way this run differs from a person's own.
//
// It is its own function so that those differences are stated in
// exactly one place. A test that rebuilt them beside this would be
// measuring its own copy rather than the product's — which is how a
// settings window came to be checked against the value it was handed
// instead of the one on disk (D-134).
func newProtocolWindow(cfg config.Config, locale string, req api.SignRequest, job *jobs.Job) *mainWindow {
	m := newMainWindow(cfg, locale)
	m.documentsSupplied = true
	// There are no output files at all on this path — nothing is
	// written beside an input, because there is no input on disk — so
	// the output-file question has nothing to ask about.
	m.force = true
	m.hashesOnly = req.Kind == api.SignDigests
	// A remembered placement never applies to a request that arrived
	// over the protocol, whether or not the caller answered the method
	// question itself.
	//
	// A placed position is an answer to "where on *this* document",
	// given by a person who was looking at the page when they gave it.
	// The documents in a protocol batch are not that document and
	// nobody has looked at them: they arrived over a socket, from a
	// program, possibly a hundred at a time. Inheriting the position put
	// a stamp on top of a document's existing signature the first time
	// this path was used with a real card — visible to the owner,
	// because he looked; an ERP sending a hundred documents has nobody
	// looking.
	//
	// So the position is dropped and the corner is what is left: the
	// person still chooses in the window, exactly as they do locally, or
	// the default corner applies. Nothing is written to disk — the
	// remembered position is the person's own and stays theirs.
	m.cfg = withoutRememberedPlacement(m.cfg)
	m.suppliedStamp = req.Stamp
	m.applySuppliedStamp()
	m.remote = &remoteBatch{
		req:           req,
		job:           job,
		outcomes:      make([]api.SignOutcome, len(req.Digests)),
		stopCountdown: make(chan struct{}),
		expired:       make(chan struct{}),
		delivered:     make(chan struct{}),
	}
	if req.Level != "" {
		// A caller that named a level gets that level; one that did not
		// gets the person's own standing answer, which is what the
		// configuration already holds.
		m.cfg.SignatureLevel = req.Level
	}

	m.inputs = make([]interactiveInput, 0, len(req.Digests))
	items := make([]jobs.Item, 0, len(req.Digests))
	for i, digest := range req.Digests {
		label := protocolLabel(req, i)
		m.inputs = append(m.inputs, interactiveInput{digest: digest, label: label})
		items = append(items, jobs.Item{DisplayName: label, State: jobs.StateWaiting})
	}
	m.remoteItems = items
	return m
}

// protocolLabel is what the window shows for document i. Already
// sanitised by internal/api; a caller that supplied no labels gets a
// count, because "document 3 of 100" is more use on a consent screen
// than a blank row.
func protocolLabel(req api.SignRequest, i int) string {
	if i < len(req.Labels) && req.Labels[i] != "" {
		return req.Labels[i]
	}
	return fmt.Sprintf("#%d", i+1)
}

// certificatesOfferedFor narrows the certificate list to what this
// request may be signed with.
//
// With no thumbprint named, that is every certificate a person is
// normally offered, and they choose exactly as they do locally. With
// one named, it is that certificate and nothing else — see
// api.SignRequest.Thumbprint for why the hash path requires it: the
// caller has already built a CMS around a particular signer
// certificate, so a signature made with a different key produces a
// document that verifies against nothing. The person still chooses the
// row and still presses Approve (SPEC §6.5, §18.15); what they cannot
// do is be led into producing an invalid signature.
func certificatesOfferedFor(certs []classify.Info, thumbprint string) ([]classify.Info, error) {
	if len(certs) == 0 {
		return nil, errs.New(errs.CodeCertNotFound, errors.New("no certificate is available"))
	}
	if thumbprint == "" {
		return certs, nil
	}
	for _, info := range certs {
		if info.Thumbprint == thumbprint {
			return []classify.Info{info}, nil
		}
	}
	return nil, errs.New(errs.CodeCertNotFound, errors.New("the requested certificate is not available"))
}

// protocolSigner is the agent's own signing flow, as internal/api sees
// it: an api.Signer that opens a window and waits for a person.
//
// It serialises: one consent window at a time. F7 §10 bounds a caller
// to one job, but two different applications can each have one, and a
// second window opening over the one somebody is reading would be the
// maze F6b spent a whole pass removing. A job that arrives while
// another is being decided stays in JobQueued — which is exactly what
// that state is for — and its own 120 seconds start when its window
// opens, not when it was accepted.
type protocolSigner struct {
	mu       sync.Mutex
	fallback config.Config
}

func newProtocolSigner(fallback config.Config) *protocolSigner {
	return &protocolSigner{fallback: fallback}
}

// Sign implements api.Signer.
//
// It returns when the run ends (D33) and keeps the one-window slot until
// the window has actually gone: the report a person is reading is still
// a window, and the next request's must not open over it.
func (s *protocolSigner) Sign(ctx context.Context, req api.SignRequest, job *jobs.Job) (api.SignResult, error) {
	s.mu.Lock()

	// The configuration is read here rather than captured when the
	// listener started: the agent outlives every window and every save
	// those windows make, and a copy handed down from startup is how a
	// setting saved a moment ago comes back as the old one (D-134).
	cfg := currentConfig(s.fallback)
	result, gone := protocolFlow(ctx, cfg, cfg.Locale, req, job)
	go func() {
		<-gone
		s.mu.Unlock()
	}()
	return result, nil
}

// holdSlot runs f in the one-window slot: after any consent window up
// now has gone, and with none opening until f returns. The cloud
// channel's question about a server is the one window that takes it
// without being a signing (F14 §2), so it never opens over a batch
// somebody is reading.
func (s *protocolSigner) holdSlot(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f()
}

// newJobRegistry is the agent's own job registry. One per process,
// like the pairing store and for the same reason (D-182): a job's
// identity, its one-at-a-time slot and its result all have to be the
// same fact to whichever request asks about them.
func newJobRegistry() *jobs.Registry { return jobs.NewRegistry(nil) }

// narrowToRequest leaves on offer only what this request may be signed
// with. When that is nothing it returns what the caller is told and what
// the person is told; both are empty otherwise. listErr is the listing's
// own failure, if it failed.
//
// The caller is told what happened, not INTERNAL. That used to be a
// hardcoded errs.CodeInternal, which meant SMART_CARD_SERVICE_DOWN — a
// code docs/PROTOCOL.md documents, with a 422 and a remedy of its own ("a
// service to start, not hardware to plug in") — could not be produced by
// any request this agent has ever served (D-236).
func (m *mainWindow) narrowToRequest(listErr error) (code, why errs.Code) {
	if listErr != nil {
		code = codeOfInteractive(listErr)
		slog.Info("protocol: the certificate listing failed for a request",
			"jobId", m.remote.job.ID, "code", string(code))
		return code, code
	}
	certs, err := certificatesOfferedFor(m.certInfos, m.remote.req.Thumbprint)
	if err == nil {
		m.certInfos = certs
		return "", ""
	}
	code = codeOfInteractive(err)
	slog.Info("protocol: no certificate to offer for a request",
		"jobId", m.remote.job.ID, "code", string(code))
	// The person's reason is the window's own, except that with
	// certificates here and only the named one missing the window would
	// have had none.
	why = code
	if len(m.certInfos) == 0 && m.certReason != "" {
		why = m.certReason
	}
	return code, why
}

// gatherCertificatesBeforeOpening enumerates before there is a window,
// for the one caller that has to be able to answer without ever showing
// one: a program on this computer, which is answered with a code (SPEC §7).
// Nothing a person started comes through here — `sign` opens its window
// first and lets the answer arrive into it (D-236).
func (m *mainWindow) gatherCertificatesBeforeOpening(ctx context.Context) error {
	report, err := m.gather(ctx)
	if err != nil {
		slog.Error("signing flow: listing certificates failed", "error", err)
		return err
	}
	m.applyListing(certificateListing{report: report})
	return nil
}

// withoutRememberedPlacement drops the position a person placed by
// looking at a page, and leaves everything else about the stamp alone —
// whether there is one, which corner, which page, the reference line.
//
// It is a value returned rather than a field cleared because the
// configuration it is applied to is this run's own copy: what is on
// disk is the person's standing answer and is not touched (D-103).
func withoutRememberedPlacement(cfg config.Config) config.Config {
	if cfg.StampPosition == config.StampPositionCustom {
		cfg.StampPosition = config.DefaultStampPosition
	}
	cfg.StampPlacedPage, cfg.StampX, cfg.StampY = 0, 0, 0
	return cfg
}
