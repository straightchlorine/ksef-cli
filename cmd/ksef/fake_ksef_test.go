package main

import (
	"strings"
	"testing"
	"time"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api"
	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api/apitest"
)

// fakeKSeF starts the fake server and returns a client for it and the server,
// whose fields change its answers. authCode and invoiceCode are the statuses
// the login and the sent invoice end with.
func fakeKSeF(t *testing.T, authCode, invoiceCode int) (*api.Client, *apitest.Server) {
	t.Helper()
	srv := apitest.New(t, authCode, invoiceCode, sampleInvoice)

	c := newClient(Connection{Env: "test", NIP: "1234567890", Token: "secret-token", CacheDir: t.TempDir()})
	c.BaseURL = srv.URL
	c.PollInterval = time.Nanosecond

	return c, srv
}

// withStdin makes s what the prompts read, until the test ends.
func withStdin(t *testing.T, s string) {
	t.Helper()

	old := stdin
	stdin = strings.NewReader(s)
	t.Cleanup(func() { stdin = old })
}
