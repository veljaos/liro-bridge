package main

// The signing flow: one window, several steps.
//
// Signing one document used to open six windows in sequence — the
// document list, the consent screen, the signing method, the placement
// picker, and back again. Each was defensible on its own and together
// they were a maze: every step took the foreground from the one before
// it, arrived somewhere else on the screen, and left nothing to press
// but a button that opened the next window.
//
// There is one window now. Its content changes:
//
//	1  Documents     drop, browse, list, remove
//	2  Certificate   the list, and the approval
//	3  Method        three cards
//	   -> Sign
//
// The steps are three pages this one window navigates between, not
// three windows. A navigation between two embedded pages costs a
// fraction of what a second WebView2 window costs (measured at a little
// over two seconds on the machine this was reported from), keeps the
// window's place on screen, and takes the foreground from nothing.
//
// The placement picker is the one thing that still opens separately,
// and only because it needs the room to show a page of the document at
// a size worth dragging on. It opens as the consequence of the first
// method rather than as a step of its own: choosing "sign, choosing
// where the signature goes" and pressing Sign opens it on the batch's
// first document. Closing it comes back to the method step and signs
// nothing.
//
// Nothing here weakens SPEC §6.5. The certificate step is still the
// agent's own window, the approval is still a deliberate press of a
// button nobody focused for the user, and a caller that supplies its
// own answers still sees that step and nothing else.

import (
	"context"
	"fmt"
	"log/slog"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/veljaos/liro-bridge/internal/audit"
	"github.com/veljaos/liro-bridge/internal/cli"
	"github.com/veljaos/liro-bridge/internal/config"
	"github.com/veljaos/liro-bridge/internal/consent"
	"github.com/veljaos/liro-bridge/internal/trust/classify"
	"github.com/veljaos/liro-bridge/internal/ui"
)

// flowStep is one step of the signing flow. The order of the constants
// is the order of the steps.
type flowStep int

const (
	stepDocuments flowStep = iota
	stepCertificate
	stepMethod
)

// The three pages the one window shows. main.html carries the documents
// step and everything after the approval — the progress, the report,
// and the questions in between; consent.html is the certificate step;
// stamp.html is the method.
const (
	pageMain    = "/pages/main.html"
	pageConsent = "/pages/consent.html"
	pageStamp   = "/pages/stamp.html"
)

func (s flowStep) page() string {
	switch s {
	case stepCertificate:
		return pageConsent
	case stepMethod:
		return pageStamp
	default:
		return pageMain
	}
}

// The window's size at each step, measured rather than guessed, and the
// reason the window resizes at all: the document list and the
// certificate list need room, and three method cards do not. A window
// sized for its largest step is a window that is mostly empty for the
// other two.
//
// Width changes with height because the content does: a list of file
// names and a list of certificates are wide, and three button-sized
// targets are not. The window keeps its own centre across the change
// (ui.Window.Resize), so it stays where the person is looking.
const (
	// stepDocumentsWidth/Height: eight document rows without scrolling,
	// with the footer and the three actions still on screen under a
	// two-hundred-document list (D-106). The same size carries the
	// progress screen, the report, and the questions asked between the
	// approval and the first signature.
	stepDocumentsWidth  = 560
	stepDocumentsHeight = 690

	// stepCertificateWidth/Height: six certificate rows, which is the
	// bookkeeper's machine holding several clients' cards — SPEC §14.1
	// calls that normal rather than an edge case. The header and footer
	// take 216 points between them and six rows plus their gaps are 544.
	stepCertificateWidth  = 520
	stepCertificateHeight = 760

	// stepMethodWidth/Height: the three methods and whatever the chosen
	// one reveals under itself, the step header, and the actions.
	// Measured in sr-Cyrl, the longest of the three catalogues, with
	// the second method chosen — the fullest the screen gets, since the
	// four corners are taller than anything the other two reveal: the
	// form needs 208 points there and the chrome above and below it
	// 163, and the rest is about ten points of headroom so that a
	// one-word label change does not immediately put a scrollbar back.
	//
	// It was 345 while this screen was a window of its own, which is
	// what the step header costs: measured, and found the hard way —
	// the layout test passed at 345 because it was posting a payload
	// with no header in it while the real screen had one, and the third
	// option was cut off on screen.
	stepMethodWidth  = 440
	stepMethodHeight = 380

	// stepMethodTwoHeight is the same screen with two methods on it,
	// which is what a batch whose documents are not files is offered
	// (mainWindow.methodsOffered).
	//
	// Measured, not subtracted, in a real window at this size, in all
	// three catalogues, with the corners chosen — the fullest the
	// two-method screen gets, for the same reason 380 was measured that
	// way: the four corners are taller than anything the other method
	// reveals. The form needs 171 points of the 171 it is given, and
	// the gap between the last card and the actions comes out at 25.4 —
	// the same headroom the three-method screen has at 380, rather than
	// the 71.4 that leaving the height alone would have shown.
	//
	// A card and its gap are 46 points. That is why this is a second
	// height and not a lower single one: three cards do not fit at 334,
	// measured — the form asks for 208 of 171 and scrolls.
	stepMethodTwoHeight = 334
)

