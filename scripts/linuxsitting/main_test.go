package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheKitGoesOutAndAReadingComesBack(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "start"), []byte("the kit"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := handler(dir, io.Discard)
	ask := func(method, path, body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		return w
	}
	if w := ask(http.MethodGet, "/start", ""); w.Body.String() != "the kit" {
		t.Errorf("GET /start: %d %q", w.Code, w.Body)
	}
	if w := ask(http.MethodPut, "/readings/ubuntu-wayland.txt", "held"); w.Code != http.StatusNoContent {
		t.Errorf("PUT: %d", w.Code)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "readings", "ubuntu-wayland.txt")); err != nil || string(b) != "held" {
		t.Errorf("the reading: %q, %v", b, err)
	}
	for _, name := range []string{"start", "..%2fstart.txt", ".x.txt", "a.sh"} {
		if w := ask(http.MethodPut, "/readings/"+name, "x"); w.Code != http.StatusBadRequest {
			t.Errorf("PUT %s: %d", name, w.Code)
		}
	}
}
