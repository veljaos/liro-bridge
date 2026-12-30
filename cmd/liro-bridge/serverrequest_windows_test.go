package main

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/veljaos/liro-bridge/internal/api"
	"github.com/veljaos/liro-bridge/internal/cli"
	"github.com/veljaos/liro-bridge/internal/config"
	"github.com/veljaos/liro-bridge/internal/consent"
	"github.com/veljaos/liro-bridge/internal/errs"
	"github.com/veljaos/liro-bridge/internal/i18n"
	"github.com/veljaos/liro-bridge/internal/jobs"
	"github.com/veljaos/liro-bridge/internal/platform"
	"github.com/veljaos/liro-bridge/internal/ui"
)

// What a request from a server looks like to the person (D-551).

// serverFlow runs a server's request with a window that records and a
// listing that waits. The first two tests open no real window.
func serverFlow(t *testing.T) (win *recordingWindow, opts *ui.Options, answer chan cli.Report, ended chan api.SignResult) {
	t.Helper()
	tempConfigHome(t)
	win, opts = &recordingWindow{}, &ui.Options{}
	opened := make(chan struct{})
	answer, ended = make(chan cli.Report), make(chan api.SignResult, 1)
	original := newUIWindow
	t.Cleanup(func() { newUIWindow = original })
	newUIWindow = func(o ui.Options) (ui.Window, error) { *opts = o; close(opened); return win, nil }
	swapGather(t, func(context.Context) (cli.Report, error) { return <-answer, nil })

	req := digestRequest(3, "")
	req.FromServer = true
	req.Application = "https://erp.example.com"
	go func() {
		got, gone := runProtocolFlow(context.Background(), config.Default(), "sr-Latn", req, testJob(t, 3))
		<-gone
		ended <- got
	}()
	select {
	case <-opened:
	case <-time.After(5 * time.Second):
		t.Fatal("no window while the card is being read")
	}
	return win, opts, answer, ended
}

func initsOf(t *testing.T, win *recordingWindow, n int) []map[string]any {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if got := win.posted("init"); len(got) >= n {
			return got
		}
	}
	t.Fatalf("the window was not filled %d time(s)", n)
	return nil
}

// The window is up, and says what it is doing, before the card has answered.
func TestAServersRequestHasItsWindowBeforeTheCardIsRead(t *testing.T) {
	win, opts, answer, ended := serverFlow(t)
	first := initsOf(t, win, 1)[0]
	if got := first["model"].(map[string]any)["certNoticeText"]; got != i18n.Load("sr-Latn").T("consent.looking_for_certificates") {
		t.Errorf("while the card is read the window says %q", got)
	}
	if first["namesInTheOpen"] != true {
		t.Error("the documents' names are not in the open")
	}

	answer <- cli.Report{
		Readers:      []platform.ReaderState{{Name: "Reader 0", CardPresent: true}},
		Certificates: []cli.CertRow{{OnHardware: true, Info: usableTestCertificateInfo()}},
	}
	second := initsOf(t, win, 2)[1]
	if n := len(second["model"].(map[string]any)["certificates"].([]any)); n != 1 {
		t.Errorf("%d certificates arrived in the window, want 1", n)
	}
	opts.OnMessage(ui.Message{Type: ui.MessageTypeCancel})
	if got := <-ended; got.Code != errs.CodeConsentDenied || got.NotShown != "" {
		t.Errorf("a refusal ended as %+v", got)
	}
}

