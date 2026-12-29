package main

// The signing window (F6 §1, §3, §4, §5): the one window a person
// uses. It owns the flow's state and its event loop; signflow_windows.go
// owns the steps themselves.
//
// Everything this file decides about a queue is decided in
// internal/jobs, which has no window and is tested without one. What is
// left here is wiring: turn a jobs.Queue into a payload, turn a click
// into a jobs call, and turn a jobs.Report into sentences.

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/veljaos/liro-bridge/internal/audit"
	"github.com/veljaos/liro-bridge/internal/cli"
	"github.com/veljaos/liro-bridge/internal/config"
	"github.com/veljaos/liro-bridge/internal/consent"
	"github.com/veljaos/liro-bridge/internal/errs"
	"github.com/veljaos/liro-bridge/internal/i18n"
	"github.com/veljaos/liro-bridge/internal/jobs"
	"github.com/veljaos/liro-bridge/internal/keysource"
	"github.com/veljaos/liro-bridge/internal/pades"
	"github.com/veljaos/liro-bridge/internal/pades/dss"
	"github.com/veljaos/liro-bridge/internal/pades/tsa"
	"github.com/veljaos/liro-bridge/internal/platform"
	"github.com/veljaos/liro-bridge/internal/signing"
	"github.com/veljaos/liro-bridge/internal/trust/classify"
	"github.com/veljaos/liro-bridge/internal/ui"
)

// mainWindow is the one open signing window and everything it is
// driving.
type mainWindow struct {
	win      ui.Window
	messages chan ui.Message
	dropped  chan []string
	closed   chan struct{}
	// ready is closed once win is set and the first payload has been
	// posted into it. It is what makes "the window is up" an observable
	// state rather than a moment to wait a while for (D-201), and it is
	// the happens-before edge that lets anything off this goroutine read
	// win at all.
	ready chan struct{}

	c      *i18n.Catalogue
	locale string
	cfg    config.Config

	queue   jobs.Queue
	notices []jobs.Notice

	// remoteItems is the batch a protocol request brought, in place of
	// the queue: its documents are digests or bytes, not files, and a
	// jobs.Queue is about files from end to end (Add, folder expansion,
	// duplicate paths, output paths). The run itself is the same either
	// way — jobs.Runner.RunItems is what both go through.
	remoteItems []jobs.Item

	// runner is non-nil only while a batch is running; Stop reaches it
	// from the message loop while the run is on its own goroutine.
	runner *jobs.Runner
	// report is the last finished run, for the export and open-folder
	// actions.
	report *jobs.Report

	// ---- the flow (signflow_windows.go) ----

	// page is the page the window is currently showing, so a step that
	// shares a page with the one before it does not navigate.
	page string
	// step is where in the flow the window is.
	step flowStep
	// showingReport and failed say the window is on a screen that is
	// not a step, which is what makes Cancel there mean "close" rather
	// than "go back to the document list".
	showingReport bool
	failed        bool

	// documentsSupplied means the caller brought the documents, so this
	// run has no first step — `sign --in ...`, and every request that
	// arrives with its documents already named.
	documentsSupplied bool
	// suppliedStamp is the method question already answered by the
	// caller. With it set the flow is the certificate step and nothing
	// else: one window, one click (D-124).
	suppliedStamp *consent.StampChoice
	// force skips the output-file question, matching the command line's
	// --force.
	force bool

	// remote is the protocol request this run is serving, or nil for a
	// batch a person started here (F7 §5, §6). It is what makes the
	// difference between a run that writes files and one that hands its
	// signatures back to the program that asked — and nothing else: the
	// window, the certificate step and the approval are the same, which
	// is the whole of SPEC §6.5's "a request from a paired application
	// is not more trusted than a person dropping files".
	remote *remoteBatch

	// quitAgent stops the agent this window belongs to, and is nil for
	// every window that is not the agent's own — a `sign --in` run, or
	// an `open` with no agent behind it, where the window *is* the
	// process and closing it is quitting. When it is nil the page is
	// told so and shows no Quit at all (F12 §6).
	quitAgent func()

	// doors are Settings, the certificates and the audit log, reached
	// from this window on every platform (D31). The agent's own when this
	// is the agent's window; this window's own otherwise (ownDoors).
	doors windowDoors
	// doorsOpen keeps a door from opening its window twice.
	doorsOpen doorsOpen
	// settingsClosed tells the loop that a Settings window opened from
	// here has closed, so what this window shows from the configuration
	// is read again rather than left as it was before the person changed
	// it.
	settingsClosed chan struct{}
	// unreachable says that no web application can reach this program
	// while this window is up: the agent's protocol did not start, or no
	// agent could be started at all (D27, option 3's sentence). Shown
	// above the document list as a problem.
	unreachable bool

	// waiting is the desktop notification posted alongside a window
	// nobody in this room asked for (SPEC §6.5.2), held so that it can
	// be taken down when the request it announced has been answered.
	// Nil whenever none was posted, which is every local run and every
	// desktop with no notification service.
	waiting platform.Notification

	// hashesOnly is a batch of bare digests (F7 §5): the caller built
	// the PDF and the CMS itself, so there is no document here to draw
	// a stamp on and no method to ask about.
	hashesOnly bool

	// requestedLevel is the level this batch was set to reach, kept so
	// the report can say when what was reached fell short of it (C26,
	// D-469). Empty until a batch starts, and for the best available,
	// which asked for no level (D-476).
	requestedLevel pades.Level

	// levelRequested is levelIsARequest for this batch, decided when it
	// starts (D-476).
	levelRequested bool

	// signedAnything is true once the run has begun, which is what
	// separates "the person did not approve" from "the batch happened
	// and this is what came of it". Set at the moment the card session
	// is opened, not when the first signature completes: from there on
	// the outcome is the run's to report, whatever it is.
	signedAnything bool

	// denied is set by deny, so a refusal is recorded once however many
	// ways out of the flow it took.
	denied bool

	// inputs is the batch as the flow sees it: one entry per document,
	// with the digest the batch fingerprint is built from.
	inputs []interactiveInput

	// certs is the last enumeration, and certInfos what the certificate
	// step offers from it. Gathered once per batch, on the way into
	// that step — pressing Back must not re-enumerate a smart card.
	certs     cli.Report
	certInfos []classify.Info
	// certReason is why the certificate step has nothing to offer, as
	// one of SPEC §7's codes, or "" when it has something usable. It is
	// what the screen says in place of "choose a certificate".
	certReason errs.Code
	// listing carries the enumeration to the loop for a run that opened
	// its window before asking about certificates — `sign`, where the
	// window has to be on screen whatever the answer turns out to be
	// (D-236). Nil once the answer has arrived, which is what takes its
	// case out of the select, and nil from the start on the paths that
	// enumerate before there is a window.
	listing chan certificateListing
	// selected is the chosen certificate's thumbprint, empty until the
	// person picks one.
	selected string
	// method is the signing method the flow is working with, which is
	// what decides whether there is a position step after the method
	// step.
	method string

	// auditNotice is the one-time sentence saying the audit log
	// continued in a new file because the previous chain could not be
	// continued. Empty on every batch but the one that started the new
	// chain.
	auditNotice string

	// skipAlreadySigned holds the paths the person chose not to sign
	// because their names already end in the output suffix (J-3), keyed
	// by path. Nil when the question was not asked or was answered
	// "sign them too".
	skipAlreadySigned map[string]bool

	// collisions is how many documents were left unsigned because their
	// output path was another document in the same batch. Counted
	// rather than listed: the report says how many and the queue rows
	// say which, the same shape as skipAlreadySigned.
	collisions int

	// exit is the process exit code for a run started from the command
	// line. Zero unless something failed.
	exit int

	// auditStore opens the log this flow records its batch in. It is a
	// field rather than a direct call to newAuditStore so a test can run
	// the real batch loop -- which is the only way to test it -- without
	// appending to the developer's own audit log.
	//
	// That is not hypothetical: FTEST measured four fabricated entries
	// added to the owner's real log by every `go test ./...`, sixteen
	// over one session, in an append-only hash-chained file that is
	// meant to be the record of what was actually signed (SPEC 6.7).
	// They are indistinguishable, to anyone reading the log later, from
	// real signing sessions.
	auditStore func() (*audit.Store, error)

	// now is the clock the card session's limits are counted by.
	now func() time.Time

	// gather is the certificate enumeration, a field for the same
	// reason auditStore is one: the states this window now has to be
	// right about — no reader, no card, no smart card service — are
	// states the machine running the test is not in and cannot be put
	// into. The default is gatherInteractiveCertificates, the real
	// Windows CNG and PC/SC listing, which is what every run in
	// production uses.
	gather func(context.Context) (cli.Report, error)
}

// flowRequest is a run of the signing flow that does not begin at the
// document list: the command line's `sign`, and — when F7 brings it —
// a request from a paired application. What it carries is what the
// person is then not asked.
type flowRequest struct {
	// inputs are the documents, already read for their digests.
	inputs []interactiveInput
	// force skips the output-file question.
	force bool
	// stamp, when non-nil, answers the method question, so the person
	// sees the approval and nothing else.
	stamp *consent.StampChoice
}

// certificateListing is one enumeration, handed to the window's loop by
// the goroutine that made it.
type certificateListing struct {
	report cli.Report
	err    error
}

