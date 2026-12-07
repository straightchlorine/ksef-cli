package api

import (
	"os"
	"strings"
	"testing"
	"time"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api/apitest"
)

// A cached key list past its lifetime is still used when KSeF does not answer,
// and the caller is told through Warn.
func TestFetchPublicKeyCertsStaleCacheWarns(t *testing.T) {
	c, _ := fakeKSeF(t, 200, 200)
	var warned []string
	c.Warn = func(text string) { warned = append(warned, text) }

	if _, err := c.fetchPublicKeyCerts(); err != nil {
		t.Fatal(err)
	}

	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(c.certCachePath(), old, old); err != nil {
		t.Fatal(err)
	}

	c.BaseURL = "http://127.0.0.1:1"

	certs, err := c.fetchPublicKeyCerts()
	if err != nil || len(certs) == 0 {
		t.Fatalf("got %d certificates, err %v", len(certs), err)
	}
	if len(warned) != 1 || !strings.HasSuffix(warned[0], " - using cached public keys") {
		t.Errorf("warnings %q", warned)
	}
}

func TestPickCert(t *testing.T) {
	day := 24 * time.Hour
	now := time.Date(2026, 8, 4, 12, 0, 0, 0, time.UTC)

	current := publicKeyCert{
		PublicKeyID: "current", Usage: []string{"SymmetricKeyEncryption"},
		ValidFrom: now.Add(-300 * day), ValidTo: now.Add(60 * day),
	}
	successor := publicKeyCert{
		PublicKeyID: "successor", Usage: []string{"SymmetricKeyEncryption"},
		ValidFrom: now.Add(30 * day), ValidTo: now.Add(400 * day),
	}
	expired := publicKeyCert{
		PublicKeyID: "expired", Usage: []string{"SymmetricKeyEncryption"},
		ValidFrom: now.Add(-700 * day), ValidTo: now.Add(-400 * day),
	}
	overlap := publicKeyCert{
		PublicKeyID: "overlap", Usage: []string{"SymmetricKeyEncryption"},
		ValidFrom: now.Add(-10 * day), ValidTo: now.Add(400 * day),
	}
	other := publicKeyCert{
		PublicKeyID: "other", Usage: []string{"KsefTokenEncryption"},
		ValidFrom: now.Add(-300 * day), ValidTo: now.Add(400 * day),
	}

	cases := []struct {
		name  string
		certs []publicKeyCert
		want  string // PublicKeyID, or "" for expected error
	}{
		{"single valid", []publicKeyCert{current}, "current"},
		{"future successor listed first", []publicKeyCert{successor, current}, "current"},
		{"rotation overlap: latest wins", []publicKeyCert{current, overlap}, "overlap"},
		{"expired filtered out", []publicKeyCert{expired, current}, "current"},
		{"usage respected", []publicKeyCert{other, current}, "current"},
		{"none valid", []publicKeyCert{expired, successor}, ""},
		{"wrong usage only", []publicKeyCert{other}, ""},
	}

	for _, tc := range cases {
		name := tc.name
		got, err := pickCert(tc.certs, "SymmetricKeyEncryption", now)
		if tc.want == "" {
			if err == nil {
				t.Errorf("%s: expected error, got %s", name, got.PublicKeyID)
			}
			continue
		}

		if err != nil {
			t.Errorf("%s: %v", name, err)
		} else if got.PublicKeyID != tc.want {
			t.Errorf("%s: got %s, want %s", name, got.PublicKeyID, tc.want)
		}
	}
}

// The key is picked by the client's clock, not the system's. The test gives the
// fake's certificates a two-hour window in 2030, so only a client whose clock
// stands in it finds one.
func TestPublicKeyForClock(t *testing.T) {
	moment := time.Date(2030, 6, 1, 12, 0, 0, 0, time.UTC)
	at := func(d time.Duration) func() time.Time {
		return func() time.Time { return moment.Add(d) }
	}

	cases := []struct {
		name   string
		now    func() time.Time // nil for the system clock
		wantOK bool
	}{
		{"inside the window", at(0), true},
		{"just before", at(-time.Hour - time.Second), false},
		{"just after", at(time.Hour + time.Second), false},
		{"the system's clock", nil, false},
		{"the first instant", at(-time.Hour), true},
		{"the last instant", at(time.Hour), true},
	}

	for _, tc := range cases {
		name := tc.name
		c, srv := fakeKSeF(t, 200, 200)
		srv.KeysValidFrom, srv.KeysValidTo = moment.Add(-time.Hour), moment.Add(time.Hour)
		c.Now = tc.now

		_, id, err := c.PublicKeyFor("SymmetricKeyEncryption")
		if tc.wantOK && (err != nil || id != srv.SessionKeyID) {
			t.Errorf("%s: got %q, %v", name, id, err)
		}
		if !tc.wantOK && (err == nil || !strings.Contains(err.Error(), "no currently-valid certificate")) {
			t.Errorf("%s: got %q, %v; want no valid certificate", name, id, err)
		}
	}
}

