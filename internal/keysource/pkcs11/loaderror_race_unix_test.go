//go:build linux || (darwin && cgo)

package pkcs11

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"
)

// D51. The loader's words are kept per thread, and Go may move a goroutine
// to another between two calls into C. A module that fails to load while
// the program is busy must still say why, every time: many at once, so
// that a goroutine that can be moved is.
func TestAFailedLoadAlwaysSaysWhyWhileTheProgramIsBusy(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "not-here.so")
	const workers, each = 64, 300
	var mu sync.Mutex
	silent := 0
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range each {
				_, err := openModule(missing)
				var le *LoadError
				if !errors.As(err, &le) || le.Kind != LoadNoFile {
					mu.Lock()
					silent++
					mu.Unlock()
				}
			}
		}()
	}
	wg.Wait()
	if silent > 0 {
		t.Fatalf("%d of %d failed loads lost the loader's reason", silent, workers*each)
	}
}