// runSigningFlow opens the window on the certificate step, for a caller
// that brought its own documents. It returns the process exit code.
//
// The window comes first and the certificates arrive into it. This used
// to be the other way round — enumerate, and return 1 with no window if
// that failed — which was measured on windows-latest, a machine with no
// reader and no smart card service at all: `sign --in x.pdf` gave up
// 1.011s in, with no window, nothing on stdout, and its only account of
// itself in a JSON log file inside a temporary directory. That is F10's
// stranger, who installs the agent before plugging the reader in, and
// nothing told them anything (D-236).
//
// The enumeration starts before the window is created rather than after,
// so the two overlap: on this machine they measured 0.36s and 0.86s, and
// running them in sequence would have added the smaller to the larger
// for no gain to anybody.
func runSigningFlow(ctx context.Context, cfg config.Config, locale string, req flowRequest) int {
	m := newSigningFlow(cfg, locale, req)
	m.startListing(ctx)
	return m.open(ctx, nil, stepCertificate)
}

// newSigningFlow is that run's state before there is a window. It is
// separate from runSigningFlow so that a test can hold the window this
// builds and read what is actually on it — the states this flow now has
// to be right about (no reader, no card, no smart card service) are
// states the machine running the test is not in and cannot be put into,
// so the only honest way to see those screens is to give this window a
// listing and then look at it.
func newSigningFlow(cfg config.Config, locale string, req flowRequest) *mainWindow {
	m := newMainWindow(cfg, locale)
	m.documentsSupplied = true
	m.suppliedStamp = req.stamp
	m.force = req.force
	m.inputs = req.inputs
	m.applySuppliedStamp()

	paths := make([]string, 0, len(req.inputs))
	for _, in := range req.inputs {
		paths = append(paths, in.path)
	}
	_, m.notices = m.queue.Add(paths)
	return m
}

// startListing begins the certificate enumeration on its own goroutine,
// to arrive in the window's loop whenever it arrives.
func (m *mainWindow) startListing(ctx context.Context) {
	// Buffered, so the goroutine is never left holding a value nobody
	// will take — a window that failed to open never reaches the loop.
	m.listing = make(chan certificateListing, 1)
	go func(gather func(context.Context) (cli.Report, error), out chan<- certificateListing) {
		report, err := gather(ctx)
		out <- certificateListing{report: report, err: err}
	}(m.gather, m.listing)
}

// newMainWindow is the window's state before there is a window.
func newMainWindow(cfg config.Config, locale string) *mainWindow {
	return &mainWindow{
		messages:   make(chan ui.Message, 16),
		dropped:    make(chan []string, 16),
		closed:     make(chan struct{}),
		ready:      make(chan struct{}),
		c:          i18n.Load(locale),
		locale:     locale,
		cfg:        cfg,
		method:     stampMethodOf(cfg),
		auditStore: newAuditStore,
		now:        time.Now,
		gather:     interactiveGather,
		doors:      ownDoors(cfg),

		settingsClosed: make(chan struct{}, 1),
	}
}

// applyListing records one enumeration: what to offer, and — when there
// is nothing to offer — which of SPEC §7's codes says why.
func (m *mainWindow) applyListing(l certificateListing) {
	if l.err != nil {
		slog.Error("signing flow: listing certificates failed", "error", l.err)
		m.certs = cli.Report{}
		m.certInfos = nil
		m.certReason = codeOfInteractive(l.err)
		m.exit = exitFor(m.certReason)
		return
	}
	m.certs = l.report
	m.certInfos = visibleCertificates(l.report)
	m.certReason = l.report.NothingUsableReason()
	m.exit = exitFor(m.certReason)
}

// exitFor is the process exit code a run ends with when it ends here: a
// machine with nothing to sign with is a failed `sign`, not a refused
// one, and a script has to be able to tell those apart from a signature.
//
// Assigned in both directions rather than only set, because a run that
// reaches the certificate step twice — no card, Back, card in, forward —
// must not carry the first answer's verdict into the second's.
func exitFor(reason errs.Code) int {
	if reason == "" {
		return 0
	}
	return 1
}

// runMainWindowWatching is runMainWindow with an inbox to keep draining
// while the window is open (F6 §2).
//
// Explorer starts one process per selected file and they do not all
// arrive before the first one has waited out its coalescing window —
// measured, twenty of them spread over 2390ms with a 1070ms stall in
// the middle. Rather than making everyone wait long enough for the
// worst machine, the window opens promptly and late arrivals join the
// list already on screen, exactly as a dropped file does. Nothing is
// stranded and nothing is signed that the person did not select.
func runMainWindowWatching(ctx context.Context, cfg config.Config, locale string, initialPaths []string, inbox *jobs.Inbox) int {
	return runAgentWindow(ctx, cfg, locale, initialPaths, inbox, nil, ownDoors(cfg), false)
}

// runAgentWindow is runMainWindowWatching with the agent's own stop
// behind it, for the window the agent opens for itself (F12 §6).
func runAgentWindow(ctx context.Context, cfg config.Config, locale string, initialPaths []string, inbox *jobs.Inbox, quitAgent func(), doors windowDoors, unreachable bool) int {
	m := newMainWindow(cfg, locale)
	m.quitAgent = quitAgent
	m.doors = doors
	m.unreachable = unreachable
	if len(initialPaths) > 0 {
		_, notices := m.queue.Add(initialPaths)
		m.notices = notices
	}
	return m.open(ctx, inbox, stepDocuments)
}

// open creates the window on first and runs the flow until the window
// closes.
// newUIWindow is the seam every window in this flow is created
// behind, on the precedent of auditStore and interactiveGather (D-236).
//
// It exists for one test, and that test is the only thing enforcing a
// clause of the specification. SPEC §6.5.2: **"A new window for every
// request. Never a hidden window shown again, never one re-used
// between requests."** That has always been true here — open creates a
// window and closes it, and nothing holds one — but it was true by
// accident of how the code was written rather than by anything that
// would notice if it stopped being. It became a requirement when
// §6.5.2 was written, and a requirement nothing enforces is a comment.
var newUIWindow = ui.NewWindow

// newNotifier is the seam SPEC §6.5.2's notification is posted behind,
// for the same reason as newUIWindow above: the clauses about it — that
// it is posted for a request the person did not make, that it is
// withdrawn when the request is answered, and that failing to post one
// stops nothing — are requirements, and a requirement nothing enforces
// is a comment.
var newNotifier = platform.NewNotifier

func (m *mainWindow) open(ctx context.Context, inbox *jobs.Inbox, first flowStep) int {
	width, height := m.sizeOf(first)
	win, err := newUIWindow(ui.Options{
		Title:  markTrialHere(m.c, m.c.T("main.title")),
		Width:  width,
		Height: height,
		// A window that begins at the approval is one somebody is
		// waiting on — a caller's request, or a `sign --in` batch whose
		// documents were named on the command line — rather than one
		// being browsed, and SPEC §6.5 wants it in front. A window the
		// person opened themselves is one they are already looking at,
		// and making it topmost would only put it over everything else
		// they do with it, the file chooser included.
		//
		// **It is not a test for "the person did not initiate this",
		// although it used to say it was.** `sign --in` starts here too
		// and is as initiated as anything gets. m.remote is that test,
		// and it is what the notification below uses.
		AlwaysOnTop: first == stepCertificate,
		Assets:      assetsFS,
		VirtualHost: liroVirtualHost,
		StartPage:   first.page(),
		OnMessage:   func(msg ui.Message) { m.messages <- msg },
		// F6 §1: files dropped from Explorer. It hands the paths to
		// the loop and does nothing else — reading two hundred files'
		// sizes here would hold up every callback behind it, and the
		// loop is where the queue lives anyway.
		OnFilesDropped: filesDroppedHandler(func(paths []string) { m.dropped <- paths }),
		OnClosed:       func() { close(m.closed) },
	})
	if err != nil {
		slog.Error("signing window: could not open", "error", err)
		return 1
	}
	m.win = win
	m.page = first.page()
	m.step = first
	defer func() { _ = win.Close() }()

	switch first {
	case stepCertificate:
		m.postCertificateStep()
	default:
		if err := win.PostJSON(m.filesPayload("init")); err != nil {
			slog.Error("signing window: could not post the initial state", "error", err)
			return 1
		}
	}

	// The first step is fitted here and not in show, because open does
	// not go through show to put it up — it posts the payload itself.
	// **That gap was the whole of the first screen**, which is the one
	// a person looks at longest: every later step was measured against
	// its content and the one they arrive on was not.
	m.fitToContent(width, height)

	close(m.ready)

	// SPEC §6.5.2's second clause: a notification alongside a window
	// the person did not ask for, saying to go and look at it.
	//
	// **Only for a request that came from somewhere else.** A person
	// who has just typed `liro-bridge sign` is looking at the screen
	// they asked for, and telling them a window they opened is open is
	// noise. The case this is for is the one where a request arrives
	// while they are in a browser or a spreadsheet: measured, a new
	// window does take focus on the desktop this was built on (D-337),
	// and §6.5.2 exists because nothing may *depend* on that.
	//
	// It is posted after the first step, so it never announces a window
	// that then fails to draw. **It is withdrawn when the request is
	// answered** (D-341), not when this window closes: at approval in
	// startSigning, the moment the consent clock stops, and at refusal or
	// timeout in deny. D-355 §7 watched it outlive the approval through
	// the PIN because this defer was the only withdrawal (D-357). The
	// defer stays as the backstop for a run that ends any other way.
	if m.remote != nil {
		m.announceWaiting()
	}
	defer m.withdrawWaiting()

	if inbox != nil {
		stop := make(chan struct{})
		defer close(stop)
		go watchInbox(inbox, m.dropped, stop)
	}

	if m.remote != nil {
		// The clock starts when the window is actually up, not when the
		// request was accepted and not when this function was entered:
		// a job that waited behind another one's window gets its own
		// hundred and twenty seconds, and none of them is spent on
		// enumerating a smart card or creating a WebView2 instance
		// (F7 §7.4).
		//
		// A server's request opens its window before the card has been
		// read; its clock starts when the certificates are in it (loop).
		defer m.remote.endCountdown()
		if m.listing == nil {
			m.startConsentClock()
		}
	}

	m.loop(ctx)
	m.finishRemote()
	return m.exit
}

