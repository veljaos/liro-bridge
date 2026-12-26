package jobs

import (
	"testing"

	"github.com/veljaos/liro-bridge/internal/pades/verify"
)

// One document stamped by an authority nobody listed is said, however many
// others were stamped by one that is.
func TestABatchIsAsTrustedAsItsLeastTrustedTimestamp(t *testing.T) {
	q, n, u := string(verify.TimestampQualified), string(verify.TimestampNotQualified), string(verify.TimestampUnchecked)
	for _, tc := range []struct{ a, b, want string }{
		{"", "", ""}, {"", q, q}, {q, "", q}, {q, u, u}, {u, q, u}, {u, n, n}, {n, q, n}, {q, n, n}, {q, "something new", "something new"},
	} {
		if got := leastTrusted(tc.a, tc.b); got != tc.want {
			t.Errorf("%q with %q gives %q, want %q", tc.a, tc.b, got, tc.want)
		}
	}
}
