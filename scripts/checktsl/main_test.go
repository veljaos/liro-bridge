package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The real bundled list, on days that make each answer.
func TestCheck(t *testing.T) {
	list, err := os.ReadFile("../../internal/trust/tsl/seed/TSL-RS.xml")
	if err != nil {
		t.Fatal(err)
	}
	at := func(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }
	for name, tc := range map[string]struct {
		body []byte
		err  error
		now  time.Time
		want []string
	}{
		"good":                       {list, nil, at(2027, 1, 1), nil},
		"no network":                 {nil, errors.New("no route"), at(2027, 1, 1), []string{"could not be downloaded"}},
		"refused":                    {[]byte(strings.Replace(string(list), ">38<", ">39<", 1)), nil, at(2027, 1, 1), []string{"refuse the list"}},
		"past its date":              {list, nil, at(2027, 6, 22), []string{"past its own next-update date"}},
		"61 days before it expires":  {list, nil, at(2029, 10, 15), []string{"next-update"}},
		"59 days before it expires":  {list, nil, at(2029, 10, 18), []string{"next-update", "expires on 2029-12-16"}},
		"a page instead of the list": {[]byte("<html>maintenance</html>"), nil, at(2027, 1, 1), []string{"refuse the list"}},
	} {
		t.Run(name, func(t *testing.T) {
			var raw []byte
			fetch := func(context.Context, string) ([]byte, error) { raw = tc.body; return tc.body, tc.err }
			got := check(filepath.Join(t.TempDir(), "c.xml"), fetch, &raw, tc.now)
			if len(got) != len(tc.want) {
				t.Fatalf("problems %q, want %d", got, len(tc.want))
			}
			for i, w := range tc.want {
				if !strings.Contains(got[i], w) {
					t.Errorf("problem %d is %q, want %q in it", i, got[i], w)
				}
			}
		})
	}
}
