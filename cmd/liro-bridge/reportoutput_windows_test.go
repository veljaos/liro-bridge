//go:build windows

package main

// D56: the report told a person where a document went when nothing was
// written. On a batch that signed nothing it still drew its output row
// — "Sačuvano u — vraćeno aplikaciji koja je tražila" above "Nivo
// potpisa — —" — under the heading "0 potpisano · 1 neuspešno"
// (D-505, read off the screen by the owner). The level row below it was
// already conditional, so the two sat side by side disagreeing.
//
// These guards drive the real payload builder, postReport's own map, for
// both doors: a local batch and a protocol batch.

import (
	"testing"

	"github.com/veljaos/liro-bridge/internal/config"
	"github.com/veljaos/liro-bridge/internal/jobs"
)

// reportWindow builds the window in the state postReport is called in,
// through the product's own constructors: newMainWindow for a person's
// own batch, newProtocolWindow for one that arrived over the protocol.
// Both doors are driven, because D56's row serves both and reads
// differently in each.
func reportWindow(t *testing.T, remote bool) *mainWindow {
	t.Helper()
	if remote {
		return protocolWindowWith(t, config.Default(), digestRequest(1, "AABBCCDD"))
	}
	m := newMainWindow(config.Default(), "sr-Latn")
	m.win = &recordingWindow{}
	return m
}

// reportPayloadFor runs the window's real report builder and returns the
// payload the page would be sent.
func reportPayloadFor(t *testing.T, r jobs.Report, remote bool) map[string]any {
	t.Helper()
	m := reportWindow(t, remote)
	m.postReport(r)
	w, ok := m.win.(*recordingWindow)
	if !ok {
		t.Fatal("the window is not a recordingWindow")
	}
	reports := w.posted("report")
	if len(reports) != 1 {
		t.Fatalf("%d report payloads, want one; this guard measures nothing", len(reports))
	}
	return reports[0]
}

// TestAReportThatSignedNothingNamesNoDestination is D56's guard. Red
// before the fix on both doors.
func TestAReportThatSignedNothingNamesNoDestination(t *testing.T) {
	cases := []struct {
		name   string
		report jobs.Report
		remote bool
	}{
		{
			name:   "a protocol batch refused LEVEL_NOT_REACHED",
			report: jobs.Report{Succeeded: 0, Failed: 1},
			remote: true,
		},
		{
			name:   "a local batch where every document failed",
			report: jobs.Report{Succeeded: 0, Failed: 3, OutputDir: `C:\Users\somebody\Documents`},
		},
		{
			name:   "a local batch with no output folder and nothing signed",
			report: jobs.Report{Succeeded: 0, Failed: 1},
		},
		{
			name:   "a batch stopped before it signed anything",
			report: jobs.Report{Succeeded: 0, Failed: 0, Stopped: true},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := reportPayloadFor(t, tc.report, tc.remote)

			hidden, _ := p["outputHidden"].(bool)
			if !hidden {
				t.Errorf("the output row is shown for a batch that signed nothing: outputText = %q. "+
					"A person is told where a thing went that does not exist (D56).", p["outputText"])
			}
			if canOpen, _ := p["canOpenOutput"].(bool); canOpen {
				t.Error("the report offers to open an output folder for a batch that wrote nothing")
			}
		})
	}
}

// TestAReportThatSignedSomethingStillNamesItsDestination is the
// control. Without it the guard above would pass on a report that had
// stopped naming a destination at all.
func TestAReportThatSignedSomethingStillNamesItsDestination(t *testing.T) {
	cases := []struct {
		name       string
		report     jobs.Report
		remote     bool
		wantKey    string
		wantCanOpn bool
	}{
		{
			name:    "a protocol batch that signed one document",
			report:  jobs.Report{Succeeded: 1},
			remote:  true,
			wantKey: "main.report_output_returned",
		},
		{
			name:       "a local batch with an output folder",
			report:     jobs.Report{Succeeded: 2, OutputDir: `C:\Users\somebody\Documents`},
			wantCanOpn: true,
		},
		{
			name:    "a local batch with no folder, writing beside each input",
			report:  jobs.Report{Succeeded: 2},
			wantKey: "main.report_output_various",
		},
		{
			name:    "a partly failed batch that still signed one",
			report:  jobs.Report{Succeeded: 1, Failed: 4},
			wantKey: "main.report_output_various",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := reportWindow(t, tc.remote)
			p := reportPayloadFor(t, tc.report, tc.remote)

			if hidden, _ := p["outputHidden"].(bool); hidden {
				t.Fatal("the output row is hidden for a batch that did sign something")
			}
			got, _ := p["outputText"].(string)
			switch {
			case tc.wantKey != "":
				if want := m.c.T(tc.wantKey); got != want {
					t.Errorf("outputText = %q, want %q", got, want)
				}
			default:
				if got != tc.report.OutputDir {
					t.Errorf("outputText = %q, want the folder %q", got, tc.report.OutputDir)
				}
			}
			if canOpen, _ := p["canOpenOutput"].(bool); canOpen != tc.wantCanOpn {
				t.Errorf("canOpenOutput = %v, want %v", canOpen, tc.wantCanOpn)
			}
		})
	}
}
