package main

import (
	"fmt"
	"image/png"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	"github.com/veljaos/liro-bridge/internal/pades/render"
	"github.com/veljaos/liro-bridge/internal/platform"
)

// newPreviewDir makes the directory one window's page images live in.
// They are pictures of a document being signed, so whoever makes it
// removes it when the window closes; what a crash leaves behind is swept
// at the next start (previews.go).
//
// CacheDir rather than ConfigDir: on Linux those are two different
// directories, and the one a backup or a sync tool is pointed at is not
// where a person's contract should be rendered (D-348).
func newPreviewDir() (string, error) {
	cache := platform.CacheDir(runtime.GOOS, platform.OSEnv)
	if err := os.MkdirAll(cache, 0o700); err != nil {
		return "", fmt.Errorf("making the cache directory for the page images: %w", err)
	}
	dir, err := os.MkdirTemp(cache, "preview-")
	if err != nil {
		return "", fmt.Errorf("making a directory for the page images: %w", err)
	}
	return dir, nil
}

// pageImages is one document drawn page by page into its own directory,
// for the two windows that show one: where the stamp goes, and what is
// being approved. It is used from one goroutine at a time.
type pageImages struct {
	doc     *render.Document
	scratch string

	// notes adds up what the renderer could not draw, for the log.
	notes map[string]int
	// incomplete says which pages' pictures may lack something.
	incomplete map[int]bool

	// rendered maps "page@scale" to the file name already written.
	// Everything at a different scale is thrown away when the scale
	// changes, which is what F6b §6 asks for: an image at the wrong
	// zoom is not worth the disk it sits on.
	rendered  map[string]string
	lastScale float64
}

func newPageImages(doc *render.Document, scratch string) pageImages {
	return pageImages{
		doc: doc, scratch: scratch,
		notes: map[string]int{}, incomplete: map[int]bool{}, rendered: map[string]string{},
	}
}

// render draws one page to a PNG in the scratch directory, unless it is
// already there.
func (s *pageImages) render(page int, scale float64) (string, error) {
	if scale != s.lastScale {
		// A different zoom means every cached image is the wrong size.
		for _, name := range s.rendered {
			_ = os.Remove(filepath.Join(s.scratch, name))
		}
		s.rendered = map[string]string{}
		s.lastScale = scale
	}
	key := fmt.Sprintf("%d@%s", page, strconv.FormatFloat(scale, 'f', 4, 64))
	if name, ok := s.rendered[key]; ok {
		return name, nil
	}

	started := time.Now()
	res, err := s.doc.RenderPage(page, scale)
	if err != nil {
		return "", err
	}
	for k, v := range res.Notes {
		s.notes[k] += v
	}
	s.incomplete[page] = res.Incomplete()
	name := fmt.Sprintf("p%d-%s.png", page, strconv.FormatFloat(scale, 'f', 4, 64))
	f, err := os.Create(filepath.Join(s.scratch, name))
	if err != nil {
		return "", err
	}
	// The window is waiting for this image, so speed is what matters
	// rather than the last few percent of compression: a page is mostly
	// white, which the fast setting still packs down well.
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(f, res.Image); err != nil {
		_ = f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	s.rendered[key] = name
	slog.Debug("preview: page rendered",
		"page", page, "scale", scale,
		"pixels", res.Image.Bounds().Dx()*res.Image.Bounds().Dy(),
		"ms", time.Since(started).Milliseconds())
	return name, nil
}

// prefetch draws the page either side of the one on screen, so turning
// a page is immediate. F6b §2.1: the current page and at most one
// either side — a two-hundred-page document costs three renders, not
// two hundred.
func (s *pageImages) prefetch(page int, scale float64) {
	for _, p := range []int{page - 1, page + 1} {
		if p < 1 || p > s.doc.PageCount() {
			continue
		}
		if _, err := s.render(p, scale); err != nil {
			slog.Debug("preview: could not pre-render a neighbouring page", "page", p, "error", err)
		}
	}
}
