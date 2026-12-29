package main

// Reading a document before approving it (D-554).
//
// A request brings documents nobody at this computer has seen. Each name
// in the approval window opens its document here: the pages, drawn by this
// project's own renderer into pictures. Nothing in the document can do
// anything — no script runs, no link opens, no attachment is saved —
// because what reaches the window is a picture and the page has nothing
// else of the document but its name, as text.
//
// What is opened is the bytes that arrived, by their place in the request.
// The same bytes are what the fingerprint covers and what is signed, so
// what is read is what is approved.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"time"

	"github.com/veljaos/liro-bridge/internal/api"
	"github.com/veljaos/liro-bridge/internal/errs"
	"github.com/veljaos/liro-bridge/internal/i18n"
	"github.com/veljaos/liro-bridge/internal/pades/render"
	"github.com/veljaos/liro-bridge/internal/ui"
)

const (
	viewWindowWidth  = 900
	viewWindowHeight = 640
)

// viewSlow is how long a page may be drawn before the person is told not
// to wait for it. It goes on being drawn, and is shown if it is finished.
const viewSlow = 20 * time.Second

// documentsCanBeOpened says whether the approval window has documents
// behind its names. A person's own documents are files they chose; a
// batch of fingerprints has none.
func (m *mainWindow) documentsCanBeOpened() bool {
	return m.remote != nil && m.remote.req.Kind == api.SignDocuments
}

// documentsNote is the line under the names: how to open one, or that
// there is nothing to open.
func (m *mainWindow) documentsNote() string {
	switch {
	case m.documentsCanBeOpened():
		return m.c.T("consent.open_hint")
	case m.remote == nil:
		return ""
	case m.documentCount() == 1:
		return m.c.T("consent.only_fingerprint_one")
	default:
		return m.c.T("consent.only_fingerprint_many")
	}
}

// openDocument shows one document of the request and waits until its
// window is closed. It returns true when the approval window is finished
// too.
func (m *mainWindow) openDocument(ctx context.Context, index int) (done bool) {
	if !m.documentsCanBeOpened() || index < 0 || index >= len(m.remote.req.Documents) {
		slog.Warn("approval window: asked to open a document that is not there", "index", index)
		return false
	}
	problem := ""
	defer func() {
		// The page holds Approve back for a moment after this: the second
		// click of a double click on Close would otherwise land in the
		// window underneath.
		if err := m.win.PostJSON(map[string]any{"type": "documentClosed", "text": problem}); err != nil {
			slog.Debug("approval window: could not say that the document was closed", "error", err)
		}
	}()

	// Before the window, which takes a moment to open: a name pressed in
	// the last second is an answer in time.
	m.remote.startReading(nil)
	defer m.remote.stopReading()
	v, err := openDocumentViewer(m.c, protocolLabel(m.remote.req, index), m.remote.req.Documents[index].Content, m.win.Handle())
	if err != nil {
		slog.Warn("approval window: a document could not be opened", "jobId", m.remote.job.ID, "index", index, "error", err)
		problem = m.c.T("view.unavailable")
		return false
	}
	slog.Info("approval window: a document was opened", "jobId", m.remote.job.ID, "index", index)
	m.remote.startReading(v.win)
	defer v.close()

	for {
		select {
		// The approval window's own loop reads these three again, and
		// says and records what they mean.
		case <-ctx.Done():
			return false
		case <-m.remote.expired:
			return false
		case <-m.closed:
			return false
		case l := <-m.listing:
			m.listing = nil
			if m.listingArrived(l) {
				return true
			}
		case msg := <-v.messages:
			if !v.handle(msg) {
				return false
			}
		case r := <-v.results:
			v.show(r)
		case <-v.slow.C:
			v.post(map[string]any{"type": "note", "text": v.c.T("view.page_failed")})
		}
	}
}

// viewRequest is what the page asks for, read back through Eval after its
// one message (D-095). Scale is the picture's pixels to one point.
type viewRequest struct {
	Action string  `json:"action"`
	Page   int     `json:"page"`
	Scale  float64 `json:"scale"`
}

// viewResult is one answer of the drawing goroutine.
type viewResult struct {
	page       int
	pageCount  int
	info       render.Page
	name       string // the picture's file; empty when there is none
	incomplete bool
	opened     bool  // the first answer: only how large the first page is
	err        error // the document could not be opened at all
}

