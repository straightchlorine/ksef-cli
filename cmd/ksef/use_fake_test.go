package main

import (
	"testing"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api"
)

// useFake points the commands' own config loading at the fake server.
// It returns the path of the config file it writes.
func useFake(t *testing.T, c *api.Client) string {
	t.Helper()
	conf := writeInvoice(t, "env=test\nnip="+c.NIP+"\ncache_dir="+c.CacheDir+"\n")
	t.Setenv("KSEF_CONFIG", conf)
	t.Setenv("KSEF_TOKEN", c.Token)

	saved := apiSeams
	apiSeams.BaseURL = c.BaseURL
	apiSeams.PollInterval = c.PollInterval
	t.Cleanup(func() { apiSeams = saved })

	return conf
}
