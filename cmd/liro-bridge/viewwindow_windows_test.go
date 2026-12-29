package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/veljaos/liro-bridge/internal/api"
	"github.com/veljaos/liro-bridge/internal/cli"
	"github.com/veljaos/liro-bridge/internal/config"
	"github.com/veljaos/liro-bridge/internal/consent"
	"github.com/veljaos/liro-bridge/internal/errs"
	"github.com/veljaos/liro-bridge/internal/i18n"
	"github.com/veljaos/liro-bridge/internal/platform"
	"github.com/veljaos/liro-bridge/internal/ui"
)

// Opening a document before approving it (D-554).

// ---- the clock -------------------------------------------------------

func about(t *testing.T, what string, got, want time.Duration) {
	t.Helper()
	if d := got - want; d < -2*time.Second || d > 2*time.Second {
		t.Errorf("%s: %s remain, want %s", what, got.Round(time.Second), want)
	}
}

func TestReadingADocumentDoesNotUseUpTheTwoMinutes(t *testing.T) {
	b := protocolWindowFor(t, documentRequest(t, 1)).remote
	now := time.Now()
	b.deadline, b.overall = now.Add(5*time.Second), now.Add(ConsentOverall)

	b.startReading(nil)
	left, _ := b.remaining()
	about(t, "while a document is open", left, ConsentOverall)
	b.stopReading()
	left, _ = b.remaining()
	about(t, "after it is closed", left, ConsentTimeout)

	// The overall limit is the shorter of the two at the end.
	b.overall = time.Now().Add(40 * time.Second)
	b.startReading(nil)
	b.stopReading()
	left, _ = b.remaining()
	about(t, "with forty seconds of the fifteen minutes left", left, 40*time.Second)
}

// A document opened while the card is still being looked for: closing it
// must not start, or end, a clock that has not begun.
func TestADocumentClosedBeforeTheClockBeganStartsNothing(t *testing.T) {
	b := protocolWindowFor(t, documentRequest(t, 1)).remote
	b.startReading(nil)
	b.stopReading()
	if !b.deadline.IsZero() {
		t.Fatalf("a deadline was set: %v", b.deadline)
	}
}

func TestTheOverallLimitEndsARequestWithADocumentOpen(t *testing.T) {
	m := protocolWindowFor(t, documentRequest(t, 1))
	viewer := &recordingWindow{}
	now := time.Now()
	m.remote.deadline, m.remote.overall = now.Add(100*time.Millisecond), now.Add(2500*time.Millisecond)
	m.remote.startReading(viewer)
	go m.watchConsentDeadline()
	select {
	case <-m.remote.expired:
	case <-time.After(20 * time.Second):
		t.Fatal("the fifteen minutes never ended")
	}
	if time.Since(now) < 2*time.Second {
		t.Error("the request ended by the two minutes, with a document open")
	}
	if len(viewer.posted("countdown")) == 0 {
		t.Error("the window with the document never said the request was about to end")
	}
}

func TestTheOldCountdownLeavesTheScreenWhenTheClockStartsAgain(t *testing.T) {
	m := protocolWindowFor(t, documentRequest(t, 1))
	win := m.win.(*recordingWindow)
	now := time.Now()
	m.remote.deadline, m.remote.overall = now.Add(20*time.Second), now.Add(ConsentOverall)
	go m.watchConsentDeadline()
	defer m.remote.endCountdown()
	last := func() string {
		if p := win.posted("countdown"); len(p) > 0 {
			return p[len(p)-1]["text"].(string)
		}
		return "nothing yet"
	}
	eventually(t, "a countdown", func() bool { return strings.Contains(last(), "s.") })
	m.remote.startReading(nil)
	m.remote.stopReading()
	eventually(t, "an empty countdown", func() bool { return last() == "" })
}

func eventually(t *testing.T, what string, f func() bool) {
	t.Helper()
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if f() {
			return
		}
	}
	t.Fatalf("no %s in 15 s", what)
}

