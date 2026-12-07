package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/convert"
)

// serveNBP points the rate lookup at a server that answers with handler.
func serveNBP(t *testing.T, handler http.HandlerFunc) {
	t.Helper()

	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	old := nbpBaseURL
	nbpBaseURL = srv.URL
	t.Cleanup(func() { nbpBaseURL = old })
}

func TestNBPLookupReturnsTheTable(t *testing.T) {
	serveNBP(t, func(w http.ResponseWriter, r *http.Request) {
		if ua := r.Header.Get("User-Agent"); ua != userAgent() || !strings.HasPrefix(ua, "ksef-cli/") {
			t.Errorf("User-Agent %q", ua)
		}
		_, _ = w.Write([]byte(`{"rates":[{"no":"2/A","effectiveDate":"2026-02-27","mid":4.3955}]}`))
	})

	var rate convert.Rate
	var err error
	stderr := capturing(t, &os.Stderr, func() { rate, err = nbpLookup("EUR", "2026-02-28") })

	if want := (convert.Rate{Mid: "4.3955", Table: "2/A", Date: "2026-02-27"}); err != nil || rate != want {
		t.Errorf("rate %+v, err %v, want %+v", rate, err, want)
	}
	if stderr != "" {
		t.Errorf("the lookup wrote %q; the command prints the table", stderr)
	}

	serveNBP(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"rates":[]}`)) })

	if _, err = nbpLookup("EUR", "2026-02-28"); err == nil {
		t.Error("no rate: want an error")
	}
}
