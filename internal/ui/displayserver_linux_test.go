//go:build linux

package ui

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestTheSessionDecidesWhichBackendIsRequired(t *testing.T) {
	for _, tc := range []struct{ session, wayland, socket, want string }{
		{"wayland", "wayland-0", "", DisplayWayland},
		{"wayland", "", "", DisplayWayland}, // the socket is missing: no window, not an X11 one
		{"", "wayland-0", "", DisplayWayland},
		{"tty", "wayland-0", "", DisplayWayland},
		{"", "", "7", DisplayWayland},
		{"x11", "", "", ""},
		{"x11", "wayland-0", "", ""}, // left over from an earlier login
		{"", "", "", ""},
	} {
		env := map[string]string{"XDG_SESSION_TYPE": tc.session, "WAYLAND_DISPLAY": tc.wayland, "WAYLAND_SOCKET": tc.socket}
		if got := requiredBackend(func(k string) string { return env[k] }); got != tc.want {
			t.Errorf("%+v: required %q", tc, got)
		}
	}
}

func TestADisplayIsNamedForWhatItIs(t *testing.T) {
	for in, want := range map[string]string{
		"GdkWaylandDisplay": DisplayWayland, "GdkX11Display": DisplayX11, "": DisplayNone, "GdkBroadwayDisplay": "GdkBroadwayDisplay",
	} {
		if got := displayServerName(in); got != want {
			t.Errorf("%q is named %q, want %q", in, got, want)
		}
	}
}

const askDisplayServer = "LIRO_TEST_ASK_DISPLAY_SERVER"

// TestAskDisplayServer is not a test of its own: it is the child the two
// below start, because one process can start GTK once.
func TestAskDisplayServer(t *testing.T) {
	if os.Getenv(askDisplayServer) == "" {
		t.Skip("the child of the tests beside it")
	}
	t.Logf("ANSWER=%s", DisplayServer())
}

func displayServerOfAChild(t *testing.T, env ...string) string {
	t.Helper()
	cmd := exec.Command(os.Args[0], "-test.run=^TestAskDisplayServer$", "-test.v")
	for _, kv := range os.Environ() {
		switch name, _, _ := strings.Cut(kv, "="); name {
		case "XDG_SESSION_TYPE", "WAYLAND_DISPLAY", "WAYLAND_SOCKET", "GDK_BACKEND":
		default:
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, append(env, askDisplayServer+"=1")...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the child: %v\n%s", err, out)
	}
	_, after, ok := strings.Cut(string(out), "ANSWER=")
	if !ok {
		t.Fatalf("the child did not answer:\n%s", out)
	}
	return strings.Fields(after)[0]
}

// The X server is there and answers, and a Wayland session whose
// compositor does not is left without a window rather than given one on
// it. GDK_BACKEND does not get round that.
func TestAWaylandSessionNeverFallsBackToX11(t *testing.T) {
	if os.Getenv("DISPLAY") == "" {
		t.Skip("no X server to fall back to")
	}
	if got := displayServerOfAChild(t, "XDG_SESSION_TYPE=x11"); got != DisplayX11 {
		t.Fatalf("the control: an Xorg session's windows are on %q", got)
	}
	for _, env := range [][]string{
		{"XDG_SESSION_TYPE=wayland", "WAYLAND_DISPLAY=liro-no-such-socket"},
		{"XDG_SESSION_TYPE=wayland"},
		{"WAYLAND_DISPLAY=liro-no-such-socket"},
		{"XDG_SESSION_TYPE=wayland", "WAYLAND_DISPLAY=liro-no-such-socket", "GDK_BACKEND=x11"},
	} {
		if got := displayServerOfAChild(t, env...); got != DisplayNone {
			t.Errorf("%v: a window would open on %q", env, got)
		}
	}
}

// And where the compositor answers, the windows are on it.
func TestAWaylandSessionGetsWayland(t *testing.T) {
	w := os.Getenv("LIRO_TEST_WAYLAND_DISPLAY")
	if w == "" {
		t.Skip("LIRO_TEST_WAYLAND_DISPLAY names no compositor")
	}
	if got := displayServerOfAChild(t, "XDG_SESSION_TYPE=wayland", "WAYLAND_DISPLAY="+w); got != DisplayWayland {
		t.Errorf("a Wayland session's windows are on %q", got)
	}
}