func (s flowStep) size() (width, height int) {
	switch s {
	case stepCertificate:
		return stepCertificateWidth, stepCertificateHeight
	case stepMethod:
		return stepMethodWidth, stepMethodHeight
	default:
		return stepDocumentsWidth, stepDocumentsHeight
	}
}

// sizeOf is one step's size for this run.
//
// Every step but the method screen has one size. That screen's height
// follows how many methods this batch is offered, because a window
// sized for three cards showing two is a card and a gap — 46 points,
// measured — of white nobody asked for, which is the objection D-208
// made to arriving at a height by reasoning instead of by looking.
func (m *mainWindow) sizeOf(step flowStep) (width, height int) {
	w, h := step.size()
	if step == stepMethod && !m.canPlaceByLooking() {
		h = stepMethodTwoHeight
	}
	return w, h
}

// jsStep is the step header: where you are, and the way back.
//
// Small dots rather than the words, because the step is context and not
// the subject of the screen. The words are still there for anyone who
// needs them — Label is the row's aria-label, so a screen reader says
// "Korak 2 od 3" while the eye sees three dots.
type jsStep struct {
	Index    int    `json:"index"`
	Total    int    `json:"total"`
	Back     bool   `json:"back"`
	BackText string `json:"backText"`
	Label    string `json:"label"`
}

// stepsFor is the flow this run actually has.
//
// It is computed rather than fixed because two things can shorten it: a
// caller that brings its own documents has no first step, and a caller
// that brings its own answer to the method question has no third —
// which is what makes "the person sees the approval and nothing else"
// one window and one click (D-124).
//
// Nothing lengthens it. Choosing to place the stamp by looking at the
// page used to add a fourth step, which asked nothing: it said where
// the last position was and then opened the picker. The picker is the
// consequence of that choice, not a step before it.
func (m *mainWindow) stepsFor() []flowStep {
	var out []flowStep
	if !m.documentsSupplied {
		out = append(out, stepDocuments)
	}
	out = append(out, stepCertificate)
	if m.asksHowToSign() {
		out = append(out, stepMethod)
	}
	return out
}

// asksHowToSign reports whether this run has a method question at all.
//
// Two things remove it. A caller that supplied its own answer has
// answered it (D-124), and a batch of bare digests has nothing to ask
// about: on the hash path the caller built the PDF and the CMS itself
// (SPEC §4.3), so there is no page for this agent to draw a stamp on
// and no document it could draw one into. Asking anyway would be a
// screen whose every answer does the same thing.
func (m *mainWindow) asksHowToSign() bool {
	return m.suppliedStamp == nil && !m.hashesOnly
}

// headerFor is the step header for one step, or nil when this run has
// only one step — a single dot is not a sequence, and a header saying
// "1 of 1" is noise on the one screen that must be nothing but the
// approval.
func (m *mainWindow) headerFor(step flowStep) *jsStep {
	steps := m.stepsFor()
	if len(steps) < 2 {
		return nil
	}
	for i, s := range steps {
		if s != step {
			continue
		}
		return &jsStep{
			Index:    i + 1,
			Total:    len(steps),
			Back:     i > 0,
			BackText: m.c.T("step.back"),
			Label:    fmt.Sprintf(m.c.T("step.counter"), i+1, len(steps)),
		}
	}
	return nil
}

