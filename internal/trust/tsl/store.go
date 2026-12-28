package tsl

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// DefaultURL is the Ministry's own publication endpoint for the Trusted
// List. F1 §4.8 requires this to be configurable; this constant is only
// the default a caller may use.
const DefaultURL = "https://www.mit.gov.rs/TrustedList/TSL-RS.xml"

// RefreshInterval is how often Run refreshes the list once started, per
// F1 §4.8 ("every 24 hours").
const RefreshInterval = 24 * time.Hour

// SourceKind identifies where the currently active List came from.
type SourceKind int

const (
	SourceEmbedded SourceKind = iota
	SourceCache
	SourceNetwork
)

func (k SourceKind) String() string {
	switch k {
	case SourceEmbedded:
		return "embedded"
	case SourceCache:
		return "cache"
	case SourceNetwork:
		return "network"
	default:
		return "unknown"
	}
}

// Provenance describes where the list currently in use came from and how
// old it is.
type Provenance struct {
	Source    SourceKind
	IssuedAt  time.Time
	FetchedAt time.Time
	Sequence  int

	// NextUpdate is the day the list in use was to be replaced by.
	NextUpdate time.Time

	// Refused is true when the last refresh got a list and would not take
	// it. A network that did not answer is not a refusal.
	Refused bool
}

// Outdated reports whether the list in use can no longer be relied on to
// know the newest issuers: a newer one was refused, or its own date has
// passed. The list still answers for everything it knows, and nothing
// about signing depends on it.
func (p Provenance) Outdated(now time.Time) bool {
	return p.Refused || (!p.NextUpdate.IsZero() && now.After(p.NextUpdate))
}

// Store holds the current Trusted List and keeps it fresh.
type Store interface {
	// Current returns the list in use, its issue date, and where it came
	// from. It never returns an error for a stale list — staleness is
	// reported, not treated as failure.
	Current(ctx context.Context) (*List, Provenance, error)

	// Refresh attempts to fetch a newer list. Failure is logged and
	// returned, but leaves the existing list in place.
	Refresh(ctx context.Context) error
}

// ErrRollback means a fetched list's sequence number is lower than the
// one currently in use — a rollback attempt (F1 §4.8) — and was
// rejected.
var ErrRollback = errors.New("trusted list sequence number went backwards")

// Fetcher retrieves the raw Trusted List XML from a URL. The default,
// HTTPFetcher, uses net/http; tests supply a fake so Store's rollback,
// caching and failure-handling logic never depends on the network.
type Fetcher func(ctx context.Context, url string) ([]byte, error)

// HTTPFetcher is the production Fetcher.
func HTTPFetcher(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetching trusted list: unexpected status %s", resp.Status)
	}
	// The published list is under 1 MB; refuse anything wildly larger
	// rather than reading an unbounded body from a network endpoint.
	const maxSize = 32 << 20
	return io.ReadAll(io.LimitReader(resp.Body, maxSize))
}

// FileStore is the Store implementation used by the agent: it starts
// from an embedded seed, persists fetched lists to a local cache file,
// and never fails closed just because the network is unavailable
// (F1 §4.8; SPEC §11.1).
type FileStore struct {
	url       string
	cachePath string
	fetch     Fetcher
	now       func() time.Time

	// mu guards current and provenance, which Refresh replaces and
	// Current reads. A FileStore may be shared by a background refresh
	// goroutine (Run) and a caller reading Current concurrently.
	mu         sync.Mutex
	current    *List
	currentRaw []byte
	provenance Provenance
}

// NewFileStore constructs a FileStore. cachePath is where the last
// successfully fetched list is persisted; the caller decides where that
// is (internal/platform, not this package — SPEC §4.2 rule 3 keeps
// internal/trust free of any internal/ dependency). fetch is normally
// HTTPFetcher; tests pass a fake.
//
// Construction loads the best list already available: the on-disk cache
// if it is present, verifiable and at least as new as the embedded seed,
// otherwise the embedded seed itself. This never touches the network.
func NewFileStore(cachePath, url string, fetch Fetcher) (*FileStore, error) {
	s := &FileStore{
		url:       url,
		cachePath: cachePath,
		fetch:     fetch,
		now:       time.Now,
	}

	seedList, err := accept(nil, nil, seedXML, time.Time{})
	if err != nil {
		// The embedded seed is checked at build time (TestVerifyBundledSeedSucceeds);
		// reaching this in production would mean the binary itself is broken.
		return nil, fmt.Errorf("tsl: embedded seed failed verification: %w", err)
	}

	if raw, mtime, err := readCache(cachePath); err == nil {
		list, perr := accept(nil, nil, raw, time.Time{})
		if perr != nil {
			list, perr = accept(proven(cachePath), nil, raw, time.Time{})
		}
		switch {
		case perr != nil:
			slog.Warn("tsl: cached list failed verification, falling back to embedded seed", "error", perr)
		case list.Sequence < seedList.Sequence:
			// A program newer than its cache: the list it brought is the
			// one to use.
		default:
			s.use(list, raw, Provenance{Source: SourceCache, FetchedAt: mtime})
			return s, nil
		}
	}
	s.use(seedList, seedXML, Provenance{Source: SourceEmbedded})
	return s, nil
}

// use puts an accepted list in place. p says where it came from; the rest
// of the provenance is the list's own.
func (s *FileStore) use(list *List, raw []byte, p Provenance) {
	p.IssuedAt, p.Sequence, p.NextUpdate = list.IssuedAt, list.Sequence, list.NextUpdate
	s.mu.Lock()
	defer s.mu.Unlock()
	s.current, s.currentRaw, s.provenance = list, raw, p
}

