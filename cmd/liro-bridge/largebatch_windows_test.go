//go:build windows

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/veljaos/liro-bridge/internal/config"
	"github.com/veljaos/liro-bridge/internal/errs"
	"github.com/veljaos/liro-bridge/internal/i18n"
	"github.com/veljaos/liro-bridge/internal/jobs"
	"github.com/veljaos/liro-bridge/internal/keysource"
	"github.com/veljaos/liro-bridge/internal/pades"
)

// slowSession is a card that takes its time over every signature.
type slowSession struct {
	keysource.Session
	each time.Duration
}

func (s slowSession) SignDigest(ctx context.Context, alg keysource.DigestAlgorithm, digest []byte) ([]byte, error) {
	time.Sleep(s.each)
	return s.Session.SignDigest(ctx, alg, digest)
}

// TestALargeBatchInRealTime signs 520 documents slowly enough to be still at
// it after 30 minutes (P42). It takes 31 minutes, so it is asked for.
func TestALargeBatchInRealTime(t *testing.T) {
	if os.Getenv("LIRO_LARGE_BATCH") == "" {
		t.Skip("set LIRO_LARGE_BATCH=1 for the half-hour batch")
	}
	const n = 520
	tempConfigHome(t)
	_, paths := batchFixtures(t, n)
	outDir := t.TempDir()
	cfg := config.Default()
	cfg.VisibleStamp = false
	cfg.OutputFolder = outDir
	m, _ := testMainWindow(t, "sr-Latn", cfg, paths)
	d := decisionFor(t, m, outDir)
	d.session = slowSession{Session: d.session, each: 3600 * time.Millisecond}

	started := time.Now()
	m.runBatch(context.Background(), d)
	t.Logf("%s: signed %d, failed %d, not tried %d, aborted %v (%s), stopped %v",
		time.Since(started).Round(time.Second), m.report.Succeeded, m.report.Failed, m.report.Skipped,
		m.report.Aborted, m.report.AbortCode, m.report.Stopped)
	codes := map[errs.Code]int{}
	for _, f := range m.report.Failures {
		codes[f.Code]++
	}
	t.Logf("reasons given: %v; in the window: %q", codes, evalString(t, m.win, "document.getElementById('state-report').innerText.slice(0, 700)"))
	if got := m.report.Succeeded + m.report.Failed + m.report.Skipped; got != n {
		t.Errorf("%d of %d documents are accounted for", got, n)
	}
	onDisk := 0
	for _, in := range paths {
		out := jobs.OutputPathFor(in, outDir, cfg.OutputSuffix)
		if _, err := os.Stat(out); err == nil {
			onDisk++
			assertVerifies(t, out)
		}
	}
	files, _ := filepath.Glob(filepath.Join(outDir, "*"))
	if onDisk != m.report.Succeeded || len(files) != onDisk {
		t.Errorf("%d signed files on the disk (%d files in all), and the report says %d", onDisk, len(files), m.report.Succeeded)
	}
}

// clockedSession is the same card by a clock that moves only when it signs.
type clockedSession struct {
	keysource.Session
	now  *time.Time
	each time.Duration
}

func (s clockedSession) SignDigest(ctx context.Context, alg keysource.DigestAlgorithm, digest []byte) ([]byte, error) {
	*s.now = s.now.Add(s.each)
	return s.Session.SignDigest(ctx, alg, digest)
}

// TestABatchThatRunsOutOfTimeSaysWhichDocumentsAreLeft is the same half hour
// at once, through both doors (D-555): the batch ends there, the reason is
// the time and not the card, every document that was not signed is named,
// and every one the report counts is on the disk.
func TestABatchThatRunsOutOfTimeSaysWhichDocumentsAreLeft(t *testing.T) {
	const n = 520
	tempConfigHome(t)
	_, paths := batchFixtures(t, n)
	outDir := t.TempDir()
	cfg := config.Default()
	cfg.VisibleStamp = false
	cfg.OutputFolder = outDir
	m, _ := testMainWindow(t, "sr-Latn", cfg, paths)
	d := decisionFor(t, m, outDir)
	now := time.Now()
	m.now = func() time.Time { return now }
	d.session = clockedSession{Session: d.session, now: &now, each: 3600 * time.Millisecond}
	m.runBatch(context.Background(), d)

	r := m.report
	if !r.Aborted || r.AbortCode != errs.CodeSessionExpired {
		t.Fatalf("the batch ended as %+v", r)
	}
	if r.Succeeded < 499 || r.Failed != 1 || len(r.NotReached) != r.Skipped || r.Succeeded+r.Failed+r.Skipped != n {
		t.Fatalf("signed %d, failed %d, not tried %d, named %d; all together it should be %d",
			r.Succeeded, r.Failed, r.Skipped, len(r.NotReached), n)
	}
	files, _ := filepath.Glob(filepath.Join(outDir, "*"))
	if len(files) != r.Succeeded {
		t.Errorf("%d files on the disk, and the report says %d", len(files), r.Succeeded)
	}
	assertVerifies(t, jobs.OutputPathFor(paths[r.Succeeded-1], outDir, cfg.OutputSuffix))
	c := i18n.Load("sr-Latn")
	if got := evalString(t, m.win, "document.getElementById('report-abort').textContent"); got != c.T("main.aborted_session") {
		t.Errorf("the window says %q", got)
	}
	rows := evalString(t, m.win, "Array.from(document.querySelectorAll('#report-failure-list li')).map(function (e) { return e.textContent; }).join('\\n')")
	saved := m.reportText(*r)
	for i := r.Succeeded; i < n; i++ {
		name := filepath.Base(paths[i])
		if !strings.Contains(rows, name) || !strings.Contains(saved, name) {
			t.Errorf("%s was not signed, and is not named in the window and in the saved report", name)
		}
	}
}

func TestACallerIsToldWhichOfItsDocumentsRanOutOfTime(t *testing.T) {
	const n = 500
	tempConfigHome(t)
	m := protocolWindowFor(t, digestRequest(n, ""))
	m.auditStore = tempAuditStore(t)
	now := time.Now()
	m.now = func() time.Time { return now }
	m.runBatch(context.Background(), consentDecision{
		approved: true, level: pades.LevelBB, allowBB: true, cfg: m.cfg,
		session: clockedSession{Session: newStampSession(t), now: &now, each: 4 * time.Second},
	})
	signed, late := 0, 0
	for i, o := range m.remote.final.Outcomes {
		switch {
		case len(o.Signature) > 0:
			signed++
		case o.Code == errs.CodeSessionExpired:
			late++
		default:
			t.Errorf("digest %d came back as %+v", i, o)
		}
	}
	if signed < 449 || signed+late != n {
		t.Errorf("%d signed and %d out of time, of %d", signed, late, n)
	}
}

// The saved report, as the screen, names no folder when nothing went into one
// (D56).
func TestTheSavedReportNamesNoFolderWhenNothingWasSigned(t *testing.T) {
	c := i18n.Load("en")
	m := &mainWindow{c: c}
	for signed, want := range map[int]bool{0: false, 1: true} {
		text := m.reportText(jobs.Report{Succeeded: signed, Failed: 1, OutputDir: `C:\out`})
		if got := strings.Contains(text, `C:\out`); got != want {
			t.Errorf("with %d signed, the folder is named: %v\n%s", signed, got, text)
		}
	}
}
