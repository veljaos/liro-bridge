package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func releaseOf(names ...[2]string) Manifest {
	var as []Artefact
	for _, n := range names {
		kind := KindMSI
		if strings.HasSuffix(n[0], ".exe") {
			kind = KindEXE
		}
		as = append(as, Artefact{Name: n[0], Kind: kind, Scope: n[1], SHA256: strings.Repeat("ab", 32), Size: 4_000_000})
	}
	return testManifest("1.2.3", as...)
}

const (
	userMSI    = "liro-bridge-1.2.3-x64.msi"
	machineMSI = "liro-bridge-1.2.3-x64-per-machine.msi"
	plainEXE   = "liro-bridge-1.2.3-x64.exe"
)

// The agent takes the package that matches how it was installed, by what
// the package says and not by where it stands in the list (D63).
func TestTheAgentTakesThePackageForItsOwnInstallation(t *testing.T) {
	for _, order := range [][][2]string{
		{{userMSI, ScopePerUser}, {machineMSI, ScopePerMachine}, {plainEXE, ""}},
		{{plainEXE, ""}, {machineMSI, ScopePerMachine}, {userMSI, ScopePerUser}},
	} {
		m := releaseOf(order...)
		for scope, want := range map[string]string{ScopePerUser: userMSI, ScopePerMachine: machineMSI} {
			if got, ok := m.Installer(scope); !ok || got.Name != want {
				t.Errorf("%s: took %q (%v), want %q", scope, got.Name, ok, want)
			}
		}
	}

	// A release that does not say is one the agent does not guess about:
	// guessing is what installed the wrong one.
	silent := releaseOf([2]string{machineMSI, ""}, [2]string{userMSI, ""})
	if got, ok := silent.Installer(ScopePerUser); ok {
		t.Errorf("took %q from a release that does not say which package is which", got.Name)
	}
	if got, ok := releaseOf([2]string{userMSI, ScopePerUser}).Installer(ScopePerMachine); ok {
		t.Errorf("a per-machine installation was given %q", got.Name)
	}
}

// Every agent up to 0.9.3 takes the first msi in the list, whatever it is.
// The release is what has to be right for them, so the build refuses one
// that is not.
func TestAReleaseIsRefusedUnlessAnOldAgentWouldTakeThePerUserPackage(t *testing.T) {
	if err := CheckInstallers(releaseOf([2]string{userMSI, ScopePerUser}, [2]string{machineMSI, ScopePerMachine}, [2]string{plainEXE, ""})); err != nil {
		t.Errorf("the right release was refused: %v", err)
	}
	for why, m := range map[string]Manifest{
		"per-machine first":       releaseOf([2]string{machineMSI, ScopePerMachine}, [2]string{userMSI, ScopePerUser}),
		"no per-user package":     releaseOf([2]string{machineMSI, ScopePerMachine}),
		"no per-machine package":  releaseOf([2]string{userMSI, ScopePerUser}),
		"no installer at all":     releaseOf([2]string{plainEXE, ""}),
		"a package without scope": releaseOf([2]string{userMSI, ScopePerUser}, [2]string{machineMSI, ""}),
		"scopes the wrong way":    releaseOf([2]string{machineMSI, ScopePerUser}, [2]string{userMSI, ScopePerMachine}),
		"two for one person":      releaseOf([2]string{userMSI, ScopePerUser}, [2]string{"other-x64.msi", ScopePerUser}, [2]string{machineMSI, ScopePerMachine}),
		"an exe with a scope":     releaseOf([2]string{userMSI, ScopePerUser}, [2]string{machineMSI, ScopePerMachine}, [2]string{plainEXE, ScopePerUser}),
	} {
		if err := CheckInstallers(m); err == nil {
			t.Errorf("%s: accepted", why)
		}
	}
}

// The check's twenty seconds are for a file of a few hundred bytes. The
// installer is megabytes, and on a slow connection it was cut off and
// reported as a failed update (D-528).
func TestADownloadIsNotHeldToTheChecksOwnTimeout(t *testing.T) {
	body := []byte(strings.Repeat("x", 4096))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body[:100])
		w.(http.Flusher).Flush()
		select {
		case <-time.After(400 * time.Millisecond):
		case <-r.Context().Done():
			return
		}
		_, _ = w.Write(body[100:])
	}))
	defer srv.Close()
	client := srv.Client()
	client.Timeout = 100 * time.Millisecond
	c := NewChecker(client)
	c.downloadBase = srv.URL + "/"
	sum := sha256.Sum256(body)
	a := Artefact{Name: userMSI, Kind: KindMSI, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(body))}

	if _, err := c.Download(context.Background(), testManifest("1.2.3", a), a); err != nil {
		t.Fatalf("a download slower than a check was cut off: %v", err)
	}
	// The caller's own limit still holds, and the check keeps its own.
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := c.Download(ctx, testManifest("1.2.3", a), a); err == nil {
		t.Error("a download went past the time its caller gave it")
	}
	if client.Timeout != 100*time.Millisecond {
		t.Error("the check's own timeout was changed")
	}
}