// A cached list whose only key for the usage has expired is dropped, and the
// fresh list from KSeF gives the successor.
func TestPublicKeyForExpiredKeyInFreshCache(t *testing.T) {
	moment := time.Date(2030, 6, 1, 12, 0, 0, 0, time.UTC)

	c, srv := fakeKSeF(t, 200, 200)
	c.Now = func() time.Time { return moment }

	srv.KeysValidFrom, srv.KeysValidTo = moment.Add(-48*time.Hour), moment.Add(-24*time.Hour)
	if _, err := c.fetchPublicKeyCerts(); err != nil {
		t.Fatal(err)
	}

	if err := os.Chtimes(c.certCachePath(), moment, moment); err != nil { // the cache is fresh by the client's clock
		t.Fatal(err)
	}

	srv.KeysValidFrom, srv.KeysValidTo = moment.Add(-time.Hour), moment.Add(time.Hour)

	_, id, err := c.PublicKeyFor("SymmetricKeyEncryption")
	if err != nil || id != srv.SessionKeyID {
		t.Errorf("got %q, %v; want the key of the fresh list", id, err)
	}
	if n := srv.KeyFetches.Load(); n != 2 {
		t.Errorf("the list was fetched %d times, want 2: once cached, once after the miss", n)
	}
}

// A fresh list with no valid key is an error after one fetch, not two.
func TestPublicKeyForNoValidKey(t *testing.T) {
	moment := time.Date(2030, 6, 1, 12, 0, 0, 0, time.UTC)

	c, srv := fakeKSeF(t, 200, 200)
	c.Now = func() time.Time { return moment }
	srv.KeysValidFrom, srv.KeysValidTo = moment.Add(-48*time.Hour), moment.Add(-24*time.Hour)

	if _, _, err := c.PublicKeyFor("SymmetricKeyEncryption"); err == nil {
		t.Error("want an error")
	}
	if n := srv.KeyFetches.Load(); n != 1 {
		t.Errorf("the list was fetched %d times, want 1", n)
	}

	if err := os.Chtimes(c.certCachePath(), moment, moment); err != nil { // the cache is fresh by the client's clock
		t.Fatal(err)
	}

	if _, _, err := c.PublicKeyFor("SymmetricKeyEncryption"); err == nil {
		t.Error("want an error")
	}
	if n := srv.KeyFetches.Load(); n != 2 {
		t.Errorf("the list was fetched %d times, want 2: once cached, once after the miss", n)
	}
}

// A key list cached before KSeF rotated its keys is dropped when KSeF refuses
// the key, and the login goes through with the fresh list.
func TestWithPublicKeyRotatedKey(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	if _, err := c.fetchPublicKeyCerts(); err != nil {
		t.Fatal(err)
	}

	srv.TokenKeyID = apitest.KeyID()
	if got, err := c.Authenticate(); err != nil || got != "access-token" {
		t.Errorf("a rotated key should be ridden out, got %q, %v", got, err)
	}
	if n := srv.KeyFetches.Load(); n != 2 {
		t.Errorf("the list was fetched %d times, want 2: once cached, once after the refusal", n)
	}
}

// A key refused again after the fresh list is an error, not a loop.
func TestWithPublicKeyKeyRefusedTwice(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	srv.RefusesKeys = true

	_, err := c.Authenticate()
	if err == nil || !strings.Contains(err.Error(), "21470") {
		t.Errorf("want the 21470 error, got %v", err)
	}
	if n := srv.KeyFetches.Load(); n != 2 {
		t.Errorf("the list was fetched %d times, want 2", n)
	}
}

// FetchPublicKey asks KSeF even when a fresh cache holds the list.
func TestFetchPublicKeyBypassesTheCache(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	if _, _, err := c.PublicKeyFor("SymmetricKeyEncryption"); err != nil {
		t.Fatal(err)
	}

	if _, id, err := c.FetchPublicKey("SymmetricKeyEncryption"); err != nil || id != srv.SessionKeyID {
		t.Errorf("got %q, %v", id, err)
	}
	if n := srv.KeyFetches.Load(); n != 2 {
		t.Errorf("the list was fetched %d times, want 2", n)
	}
}

// Unlike PublicKeyFor, FetchPublicKey does not fall back to an older cache:
// when KSeF cannot be reached, that is the answer.
func TestFetchPublicKeyUnreachableIgnoresTheCache(t *testing.T) {
	c, _ := fakeKSeF(t, 200, 200)
	if _, err := c.fetchPublicKeyCerts(); err != nil {
		t.Fatal(err)
	}

	c.BaseURL = "http://127.0.0.1:1"

	_, _, err := c.FetchPublicKey("SymmetricKeyEncryption")
	if err == nil || !IsUnreachable(err) {
		t.Errorf("want a transport error, got %v", err)
	}
}

func TestIsUnreachable(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	moment := time.Date(2030, 6, 1, 12, 0, 0, 0, time.UTC)
	c.Now = func() time.Time { return moment }
	srv.KeysValidFrom, srv.KeysValidTo = moment.Add(-48*time.Hour), moment.Add(-24*time.Hour)

	_, _, noKey := c.FetchPublicKey("SymmetricKeyEncryption")

	c.BaseURL = "http://127.0.0.1:1"
	_, _, dead := c.FetchPublicKey("SymmetricKeyEncryption")

	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"no valid certificate", noKey, false},
		{"no connection", dead, true},
		{"no error", nil, false},
	}

	for _, tc := range cases {
		if got := IsUnreachable(tc.err); got != tc.want {
			t.Errorf("%s: got %v for %v, want %v", tc.name, got, tc.err, tc.want)
		}
	}
}