// With nothing to sign with the window goes by itself, the server is told
// what it always was, the person's reason is there to be said, and no
// refusal is recorded: nobody refused.
func TestAServersRequestWithNothingToSignWithClosesItsWindow(t *testing.T) {
	win, _, answer, ended := serverFlow(t)
	initsOf(t, win, 1)
	answer <- cli.Report{Readers: []platform.ReaderState{{Name: "Reader 0"}}}
	select {
	case got := <-ended:
		if got.Code != errs.CodeCertNotFound || got.NotShown != errs.CodeCardNotPresent {
			t.Errorf("ended as %+v", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the window stays up with nothing to choose")
	}
	win.mu.Lock()
	closed := win.closed
	win.mu.Unlock()
	if !closed {
		t.Error("the window was not closed")
	}
	store, err := newAuditStore()
	if err != nil {
		t.Fatal(err)
	}
	if entries, err := store.All(); err != nil || len(entries) != 0 {
		t.Errorf("%d audit entries (%v), want none", len(entries), err)
	}
}

// The report says where the signatures went in one sentence, naming the
// server when it was one.
func TestTheReportOfAServersRequestNamesTheServer(t *testing.T) {
	req := digestRequest(1, "")
	req.FromServer, req.Application = true, "https://erp.example.com"
	m := protocolWindowFor(t, req)
	m.postReport(jobs.Report{Succeeded: 1})
	p := m.win.(*recordingWindow).posted("report")[0]
	if want := "Rezultat je vra\u0107en serveru https://erp.example.com."; p["outputText"] != want || p["outputSentence"] != true {
		t.Errorf("the report says %q (a sentence of its own: %v), want %q", p["outputText"], p["outputSentence"], want)
	}
}

// The real page: names in the open before the approval, whole, and counted
// where they are not all there; nothing pushed off the window.
func TestTheNamesSomebodyElseSentAreInTheOpen(t *testing.T) {
	long := strings.Repeat("Ugovor o poslovnoj saradnji ", 4) + "2026.pdf"
	many := func(n int, name string) (out []string) {
		for i := range n {
			out = append(out, fmt.Sprintf("%d %s", i+1, name))
		}
		return out
	}
	for _, locale := range everyLocale {
		c := i18n.Load(locale)
		win, _ := sharedConsentWindow(t)
		for _, tc := range []struct {
			what        string
			names       []string
			least, most int
		}{
			{"one", many(1, "ugovor.pdf"), 1, 1},
			{"five", many(5, "ugovor.pdf"), 5, 5},
			{"forty", many(40, "ugovor.pdf"), 5, 5},
			{"forty long", many(40, long), 1, 4},
		} {
			where := "names in the open, " + tc.what + ", " + locale
			vm := consent.BuildViewModel("https://erp.example.com", make([][]byte, len(tc.names)), tc.names, sixCertificates())
			vm.Files, vm.FilesOverflow = consent.AllFileNames(tc.names), 0
			payload := withStepHeaderIn(locale, buildConsentInit(c, vm, "", ""))
			payload["namesInTheOpen"] = true
			payload["openable"] = true
			payload["documentsNote"] = c.T("consent.open_hint")
			evalNumber(t, win, "(document.getElementById('details').open = false, 1)")
			if err := win.PostJSON(payload); err != nil {
				t.Fatal(err)
			}
			shown := int(evalNumber(t, win, "document.querySelectorAll('#open-name-list li').length"))
			if shown < tc.least || shown > tc.most {
				t.Errorf("%s: %d shown, want %d to %d", where, shown, tc.least, tc.most)
			}
			more := evalString(t, win, "document.getElementById('open-name-more').textContent")
			want := ""
			if left := len(tc.names) - shown; left > 0 {
				want = fmt.Sprintf(c.T("consent.files_overflow"), left)
			}
			if more != want {
				t.Errorf("%s: the line under them says %q, want %q", where, more, want)
			}
			if cut := evalNumber(t, win, `(function () { var n = 0;
				document.querySelectorAll('#open-name-list li').forEach(function (e) {
					var r = e.getBoundingClientRect(), b = document.getElementById('open-names').getBoundingClientRect();
					if (e.scrollWidth > e.clientWidth + 1 || r.bottom > b.bottom + 1 || r.bottom > innerHeight || r.height < 5) n++;
				}); return n; })()`); cut != 0 {
				t.Errorf("%s: %v names are cut", where, cut)
			}
			assertPageDoesNotScroll(t, win, where, "#cert-list", "#file-list")
			assertButtonsVisible(t, win, where, "#cert-list, #file-list")
			assertNoHorizontalOverflow(t, win, where)
			openConsentDetails(t, win)
			assertPageDoesNotScroll(t, win, where+", details", "#cert-list", "#file-list")
			assertButtonsVisible(t, win, where+", details", "#cert-list, #file-list")
			// Every name can be pressed: in the open, or by scrolling the
			// list in Details to its end.
			if len(tc.names) > shown {
				if got := evalString(t, win, `(function () {
					var names = document.querySelectorAll('#file-list button'), last = names[names.length - 1];
					last.scrollIntoView({block: 'nearest'});
					var r = last.getBoundingClientRect();
					return names.length + ' ' + (document.elementFromPoint(r.left + 4, r.bottom - 6) === last);
				})()`); got != fmt.Sprintf("%d true", len(vm.Files)) {
					t.Errorf("%s: names in Details, and whether the last can be pressed: %s, want all %d", where, got, len(vm.Files))
				}
			}
		}
		// A person's own documents stay where they were.
		vm := consent.BuildViewModel(consent.ApplicationLocal, [][]byte{{1}}, []string{"ugovor.pdf"}, sixCertificates())
		if err := win.PostJSON(withStepHeaderIn(locale, buildConsentInit(c, vm, "", ""))); err != nil {
			t.Fatal(err)
		}
		if !evalBool(t, win, "document.getElementById('open-names').hidden && !document.getElementById('file-list').hidden") {
			t.Errorf("%s: a person's own documents are listed in the open", locale)
		}
	}
}

// The real page: the sentence stands without the label of a folder.
func TestTheReturnedSentenceHasNoLabel(t *testing.T) {
	m, _ := testMainWindow(t, "sr-Latn", config.Default(), nil)
	for _, sentence := range []bool{true, false} {
		if err := m.win.PostJSON(map[string]any{"type": "report", "outputText": "x", "outputSentence": sentence}); err != nil {
			t.Fatal(err)
		}
		if got := evalBool(t, m.win, "document.getElementById('report-output-label').getClientRects().length === 0"); got != sentence {
			t.Errorf("outputSentence %v: label out of sight %v", sentence, got)
		}
	}
}
