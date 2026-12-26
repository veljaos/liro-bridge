package main

import (
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/veljaos/liro-bridge/internal/ui"
)

// askSize is what ask.js says of its page, in the page's own units. They
// are not the window's when the person has enlarged their text: Windows
// enlarges the page inside a window of the same size, so at 225 % a window
// 420 wide is a page 187 wide (D-501).
type askSize struct {
	Width        int `json:"width"`
	Height       int `json:"height"`
	Needed       int `json:"needed"`
	ScreenHeight int `json:"screenHeight"`
}

// screenEdge is what is left of the screen's height for a title bar.
const screenEdge = 48

// fitWindow makes a window that asks about somebody by name as large as
// its page needs, so that the name is on screen whole at any text size
// (D54). width and height are the size it was opened at.
//
// The width first, because it decides the lines and so the height. What
// the screen does not allow is left to the page: ask.css.
func fitWindow(win ui.Window, width, height int) {
	w, h := width, height
	size, err := readAskSize(win)
	for step := 0; step < 6 && err == nil && size.Width > 0 && size.Height > 0; step++ {
		nextW, nextH := w, h
		most := size.ScreenHeight - screenEdge
		switch {
		case step == 0 && size.Width < width-1:
			nextW, nextH = w*width/size.Width, h*width/size.Width
		case size.Needed > size.Height && size.Height < most:
			nextH = (h*min(size.Needed, most) + size.Height - 1) / size.Height
		}
		if nextW <= w && nextH <= h {
			return
		}
		if err = win.Resize(nextW, nextH); err != nil {
			break
		}
		w, h = nextW, nextH
		before := size
		// A resize reaches the page after Resize returns.
		for wait := time.Now().Add(time.Second); time.Now().Before(wait); time.Sleep(15 * time.Millisecond) {
			size, err = readAskSize(win)
			if err != nil || size.Width != before.Width || size.Height != before.Height {
				break
			}
		}
		if size.Width == before.Width && size.Height == before.Height {
			return // as large as this screen lets it be
		}
	}
	if err != nil && !errors.Is(err, ui.ErrWindowClosed) {
		slog.Warn("a window could not be sized to what it says; its page scrolls instead", "error", err)
	}
}

func readAskSize(win ui.Window) (askSize, error) {
	var s askSize
	raw, err := win.Eval("window.liroAskSize ? window.liroAskSize() : '{}'")
	if err != nil {
		return s, err
	}
	var inner string
	if err := json.Unmarshal([]byte(raw), &inner); err != nil {
		return s, err
	}
	return s, json.Unmarshal([]byte(inner), &s)
}