// documentViewer is one open document. The drawing is on a goroutine of
// its own, so that a page which takes long neither holds the window nor
// the clock.
type documentViewer struct {
	win      ui.Window
	messages chan ui.Message
	c        *i18n.Catalogue
	scratch  string

	requests chan viewRequest // holds the newest request only
	results  chan viewResult
	slow     *time.Timer
	stop     chan struct{}
	finished chan struct{}
}

func openDocumentViewer(c *i18n.Catalogue, name string, content []byte, owner uintptr) (*documentViewer, error) {
	scratch, err := newPreviewDir()
	if err != nil {
		return nil, err
	}
	v := &documentViewer{
		messages: make(chan ui.Message, 8),
		c:        c,
		scratch:  scratch,
		requests: make(chan viewRequest, 1),
		results:  make(chan viewResult),
		slow:     time.NewTimer(viewSlow),
		stop:     make(chan struct{}),
		finished: make(chan struct{}),
	}
	v.win, err = newUIWindow(ui.Options{
		Title:       c.T("view.title"),
		Width:       viewWindowWidth,
		Height:      viewWindowHeight,
		Owner:       owner,
		AlwaysOnTop: owner == 0,
		Assets:      assetsFS,
		VirtualHost: liroVirtualHost,
		ScratchHost: placeScratchHost,
		ScratchDir:  scratch,
		StartPage:   "/pages/view.html",
		OnMessage:   func(m ui.Message) { v.messages <- m },
		OnClosed:    func() { v.messages <- ui.Message{Type: ui.MessageTypeCancel} },
	})
	if err != nil {
		_ = os.RemoveAll(scratch)
		return nil, fmt.Errorf("opening the window: %w", err)
	}
	v.post(buildViewInit(c, name))
	go v.draw(content)
	return v, nil
}

// close shuts the window and removes the pictures, which are of somebody's
// document. A page still being drawn is waited for elsewhere: it may be
// writing one.
func (v *documentViewer) close() {
	close(v.stop)
	v.slow.Stop()
	_ = v.win.Close()
	remove := func() {
		if err := os.RemoveAll(v.scratch); err != nil {
			slog.Warn("preview: could not remove the page image directory", "error", err)
		}
	}
	select {
	case <-v.finished:
		remove()
	case <-time.After(200 * time.Millisecond):
		go func() { <-v.finished; remove() }()
	}
}

// handle takes one message from the page. It returns false when the person
// closed the document.
func (v *documentViewer) handle(msg ui.Message) bool {
	switch msg.Type {
	case ui.MessageTypeCancel:
		return false
	case ui.MessageTypeApprove:
		req, err := readViewRequest(v.win)
		if err != nil {
			slog.Warn("preview: reading what the window wants failed", "error", err)
			return true
		}
		if req.Action != "page" {
			return true
		}
		select {
		case <-v.requests:
		default:
		}
		v.requests <- req
		v.slow.Reset(viewSlow)
	}
	return true
}

// draw opens the document and then draws the pages asked for. After each it
// draws the ones next to it, so that turning a page is immediate.
func (v *documentViewer) draw(content []byte) {
	defer close(v.finished)
	var images pageImages
	err := guarded(func() error {
		doc, err := render.Open(content)
		if err == nil && doc.PageCount() < 1 {
			err = errors.New("the document has no pages")
		}
		if err == nil {
			images = newPageImages(doc, v.scratch)
		}
		return err
	})
	if err != nil {
		slog.Info("preview: the document cannot be shown", "error", err)
		v.answer(viewResult{err: err})
		return
	}
	defer func() {
		if len(images.notes) > 0 {
			slog.Info("preview: not everything could be drawn exactly", "what", images.notes)
		}
	}()
	if !v.answer(viewResult{opened: true, pageCount: images.doc.PageCount(), page: 1, info: sizeOf(&images, 1)}) {
		return
	}
	for {
		var req viewRequest
		select {
		case <-v.stop:
			return
		case req = <-v.requests:
		}
		page := min(max(req.Page, 1), images.doc.PageCount())
		if !v.answer(drawPage(&images, page, req.Scale)) {
			return
		}
		for _, next := range []int{page + 1, page - 1} {
			if next < 1 || next > images.doc.PageCount() || len(v.requests) > 0 {
				continue
			}
			select {
			case <-v.stop:
				return
			default:
				drawPage(&images, next, req.Scale)
			}
		}
	}
}

