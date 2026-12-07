package main

import (
	"time"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api"
)

// apiSeams are the client fields the normal path leaves at their defaults;
// tests point them at a fake server.
var apiSeams struct {
	BaseURL      string        // empty for the environment's own URL
	PollInterval time.Duration // zero for the client's own wait
}

// newClient is the client for a connection. It is the one place that hands the
// warning output, the clock and the user agent to the API client.
func newClient(conn Connection) *api.Client {
	return &api.Client{
		Env:          conn.Env,
		NIP:          conn.NIP,
		Token:        conn.Token,
		CacheDir:     conn.CacheDir,
		UserAgent:    userAgent(),
		Warn:         warn,
		BaseURL:      apiSeams.BaseURL,
		PollInterval: apiSeams.PollInterval,
		Now:          timeNow,
	}
}