// isLastStep reports whether step is the end of the flow — which is
// what decides whether its primary action says Next or Sign.
func (m *mainWindow) isLastStep(step flowStep) bool {
	steps := m.stepsFor()
	return len(steps) > 0 && steps[len(steps)-1] == step
}

// primaryLabelFor is what the primary action of step says: Sign on the
// last step, Next on every other.
func (m *mainWindow) primaryLabelFor(step flowStep) string {
	if m.isLastStep(step) {
		return m.c.T("stampwindow.sign")
	}
	return m.c.T("step.next")
}

// ---- moving between steps ------------------------------------------

// show puts the window on one step: navigating if the step lives on
// another page, resizing to what that step needs, and posting the
// step's own payload.
func (m *mainWindow) show(step flowStep) {
	if !m.gotoPage(step.page()) {
		return
	}
	m.step = step
	m.showingReport = false
	w, h := m.sizeOf(step)
	m.resize(w, h)

	switch step {
	case stepDocuments:
		m.postFiles()
	case stepCertificate:
		m.postCertificateStep()
	case stepMethod:
		m.postStampStep()
	}

	m.fitToContent(w, h)
}

// stepMaxHeight bounds what a measured step is allowed to grow to.
//
// It is a bound and not a design height: no screen in this program is
// meant to be this tall, and a step that measures taller has something
// wrong with it that a bigger window would only hide. The right answer
// is the monitor's own work area, which neither window host exposes to
// this package yet; until one does, this stops a measurement from
// producing a window taller than the screen it is on.
const stepMaxHeight = 900

// fitToContent grows the window to the height its content actually
// needs, leaving the declared height as a floor.
//
// **Every height in this file was measured on Windows**, and a height
// measured on one platform is a fact about that platform. The same
// pages in WebKitGTK, with this desktop's own UI font rather than Segoe
// UI, are taller: the method step arrived on Linux needing a scrollbar
// to reach its own buttons, which nothing in this project's tests could
// have seen because every test of these screens is a Windows test
// against a WebView2 window.
//
// So the number stops being the answer and becomes the floor, and the
// page says how much room it needs. That is D-208's own rule — it
// objected to "arriving at a height by reasoning instead of by looking"
// — applied to the one thing that can always look, which is the page.
//
// **It grows and never shrinks**, for two reasons. A measurement taken
// before the step's content has finished arriving is too small rather
// than too large, and shrinking on it would be a window that jumps;
// and the declared heights are deliberate minimums on the platform
// they were measured on, where a card and a gap of white nobody asked
// for was the objection in the first place.
func (m *mainWindow) fitToContent(width, declared int) {
	got, err := m.win.Eval("document.documentElement.scrollHeight")
	if err != nil {
		// Not a failure of the step: the window still shows what it
		// showed, at the height this platform's own numbers chose.
		slog.Debug("signing flow: could not measure the step's content height", "error", err)
		return
	}
	measured, err := strconv.Atoi(strings.Trim(strings.TrimSpace(got), `"`))
	if err != nil {
		slog.Debug("signing flow: the step's content height did not read as a number", "value", got)
		return
	}

	slog.Debug("signing flow: step height", "declared", declared, "measured", measured, "width", width)
	if measured <= declared {
		return
	}
	if measured > stepMaxHeight {
		slog.Warn("signing flow: a step measured taller than any screen in this program should be, and was capped",
			"measured", measured, "cap", stepMaxHeight)
		measured = stepMaxHeight
	}
	m.resize(width, measured)
}

// gotoPage navigates the window to page unless it is already there.
func (m *mainWindow) gotoPage(page string) bool {
	if m.page == page {
		return true
	}
	if err := m.win.Navigate(page); err != nil {
		slog.Error("signing flow: could not show the next step", "page", page, "error", err)
		return false
	}
	m.page = page
	if page == pageMain {
		// A navigation is a fresh document: every data-i18n label on it
		// is blank until the strings arrive, because that is what
		// carries them (bridge.js). The other two pages get theirs from
		// the step that posts them; this one has screens — the queue,
		// the report, the three questions — that do not, and they came
		// up with every button unlabelled until this.
		//
		// The strings and nothing else. This used to post the document
		// list's whole payload, which also *showed* the document list —
		// so navigating here on the way to the progress screen put step
		// 1 back on screen and left it there for as long as opening the
		// card took. A page arrives showing nothing until the step that
		// navigated to it says which screen it wants.
		if err := m.win.PostJSON(map[string]any{
			"type":    "strings",
			"strings": m.staticStrings(),
		}); err != nil {
			slog.Warn("signing flow: posting the page's strings failed", "error", err)
		}
	}
	return true
}