// refused records that a list arrived and was not taken.
func (s *FileStore) refused() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.provenance.Refused = true
}

func readCache(path string) ([]byte, time.Time, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, time.Time{}, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, time.Time{}, err
	}
	return b, info.ModTime(), nil
}

// Current implements Store.
func (s *FileStore) Current(_ context.Context) (*List, Provenance, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current, s.provenance, nil
}

// Refresh implements Store. A fetch or verification failure, or a
// rollback attempt, is logged and returned, but never replaces the list
// already in use (F1 §4.8: "network failure is never fatal").
func (s *FileStore) Refresh(ctx context.Context) error {
	now := s.now()
	defer func() {
		s.mu.Lock()
		next, sequence := s.provenance.NextUpdate, s.provenance.Sequence
		s.mu.Unlock()
		if !next.IsZero() && now.After(next) {
			slog.Warn("tsl: the list in use is past its next-update date; signing is not affected",
				"sequence", sequence, "nextUpdate", next.Format(time.RFC3339))
		}
	}()

	raw, err := s.fetch(ctx, s.url)
	if err != nil {
		slog.Warn("tsl: refresh failed, keeping current list", "error", err)
		return fmt.Errorf("fetching trusted list: %w", err)
	}

	s.mu.Lock()
	current, currentRaw := s.current, s.currentRaw
	s.mu.Unlock()
	currentSeq := current.Sequence

	list, err := accept(current, nil, raw, now)
	var eu *euList
	if err != nil {
		if eu = s.askEU(ctx, current, raw, now); eu != nil {
			list, err = accept(current, eu, raw, now)
		}
	}
	if err != nil {
		s.refused()
		slog.Warn("tsl: fetched list failed verification, keeping current list", "error", err)
		return err
	}

	if list.Sequence < currentSeq {
		s.refused()
		slog.Warn("tsl: fetched list has a lower sequence number than the current one, rejecting as a rollback",
			"fetchedSequence", list.Sequence, "currentSequence", currentSeq)
		return fmt.Errorf("%w: fetched %d, have %d", ErrRollback, list.Sequence, currentSeq)
	}

	if !PinnedSigners[list.signer] && list.signer != current.signer {
		if eu != nil {
			slog.Info("tsl: the list is signed by a certificate the EU's list names for Serbia",
				"signer", list.signer, "sequence", list.Sequence, "euList", eu.sequence)
			if err := writeCacheAtomically(euProof(s.cachePath, list.Sequence), eu.raw); err != nil {
				slog.Warn("tsl: could not keep the EU list that proves the new signer", "error", err)
			}
		} else {
			slog.Info("tsl: the list is signed by a certificate the list before it announced",
				"signer", list.signer, "sequence", list.Sequence, "announcedBy", currentSeq)
		}
		if err := keepProof(s.cachePath, map[int][]byte{currentSeq: currentRaw, list.Sequence: raw}); err != nil {
			slog.Warn("tsl: could not keep the lists that prove the new signer", "error", err)
		}
	}

	if err := writeCacheAtomically(s.cachePath, raw); err != nil {
		// The fetch and verification succeeded; a cache-write failure
		// (e.g. read-only disk) should not discard a perfectly good,
		// freshly verified list from this run's memory.
		slog.Warn("tsl: failed to persist refreshed list to cache", "error", err)
	}

	s.use(list, raw, Provenance{Source: SourceNetwork, FetchedAt: now})
	return nil
}

// askEU gets the EU's list, when there is something to ask it: raw is a
// Serbian list newer than the one in use, whole and properly signed, whose
// signer is known neither here nor to the list in use. It returns nil where
// there is not, and where the answer is no list that verifies.
func (s *FileStore) askEU(ctx context.Context, current *List, raw []byte, now time.Time) *euList {
	signer, err := SignerCertificate(raw)
	if err != nil {
		return nil
	}
	fp := fingerprint(signer.Raw)
	if PinnedSigners[fp] || current.names(fp) || len(current.EUSigners) == 0 {
		return nil
	}
	if list, err := Parse(raw); err != nil || list.Sequence <= current.Sequence {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, euListTimeout)
	defer cancel()
	euRaw, err := s.fetch(ctx, EUListURL)
	if err != nil {
		slog.Warn("tsl: the list has a new signer, and the EU's list could not be asked about it", "signer", fp, "error", err)
		return nil
	}
	eu, err := current.readEUList(euRaw, now)
	if err != nil {
		slog.Warn("tsl: the list has a new signer, and the EU's list proves nothing about it", "signer", fp, "error", err)
		return nil
	}
	if !eu.names(fp) {
		slog.Warn("tsl: the list has a new signer, and the EU's list does not name it for Serbia", "signer", fp, "euList", eu.sequence)
	}
	return eu
}

// writeCacheAtomically writes data to path via a temp file plus rename,
// so a crash mid-write never leaves a truncated cache (same pattern as
// internal/config.Save, applied independently here since this package
// may not depend on internal/config).
func writeCacheAtomically(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tsl-cache-*.xml.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }() // no-op once the rename below succeeds

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

// Run refreshes immediately, then again every interval, until ctx is
// done. Callers that want the "at startup and every 24 hours" behaviour
// of F1 §4.8 run this in a goroutine with interval set to
// RefreshInterval; tests use a short interval instead of waiting a day.
func (s *FileStore) Run(ctx context.Context, interval time.Duration) {
	if err := s.Refresh(ctx); err != nil {
		slog.Warn("tsl: startup refresh failed", "error", err)
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.Refresh(ctx); err != nil {
				slog.Warn("tsl: scheduled refresh failed", "error", err)
			}
		}
	}
}
