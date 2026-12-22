package main

import (
	"strings"
	"testing"
)

// A URL field a person can type into is a place a credential can end up,
// and a log line is somewhere it must never reach.
func TestSafeAuthorityRemovesCredentialsFromTheURL(t *testing.T) {
	cases := map[string]string{
		"https://test-tsa.ca.posta.rs/timestamp1": "https://test-tsa.ca.posta.rs/timestamp1",
		"": "none",
		"https://Test.Korisnik:123456@test-tsa.ca.posta.rs/ts": "https://credentials-removed@test-tsa.ca.posta.rs/ts",
		"http://someone:hunter2@tsa.example/path?q=1":          "http://credentials-removed@tsa.example/path?q=1",
		"https://onlyuser@tsa.example/":                        "https://credentials-removed@tsa.example/",
		"://not a url":                                         "unparseable",
	}
	for in, want := range cases {
		if got := safeAuthority(in); got != want {
			t.Errorf("safeAuthority(%q) = %q, want %q", in, got, want)
		}
	}
}

// The control: a secret that went in must not come out, however the
// output is spelled.
func TestSafeAuthorityLeaksNoPassword(t *testing.T) {
	const secret = "hunter2"
	got := safeAuthority("https://someone:" + secret + "@tsa.example/path")
	if strings.Contains(got, secret) {
		t.Fatalf("safeAuthority leaked the password: %q", got)
	}
	if strings.Contains(got, "someone") {
		t.Fatalf("safeAuthority leaked the user name: %q", got)
	}
}