func (m *mainWindow) resize(width, height int) {
	if err := m.win.Resize(width, height); err != nil {
		slog.Warn("signing flow: resizing the window failed", "error", err)
	}
}

// firstStep is where this run begins, and where cancelling a step
// returns to.
func (m *mainWindow) firstStep() flowStep {
	steps := m.stepsFor()
	return steps[0]
}

// back moves one step earlier. Someone who picked the wrong certificate
// goes back one step, not out of the flow and into it again.
func (m *mainWindow) back() {
	steps := m.stepsFor()
	for i, s := range steps {
		if s == m.step && i > 0 {
			m.show(steps[i-1])
			return
		}
	}
}

// advance moves one step later, or starts signing when there is no
// later step.
func (m *mainWindow) advance(ctx context.Context) bool {
	steps := m.stepsFor()
	for i, s := range steps {
		if s != m.step {
			continue
		}
		if i+1 < len(steps) {
			m.show(steps[i+1])
			return false
		}
	}
	return m.startSigning(ctx)
}

// ---- the certificate step ------------------------------------------

// postCertificateStep enumerates the certificates and posts the
// approval screen. The enumeration happens here, on the way into the
// step, because it is the only slow thing in the flow and it must not
// be done twice for one batch.
func (m *mainWindow) postCertificateStep() {
	vm := consent.BuildViewModel(m.applicationName(), m.digests(), m.fileNames(), m.certInfos)
	if m.documentsCanBeOpened() {
		// Every name, not the first ten: the name is how a document is
		// opened, and the eleventh is as much a part of what is approved.
		vm.Files, vm.FilesOverflow = consent.AllFileNames(m.fileNames()), 0
	}
	payload := buildConsentInit(m.c, vm, m.certificateNotice(),
		pinStaysSentence(m.c, runtime.GOOS, m.cfg.PreferPKCS11, m.certInfos))
	payload["otherProgramsText"] = otherProgramsSentence(m.c, ui.DisplayServer())
	payload["step"] = m.headerFor(stepCertificate)
	// A person who chose the documents knows what they are. One asked to
	// sign somebody else's sees their names without opening anything.
	payload["namesInTheOpen"] = m.remote != nil
	payload["openable"] = m.documentsCanBeOpened()
	payload["documentsNote"] = m.documentsNote()
	if err := m.win.PostJSON(payload); err != nil {
		slog.Error("signing flow: could not post the certificate step", "error", err)
	}
}

// certificateNotice is the sentence the certificate step shows when
// there is nothing on it to choose. Empty when there is something, and
// empty when the list itself can explain.
//
// The whole-machine states get a sentence because they are the ones a
// person can do something about and they are not the same thing: no
// reader is a cable, no card is a card, and a stopped Windows service is
// neither.
//
// A list with rows on it says nothing here at all. Every unusable row
// already carries its own reason underneath it, and a summary above
// saying the same words again is what a photograph of the real window
// showed: one certificate whose card was out, with "Ubacite karticu u
// čitač." printed twice on one screen. The rows are more specific than
// any summary could be, so they are left to it (D-236).
//
// One thing no row can say is said above them: that the Trusted List is
// outdated, so "qualified" may be missing where it belongs (D-538).
func (m *mainWindow) certificateNotice() string {
	if m.listing != nil {
		// The enumeration has not answered yet. Without this the screen
		// would spend that second asserting that nothing here can sign,
		// which is a statement about a question nobody has answered.
		return m.c.T("consent.looking_for_certificates")
	}
	if len(m.certInfos) > 0 {
		return trustedListNotice(m.c, m.certs)
	}
	if m.certReason == "" {
		return ""
	}
	return m.c.T(cli.NothingUsableKey(m.certReason))
}

