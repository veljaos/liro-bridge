package ui

// The display servers DisplayServer names.
const (
	DisplayWayland = "wayland"
	DisplayX11     = "x11"
	// DisplayNone is Linux with no display to open a window on.
	DisplayNone = "none"
)

// DisplayServer is the display server this program's windows are on, on
// Linux, and empty everywhere else, where there is one and it is not a
// question. It starts the UI thread if nothing has yet.
func DisplayServer() string { return displayServer() }
