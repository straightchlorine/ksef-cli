package api

import (
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"testing"
)

func TestVerificationURL(t *testing.T) {
	invoice := []byte("<Faktura/>")
	sum := sha256.Sum256(invoice)
	hash := base64.RawURLEncoding.EncodeToString(sum[:])

	cases := []struct{ env, host string }{
		{"test", "https://qr-test.ksef.mf.gov.pl"},
		{"demo", "https://qr-demo.ksef.mf.gov.pl"},
		{"prod", "https://qr.ksef.mf.gov.pl"},
	}

	for _, tc := range cases {
		got, err := VerificationURL(tc.env, "1234567890", "2026-02-01", invoice)
		if want := tc.host + "/invoice/1234567890/01-02-2026/" + hash; err != nil || got != want {
			t.Errorf("%s: got %q, %v; want %q", tc.env, got, err, want)
		}
	}
}

// An environment the tool does not know has no host, so there is no link.
func TestVerificationURLUnknownEnvironment(t *testing.T) {
	got, err := VerificationURL("unknown", "1234567890", "2026-02-01", []byte("x"))
	if err == nil || got != "" || !strings.Contains(err.Error(), `unknown KSeF environment "unknown"`) {
		t.Errorf("got %q, %v", got, err)
	}
}

// The link carries the date in KSeF's order, so a date that does not parse is
// an error, not a link with a wrong day.
func TestVerificationURLBadDate(t *testing.T) {
	cases := []string{"", "01-02-2026", "2026-02-30", "2026-2-1"}

	for _, date := range cases {
		got, err := VerificationURL("prod", "1234567890", date, []byte("x"))
		if err == nil || got != "" || !strings.Contains(err.Error(), "invoice date P_1") {
			t.Errorf("%q: got %q, %v", date, got, err)
		}
	}
}

// Only test, demo and prod are known environments, and only prod is production.
func TestLookup(t *testing.T) {
	cases := []struct {
		name       string
		known      bool
		production bool
	}{
		{"test", true, false},
		{"demo", true, false},
		{"prod", true, true},
		{"fake", false, false},
		{"", false, false},
		{"Prod", false, false},
	}

	for _, tc := range cases {
		env, known := Lookup(tc.name)
		if known != tc.known || env.Production != tc.production {
			t.Errorf("Lookup(%q) = known %v, production %v; want %v, %v",
				tc.name, known, env.Production, tc.known, tc.production)
		}
	}
}

func TestBaseURL(t *testing.T) {
	cases := []struct {
		name   string
		client Client
		want   string
		errHas string
	}{
		{"known environment", Client{Env: "demo"}, "https://api-demo.ksef.mf.gov.pl/v2", ""},
		{"a base URL set on the client", Client{Env: "demo", BaseURL: "http://127.0.0.1:1"}, "http://127.0.0.1:1", ""},
		{"a base URL without an environment", Client{BaseURL: "http://127.0.0.1:1"}, "http://127.0.0.1:1", ""},
		{"unknown environment", Client{Env: "typo"}, "", `unknown KSeF environment "typo"; known: test, demo, prod`},
		{"no environment", Client{}, "", `unknown KSeF environment ""`},
	}

	for _, tc := range cases {
		got, err := tc.client.resolveBaseURL()
		if got != tc.want || (tc.errHas == "") != (err == nil) ||
			err != nil && !strings.Contains(err.Error(), tc.errHas) {
			t.Errorf("%s: got %q, %v; want %q, an error with %q", tc.name, got, err, tc.want, tc.errHas)
		}
	}
}

func TestEnvironmentNames(t *testing.T) {
	if got := strings.Join(EnvironmentNames(), " "); got != "test demo prod" {
		t.Errorf("names %q", got)
	}

	if got := EnvironmentChoices(); got != "test, demo or prod" {
		t.Errorf("choices %q", got)
	}
}