// gatherCertificates fills in what the certificate step shows. It is
// called on the way out of the documents step (or once, at the start,
// for a run that has no documents step) rather than on every arrival at
// the certificate step: pressing Back from the method step must not
// re-enumerate a smart card.
func (m *mainWindow) gatherCertificates(ctx context.Context) bool {
	report, err := m.gather(ctx)
	if err != nil {
		slog.Error("signing flow: listing certificates failed", "error", err)
		m.fail(err)
		return false
	}
	m.applyListing(certificateListing{report: report})
	return true
}

// visibleCertificates is what a person is offered: every enumerated row
// less the ones no listing shows by default — a Windows-internal
// artefact, and a certificate that is not for signing at all
// (classify.Info.HiddenByDefault). One rule, in one place, for the
// `certs` command, the Certificates window and this flow.
func visibleCertificates(report cli.Report) []classify.Info {
	out := make([]classify.Info, 0, len(report.Certificates))
	for _, row := range report.Certificates {
		if row.Hidden() {
			continue
		}
		out = append(out, row.Info)
	}
	return out
}

// approveCertificate is what pressing Approve means: the human said yes
// to this batch with this certificate. It is the product's only real
// gate (SPEC §6.5) and it is unchanged by being a step — the button was
// not focused for the user, and nothing else on the screen can produce
// this.
func (m *mainWindow) approveCertificate(ctx context.Context) bool {
	if m.selected == "" {
		return false
	}
	return m.advance(ctx)
}

// ---- denials and failures ------------------------------------------

// deny records a refusal in the audit log. Every way out of the flow
// after the certificate step has been reached goes through it: SPEC
// §6.7 wants the refusals as much as the approvals.
func (m *mainWindow) deny() {
	// A refusal answers the request as an approval does, and a timeout
	// and a closed window both arrive here (D-357).
	m.withdrawWaiting()
	if m.denied {
		// One refusal, however many ways out of the flow it took. A
		// person who presses Cancel and then closes the window has
		// refused once.
		return
	}
	m.denied = true
	open := m.auditStore
	if open == nil {
		open = newAuditStore
	}
	store, err := open()
	// A refusal can be the entry that opens a new chain just as a
	// signature can. It is carried the same way and shown the same way —
	// on the next screen that has somewhere to put it.
	entry := auditRecord{
		thumbprint:  m.selected,
		application: m.applicationName(),
		channel:     m.auditChannel(),
		documents:   m.documentCount(),
		outcome:     audit.OutcomeDenied,
	}
	if d := recordInteractiveAudit(store, err, entry); d != nil {
		m.auditNotice = auditChainNotice(m.c, store, d)
	}
}

// cancelFlow is what Cancel and Escape mean. Refusing is a decision and
// is recorded; stepping back is not a decision and is not.
//
// It returns true when the window should close, which is what
// cancelling means for a run that has no document list to return to.
func (m *mainWindow) cancelFlow() bool {
	if m.failed || m.showingReport {
		return true
	}
	if m.step != m.firstStep() {
		m.deny()
	}
	if m.documentsSupplied {
		return true
	}
	if m.step == stepDocuments {
		return true
	}
	m.selected = ""
	m.show(stepDocuments)
	return false
}

// fail shows the one screen for something that went wrong before a
// single document could be signed — the card, the timestamp authority,
// the certificate. The report screen is for a batch that ran; this is
// for one that never did.
// failRemote tells a protocol caller why its batch never started —
// the card, the certificate, the timestamp authority — with the same
// code the person is shown a sentence for.
//
// Separate from fail because fail is about a screen: it exists so that
// a caller is never left with CONSENT_DENIED for something the person
// never got the chance to deny.
func (m *mainWindow) failRemote(err error) {
	if m.remote == nil || m.remote.code != "" {
		return
	}
	m.remote.code = codeOfInteractive(err)
}

func (m *mainWindow) fail(err error) {
	m.failed = true
	m.exit = 1
	if !m.gotoPage(pageMain) {
		return
	}
	m.resize(stepDocumentsWidth, stepDocumentsHeight)
	if postErr := m.win.PostJSON(askFailedPayload(cli.ErrorMessage(err, m.c), err, m.c)); postErr != nil {
		slog.Warn("signing flow: posting the failure failed", "error", postErr)
	}
}