// announceWaiting posts the "go and look" notification, and a failure
// to post one is a log line rather than anything a person notices.
//
// SPEC §6.5.2: "best-effort, and its absence is never a refusal. On a
// desktop with no notification service the agent logs plainly that it
// could not post one and carries on. Refusing to sign because a
// notification could not be shown would block a person for no security
// gain: the window exists either way, and the timeout protects either
// way."
//
// The application it names is the one bound at pairing, never one
// supplied in the request — SPEC §6.6's rule about the consent screen,
// and it matters more here: a notification is the one surface in this
// program that appears without anybody opening it.
func (m *mainWindow) announceWaiting() {
	n, err := newNotifier().Notify(
		m.c.T("notification.waiting_summary"),
		fmt.Sprintf(m.c.T("notification.waiting_body"), m.applicationName()),
	)
	if err != nil {
		slog.Info("signing window: no desktop notification was posted for a waiting request",
			"jobId", m.remote.job.ID, "error", err)
		return
	}
	m.waiting = n
}

// withdrawWaiting takes the notification down. A notification still
// saying a signature is waiting, for a batch signed ten minutes ago, is
// worse than never having posted one.
func (m *mainWindow) withdrawWaiting() {
	if m.waiting == nil {
		return
	}
	m.waiting.Close()
	m.waiting = nil
}

// finishRemote settles what a protocol request is told when its window
// has closed without a signature.
//
// Every way out of the flow before signing means the same thing to the
// caller — the person did not approve this — so there is one place
// that says so rather than a branch in each of Cancel, Escape, the
// title bar's close box and the window being closed from Go. Nothing
// here overwrites a code the flow already set: an expired window has
// already said CONSENT_TIMEOUT, which is a different answer from a
// refusal and the one a caller may act on by asking again.
func (m *mainWindow) finishRemote() {
	if m.remote == nil {
		return
	}
	m.remote.endCountdown()
	if m.remote.code != "" || m.signedAnything {
		return
	}
	m.remote.code = errs.CodeConsentDenied
	// SPEC §6.7 wants the refusals as much as the approvals, and
	// closing the window is a refusal however it was closed.
	m.deny()
}

// batchItems is the documents this run is signing, whichever front
// door brought them. The queue's copy for a local batch; the protocol
// request's own slice for a remote one, which the runner updates in
// place so the queue screen shows each document's state as it changes.
func (m *mainWindow) batchItems() []jobs.Item {
	if m.remote != nil {
		return m.remoteItems
	}
	return m.queue.Items()
}

// documentCount is how many documents this run covers.
func (m *mainWindow) documentCount() int {
	if m.remote != nil {
		return len(m.remoteItems)
	}
	return m.queue.Len()
}

// inboxPollInterval is how often an open window looks for stragglers.
// Short enough that a late file appears while the person is still
// looking at the list, cheap enough to run for as long as the window is
// open: it is one Stat on a file that is usually not there.
const inboxPollInterval = 250 * time.Millisecond

// watchInbox drains the inbox into dropped until stop is closed.
func watchInbox(box *jobs.Inbox, dropped chan<- []string, stop <-chan struct{}) {
	ticker := time.NewTicker(inboxPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			paths, err := box.Take()
			if err != nil {
				slog.Warn("signing window: reading the shell inbox failed", "error", err)
				continue
			}
			if len(paths) == 0 {
				continue
			}
			slog.Info("signing window: adding documents that arrived after the window opened", "count", len(paths))
			select {
			case dropped <- paths:
			case <-stop:
				return
			}
		}
	}
}

// loop is the window's event loop: drops in, clicks in, everything else
// driven from here on one goroutine, so nothing touches the queue
// concurrently.
func (m *mainWindow) loop(ctx context.Context) {
	// A protocol request expires if nobody answers (F7 §7.4). Nil for
	// a local batch, where a person opened the window themselves and
	// nothing is waiting on them.
	var expired <-chan struct{}
	if m.remote != nil {
		expired = m.remote.expired
	}

	for {
		select {
		case <-ctx.Done():
			return
		case <-expired:
			// Nobody answered. The window closes, the refusal is
			// recorded, and the caller is told CONSENT_TIMEOUT and can
			// submit again.
			m.consentExpired()
			return
		case <-m.closed:
			// The user closed the window. A run in flight is asked to
			// stop after the document it is on — never interrupted, so
			// no half-written file is left behind (F6 §7).
			if m.runner != nil {
				m.runner.Stop()
			}
			return
		case l := <-m.listing:
			// The certificates, for a window that opened before there
			// was an answer. Receiving from a nil channel blocks for
			// ever, so clearing the field is what takes this case out
			// of the select once the one answer has arrived.
			m.listing = nil
			if done := m.listingArrived(l); done {
				return
			}
		case paths := <-m.dropped:
			// Documents are added at the step that is about them.
			// Anywhere else the drop is not lost and not silently
			// folded into a batch that has already been approved
			// (SPEC §6.5) — it is refused, loudly in the log.
			if m.step != stepDocuments || m.showingReport {
				slog.Info("signing window: files dropped away from the document step are ignored", "count", len(paths))
				continue
			}
			m.addPaths(paths)
		case <-m.settingsClosed:
			// The person may have changed what this window shows — the
			// output folder above all — in the Settings they opened from
			// it. The configuration on disk is the standing answer, so it
			// is read again, and the document step redrawn if that is
			// where the window is.
			m.cfg = currentConfig(m.cfg)
			if m.step == stepDocuments && !m.showingReport && !m.failed && m.runner == nil {
				m.postFiles()
			}
		case msg := <-m.messages:
			switch msg.Type {
			case ui.MessageTypeSelectCertificate:
				m.selected = msg.Thumbprint
			case ui.MessageTypeCancel:
				if m.runner != nil {
					m.runner.Stop()
					return
				}
				if m.cancelFlow() {
					return
				}
			case ui.MessageTypeApprove:
				if done := m.handleAction(ctx); done {
					return
				}
			case ui.MessageTypeQuit:
				// Only the agent's own window offers this, and a window
				// that is not the agent's has no quitAgent to call — so
				// a message sent by anything else does nothing at all.
				if m.quitAgent == nil {
					slog.Debug("signing window: a quit was asked for by a window that does not own an agent")
					continue
				}
				// Not "the person quit": this line said so at 21:36:47 on
				// the Ubuntu VM when no person had (D-425, D34). It says
				// what sent the message and what fired the button, as far
				// as the page could see.
				slog.Info("signing window: Izađi in the agent's own window sent quit, so the agent stops", "trigger", msg.Trigger)
				m.quitAgent()
				return
			}
		}
	}
}

// listingArrived puts the certificates into a window that was opened
// before they were known. It returns true when there is nothing more for
// the window to do.
func (m *mainWindow) listingArrived(l certificateListing) (done bool) {
	select {
	case <-m.closed:
		// The window went away while the machine was still being asked.
		// Nobody was told anything and nobody refused anything, so the
		// answer is dropped rather than applied — and, in particular, not
		// posted into a closed window, which would log an ERROR about a
		// race that is ordinary. Measured on the runner, where closing the
		// window the instant it appears is exactly what the regression
		// test does.
		return true
	default:
	}
	m.applyListing(l)
	if m.remote != nil {
		if code, why := m.narrowToRequest(l.err); code != "" {
			// Nothing to ask about, so the window goes, and the person is
			// told why by whoever brought them here.
			m.remote.code, m.remote.notShown = code, why
			return true
		}
		m.startConsentClock()
	}
	if m.step == stepCertificate && !m.showingReport && !m.failed {
		m.postCertificateStep()
	}
	return false
}

// mainAction is what the page recorded before sending its one approve
// message (D-083: the page->Go surface stays at exactly three types).
type mainAction struct {
	Action string `json:"action"`
	Index  int    `json:"index"`
}

func (m *mainWindow) readAction() mainAction {
	raw, err := m.win.Eval("window.__liroAction()")
	if err != nil {
		slog.Warn("signing window: reading the action failed", "error", err)
		return mainAction{}
	}
	var jsonStr string
	if err := json.Unmarshal([]byte(raw), &jsonStr); err != nil {
		slog.Warn("signing window: decoding the action envelope failed", "error", err)
		return mainAction{}
	}
	var a mainAction
	if err := json.Unmarshal([]byte(jsonStr), &a); err != nil {
		slog.Warn("signing window: decoding the action failed", "error", err)
		return mainAction{}
	}
	return a
}

