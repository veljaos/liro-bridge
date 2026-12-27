//go:build linux

package ui

import (
	"log/slog"
	"os"

	"github.com/diamondburned/gotk4/pkg/gdk/v4"
)

// Which display server this program's windows are on, and the request that
// in a Wayland session it is Wayland and nothing else (SPEC §6.5.2, D-540).
//
// Under X11 any program of the same user can press Approve and read what
// is typed. A Wayland session usually has an X server beside it, and GTK
// falls back to it by itself when the compositor does not answer, so
// without this a person who chose Wayland could get the weaker window and
// nothing would say so.

// requiredBackend is the GDK backend to insist on, or "" to let GTK
// choose.
//
// The session's own type decides where it is stated. In a session that
// says x11, a WAYLAND_DISPLAY left behind by an earlier login must not
// leave the person with no window at all.
func requiredBackend(getenv func(string) string) string {
	switch getenv("XDG_SESSION_TYPE") {
	case "wayland":
		return DisplayWayland
	case "x11":
		return ""
	}
	if getenv("WAYLAND_DISPLAY") != "" || getenv("WAYLAND_SOCKET") != "" {
		return DisplayWayland
	}
	return ""
}

// requireSessionBackend must run before GTK starts. GDK_BACKEND cannot
// widen what it allows: GDK takes from that variable only the backends
// the program has allowed.
func requireSessionBackend() {
	if b := requiredBackend(os.Getenv); b != "" {
		gdk.SetAllowedBackends(b)
	}
}

// displayServerName turns GDK's own type for the open display into the
// name that is logged and recorded. A type not known here is recorded as
// it is, rather than as either of the two.
func displayServerName(gdkType string) string {
	switch gdkType {
	case "GdkWaylandDisplay":
		return DisplayWayland
	case "GdkX11Display":
		return DisplayX11
	case "":
		return DisplayNone
	}
	return gdkType
}

// readDisplayServer is called once, on the UI thread, after GTK started.
func readDisplayServer() string {
	name := DisplayNone
	if d := gdk.DisplayGetDefault(); d != nil {
		name = displayServerName(d.TypeFromInstance().Name())
	}
	if name == DisplayWayland {
		slog.Info("ui: windows open on this display server", "displayServer", name)
	} else {
		slog.Warn("ui: windows open on this display server, where other programs of this user can press their buttons", "displayServer", name)
	}
	return name
}

func displayServer() string {
	if err := theUIThread.start(); err != nil {
		return DisplayNone
	}
	return theUIThread.displayServer
}