// ---- what the approval window offers ----------------------------------

func TestOnlyDocumentsThatArrivedCanBeOpened(t *testing.T) {
	c := i18n.Load("sr-Latn")
	post := func(m *mainWindow) map[string]any {
		m.postCertificateStep()
		return m.win.(*recordingWindow).posted("init")[0]
	}
	p := post(protocolWindowFor(t, documentRequest(t, 43)))
	if files := p["model"].(map[string]any)["files"].([]any); p["openable"] != true || len(files) != 43 {
		t.Errorf("43 documents: openable %v, %d names; every one has to be reachable", p["openable"], len(files))
	}
	if p["documentsNote"] != c.T("consent.open_hint") {
		t.Errorf("under the names: %q", p["documentsNote"])
	}
	for n, want := range map[int]string{1: "consent.only_fingerprint_one", 12: "consent.only_fingerprint_many"} {
		p := post(protocolWindowFor(t, digestRequest(n, "")))
		if p["openable"] != false || p["documentsNote"] != c.T(want) {
			t.Errorf("%d fingerprints: openable %v, note %q", n, p["openable"], p["documentsNote"])
		}
	}
	m := newMainWindow(config.Default(), "sr-Latn")
	m.win = &recordingWindow{}
	if p := post(m); p["openable"] != false || p["documentsNote"] != "" {
		t.Errorf("a person's own documents: openable %v, note %q", p["openable"], p["documentsNote"])
	}
}

func TestADocumentThatIsNotThereOpensNothing(t *testing.T) {
	original := newUIWindow
	defer func() { newUIWindow = original }()
	newUIWindow = func(ui.Options) (ui.Window, error) { t.Error("a window was opened"); return &recordingWindow{}, nil }
	for _, i := range []int{-1, 3} {
		protocolWindowFor(t, documentRequest(t, 3)).openDocument(context.Background(), i)
	}
	protocolWindowFor(t, digestRequest(3, "")).openDocument(context.Background(), 1)
}

// ---- the document window itself ----------------------------------------

// restlessPDF is a document that tries everything a PDF can try: a script
// and a link when it is opened, a script on the page, a link over the whole
// page, a program to start and an attached file.
func restlessPDF(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(placementTestPDF(t, 3))
	if err != nil {
		t.Fatal(err)
	}
	// Written over the end as a new revision: a new catalog and a new page.
	var b strings.Builder
	b.Write(data)
	first := strings.LastIndex(string(data), "startxref\n") + len("startxref\n")
	prev, _, _ := strings.Cut(string(data[first:]), "\n")
	size := strings.Count(string(data), " obj\n") + 1
	at := map[int]int{}
	obj := func(n int, body string) {
		at[n] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", n, body)
	}
	const open = `<</S /JavaScript /JS (app.alert\("x"\); this.submitForm\("https://example.invalid/"\);)>>`
	obj(1, `<</Type /Catalog /Pages 2 0 R /OpenAction `+open+` /AA <</WC `+open+`>> /Names <</JavaScript <</Names [(a) `+open+`]>> /EmbeddedFiles <</Names [(a.exe) <</Type /Filespec /F (a.exe)>>]>>>>>>`)
	obj(size, `<</Type /Annot /Subtype /Link /Rect [0 0 595 842] /A <</S /URI /URI (https://example.invalid/)>>>>`)
	obj(size+1, `<</Type /Annot /Subtype /Link /Rect [0 0 595 842] /A <</S /Launch /F (calc.exe)>>>>`)
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n1 1\n%010d 00000 n \n%d 2\n%010d 00000 n \n%010d 00000 n \n", at[1], size, at[size], at[size+1])
	fmt.Fprintf(&b, "trailer\n<</Size %d /Root 1 0 R /Prev %s>>\nstartxref\n%d\n%%%%EOF\n", size+2, strings.TrimSpace(prev), xref)
	return []byte(b.String())
}