// handleAction runs one page action. It returns true when the window
// should close.
func (m *mainWindow) handleAction(ctx context.Context) bool {
	// The method step reports its whole form in one read, so it is
	// read as a form and not as a bare action.
	if !m.showingReport && !m.failed && m.step == stepMethod {
		return m.handleStampAction(ctx)
	}

	a := m.readAction()
	switch a.Action {
	case "browse":
		m.browse()
	case "remove":
		m.removeAt(a.Index)
	case "clear":
		m.queue.Clear()
		m.notices = nil
		m.postFiles()
	case "chooseOutputFolder":
		m.chooseOutputFolder()
	case "clearOutputFolder":
		m.clearOutputFolder()
	case "next":
		return m.next(ctx)
	case "back":
		m.back()
	case "approve":
		return m.approveCertificate(ctx)
	case "openDocument":
		return m.openDocument(ctx, a.Index)
	case "stop":
		if m.runner != nil {
			m.runner.Stop()
		}
	case "openOutput":
		m.openOutputFolder()
	case "exportReport":
		m.exportReport()
	case "newBatch":
		if m.documentsSupplied {
			// The page does not offer it here (canSignMore), and on a
			// protocol window a second run would be a second answer to a
			// caller that has already had one (D33).
			slog.Warn("signing window: newBatch on a window whose documents were supplied, ignored")
			break
		}
		m.queue.Clear()
		m.notices = nil
		m.report = nil
		m.selected = ""
		m.skipAlreadySigned = nil
		m.collisions = 0
		m.auditNotice = ""
		m.show(stepDocuments)
	case "openSettings":
		openDoor("settings", &m.doorsOpen.settings, func() { m.doors.settings(m.win.Handle()) }, m.settingsClosed)
	case "openCertificates":
		openDoor("certificates", &m.doorsOpen.certificates, m.doors.certificates, nil)
	case "openAuditLog":
		openDoor("auditLog", &m.doorsOpen.auditLog, m.doors.auditLog, nil)
	case "finish":
		// The expected end of a batch, and the report screen's primary
		// action: the work is done, so the window closes. Signing more
		// is the other button, beside it.
		return true
	default:
		slog.Warn("signing window: approve with no action recorded")
	}
	return false
}

// next is the primary action of whichever step is showing.
func (m *mainWindow) next(ctx context.Context) bool {
	if m.step == stepDocuments {
		if m.queue.Len() == 0 {
			return false
		}
		m.readInputs()
		if !m.gatherCertificates(ctx) {
			return false
		}
	}
	return m.advance(ctx)
}

func (m *mainWindow) addPaths(paths []string) {
	before := m.queue.Len()
	added, notices := m.queue.Add(paths)
	m.notices = notices
	// Counts only — never a name or a path (SPEC §18.3). This is what
	// settles "it added a duplicate anyway" from a machine that is not
	// this one: added plus duplicates plus anything unreadable accounts
	// for every path that arrived, and the queue length says what the
	// list should be showing.
	duplicates := 0
	unreadable := 0
	for _, n := range notices {
		switch n.Kind {
		case jobs.NoticeDuplicate:
			duplicates++
		case jobs.NoticeUnreadable:
			unreadable++
		}
	}
	slog.Info("signing window: documents added",
		"arrived", len(paths), "added", added,
		"duplicates", duplicates, "unreadable", unreadable,
		"queueWas", before, "queueNow", m.queue.Len())
	m.postFiles()
}

func (m *mainWindow) removeAt(index int) {
	items := m.queue.Items()
	if index < 0 || index >= len(items) {
		// The page's index and Go's list disagreeing means a stale
		// click, not an attack — but acting on it would remove the
		// wrong document, so it is dropped and logged.
		slog.Warn("signing window: remove for an index that is not in the queue", "index", index)
		return
	}
	m.queue.Remove(items[index].Path)
	m.notices = nil
	m.postFiles()
}

func (m *mainWindow) browse() {
	paths, ok, err := ui.ChooseFiles(m.win.Handle(),
		m.c.T("main.choose_files"),
		m.c.T("main.file_filter_pdf"),
		m.c.T("main.file_filter_all"))
	if err != nil {
		slog.Warn("signing window: the file chooser failed", "error", err)
		m.postChooserFailure(err, "chooser.files_failed")
		return
	}
	if !ok || len(paths) == 0 {
		return
	}
	m.addPaths(paths)
}

// chooseOutputFolder asks for a folder to write signatures into.
//
// The chooser starts on the folder already chosen, so an accidental OK
// keeps what was there instead of answering "the Desktop" — which is
// what it did answer, silently, and why every signed document was
// landing there (docs/decisions.md).
func (m *mainWindow) chooseOutputFolder() {
	dir, ok, err := ui.ChooseFolder(m.win.Handle(), m.c.T("main.choose_output_folder"), m.cfg.OutputFolder)
	if err != nil {
		slog.Warn("signing window: the folder chooser failed", "error", err)
		m.postChooserFailure(err, "chooser.folder_failed")
		return
	}
	if !ok {
		return
	}
	m.cfg.OutputFolder = dir
	m.saveConfig()
	m.postFiles()
}

// clearOutputFolder goes back to the default: each signature beside its
// own input. Without it a chosen folder was a one-way door — the main
// window could set one and had no way to unset it, so the only way back
// was the Settings window's text field or editing config.json by hand.
func (m *mainWindow) clearOutputFolder() {
	m.cfg.OutputFolder = ""
	m.saveConfig()
	m.postFiles()
}

// saveConfig writes the person's own answers to disk. A request that came from
// a program or a server has its own copy of them, without the remembered
// placement and with the caller's level in it, and saving that copy erased the
// one and replaced the other (A12): what is chosen for it is for it alone.
func (m *mainWindow) saveConfig() {
	if m.remote != nil {
		return
	}
	if err := config.Save(config.DefaultPath(), m.cfg); err != nil {
		slog.Warn("signing window: saving the configuration failed", "error", err)
	}
}

// ---- payloads ------------------------------------------------------

func (m *mainWindow) postFiles() {
	if err := m.win.PostJSON(m.filesPayload("files")); err != nil {
		slog.Warn("signing window: posting the file list failed", "error", err)
	}
}

