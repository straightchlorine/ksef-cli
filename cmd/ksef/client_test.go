package main

import "testing"

func TestUserAgentIsOne(t *testing.T) {
	if got := newClient(Connection{Env: "test"}).UserAgent; got != userAgent() {
		t.Errorf("KSeF client %q, NBP %q", got, userAgent())
	}
}
