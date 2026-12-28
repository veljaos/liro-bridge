// Command checktsl asks, once a week in CI, the question every installed
// program asks once a day: can the Trusted List the Ministry publishes be
// taken? (.github/workflows/trusted-list.yml, D-538.)
//
// On 2026-12-21 the answer became no for every version there was, and it
// was found five days later by accident, in a log read for another
// reason. This says it in an e-mail.
//
// It uses the program's own store, from the bundled list and with no
// cache, which is a program installed today. It fails when
//
//   - the list does not arrive after three attempts;
//   - the program would refuse it;
//   - it is past its own next-update date;
//   - it is signed by a certificate this version takes only on the EU's word
//     or an announcement (D-538, D-542). This version is well, and every one
//     before 1.0 refuses the list, so the certificate has to be pinned;
//   - the certificate that signed it, or the longest-lived one it announces
//     for the next list, expires within 60 days. That one is a warning, and it
//     fails too, because GitHub sends nobody an e-mail about a warning.
package main

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/veljaos/liro-bridge/internal/trust/tsl"
)

// notice is how long before a signing certificate expires this speaks.
const notice = 60 * 24 * time.Hour

func main() {
	var raw []byte
	fetch := func(ctx context.Context, url string) (b []byte, err error) {
		for attempt := 1; attempt <= 3; attempt++ {
			one, cancel := context.WithTimeout(ctx, 60*time.Second)
			b, err = tsl.HTTPFetcher(one, url)
			cancel()
			if err == nil {
				if url == tsl.DefaultURL {
					raw = b
				}
				return b, nil
			}
			fmt.Printf("attempt %d: %v\n", attempt, err)
			if attempt < 3 {
				time.Sleep(20 * time.Second)
			}
		}
		return nil, err
	}
	dir, err := os.MkdirTemp("", "checktsl")
	if err != nil {
		fail("%v", err)
	}
	problems := check(filepath.Join(dir, "tsl-cache.xml"), fetch, &raw, time.Now())
	_ = os.RemoveAll(dir)
	for _, p := range problems {
		fmt.Printf("::error title=Trusted List::%s\n", p)
	}
	if len(problems) > 0 {
		os.Exit(1)
	}
}

func fail(format string, a ...any) {
	fmt.Printf("::error title=Trusted List::"+format+"\n", a...)
	os.Exit(1)
}

// check is everything but the network and the exit code. raw points at
// what fetch last brought.
func check(cache string, fetch tsl.Fetcher, raw *[]byte, now time.Time) (problems []string) {
	say := func(format string, a ...any) { problems = append(problems, fmt.Sprintf(format, a...)) }

	store, err := tsl.NewFileStore(cache, tsl.DefaultURL, fetch)
	if err != nil {
		return []string{err.Error()}
	}
	_, bundled, _ := store.Current(context.Background())
	if err := store.Refresh(context.Background()); err != nil {
		if len(*raw) == 0 {
			say("the list could not be downloaded from %s: %v", tsl.DefaultURL, err)
		} else {
			say("installed programs refuse the list the Ministry publishes now: %v. If its signing certificate has changed, verify the new one as D-538 did and release it.", err)
		}
		return problems
	}
	list, prov, _ := store.Current(context.Background())
	fmt.Printf("bundled list %d; published list %d, issued %s, next update by %s\n", bundled.Sequence, prov.Sequence,
		day(prov.IssuedAt), day(prov.NextUpdate))
	if prov.Outdated(now) {
		say("list %d is past its own next-update date, %s, and no newer one is published", prov.Sequence, day(prov.NextUpdate))
	}

	signer, err := tsl.SignerCertificate(*raw)
	if err != nil {
		return append(problems, err.Error())
	}
	if !tsl.PinnedSigners[name(signer)] {
		say("list %d is signed by a certificate that is not built into the program, %s. This version took it on another list's word; versions before 1.0 refuse it. Verify it as D-538 did and release it.", prov.Sequence, name(signer))
	}
	// A list that announces its successor's signers is answered for by the
	// one that lasts longest; today's announce nobody, and then the one in
	// use is all there is to go by.
	last := signer
	fmt.Printf("signed by %s, valid to %s\n", name(signer), day(signer.NotAfter))
	for i, c := range list.NextSigners {
		fmt.Printf("announces %s, valid to %s\n", name(c), day(c.NotAfter))
		if i == 0 || c.NotAfter.After(last.NotAfter) {
			last = c
		}
	}
	for _, c := range unique(signer, last) {
		if left := c.NotAfter.Sub(now); left < notice {
			say("the signing certificate %s expires on %s, in %d days: the Ministry will change it, and the program needs the new one unless a list announces it first",
				name(c), day(c.NotAfter), int(left.Hours()/24))
		}
	}
	return problems
}

// name is a certificate's SHA-256, which is what the program knows it by. Not
// its subject: no tool here prints one (scripts/guards).
func name(c *x509.Certificate) string { return fmt.Sprintf("%x", sha256.Sum256(c.Raw)) }

func unique(a, b *x509.Certificate) []*x509.Certificate {
	if a.Equal(b) {
		return []*x509.Certificate{a}
	}
	return []*x509.Certificate{a, b}
}

func day(t time.Time) string {
	if t.IsZero() {
		return "(not said)"
	}
	return t.UTC().Format("2006-01-02")
}