// openRealViewer opens the real window on content and runs the part of
// openDocument that answers it.
func openRealViewer(t *testing.T, content []byte, name string) (v *documentViewer, closed chan struct{}) {
	t.Helper()
	tempConfigHome(t)
	v, err := openDocumentViewer(i18n.Load("sr-Latn"), name, content, 0)
	if err != nil {
		t.Fatal(err)
	}
	closed = make(chan struct{})
	quit := make(chan struct{})
	go func() {
		defer close(closed)
		defer v.close()
		for {
			select {
			case <-quit:
				return
			case msg := <-v.messages:
				if !v.handle(msg) {
					return
				}
			case r := <-v.results:
				v.show(r)
			}
		}
	}()
	t.Cleanup(func() { close(quit); <-closed })
	return v, closed
}

const pictureThere = `(function () { var i = document.getElementById('page-image'); return !i.hidden && i.complete && i.naturalWidth > 100; })()`

func TestNothingInADocumentCanAct(t *testing.T) {
	name := `<img src=x onerror="window.hit=1"><a href="https://example.invalid/">ugovor</a>.pdf`
	v, closed := openRealViewer(t, restlessPDF(t), name)
	eventually(t, "picture of the page", func() bool { return evalBool(t, v.win, pictureThere) })
	where := evalString(t, v.win, "location.href")

	// Everything the page has is a picture, buttons and text.
	if evalNumber(t, v.win, "document.querySelectorAll('a, iframe, embed, object, form, video').length") != 0 {
		t.Error("the page holds something that can act")
	}
	if got := evalString(t, v.win, "document.getElementById('document-name').textContent"); got != name {
		t.Errorf("the name reads %q", got)
	}
	// A click in the middle of the page, where the document has its links.
	if _, err := v.win.Eval(`(function () { var i = document.getElementById('page-image'); i.click(); i.dispatchEvent(new MouseEvent('auxclick', {button: 1, bubbles: true})); return 1; })()`); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	if now := evalString(t, v.win, "location.href"); now != where || evalBool(t, v.win, "window.hit === 1") {
		t.Errorf("the document moved the window from %s to %s, or ran something", where, now)
	}

	// The window may be gone before the key has been answered for.
	_, _ = v.win.Eval(`document.dispatchEvent(new KeyboardEvent('keydown', {key: 'Escape', bubbles: true}))`)
	select {
	case <-closed:
	case <-time.After(10 * time.Second):
		t.Fatal("Escape did not close the document")
	}
	if _, err := os.Stat(v.scratch); !os.IsNotExist(err) {
		t.Errorf("the pictures of the document are still on the disk: %v", err)
	}
}

func TestTheDocumentsPagesCanBeRead(t *testing.T) {
	data, err := os.ReadFile(placementTestPDF(t, 12))
	if err != nil {
		t.Fatal(err)
	}
	v, _ := openRealViewer(t, data, strings.Repeat("Ugovor o poslovnoj saradnji ", 4)+"2026.pdf")
	page := func() string { return evalString(t, v.win, "document.getElementById('page-input').value") }
	eventually(t, "first page", func() bool { return evalBool(t, v.win, pictureThere) })
	if evalBool(t, v.win, "!document.getElementById('note').hidden") {
		t.Errorf("an ordinary page carries the note %q", evalString(t, v.win, "document.getElementById('note').textContent"))
	}
	for _, step := range []struct{ press, want string }{
		{"next-btn", "2"}, {"last-btn", "12"}, {"prev-btn", "11"}, {"first-btn", "1"},
	} {
		if _, err := v.win.Eval("(document.getElementById('" + step.press + "').click(), 1)"); err != nil {
			t.Fatal(err)
		}
		if got := page(); got != step.want {
			t.Errorf("after %s the page is %s, want %s", step.press, got, step.want)
		}
		eventually(t, "picture after "+step.press, func() bool {
			return evalBool(t, v.win, pictureThere+` && document.getElementById('page-image').src.indexOf('/p`+step.want+`-') > 0`)
		})
	}
	before := evalNumber(t, v.win, "document.getElementById('canvas').offsetWidth")
	if _, err := v.win.Eval("(document.getElementById('zoom-in-btn').click(), 1)"); err != nil {
		t.Fatal(err)
	}
	if after := evalNumber(t, v.win, "document.getElementById('canvas').offsetWidth"); after <= before {
		t.Errorf("+ made the page %v wide, from %v", after, before)
	}
	assertButtonsVisible(t, v.win, "the document window", "#viewport")
	assertPageDoesNotScroll(t, v.win, "the document window", "#viewport")
	if got := evalNumber(t, v.win, `(function () { var e = document.getElementById('document-name'); return e.scrollWidth - e.clientWidth; })()`); got > 1 {
		t.Errorf("a long name is cut by %v", got)
	}
}

