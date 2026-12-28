//go:build windows

package main

import (
	"testing"

	"github.com/veljaos/liro-bridge/internal/ui"
)

func openAsk(t *testing.T, a askCase) ui.Window {
	t.Helper()
	win, err := ui.NewWindow(ui.Options{Title: "test", Width: a.width, Height: a.height, Assets: assetsFS, VirtualHost: liroVirtualHost, StartPage: a.page})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = win.Close() })
	return win
}
