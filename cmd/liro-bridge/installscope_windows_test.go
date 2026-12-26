//go:build windows

package main

import (
	"os"
	"strings"
	"testing"

	"github.com/veljaos/liro-bridge/internal/update"
)

func TestWhoThisCopyWasInstalledFor(t *testing.T) {
	const home = `C:\Users\ana`
	for _, tc := range []struct {
		why, exe string
		marked   bool
		want     string
	}{
		{"the per-user package", `C:\Users\ana\AppData\Local\Programs\Liro Bridge\liro-bridge.exe`, false, update.ScopePerUser},
		{"the per-machine package", `C:\Program Files\Liro Bridge\liro-bridge.exe`, true, update.ScopePerMachine},
		{"both, and this is the person's own", `c:\users\ANA\AppData\Local\Programs\Liro Bridge\liro-bridge.exe`, true, update.ScopePerUser},
		{"the plain EXE, nothing installed", `D:\alati\liro-bridge.exe`, false, update.ScopePerUser},
		{"another person's folder is not this one's", `C:\Users\anabela\liro-bridge.exe`, true, update.ScopePerMachine},
	} {
		if got := scopeOf(tc.exe, home, tc.marked); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.why, got, tc.want)
		}
	}
}

// The mark this reads and the package's own refusal are the same registry
// value the per-machine package writes. If the installer renames it, both
// stop working and nothing else says so.
func TestTheInstallerWritesAndReadsTheMarkTheAgentReads(t *testing.T) {
	b, err := os.ReadFile("../../build/msi/liro-bridge.wxs")
	if err != nil {
		t.Fatal(err)
	}
	wxs := strings.Join(strings.Fields(string(b)), " ")
	for _, want := range []string{
		`<RegistryValue Root="$(var.RegRoot)" Key="Software\Liro\Bridge" Name="InstalledFolder"`,
		`<RegistrySearch Id="LiroPerMachineInstalled" Root="HKLM" Key="Software\Liro\Bridge" Name="InstalledFolder" Type="raw" Win64="yes" />`,
		`<![CDATA[Installed OR NOT LIROPERMACHINE]]>`,
	} {
		if !strings.Contains(wxs, want) {
			t.Errorf("the installer no longer has %s", want)
		}
	}
}