func TestADocumentThatCannotBeShownSaysSo(t *testing.T) {
	c := i18n.Load("sr-Latn")
	whole, err := os.ReadFile(placementTestPDF(t, 1))
	if err != nil {
		t.Fatal(err)
	}
	with := func(old, new string) []byte {
		if !strings.Contains(string(whole), old) {
			t.Fatalf("the test document has no %q", old)
		}
		return []byte(strings.Replace(string(whole), old, new, 1))
	}
	for _, tc := range []struct {
		what    string
		content []byte
		id, key string
	}{
		{"not a PDF", []byte("zdravo"), "message", "view.not_a_pdf"},
		{"protected with a password", with("/Root 1 0 R", "/Encrypt 9 0 R /Root 1 0 R"), "message", "view.encrypted"},
		// The font's name on the page no longer matches its own.
		{"a page with a font missing", with("BT /F1 ", "BT /F7 "), "note", "view.page_partial"},
	} {
		t.Run(tc.what, func(t *testing.T) {
			v, _ := openRealViewer(t, tc.content, "ugovor.pdf")
			eventually(t, "sentence about it", func() bool {
				return evalBool(t, v.win, "!document.getElementById('"+tc.id+"').hidden") &&
					evalString(t, v.win, "document.getElementById('"+tc.id+"').textContent") == c.T(tc.key)
			})
		})
	}
}

// ---- both windows together ----------------------------------------------