// ---- the method step -----------------------------------------------

// canPlaceByLooking reports whether this batch has a page the placement
// picker could be opened on: the first document has to be a file on
// this machine.
//
// It is only ever false for a batch that arrived over the protocol.
// Measured rather than assumed: interactiveInput is built in three
// places and exactly one of them leaves path empty
// (protocolflow_windows.go). A local batch's documents are files by
// construction — that is where their names come from.
//
// A local document this project's rasteriser cannot draw is a different
// condition and is not this one. There the file exists; only the
// picture cannot be made. That case keeps all three methods and keeps
// its own refusal (place.unavailable), because the person may well have
// a document the next release can draw, and because the refusal is the
// only place the reason can be said.
func (m *mainWindow) canPlaceByLooking() bool {
	return firstInputPath(m.inputs) != ""
}

// methodsOffered is which of the three signing methods this batch's
// method screen shows.
//
// An option that cannot work on this path is not offered on it.
// Choosing to place the stamp by looking at the page, for a batch whose
// documents are not files, could only ever end in a refusal — and
// refusing after the person has chosen is worse than not offering. The
// first method is therefore absent rather than disabled: a greyed row
// invites the question "why not", which is a sentence that would then
// have to be written, translated three ways and placed on a screen
// whose whole value is being small.
//
// The same predicate decides what signAtAChosenPosition does if that
// method is somehow reached anyway, so the screen and the refusal cannot
// come to disagree about one fact (D-108, D-124, D-138).
func (m *mainWindow) methodsOffered() []string {
	if m.canPlaceByLooking() {
		return allStampMethods
	}
	return offeredStampMethods
}

// postStampStep posts the method screen: the three methods, the step
// header, and Sign.
//
// Sign, for all three of them. Choosing to place the stamp by looking
// at the page used to say Next instead, because it led to a step that
// asked nothing and then opened the picker; the picker opens from here
// now, so every method ends this screen the same way.
func (m *mainWindow) postStampStep() {
	payload := buildStampInit(m.c, m.cfg, stampRoleStep, m.method, m.methodsOffered())
	payload["step"] = m.headerFor(stepMethod)
	payload["primaryLabel"] = m.primaryLabelFor(stepMethod)
	if err := m.win.PostJSON(payload); err != nil {
		slog.Error("signing flow: could not post the signing method", "error", err)
	}
}

// handleStampAction is one click on the method screen.
func (m *mainWindow) handleStampAction(ctx context.Context) bool {
	form, err := readStampSettings(m.win)
	if err != nil {
		slog.Warn("signing flow: reading the signing method failed", "error", err)
		return false
	}

	if form.Action == "back" {
		m.back()
		return false
	}
	if !form.Saved {
		return false
	}
	m.cfg = applyStampSettings(m.cfg, form)
	m.method = stampMethodOf(m.cfg)
	if form.Method == stampMethodPlaced {
		// A method chosen but not yet acted on: the configuration only
		// says "placed" once something has actually been placed, and
		// the picker is what places it.
		m.method = stampMethodPlaced
	}
	m.saveConfig()

	if m.method == stampMethodPlaced {
		return m.signAtAChosenPosition(ctx)
	}
	return m.advance(ctx)
}

// placementOutcome is what an answer from the picker means for the
// flow: whether there is now a position to sign with, which method the
// method screen should show if there is not, and what — if anything —
// it has to say about why.
type placementOutcome struct {
	cfg    config.Config
	sign   bool
	method string
	note   string
}

// placementResult is the picker's three endings, as a function of what
// it answered and nothing else.
//
// It is a function of its own so that all three can be exercised
// without a placement window: a position chosen, the window cancelled,
// and — the one that has to be right — a document the renderer cannot
// draw at all. That last is F6b §5's rule, a preview this project
// cannot produce must not become a document this project will not
// sign, and it is unreachable from the screen otherwise.
func placementResult(cfg config.Config, place func(config.Config) (config.Config, bool, string)) placementOutcome {
	next, placed, note := place(cfg)
	if note != "" {
		// The remembered position is left exactly as it was on disk;
		// the corners are what is being offered instead, which is not
		// the same thing as what the configuration holds.
		return placementOutcome{cfg: next, method: stampMethodCorners, note: note}
	}
	if !placed {
		// Closing the picker signs nothing and changes nothing. The
		// method screen is still behind it, still showing the method
		// that was chosen, and the person can choose again or press
		// Sign to open the picker a second time.
		return placementOutcome{cfg: next, method: stampMethodPlaced}
	}
	return placementOutcome{cfg: next, sign: true, method: stampMethodPlaced}
}

