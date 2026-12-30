//go:build windows

package main

// D58: the program signs 311 documents and the log names no batch, no
// outcome, no PIN prompt. Measured at scale (D-518): across 1345 lines
// for 311 signatures in 12 batches, the words `batch`, `outcome`, `pin`,
// `signed`, `audit` and `tsa` appear **zero** times each. No line says a
// batch began or ended, that anything was signed, what the outcome was,
// or which authority stamped it — while Windows' own log recorded 312
// card verifications over the same period.
//
// This guard drives runBatch, the one function both doors converge on,
// and reads bridge.log's own output back.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/veljaos/liro-bridge/internal/config"
)

// logLinesMatching returns the captured lines containing every one of
// the given fragments.
func logLinesMatching(log string, fragments ...string) []string {
	var out []string
	for _, line := range strings.Split(log, "\n") {
		ok := true
		for _, f := range fragments {
			if !strings.Contains(line, f) {
				ok = false
				break
			}
		}
		if ok && strings.TrimSpace(line) != "" {
			out = append(out, line)
		}
	}
	return out
}

// TestABatchSaysInTheLogThatItBeganAndWhatItDid is D58's guard.
func TestABatchSaysInTheLogThatItBeganAndWhatItDid(t *testing.T) {
	_, paths := batchFixtures(t, 3)
	outDir := t.TempDir()

	cfg := config.Default()
	cfg.VisibleStamp = false
	cfg.OutputFolder = outDir
	m, _ := testMainWindow(t, "sr-Latn", cfg, paths)

	d := decisionFor(t, m, outDir)
	defer func() { _ = d.session.Close() }()

	buf := captureLog(t)
	m.runBatch(context.Background(), d)
	log := buf.String()

	// The control first: if the run logged nothing at all, the
	// assertions below would be measuring an empty buffer.
	if strings.TrimSpace(log) == "" {
		t.Fatal("the batch logged nothing whatsoever; this guard measures nothing")
	}
	if m.report == nil || m.report.Succeeded != 3 {
		t.Fatalf("the batch did not sign three documents; this guard measures nothing (report %+v)", m.report)
	}

	t.Run("a line says the batch began, with its size and its door", func(t *testing.T) {
		lines := logLinesMatching(log, "batch: begin")
		if len(lines) != 1 {
			t.Fatalf("%d lines say the batch began, want one.\nD58: nothing in 1345 lines said a batch began (D-518).", len(lines))
		}
		for _, field := range []string{"documents=3", "door=", "level="} {
			if !strings.Contains(lines[0], field) {
				t.Errorf("the begin line carries no %s: %s", field, lines[0])
			}
		}
	})

	t.Run("a line says the batch ended, with its outcome", func(t *testing.T) {
		lines := logLinesMatching(log, "batch: end")
		if len(lines) != 1 {
			t.Fatalf("%d lines say the batch ended, want one", len(lines))
		}
		for _, field := range []string{"signed=3", "failed=0", "skipped=0", "achievedLevel=", "outcome="} {
			if !strings.Contains(lines[0], field) {
				t.Errorf("the end line carries no %s: %s", field, lines[0])
			}
		}
	})

	t.Run("a line says what went into the audit chain", func(t *testing.T) {
		if len(logLinesMatching(log, "batch: recorded in the audit chain")) == 0 {
			t.Error("no line mentions the audit chain the program was writing to " +
				"(D-518: `audit` and `chain` appear zero times in a night of 311 signatures)")
		}
	})
}

// TestABatchThatRefusedADocumentNamesTheCodeInTheLog covers what D-505
// found: a batch ended by a refusal appeared in no log line at all, so
// the one fact needed to read an empty or short batch existed only in
// the HTTP response and the audit entry.
//
// The refusal here is a document that is not a PDF, which is a real
// refusal the fixture can actually produce; the code it carries matters
// less than that *a* code reaches bridge.log, which before this it
// never did.
func TestABatchThatRefusedADocumentNamesTheCodeInTheLog(t *testing.T) {
	dir, paths := batchFixtures(t, 2)
	// The second document is not a PDF. Written over a real fixture
	// rather than invented alongside it, so the batch is two documents
	// of which one cannot be signed.
	bad := filepath.Join(dir, "ugovor-1.pdf")
	if err := os.WriteFile(bad, []byte("this is not a PDF"), 0o600); err != nil {
		t.Fatal(err)
	}
	outDir := t.TempDir()

	cfg := config.Default()
	cfg.VisibleStamp = false
	cfg.OutputFolder = outDir
	m, _ := testMainWindow(t, "sr-Latn", cfg, paths)

	d := decisionFor(t, m, outDir)
	defer func() { _ = d.session.Close() }()

	buf := captureLog(t)
	m.runBatch(context.Background(), d)
	log := buf.String()

	if m.report == nil || m.report.Failed == 0 {
		t.Fatalf("no document was refused, so there is no code to read; this guard measures nothing (report %+v)", m.report)
	}

	lines := logLinesMatching(log, "batch: end")
	if len(lines) != 1 {
		t.Fatalf("%d lines say the batch ended, want one", len(lines))
	}
	if !strings.Contains(lines[0], "failed=1") {
		t.Errorf("the end line does not say one document failed: %s", lines[0])
	}
	// The code itself, not just a count. D-505's whole finding is that
	// the reason was nowhere.
	code := string(m.report.Failures[0].Code)
	if code == "" {
		t.Fatal("the report's own failure carries no code; this guard measures nothing")
	}
	if !strings.Contains(lines[0], code) {
		t.Errorf("the end line does not name the refusal code %q, which is the whole of D-505's finding: %s", code, lines[0])
	}
}