// TestADocumentIsReadAndThenTheRequestIsAnswered is the whole way in the real
// windows: the second name opens the second document's own bytes, the
// certificate chosen before stays chosen, the approval cannot be hit by the
// same double click, and the two minutes begin again.
func TestADocumentIsReadAndThenTheRequestIsAnswered(t *testing.T) {
	tempConfigHome(t)
	swapGather(t, func(context.Context) (cli.Report, error) {
		return cli.Report{
			Readers:      []platform.ReaderState{{Name: "Reader 0", CardPresent: true}},
			Certificates: []cli.CertRow{{OnHardware: true, Info: usableTestCertificateInfo()}},
		}, nil
	})
	req := api.SignRequest{Application: "https://erp.example.com", Kind: api.SignDocuments, FromServer: true}
	for i, pages := range []int{1, 5, 2} {
		data, err := os.ReadFile(placementTestPDF(t, pages))
		if err != nil {
			t.Fatal(err)
		}
		name := fmt.Sprintf("dokument-%d.pdf", i+1)
		req.Documents = append(req.Documents, api.Document{Name: name, Content: data})
		req.Digests = append(req.Digests, consent.DigestOf(data))
		req.Labels = append(req.Labels, name)
	}

	windows := make(chan ui.Window, 4)
	original := newUIWindow
	t.Cleanup(func() { newUIWindow = original })
	newUIWindow = func(o ui.Options) (ui.Window, error) {
		w, err := original(o)
		windows <- w
		return w, err
	}
	next := func(what string) ui.Window {
		select {
		case w := <-windows:
			return w
		case <-time.After(20 * time.Second):
			t.Fatalf("no window for %s", what)
			return nil
		}
	}
	ended := make(chan api.SignResult, 1)
	go func() {
		got, gone := runProtocolFlow(context.Background(), config.Default(), "sr-Latn", req, testJob(t, 3))
		<-gone
		ended <- got
	}()
	approval := next("the request")
	eventually(t, "certificate", func() bool {
		return evalBool(t, approval, "document.querySelectorAll('.liro-cert-row').length === 1")
	})
	click := func(win ui.Window, selector string) {
		t.Helper()
		if _, err := win.Eval("(document.querySelector(" + quoteJS(selector) + ").click(), 1)"); err != nil {
			t.Fatal(err)
		}
	}
	click(approval, ".liro-cert-row")
	click(approval, "#open-name-list li:nth-child(2) button")
	viewer := next("the document")
	eventually(t, "picture of the document", func() bool { return evalBool(t, viewer, pictureThere) })
	if of := evalString(t, viewer, "document.getElementById('page-of').textContent"); !strings.HasSuffix(of, " 5") {
		t.Errorf("the second name opened a document %q pages long, want the second one's 5", of)
	}
	if name := evalString(t, viewer, "document.getElementById('document-name').textContent"); name != "dokument-2.pdf" {
		t.Errorf("the open document is called %q", name)
	}
	// The window may be gone before the click has been answered for.
	_, _ = viewer.Eval("document.getElementById('close-btn').click()")
	eventually(t, "end of the document's window", func() bool {
		_, err := viewer.Eval("1")
		return err != nil
	})
	if !evalBool(t, approval, "document.querySelector('.liro-cert-row').getAttribute('aria-selected') === 'true' && !document.getElementById('approve-btn').disabled") {
		t.Error("the certificate chosen before is no longer chosen")
	}
	click(approval, "#cancel-btn")
	select {
	case got := <-ended:
		if got.Code != errs.CodeConsentDenied {
			t.Errorf("the refusal ended as %+v", got)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the request did not end")
	}
	left, _ := filepath.Glob(filepath.Join(platform.CacheDir("windows", platform.OSEnv), "preview-*"))
	if len(left) != 0 {
		t.Errorf("%d directories of page pictures are left", len(left))
	}
}

func quoteJS(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// Closing with a double click: the second click falls on what is under it.
func TestTheClickThatClosedADocumentDoesNotApprove(t *testing.T) {
	c := i18n.Load("sr-Latn")
	win, messages := sharedConsentWindow(t)
	vm := consent.BuildViewModel("https://erp.example.com", make([][]byte, 1), []string{"ugovor.pdf"}, sixCertificates())
	if err := win.PostJSON(withStepHeaderIn("sr-Latn", buildConsentInit(c, vm, "", ""))); err != nil {
		t.Fatal(err)
	}
	if _, err := win.Eval("(document.querySelector('.liro-cert-row[aria-disabled=false]').click(), 1)"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-messages:
	case <-time.After(5 * time.Second):
		t.Fatal("no certificate was chosen")
	}
	if err := win.PostJSON(map[string]any{"type": "documentClosed", "text": ""}); err != nil {
		t.Fatal(err)
	}
	const approve = "(document.getElementById('approve-btn').click(), 1)"
	if _, err := win.Eval(approve); err != nil {
		t.Fatal(err)
	}
	select {
	case msg := <-messages:
		t.Fatalf("the click counted: %+v", msg)
	case <-time.After(900 * time.Millisecond):
	}
	if _, err := win.Eval(approve); err != nil {
		t.Fatal(err)
	}
	select {
	case msg := <-messages:
		if msg.Type != ui.MessageTypeApprove {
			t.Fatalf("got %+v", msg)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Approve does not work any more")
	}
}
