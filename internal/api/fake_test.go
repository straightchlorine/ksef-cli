package api

import (
	"testing"
	"time"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api/apitest"
)

// fakeKSeF starts the fake server and returns a client for it, with the
// server for injecting faults. authCode and invoiceCode are the statuses the login
// and the sent invoice end with.
func fakeKSeF(t *testing.T, authCode, invoiceCode int) (*Client, *apitest.Server) {
	t.Helper()
	srv := apitest.New(t, authCode, invoiceCode, sampleInvoice)

	c := &Client{
		Env:          "fake",
		NIP:          "1234567890",
		Token:        "secret-token",
		CacheDir:     t.TempDir(),
		UserAgent:    "ksef-cli/test",
		BaseURL:      srv.URL,
		PollInterval: time.Nanosecond,
		retryUnit:    time.Nanosecond,
	}

	return c, srv
}
