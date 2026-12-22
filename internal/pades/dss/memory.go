package dss

import "sync"

// EndpointMemory remembers, for the lifetime of one batch, which
// revocation endpoints did not answer, so that a responder which timed
// out for document 1 is not asked again for document 100.
//
// Measured (FTEST J-10, and again here): an OCSP responder that accepts
// the request and never answers costs 20 s per document — ocspAttempts
// (2) attempts of ocspTimeout (10 s) — and that cost is paid inside
// every SignDocument, because revocation is collected per document.
// Ten documents against such a responder measured 3m20s; a hundred is
// about 33 minutes of timeouts for work that should take 46 seconds.
// D-076 measured MUP's real responder as dropping connections, which is
// exactly this case. A responder that is unreachable at the network
// level for one document is unreachable for the next one a fraction of
// a second later; asking again buys nothing and costs twenty seconds.
//
// Only failures are remembered. A *successful* response is deliberately
// not cached across documents: D-046's ordering rule stands — revocation
// is collected after the signature exists, so that the response
// postdates the signature — and a response fetched after document 1
// predates document 100's signature. Whether that matters for a
// qualified signature is a question for the owner, not something to
// settle by quietly reusing a response.
//
// The memory is scoped to one batch, never to the process: a new batch
// starts with no assumptions, because a responder that was down five
// minutes ago may be up now. Callers create one per batch and pass it
// through pades.Options.RevocationMemory.
//
// A nil *EndpointMemory is usable and remembers nothing: every endpoint
// is tried every time, which is exactly the behaviour of a caller that
// has not opted in (a single-document signature has nothing to
// remember for).
type EndpointMemory struct {
	mu       sync.Mutex
	dead     map[string]struct{}
	oversize map[string]int64
}

// NewEndpointMemory returns a memory for one batch.
func NewEndpointMemory() *EndpointMemory {
	return &EndpointMemory{dead: make(map[string]struct{}), oversize: make(map[string]int64)}
}

// silent reports whether url has already failed to answer during this
// batch. A nil memory never reports anything as silent.
func (m *EndpointMemory) silent(url string) bool {
	if m == nil {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.dead[url]
	return ok
}

// remember records that url produced no usable answer. A nil memory
// remembers nothing.
//
// "No usable answer" is deliberately narrower than "no evidence
// embedded": an endpoint that answered with something this package then
// declined to embed (an artefact over D-076's size cap) is not
// remembered *here*, because it did answer. It is remembered by
// rememberOversize instead, which keeps the size as well as the
// refusal — see that method for why the distinction is kept rather
// than collapsed (D52).
func (m *EndpointMemory) remember(url string) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.dead[url] = struct{}{}
}

// SilentEndpoints returns how many endpoints this memory has stopped
// asking. It exists for logging and for tests: nothing in the signing
// path branches on it.
func (m *EndpointMemory) SilentEndpoints() int {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.dead)
}

// rememberOversize records that url declared itself larger than the cap,
// and how large. Separate from remember because the two are different
// facts and the report distinguishes them: a silent endpoint produced no
// answer at all, while this one answered and said it was too big.
//
// D52: before this existed, an over-cap endpoint was deliberately not
// remembered, so that Entry.TooLarge and Entry.SkippedBytes would always
// come from an actual fetch rather than from an assumption. The
// objection was right and the cost was wrong — MUP's citizens' CRL is
// about 29.5 MB against a 5 MB cap (measured 2026-12-22: Content-Length
// 29522014), and it was downloaded in full once per document, 311 times
// in one night (D-515), for a list that could never be embedded.
// Keeping the declared **size** alongside the refusal answers the
// objection: a later document's TooLarge is as specific as the first
// one's, because it carries the same number, and the number came from
// the server rather than from a guess.
//
// Only an over-cap *declaration* is remembered, never an over-cap body
// that arrived anyway: a server that declares nothing is still read and
// still capped on what it sends.
func (m *EndpointMemory) rememberOversize(url string, size int64) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.oversize[url] = size
}

// knownOversize reports the size url declared on an earlier document of
// this batch, if it was over the cap then. A nil memory knows nothing.
func (m *EndpointMemory) knownOversize(url string) (int64, bool) {
	if m == nil {
		return 0, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	n, ok := m.oversize[url]
	return n, ok
}

// OversizeEndpoints returns how many endpoints this memory has stopped
// asking because they declared more than the cap. For logging and for
// tests; nothing in the signing path branches on it.
func (m *EndpointMemory) OversizeEndpoints() int {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.oversize)
}
