package nbp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// serve starts a server that answers with handler and counts its requests.
func serve(t *testing.T, handler http.HandlerFunc) (*Client, *int) {
	t.Helper()

	calls := new(int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*calls++
		handler(w, r)
	}))
	t.Cleanup(srv.Close)

	return &Client{BaseURL: srv.URL, UserAgent: "ksef-cli/test"}, calls
}

// answer is a handler that writes body as the answer.
func answer(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }
}

func TestClientRate(t *testing.T) {
	var path string
	c, calls := serve(t, func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.RequestURI()
		if ua := r.Header.Get("User-Agent"); ua != "ksef-cli/test" {
			t.Errorf("User-Agent %q", ua)
		}
		_, _ = w.Write([]byte(`{"rates":[{"no":"1/A","effectiveDate":"2026-02-26","mid":4.4},` +
			`{"no":"2/A","effectiveDate":"2026-02-27","mid":4.3955}]}`))
	})

	got, err := c.Rate("EUR", "2026-02-28")
	if err != nil || *calls != 1 {
		t.Fatalf("got %+v, %v after %d calls", got, err, *calls)
	}

	if want := (Rate{Mid: "4.3955", Table: "2/A", Date: "2026-02-27"}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if want := "/eur/2026-02-18/2026-02-28/?format=json"; path != want {
		t.Errorf("asked %q, want %q", path, want)
	}
}

// The table with the latest date is the one that counts, wherever NBP lists it.
func TestClientRateTakesTheLatestTable(t *testing.T) {
	c, _ := serve(t, answer(`{"rates":[{"no":"2/A","effectiveDate":"2026-02-27","mid":4.3955},`+
		`{"no":"1/A","effectiveDate":"2026-02-26","mid":4.4}]}`))

	got, err := c.Rate("EUR", "2026-02-28")
	if want := (Rate{Mid: "4.3955", Table: "2/A", Date: "2026-02-27"}); err != nil || got != want {
		t.Errorf("got %+v, %v, want %+v", got, err, want)
	}
}

func TestClientRateErrors(t *testing.T) {
	cases := map[string]struct {
		handler http.HandlerFunc
		want    string
	}{
		"not found": {
			func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, "404 NotFound - Not Found - Brak danych", http.StatusNotFound)
			},
			"NBP rate lookup: GET ",
		},
		"bad body": {answer(`<html>`), "NBP rate lookup: GET http"},
		"no rates": {answer(`{"rates":[]}`), "NBP has no EUR rate up to 2026-02-28"},
		"no mid": {
			answer(`{"rates":[{"no":"2/A","effectiveDate":"2026-02-27"}]}`),
			"NBP rate lookup: table 2/A has no mid rate",
		},
		"table after the asked day": {
			answer(`{"rates":[{"no":"3/A","effectiveDate":"2026-03-01","mid":4.3}]}`),
			"NBP rate lookup: table 3/A is dated 2026-03-01, after the asked day 2026-02-28",
		},
		"table with no date": {
			answer(`{"rates":[{"no":"3/A","mid":4.3}]}`),
			`NBP rate lookup: table "3/A" has the date "", not YYYY-MM-DD`,
		},
		"an answer past the cap": {
			answer(`{"rates":[],"pad":"` + strings.Repeat("x", maxBody) + `"}`),
			"NBP rate lookup: the answer is longer than 1 MB",
		},
	}

	for name, tc := range cases {
		c, _ := serve(t, tc.handler)

		_, err := c.Rate("EUR", "2026-02-28")
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want %q", name, err, tc.want)
		}
	}
}

func TestClientRateNetworkAndDateErrors(t *testing.T) {
	c := &Client{BaseURL: "http://127.0.0.1:1"}
	if _, err := c.Rate("EUR", "2026-02-28"); err == nil ||
		!strings.HasPrefix(err.Error(), "NBP rate lookup: ") {
		t.Errorf("network error: got %v", err)
	}

	if _, err := c.Rate("EUR", "28.02.2026"); err == nil ||
		err.Error() != `rate date "28.02.2026": want YYYY-MM-DD` {
		t.Errorf("a date that is none: got %v", err)
	}
}

// A 429 from NBP is a plain error: no wait and no second request.
func TestClientRateTooManyRequests(t *testing.T) {
	c, calls := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "1")
		http.Error(w, "slow down", http.StatusTooManyRequests)
	})

	_, err := c.Rate("EUR", "2026-02-28")
	if err == nil || !strings.Contains(err.Error(), "429 Too Many Requests: slow down") {
		t.Errorf("got %v", err)
	}
	if *calls != 1 {
		t.Errorf("%d requests, want 1", *calls)
	}
}

// What NBP writes in an error answer reaches a terminal, so the control
// characters of it do not.
func TestClientRateErrorBodyIsPrintable(t *testing.T) {
	c, _ := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "bad\x1b[31m\tred\nline", http.StatusBadGateway)
	})

	_, err := c.Rate("EUR", "2026-02-28")
	if err == nil || !strings.Contains(err.Error(), "502 Bad Gateway: bad[31m red line") {
		t.Errorf("got %q", err)
	}
}

// An error body is cut to its first 200 characters, whatever NBP sends.
func TestClientRateErrorBodyIsCut(t *testing.T) {
	c, _ := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, strings.Repeat("ż", 5000), http.StatusBadGateway)
	})

	_, err := c.Rate("EUR", "2026-02-28")
	if err == nil || !strings.HasSuffix(err.Error(), strings.Repeat("ż", maxErrorText)+"...") {
		t.Fatalf("got %q", err)
	}
	if len(err.Error()) > 1000 {
		t.Errorf("an error of %d bytes", len(err.Error()))
	}
}