// signAtAChosenPosition is what confirming the first method comes to:
// the placement picker opens on the batch's first document, with the
// certificate just chosen, at the remembered position if there is one.
// Using a position from it signs the batch; closing it signs nothing.
//
// There is no screen between the choice and the picker. There was one,
// and it asked nothing — it named the remembered position and opened
// the picker, which is where that position is shown anyway, as
// something that can be acted on rather than read.
func (m *mainWindow) signAtAChosenPosition(ctx context.Context) bool {
	doc := stampWindowDoc{
		path: firstInputPath(m.inputs),
		cert: certificateFor(m.certs, m.selected),
	}
	if !m.canPlaceByLooking() {
		// Unreachable from the screen since methodsOffered stopped
		// offering this method for a batch with no files, and kept
		// deliberately: it is the same predicate, and it is what
		// protects the path if anything ever reaches it by another
		// route. What it does is unchanged.
		//
		// A protocol batch's documents arrived over a socket and are
		// nowhere on disk, so there is no page to open the picker on.
		// placeStamp's no-path branch opens a file chooser, which here
		// would place the stamp by looking at some *other* document —
		// the same error the remembered position makes, one step
		// further on. The corners are what is left, and the screen says
		// so, exactly as it does for a document the renderer cannot
		// draw (F6b §5).
		m.method = stampMethodCorners
		m.postStampStep()
		// Its own sentence, not place.unavailable's. That one says the
		// document cannot be *displayed*, which is true of a local
		// document this project's renderer cannot draw and wrong here:
		// there is no document on disk to display at all. One string
		// was doing both jobs and was only right about one of them.
		postWindowStatus(m.win, m.c.T("place.unavailable_no_file"), ui.IntentWarning)
		return false
	}
	out := placementResult(m.cfg, func(in config.Config) (config.Config, bool, string) {
		return placeStamp(in, m.c, m.locale, doc, m.win.Handle())
	})
	m.cfg = out.cfg
	m.method = out.method

	if out.sign {
		m.saveConfig()
		return m.startSigning(ctx)
	}
	if out.note != "" {
		// A document that could not be drawn: the corners are what is
		// left, and the screen says why rather than appearing to have
		// ignored the click.
		m.postStampStep()
		postWindowStatus(m.win, out.note, ui.IntentWarning)
	}
	return false
}

// ---- helpers the flow shares with the batch ------------------------

func (m *mainWindow) digests() [][]byte {
	out := make([][]byte, 0, len(m.inputs))
	for _, in := range m.inputs {
		out = append(out, in.digest)
	}
	return out
}

func (m *mainWindow) fileNames() []string {
	out := make([]string, 0, len(m.inputs))
	for _, in := range m.inputs {
		if in.label != "" {
			out = append(out, in.label)
			continue
		}
		out = append(out, filepath.Base(in.path))
	}
	return out
}

// applicationName is who is asking, as the consent window shows it.
//
// For a request that arrived over the protocol it is the name bound at
// pairing and never one supplied in the request — SPEC §6.6's reason,
// unchanged: otherwise an application pairs as "Test" and presents
// itself as "Liro". For anything else it is "local".
func (m *mainWindow) applicationName() string {
	if m.remote != nil {
		return m.remote.req.Application
	}
	return consent.ApplicationLocal
}

// applySuppliedStamp folds a caller's supplied answer into the
// configuration, exactly as the method step would have. Nothing is
// saved to disk: an answer given by a caller is that caller's, not the
// person's standing preference (D-103).
func (m *mainWindow) applySuppliedStamp() {
	if m.suppliedStamp == nil {
		return
	}
	choice := m.suppliedStamp.Normalised()
	m.cfg.VisibleStamp = choice.Visible
	m.cfg.StampPosition = choice.Position
}