func (v *documentViewer) answer(r viewResult) bool {
	select {
	case v.results <- r:
		return true
	case <-v.stop:
		return false
	}
}

func drawPage(images *pageImages, page int, scale float64) viewResult {
	r := viewResult{page: page, pageCount: images.doc.PageCount(), info: sizeOf(images, page)}
	if !(scale > 0) {
		scale = 1
	}
	// However large the page says it is, it gets a picture: a coarser one.
	if most := math.Sqrt(0.9 * render.MaxRenderPixels / (r.info.WidthPt * r.info.HeightPt)); scale > most {
		scale = most
	}
	if err := guarded(func() (err error) {
		r.name, err = images.render(page, scale)
		return err
	}); err != nil {
		slog.Info("preview: a page cannot be shown", "page", page, "error", err)
		r.name = ""
		return r
	}
	r.incomplete = images.incomplete[page]
	return r
}

// sizeOf is a page's measurements, or A4 for a page whose own cannot be
// read: the person still has to be able to turn past it.
func sizeOf(images *pageImages, page int) (info render.Page) {
	err := guarded(func() (err error) {
		info, err = images.doc.PageInfo(page)
		return err
	})
	if err != nil || !(info.WidthPt > 0) || !(info.HeightPt > 0) {
		return render.Page{Number: page, WidthPt: 595, HeightPt: 842}
	}
	return info
}

// guarded runs f on somebody else's document: a fault in reading it is
// that page's, never the end of a program with a request to answer.
func guarded(f func() error) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("the renderer panicked: %v", p)
		}
	}()
	return f()
}

// show puts one answer on the screen.
func (v *documentViewer) show(r viewResult) {
	if r.err != nil {
		v.slow.Stop()
		text := v.c.T("view.not_a_pdf")
		var e *errs.Error
		if errors.As(r.err, &e) && e.Code == errs.CodePDFEncrypted {
			text = v.c.T("view.encrypted")
		}
		v.post(map[string]any{"type": "failed", "text": text})
		return
	}
	payload := map[string]any{
		"type":      "page",
		"page":      r.page,
		"pageCount": r.pageCount,
		"width":     r.info.WidthPt,
		"height":    r.info.HeightPt,
	}
	if r.opened {
		// So that the window can ask for a picture that fits it.
		v.post(payload)
		return
	}
	v.slow.Stop()
	payload["drawn"] = true
	switch {
	case r.name == "":
		payload["note"] = v.c.T("view.page_failed")
	case r.incomplete:
		payload["note"] = v.c.T("view.page_partial")
	}
	if r.name != "" {
		payload["image"] = ui.HostURL(placeScratchHost, r.name)
	}
	v.post(payload)
}

func (v *documentViewer) post(payload map[string]any) {
	if err := v.win.PostJSON(payload); err != nil && !errors.Is(err, ui.ErrWindowClosed) {
		slog.Warn("preview: posting to the window failed", "error", err)
	}
}

func readViewRequest(win ui.Window) (viewRequest, error) {
	raw, err := win.Eval("window.__liroAction()")
	if err != nil {
		return viewRequest{}, err
	}
	var inner string
	if err := json.Unmarshal([]byte(raw), &inner); err != nil {
		return viewRequest{}, fmt.Errorf("decoding the request envelope: %w", err)
	}
	var req viewRequest
	if err := json.Unmarshal([]byte(inner), &req); err != nil {
		return viewRequest{}, fmt.Errorf("decoding the request: %w", err)
	}
	return req, nil
}

func buildViewInit(c *i18n.Catalogue, name string) map[string]any {
	strs := map[string]string{}
	for _, k := range []string{
		"view.close", "view.whole_page", "view.fit_width", "view.opening",
		"place.first", "place.prev", "place.next", "place.last", "place.of",
	} {
		strs[k] = c.T(k)
	}
	return map[string]any{"type": "init", "strings": strs, "name": name, "zoomSteps": zoomSteps}
}