type jsFile struct {
	Name string `json:"name"`
	// Folder is set only for a document whose name alone does not
	// identify it in this list (jobs.NeedsFolder). Empty for every
	// other row, which is nearly all of them.
	Folder    string `json:"folder,omitempty"`
	State     string `json:"state,omitempty"`
	StateText string `json:"stateText,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

type jsNotice struct {
	Text    string `json:"text"`
	Problem bool   `json:"problem"`
}

func (m *mainWindow) filesPayload(kind string) map[string]any {
	items := m.queue.Items()
	needsFolder := jobs.NeedsFolder(items)
	files := make([]jsFile, 0, len(items))
	for i, it := range items {
		f := jsFile{Name: it.DisplayName}
		if needsFolder[i] {
			f.Folder = it.Folder
		}
		files = append(files, f)
	}
	payload := map[string]any{
		"type":             kind,
		"files":            files,
		"countText":        m.countText(),
		"notices":          m.noticeTexts(),
		"outputFolderText": m.outputFolderText(),
		"step":             m.headerFor(stepDocuments),
		"primaryLabel":     m.primaryLabelFor(stepDocuments),
		// Only shown when there is something to undo: a "beside each
		// document" button next to a row that already says exactly that
		// is a button that does nothing.
		"outputFolderChosen": m.cfg.OutputFolder != "",
		// F12 §6: whether this window can stop the agent behind it. A
		// desktop with no tray has no other way to.
		"canQuit": m.quitAgent != nil,
	}
	if kind == "init" {
		payload["strings"] = m.staticStrings()
	}
	return payload
}

func (m *mainWindow) countText() string {
	n := m.queue.Len()
	if n == 0 {
		return ""
	}
	// No size beside the count, nor beside each name (D29, the owner):
	// a byte count tells a person signing nothing they can act on, and
	// takes room from the names they are reading.
	//
	// One form for every number. Serbian inflects the noun after 2-4
	// differently from 5+, so a "%d dokumenata" line is wrong for two
	// and a separate singular is a second string to keep in step;
	// "Broj dokumenata: %d" is correct for all of them and needs no
	// rule. The same recasting is applied to every count a person
	// reads -- see the catalogue's other "Broj ...: %d" lines.
	return fmt.Sprintf(m.c.T("main.document_count"), n)
}

func (m *mainWindow) noticeTexts() []jsNotice {
	out := make([]jsNotice, 0, len(m.notices)+1)
	if m.unreachable {
		out = append(out, jsNotice{Text: m.c.T("main.agent_unreachable"), Problem: true})
	}
	for _, n := range m.notices {
		switch n.Kind {
		case jobs.NoticeFolderScanned:
			out = append(out, jsNotice{Text: fmt.Sprintf(m.c.T("main.notice_folder_scanned"), n.Name, n.Count)})
		case jobs.NoticeFolderEmpty:
			out = append(out, jsNotice{Text: fmt.Sprintf(m.c.T("main.notice_folder_empty"), n.Name), Problem: true})
		case jobs.NoticeDuplicate:
			out = append(out, jsNotice{Text: fmt.Sprintf(m.c.T("main.notice_duplicate"), n.Name)})
		case jobs.NoticeUnreadable:
			out = append(out, jsNotice{Text: fmt.Sprintf(m.c.T("main.notice_unreadable"), n.Name), Problem: true})
		}
	}
	return out
}

func (m *mainWindow) outputFolderText() string {
	if m.cfg.OutputFolder == "" {
		return m.c.T("main.output_beside_input")
	}
	return m.cfg.OutputFolder
}

// staticStrings is every data-i18n key this page resolves, resolved in
// Go so the page never sees a catalogue or a locale.
func (m *mainWindow) staticStrings() map[string]string {
	keys := []string{
		"main.empty_title", "main.empty_hint", "main.browse", "main.clear",
		"main.sign_opening", "main.remove_file",
		"main.output_label", "main.output_change",
		"main.output_beside", "main.stop", "main.stopping",
		"main.report_failures_title", "main.report_output_label",
		"main.report_level_label", "main.report_timestamp_label", "main.open_output", "main.export_report",
		"main.new_batch", "main.finish", "consent.per_signature_pin_warning",
		// The tray's own words for them, because they are the same
		// actions and a second wording for one thing is how two of them
		// drift — but for the audit log, whose door is named as its
		// window is titled: the tray's "Prikaži dnevnik revizije" pushed
		// Izađi onto a line of its own at text scaling 1.5 (D-425).
		"tray.quit", "tray.settings", "tray.certificates", "auditwindow.title",
		// The questions asked between the approval and the first
		// signature live on this page now, so its static labels do too.
		"consent.tsa_save_without_timestamp", "consent.tsa_configure",
		"consent.output_exists_title", "consent.output_exists_explain",
		"consent.output_exists_path_label", "consent.output_exists_overwrite",
		"consent.state_failed", "consent.copy_technical_details",
		"consent.close", "consent.cancel",
	}
	out := make(map[string]string, len(keys))
	for _, k := range keys {
		out[k] = m.c.T(k)
	}
	return out
}

// ---- the run -------------------------------------------------------

// startSigning is everything between the last step and the first
// signature: the timestamp question, the output paths, and the card
// session — in that order, and all of them before the card is touched,
// so a person who cancels has not spent a PIN entry on a batch that was
// never going to be saved (D-095, D-104).
//
// All of it happens on the same window, which by now shows the page
// that will carry the progress and the report — and shows the progress
// screen itself from the moment Sign is pressed, not from the moment
// the first signature completes.
//
// That last is not cosmetic. Navigating here used to put the document
// list back on screen, and it stayed there while the card session was
// opened — measured at about a second, and the whole point of the
// "Preparing card…" state (SPEC §12.9) is that this is exactly the
// interval a person must not be told nothing is happening in. Worse,
// what it showed was step 1: the flow appeared to jump back to where it
// started.
func (m *mainWindow) startSigning(ctx context.Context) bool {
	if m.documentCount() == 0 || m.selected == "" {
		return false
	}
	if m.remote != nil {
		// The person has answered, so the clock stops and the
		// notification saying a signature is waiting comes down (D-357).
		// From here the caller is told what the run is doing rather than
		// how long the window has left.
		m.remote.endCountdown()
		m.withdrawWaiting()
		m.remote.job.Publish(jobs.Update{State: jobs.JobAwaitingPIN})
	}
	if !m.gotoPage(pageMain) {
		return false
	}
	m.resize(stepDocumentsWidth, stepDocumentsHeight)
	m.postPreparingCard()

	level := interactiveLevel(m.cfg)
	m.levelRequested = levelIsARequest(m.cfg)
	var tsaClient *tsa.Client
	allowBB := level == pades.LevelBB
	if m.hashesOnly {
		// The caller built the CMS itself and timestamps it itself: this
		// agent signs a hash and never touches a timestamp authority on
		// this path. Asking about one would be asking about something
		// that is not going to happen.
		level = pades.LevelBB
		allowBB = true
	} else if level != pades.LevelBB {
		client, err := buildTSAClient(m.cfg)
		if err != nil {
			m.fail(err)
			return false
		}
		tsaClient = client
		if tsaClient == nil {
			cfg, next, bb, proceed := resolveTSAChoice(m.win, m.messages, m.c, m.cfg, consent.TSAReasonNotConfigured, m.levelAsked(level))
			if !proceed {
				m.deny()
				m.backToStart()
				return false
			}
			m.cfg, tsaClient, allowBB = cfg, next, bb
		}
	}

	// The two questions about files, asked before the card session for
	// the same reason the timestamp one is: a person who cancels must
	// not have spent a PIN entry on a batch that was never going to be
	// written.
	//
	// A protocol batch skips both, because neither has anything to be
	// about: its documents are not files this agent chose or can name,
	// and its output is a response rather than something written beside
	// an input. Asking whether to overwrite a file that does not exist
	// would be a question with no answer.
	var outputs []interactiveOutput
	if m.remote == nil {
		// J-3.
		skipAlreadySigned, proceed := resolveAlreadySigned(m.win, m.messages, m.closed, m.c, m.inputs, m.cfg.OutputSuffix)
		if !proceed {
			m.deny()
			m.backToStart()
			return false
		}
		m.skipAlreadySigned = skipAlreadySigned

		settled := false
		outputs, settled = resolveOutputsIn(m.win, m.messages, m.c, m.inputs, m.cfg.OutputFolder, m.cfg.OutputSuffix, m.force)
		if !settled {
			m.deny()
			m.backToStart()
			return false
		}
		m.collisions = 0
		for _, o := range outputs {
			if o.collides {
				m.collisions++
			}
		}
	}

	// From here to the report, an upgrade must not interrupt this
	// (F10 §3.2). The mark goes up before the card session rather than
	// before the questions above: a person sitting on the timestamp
	// question for five minutes is not a signature in progress, and
	// blocking somebody's installer for it would be a guard that cries
	// wolf. Everything after this point is the card, the PIN dialog and
	// the documents, which is exactly what must not be interrupted.
	defer endSigningGuard(beginSigningGuard())

	// Either question above puts its own screen up. Whichever way they
	// were answered, the progress screen is what covers the card being
	// opened — the slowest thing that happens with nothing to show for
	// it.
	m.postPreparingCard()

	session, origin, err := openInteractiveSession(ctx, keysource.Thumbprint(m.selected), m.win.Handle(), m.cfg)
	if err != nil {
		slog.Warn("signing flow: the card could not be opened, so nothing was signed",
			"code", string(codeOfInteractive(err)), "documents", m.documentCount(), "error", err)
		m.failRemote(err)
		m.fail(err)
		return false
	}
	defer func() { _ = session.Close() }()

	// From here the run is what reports the outcome, whatever it turns
	// out to be: the person has approved and the card is open, so a
	// failure after this point is a failure to sign rather than a
	// refusal to.
	m.signedAnything = true

	m.requestedLevel = level
	if !m.levelRequested {
		// The best available asked for no level, so the report has
		// none to measure what it reached against (D-476).
		m.requestedLevel = ""
	}
	m.runBatch(ctx, consentDecision{
		approved:   true,
		thumbprint: m.selected,
		session:    session,
		origin:     origin,
		level:      level,
		tsaClient:  tsaClient,
		allowBB:    allowBB,
		outputs:    outputs,
		cfg:        m.cfg,
	})
	return false
}

// backToStart is where cancelling a question asked after the approval
// lands: the document list when there is one, and nowhere otherwise —
// a run that brought its own documents has nothing to go back to, so
// the window closes and the loop ends on the next cancel.
func (m *mainWindow) backToStart() {
	if m.documentsSupplied {
		m.exit = 0
		close(m.closed)
		return
	}
	m.selected = ""
	m.show(stepDocuments)
}

// readInputs reads every queued document for the digest the batch
// fingerprint is built from (SPEC §6.6).
func (m *mainWindow) readInputs() {
	items := m.queue.Items()
	inputs := make([]interactiveInput, 0, len(items))
	for _, it := range items {
		in, err := newInteractiveInput(it.Path)
		if err != nil {
			// A document that cannot even be read for its digest is
			// not something to ask consent about. It is reported in
			// the queue instead, where the rest of the batch's own
			// failures are.
			slog.Warn("signing window: a document could not be read for the batch fingerprint",
				"error", err)
			in = interactiveInput{path: it.Path, digest: nil}
		}
		inputs = append(inputs, in)
	}
	m.inputs = inputs
}

// runBatch signs the queue and shows the report.
func (m *mainWindow) runBatch(ctx context.Context, d consentDecision) {
	runner := &jobs.Runner{}
	m.runner = runner
	defer func() { m.runner = nil }()

	// D58: a batch says in the log that it began, and below that it says
	// what it did. Before this, a batch that signed two documents wrote
	// **zero bytes** to bridge.log — measured — and a night of 311
	// signatures in 12 batches produced 1345 lines in which the words
	// batch, outcome, signed and tsa appear zero times each (D-518).
	// bridge.log is where anyone looks first, and where diagnosing a
	// stalled or empty batch starts.
	//
	// This is the one function both doors converge on — a person's own
	// batch and one that arrived over the protocol — so the pair is
	// written once rather than once per door, which is what D-134's
	// lesson is about.
	batchStarted := time.Now()
	door := "local"
	if m.remote != nil {
		door = "protocol"
	}
	// No file name and no path: SPEC §18.3 forbids both in any log file,
	// and D-513 is the cost of that rule, not a reason to break it here.
	// The thumbprint identifies the certificate without identifying the
	// person, which is the same choice SPEC §6.7 made for the audit
	// entry.
	//
	// **backend and module answer D58's last clause.** "Which of two
	// NetSeT modules asked for a PIN" was recorded nowhere (D-507), and
	// it turns out the answer was already in scope here and never
	// written down: consentDecision.origin carries the backend and, for
	// PKCS#11, the module path. auditModule is reused so a path the
	// person configured themselves is kept to the same extent the audit
	// entry keeps it, rather than logging more than the audit log is
	// allowed to.
	slog.Info("batch: begin",
		"documents", m.documentCount(),
		"door", door,
		"application", m.applicationName(),
		"level", levelOrDefault(d.level),
		"levelChosen", m.levelRequested,
		"thumbprint", d.thumbprint,
		"backend", d.origin.backend,
		"module", d.origin.auditModule(),
	)

	wrapped := signing.WrapSessionAt(d.session, m.now)
	trustStore, trustedList := interactiveTrustStore(ctx)
	stampOpts := stampOptionsFor(m.c, m.cfg)
	// One memory for this batch and no longer (J-10): a revocation
	// endpoint that did not answer for the first document is not asked
	// again for the hundredth, and the next batch starts with no
	// assumptions because a responder that was down five minutes ago
	// may be up now.
	revocationMemory := dss.NewEndpointMemory()

	// SPEC §12.8: a timestamp authority that stops answering mid-batch
	// presents the choice, it does not end the batch. The question has
	// to be asked on the goroutine that owns the window's messages,
	// which is this one — so the signing goroutine hands a reply
	// channel across and waits for the answer.
	tsaAsk := make(chan chan tsaAnswer)
	tsaClient, allowBB := d.tsaClient, d.allowBB
	skipAlreadySigned := m.skipAlreadySigned

	// The run is on its own goroutine so the message loop keeps
	// answering — Stop must reach the runner while it is signing, and a
	// window that stops repainting mid-batch is the freeze F6 §3 asks
	// to avoid.
	reportCh := make(chan jobs.Report, 1)
	go func() {
		sign := func(rctx context.Context, i int, item jobs.Item) (jobs.Outcome, error) {
			asked := false
			defer func() {
				if !asked {
					wrapped.Touch()
				}
			}()
			if skipAlreadySigned[item.Path] {
				// The person was asked once, before the card was
				// touched, and said to leave these alone (J-3). Not a
				// failure and not a document still waiting: skipped.
				return jobs.Outcome{}, jobs.ErrSkipDocument
			}
			var out interactiveOutput
			if i < len(d.outputs) {
				out = d.outputs[i]
			}
			if out.collides {
				// Signing this one would write over another document in
				// this same batch. Skipped for the same reason J-3's are
				// — the request is ambiguous and guessing destroys
				// something — and counted on the report beside them.
				return jobs.Outcome{}, jobs.ErrSkipDocument
			}
			opts := interactiveSignOptions{
				level:       d.level,
				trustStore:  trustStore,
				trustedList: trustedList,
				tsaClient:   tsaClient,
				outPath:     out.path,
				overwrite:   out.overwrite,
				allowBB:     allowBB,
				stamp:       stampOpts,

				keepBTIfBLTFails: !m.levelRequested,

				revocationMemory: revocationMemory,
			}
			if m.remote != nil {
				// A protocol batch signs the same way, through the same
				// session the person approved, and hands its result back
				// rather than writing it. It is exempt from the TSA
				// retry loop below for the same reason it was exempt
				// from the question before signing: on the hash path
				// there is no timestamp step at all, and on the document
				// path a failure is reported to the caller rather than
				// asked about — there is nobody watching the window by
				// the time a batch it approved is running.
				return m.signRemoteOne(rctx, i, wrapped, opts)
			}
			var result *pades.Result
			var err error
			for {
				result, err = signInteractiveOne(rctx, item.Path, wrapped, opts)
				if err == nil || !isTSAFailure(err) {
					break
				}
				asked = true
				reply := make(chan tsaAnswer, 1)
				select {
				case tsaAsk <- reply:
				case <-rctx.Done():
					return jobs.Outcome{}, err
				}
				answer := <-reply
				if !answer.proceed {
					return jobs.Outcome{}, err
				}
				// The answer holds for every document after this one
				// too: a batch of a hundred must not ask a hundred
				// times about one dead authority.
				tsaClient, allowBB = answer.client, answer.allowBB
				opts.tsaClient, opts.allowBB = answer.client, answer.allowBB
			}
			if err != nil {
				return jobs.Outcome{}, err
			}
			return jobs.Outcome{
				OutputPath:     out.path,
				AchievedLevel:  string(result.AchievedLevel),
				TimestampTrust: timestampTrustOf(result, trustedList),
				// A remembered position that did not fit this document
				// as it stood is reported, not hidden (F6b §3).
				StampAdjusted: result.StampMoved || result.StampPageFellBack,
			}, nil
		}
		hooks := jobs.Hooks{
			OnProgress: func(p jobs.Progress) {
				m.postQueue(p, runner.Stopped())
				m.publishProgress(p)
			},
			OnItem: func(index int, item jobs.Item) {
				if item.State == jobs.StateFailed {
					m.recordRemoteFailure(index, item.FailureCode)
				}
			},
		}
		if m.remote != nil {
			reportCh <- runner.RunItems(ctx, m.remoteItems, sign, hooks)
			return
		}
		reportCh <- runner.Run(ctx, &m.queue, sign, hooks)
	}()

	// Pump the window's own events while the run proceeds. Stop and
	// close both arrive here.
	var report jobs.Report
	for done := false; !done; {
		select {
		case report = <-reportCh:
			done = true
		case <-m.closed:
			runner.Stop()
			// Wait for the document in flight rather than abandoning
			// it: F6 §3 and SPEC §18.10 both forbid leaving a
			// half-written file, and the runner only stops between
			// documents.
			report = <-reportCh
			done = true
		case msg := <-m.messages:
			if msg.Type == ui.MessageTypeApprove {
				if a := m.readAction(); a.Action == "stop" {
					runner.Stop()
					m.postQueue(jobs.Progress{Phase: jobs.PhaseSigning, Total: m.documentCount()}, true)
				}
			}
		case reply := <-tsaAsk:
			// The timestamp authority stopped answering. The same
			// question as before signing began, now about an authority
			// that was actually tried (DECISION 4, D-519).
			cfg, client, bb, proceed := resolveTSAChoice(m.win, m.messages, m.c, m.cfg, consent.TSAReasonUnreachable, m.levelAsked(d.level))
			m.cfg = cfg
			reply <- tsaAnswer{client: client, allowBB: bb, proceed: proceed}
			if proceed {
				// The window is showing the question; put the queue
				// back before the next document finishes.
				m.postQueue(jobs.Progress{Phase: jobs.PhaseSigning, Total: m.documentCount()}, runner.Stopped())
			}
		case paths := <-m.dropped:
			// Files dropped mid-batch are not silently lost, and not
			// added to a batch already approved either — the consent
			// screen approved a specific set (SPEC §6.5). They wait.
			slog.Info("signing window: files dropped during a run are ignored", "count", len(paths))
		}
	}

	// D58's other half: what it did, in one line, including the codes of
	// whatever it refused — D-505 ended a batch with LEVEL_NOT_REACHED
	// and that appeared in no log line anywhere.
	outcome := "completed"
	switch {
	case report.Aborted:
		outcome = "aborted"
	case report.Stopped:
		outcome = "stopped"
	case report.Succeeded == 0:
		outcome = "nothing signed"
	case report.Failed > 0:
		outcome = "partly failed"
	}
	slog.Info("batch: end",
		"outcome", outcome,
		"signed", report.Succeeded,
		"failed", report.Failed,
		"skipped", report.Skipped,
		"achievedLevel", levelOrDefault(report.AchievedLevel),
		"timestampTrust", levelOrDefault(report.TimestampTrust),
		"failureCodes", failureCodesOf(report),
		"abortCode", string(report.AbortCode),
		"pinPolicy", report.Timing.PINPolicy.String(),
		"firstSignature", report.Timing.FirstSignature,
		"medianSubsequent", report.Timing.MedianSubsequent,
		"elapsed", time.Since(batchStarted),
	)

	m.report = &report
	m.settleRemoteOutcomes(report)
	m.recordAudit(d, report)
	if m.remote != nil {
		// The caller's answer is final here, before the report is drawn
		// (D33): a person looking at it is not something to wait for.
		m.remote.deliver()
	}
	m.postReport(report)
}

// tsaAnswer is what the message loop tells the signing goroutine after
// asking SPEC §12.8's question mid-batch.
type tsaAnswer struct {
	client  *tsa.Client
	allowBB bool
	proceed bool
}

// stampPageNumber turns the configured page selection into the page
// number pades.StampOptions expects: 1 for the first page, -1 for the
// last (its own existing convention), or the number itself.
//
// An unparseable value cannot arrive here — config.ValidStampPage has
// already replaced it — and lands on the first page if it somehow does,
// which is SPEC §13's own default rather than a refusal.
func stampPageNumber(page string) int {
	switch page {
	case config.StampPageFirst:
		return 1
	case config.StampPageLast:
		return -1
	default:
		n, err := strconv.Atoi(page)
		if err != nil || n < 1 {
			return 1
		}
		return n
	}
}

func (m *mainWindow) recordAudit(d consentDecision, report jobs.Report) {
	open := m.auditStore
	if open == nil {
		open = newAuditStore
	}
	store, err := open()
	outcome := audit.OutcomeApproved
	switch {
	case report.Succeeded == 0 && (report.Stopped || report.Aborted):
		outcome = audit.OutcomeDenied
	case report.Succeeded == 0:
		outcome = audit.OutcomeFailed
	case report.Failed > 0 || report.Skipped > 0:
		outcome = audit.OutcomePartial
	}
	var lastErr error
	if len(report.Failures) > 0 {
		lastErr = errs.New(report.Failures[len(report.Failures)-1].Code, nil)
	}
	discontinuity := recordInteractiveAudit(store, err, auditRecord{
		thumbprint:     d.thumbprint,
		application:    m.applicationName(),
		channel:        m.auditChannel(),
		documents:      m.documentCount(),
		outcome:        outcome,
		lastErr:        lastErr,
		isTestKey:      d.session.Certificate().IsTestKey,
		level:          report.AchievedLevel,
		timestampTrust: report.TimestampTrust,
		origin:         d.origin,
	})
	// Told once, on the report screen, as a notice rather than an
	// error: nothing about this batch went wrong, and the entry that
	// carries the record is the only one that ever will, so the next
	// signature says nothing.
	m.auditNotice = auditChainNotice(m.c, store, discontinuity)

	// D58: the one thing bridge.log was silent about that another log on
	// this machine recorded 312 times. The audit chain is where a batch's
	// own record goes, and until now nothing in bridge.log mentioned that
	// it existed — `audit` and `chain` appear zero times across the 1345
	// lines of 2026-11-16 (D-518). No file name and no personal name: the
	// outcome and the count are what the entry itself carries.
	slog.Info("batch: recorded in the audit chain",
		"outcome", outcome,
		"documents", m.documentCount(),
		"achievedLevel", levelOrDefault(report.AchievedLevel),
		"storeOpenFailed", err != nil,
		"newChainStarted", discontinuity != nil,
	)
}

// levelOrDefault names a PAdES level for a log line, saying "none" for
// the empty string rather than leaving a blank value. An empty level
// means no signature was produced at all, which is a fact and should
// read as one.
func levelOrDefault[T ~string](l T) string {
	if l == "" {
		return "none"
	}
	return string(l)
}

// failureCodesOf collects the distinct error codes a batch refused
// documents with, in the order they first appeared.
//
// D-505 is why this exists: a batch ended with LEVEL_NOT_REACHED and
// that code appeared in no log line anywhere, so the one fact needed to
// read an empty batch was only in the HTTP response and the audit entry.
// Codes and not messages, because SPEC §7 makes the code the stable
// thing and because a message is where a certificate's subject would
// eventually turn up.
func failureCodesOf(r jobs.Report) []string {
	var out []string
	seen := map[errs.Code]bool{}
	for _, f := range r.Failures {
		if f.Code == "" || seen[f.Code] {
			continue
		}
		seen[f.Code] = true
		out = append(out, string(f.Code))
	}
	return out
}

// ---- queue and report payloads -------------------------------------

// postPreparingCard is the progress screen before there is any progress
// to report: the queue with every document still waiting, the label
// SPEC §12.9 asks for, and an indeterminate bar rather than a
// percentage — nothing has been signed, so 0% would be a number
// pretending to be information.
//
// It is the same screen jobs.Runner's own first progress hook posts, in
// the same phase, so nothing changes on screen when the run begins.
func (m *mainWindow) postPreparingCard() {
	m.postQueue(jobs.Progress{Phase: jobs.PhasePreparingCard, Total: m.documentCount()}, false)
}

func (m *mainWindow) postQueue(p jobs.Progress, stopping bool) {
	m.showingReport = false
	if err := m.win.PostJSON(m.queuePayload(m.batchItems(), p, stopping)); err != nil {
		slog.Warn("signing window: posting progress failed", "error", err)
	}
}

// queuePayload is what the queue screen renders. Split from postQueue so
// the rendering can be exercised with a queue in any combination of
// states — including all five at once, which a real run passes through
// but never rests in.
func (m *mainWindow) queuePayload(items []jobs.Item, p jobs.Progress, stopping bool) map[string]any {
	// The same list, one screen later, so the same rule: a name that
	// appears twice says which folder it came from. Watching two rows
	// called "ugovor.pdf" and being told one of them failed is the
	// document-list defect happening two seconds further on.
	needsFolder := jobs.NeedsFolder(items)
	files := make([]jsFile, 0, len(items))
	for i, it := range items {
		f := jsFile{
			Name:      it.DisplayName,
			State:     string(it.State),
			StateText: m.stateText(it.State),
		}
		if needsFolder[i] {
			f.Folder = it.Folder
		}
		if it.State == jobs.StateFailed {
			f.Reason = cli.ErrorMessage(errs.New(it.FailureCode, nil), m.c)
		}
		files = append(files, f)
	}

	percent := 0
	if p.Total > 0 {
		percent = p.Current * 100 / p.Total
	}
	return map[string]any{
		"type":            "queue",
		"files":           files,
		"label":           m.queueLabel(p),
		"indeterminate":   p.Phase == jobs.PhasePreparingCard,
		"percent":         percent,
		"etaText":         m.etaText(p),
		"perSignaturePIN": p.PerSignaturePIN,
		"stopping":        stopping,
	}
}

func (m *mainWindow) queueLabel(p jobs.Progress) string {
	if p.Phase == jobs.PhasePreparingCard {
		return m.c.T("consent.state_preparing_card")
	}
	current := p.Current
	if current < 1 {
		current = 1
	}
	return fmt.Sprintf(m.c.T("consent.state_signing"), current, p.Total)
}

func (m *mainWindow) etaText(p jobs.Progress) string {
	if !p.ETAKnown {
		return ""
	}
	return fmt.Sprintf(m.c.T("consent.eta_label"), formatETA(p.ETA))
}

// formatETA renders a remaining time as a short phrase. Seconds below a
// minute, whole minutes above — nobody reads "1m 47.328s".
func formatETA(d time.Duration) string {
	if d < time.Minute {
		s := int(d.Round(time.Second).Seconds())
		if s < 1 {
			s = 1
		}
		return fmt.Sprintf("%ds", s)
	}
	return fmt.Sprintf("%dmin", int(d.Round(time.Minute).Minutes()))
}

func (m *mainWindow) stateText(s jobs.State) string {
	switch s {
	case jobs.StateSigning:
		return m.c.T("main.state_signing")
	case jobs.StateDone:
		return m.c.T("main.state_done")
	case jobs.StateFailed:
		return m.c.T("main.state_failed")
	case jobs.StateSkipped:
		return m.c.T("main.state_skipped")
	default:
		return m.c.T("main.state_waiting")
	}
}

type jsFailure struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

func (m *mainWindow) postReport(r jobs.Report) {
	failures := make([]jsFailure, 0, len(r.Failures))
	for _, f := range r.Failures {
		// F6 §5: by file name, with the reason in words. The code never
		// reaches the screen (SPEC §7).
		failures = append(failures, jsFailure{
			Name:   f.Name,
			Reason: cli.ErrorMessage(errs.New(f.Code, nil), m.c),
		})
	}
	for _, name := range r.NotReached {
		failures = append(failures, jsFailure{Name: name, Reason: m.c.T("main.report_not_reached")})
	}

	title := m.c.T("main.report_title")
	if r.Stopped {
		title = m.c.T("main.report_stopped_title")
	}

	abortMessage := ""
	switch {
	case r.Aborted && r.AbortCode == errs.CodeCardNotPresent:
		abortMessage = m.c.T("main.aborted_card")
	case r.Aborted && r.AbortCode == errs.CodePINLocked:
		abortMessage = m.c.T("main.aborted_pin")
	case r.Aborted && r.AbortCode == errs.CodeSessionExpired:
		abortMessage = m.c.T("main.aborted_session")
	}

	returned := false
	outputText := m.c.T("main.report_output_various")
	if r.OutputDir != "" {
		outputText = r.OutputDir
	}
	if m.remote != nil {
		// A protocol batch wrote nothing anywhere: its output is the
		// answer to the program that asked. Saying "each document's own
		// folder" would send the person looking for files that do not
		// exist.
		//
		// A whole sentence, so without the label that stands before a
		// folder: together they read "Sačuvano u vraćeno aplikaciji".
		returned = true
		outputText = m.c.T("main.report_output_returned")
		if m.remote.req.FromServer {
			outputText = fmt.Sprintf(m.c.T("main.report_output_returned_server"), m.applicationName())
		}
	}
	// D56: when nothing was signed there is no output, and a row headed
	// "Sačuvano u" is an assertion that there is. The row was
	// unconditional on anything having been produced while the level row
	// immediately below it was conditional, so a refused batch showed
	// "Sačuvano u — vraćeno aplikaciji koja je tražila" above "Nivo
	// potpisa — —" under "0 potpisano · 1 neuspešno" (D-505, read off
	// the screen). The protocol wording was the worse of the two: it
	// asserted a delivery to a caller that was answered 422 and received
	// nothing.
	//
	// The row is withheld rather than reworded. A sentence saying
	// nothing was saved would be a second way of saying what "0
	// potpisano" in the heading already says, and §10.2's rule — a step
	// that asks nothing is not a step — applies to a row as much as to a
	// screen.
	outputHidden := r.Succeeded == 0
	levelText := r.AchievedLevel
	if levelText == "" {
		levelText = "—"
	}

	payload := map[string]any{
		"type":           "report",
		"title":          title,
		"counts":         m.countsText(r),
		"failures":       failures,
		"outputText":     outputText,
		"outputHidden":   outputHidden,
		"outputSentence": returned,
		"levelText":      levelText,
		// And nothing to open: offering a folder for a batch that wrote
		// no file into it sends a person looking for something that is
		// not there, which is the same defect one control further on.
		"canOpenOutput": r.OutputDir != "" && !outputHidden,
		"abortMessage":  abortMessage,
		// F6b §3: a remembered position reused across a batch of
		// differently shaped documents is adjusted to fit some of them,
		// and the person is told how many rather than left to notice.
		"stampAdjusted": stampAdjustedText(m.c, r.StampAdjusted),
		// J-3: how many documents the person chose to leave alone
		// because they were already signed. Said here as well as on the
		// screen that asked, because the report is what is looked at
		// afterwards and "skipped" on its own does not say why.
		"alreadySigned": alreadySignedReportText(m.c, len(m.skipAlreadySigned)),
		// Documents whose signature would have replaced another document
		// in this same batch. Skipped, and named as its own fact rather
		// than folded into "skipped": the person asked for these to be
		// signed and they were not, and the reason is not one they can
		// work out from the count.
		"outputCollision": outputCollisionReportText(m.c, m.collisions),
		// The audit log continued in a new file because the previous
		// chain could not be continued (Task 5). A notice, not an
		// error: the batch is recorded, the old file is untouched, and
		// what the person cannot find out any other way is where the
		// log is now.
		"auditNotice": m.auditNotice,
		// SPEC §18.11: the level a batch actually reached is stated,
		// and B-B — a signature with no proof of when it was made —
		// says so in words rather than being left to read as just
		// another level.
		// D61: whose the timestamp is, wherever there is one.
		"timestampText":   timestampTrustText(m.c, r.TimestampTrust),
		"timestampIntent": timestampTrustIntent(r.TimestampTrust),
		"timestampNote":   timestampTrustNote(m.c, r.TimestampTrust),
		"levelIntent":     achievedLevelIntent(r.AchievedLevel, string(m.requestedLevel)),
		"levelNote":       achievedLevelNote(m.c, r.AchievedLevel, string(m.requestedLevel)),
		// Signing more means going back to a document list, which a run
		// that brought its own documents does not have.
		"canSignMore": !m.documentsSupplied,
	}
	m.showingReport = true
	if err := m.win.PostJSON(payload); err != nil {
		slog.Warn("signing window: posting the report failed", "error", err)
	}
}

// outputCollisionReportText says how many documents were left alone
// because signing them would have written over another document in the
// same batch (jobs.CollidingOutputs). Empty when none were, which is
// the ordinary case and deserves no line.
func outputCollisionReportText(c *i18n.Catalogue, n int) string {
	switch {
	case n <= 0:
		return ""
	case n == 1:
		return c.T("main.report_output_collision_one")
	default:
		return fmt.Sprintf(c.T("main.report_output_collision_many"), n)
	}
}

// alreadySignedReportText says how many documents were left alone
// because their names already ended in the output suffix. Empty when
// none were, which is the ordinary case and deserves no line.
func alreadySignedReportText(c *i18n.Catalogue, n int) string {
	switch {
	case n <= 0:
		return ""
	case n == 1:
		return c.T("main.report_already_signed_one")
	default:
		return fmt.Sprintf(c.T("main.report_already_signed_many"), n)
	}
}

// stampAdjustedText says how many documents needed the saved stamp
// position moved to fit them. Empty when none did, which is the
// ordinary case and deserves no line of its own.
func stampAdjustedText(c *i18n.Catalogue, n int) string {
	switch {
	case n <= 0:
		return ""
	case n == 1:
		return c.T("sign.stamp_adjusted_one")
	default:
		return fmt.Sprintf(c.T("sign.stamp_adjusted_many"), n)
	}
}

func (m *mainWindow) countsText(r jobs.Report) string {
	parts := []string{fmt.Sprintf(m.c.T("main.report_succeeded"), r.Succeeded)}
	if r.Failed > 0 {
		parts = append(parts, fmt.Sprintf(m.c.T("main.report_failed"), r.Failed))
	}
	if r.Skipped > 0 {
		parts = append(parts, fmt.Sprintf(m.c.T("main.report_skipped"), r.Skipped))
	}
	return strings.Join(parts, " · ")
}

// ---- report actions ------------------------------------------------

// openOutputFolder shows the output folder in Explorer.
//
// The path handed to the file manager is one this process computed
// from the queue's own inputs and the configured folder — never a
// string the page supplied — so there is nothing here for a page to
// steer. It is passed as an argument and never through a shell, which
// is the difference between a folder called "Q3 results" and a folder
// called anything at all.
func (m *mainWindow) openOutputFolder() {
	if m.report == nil || m.report.OutputDir == "" {
		return
	}
	if err := openFolder(m.report.OutputDir); err != nil {
		slog.Warn("signing window: opening the output folder failed", "error", err)
	}
}

// exportReport writes the finished run's report where the user chooses
// (F6 §5). The audit log already records the batch; this is for the
// person, so it is plain text they can read, attach or print — not the
// audit log's hash-chained JSON.
func (m *mainWindow) exportReport() {
	if m.report == nil {
		return
	}
	dir, ok, err := ui.ChooseFolder(m.win.Handle(), m.c.T("main.export_report_title"), m.cfg.OutputFolder)
	if err != nil || !ok {
		if err != nil {
			slog.Warn("signing window: the folder chooser failed", "error", err)
			m.postChooserFailure(err, "chooser.folder_failed")
		}
		return
	}
	name := fmt.Sprintf("liro-report-%s.txt", time.Now().Format("20060102-150405"))
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(m.reportText(*m.report)), 0o600); err != nil {
		slog.Warn("signing window: writing the report failed", "error", err)
		m.postStatus(m.c.T("main.export_report_failed"), "negative")
		return
	}
	m.postStatus(fmt.Sprintf(m.c.T("main.export_report_done"), dir), "positive")
}

// reportText renders the report as plain text.
//
// File names appear here because this file is the person's own record
// of their own documents, written where they chose. That is a different
// thing from the audit log, which SPEC §6.7 forbids file names in
// precisely because it is the permanent, chained record — and which is
// written separately and is not affected by this.
func (m *mainWindow) reportText(r jobs.Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\r\n", m.c.T("main.report_title"))
	fmt.Fprintf(&b, "%s\r\n\r\n", time.Now().Format(time.RFC3339))
	fmt.Fprintf(&b, "%s\r\n", m.countsText(r))
	if r.AchievedLevel != "" {
		fmt.Fprintf(&b, "%s: %s\r\n", m.c.T("main.report_level_label"), r.AchievedLevel)
	}
	if text := timestampTrustText(m.c, r.TimestampTrust); text != "" {
		fmt.Fprintf(&b, "%s: %s\r\n", m.c.T("main.report_timestamp_label"), text)
	}
	if r.OutputDir != "" && r.Succeeded > 0 {
		// As on the screen (D56): nothing signed, nothing saved.
		fmt.Fprintf(&b, "%s: %s\r\n", m.c.T("main.report_output_label"), r.OutputDir)
	}
	if len(r.Failures)+len(r.NotReached) > 0 {
		fmt.Fprintf(&b, "\r\n%s\r\n", m.c.T("main.report_failures_title"))
		for _, f := range r.Failures {
			fmt.Fprintf(&b, "  %s — %s\r\n", f.Name, cli.ErrorMessage(errs.New(f.Code, nil), m.c))
		}
		for _, name := range r.NotReached {
			fmt.Fprintf(&b, "  %s — %s\r\n", name, m.c.T("main.report_not_reached"))
		}
	}
	return b.String()
}

// postChooserFailure says in the window that a chooser failed (D-410).
// For an error that is not one of the Linux choosers' it says nothing, as
// before, which is every error on Windows.
func (m *mainWindow) postChooserFailure(err error, failedKey string) {
	if text := chooserFailureText(m.c, err, failedKey); text != "" {
		m.postStatus(text, "negative")
	}
}

func (m *mainWindow) postStatus(text, intent string) {
	if err := m.win.PostJSON(map[string]any{
		"type": "status", "text": text, "intent": intent,
	}); err != nil {
		slog.Warn("signing window: posting a status line failed", "error", err)
	}
}
