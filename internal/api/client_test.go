package api

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"
)

// A 429 that asks for up to a minute is waited out and the request repeated,
// body and all, once. Anything else is an error that says what KSeF asks.
func TestAPICallTooManyRequests(t *testing.T) {
	cases := []struct {
		name       string
		retryAfter string
		answers    []int // the statuses the server gives, in turn
		wantHits   int32
		wantWarned int
		wantErr    string // empty for success
	}{
		{"short wait", "2", []int{429, 200}, 2, 1, ""},
		{"no wait", "0", []int{429, 200}, 2, 1, ""},
		{"longest wait", "60", []int{429, 200}, 2, 1, ""},
		{"too long", "61", []int{429, 200}, 1, 0, "asks to wait 61 seconds"},
		{"no value", "", []int{429, 200}, 1, 0, "does not say for how long"},
		{"not a number", "soon", []int{429, 200}, 1, 0, "does not say for how long"},
		{"asked once", "2", []int{429, 429, 200}, 2, 1, "asks to wait 2 seconds"},
		{"asked once, one second", "1", []int{429, 429, 200}, 2, 1, "asks to wait 1 second before"},
	}

	for _, tc := range cases {
		name := tc.name
		var warned []string
		c := &Client{retryUnit: time.Nanosecond, HTTP: &http.Client{Timeout: 30 * time.Second},
			Warn: func(text string) { warned = append(warned, text) }}

		var hits atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if b, _ := io.ReadAll(r.Body); string(b) != `{"a":1}` {
				t.Errorf("%s: request body %q", name, b)
			}
			if tc.retryAfter != "" {
				w.Header().Set("Retry-After", tc.retryAfter)
			}

			w.WriteHeader(tc.answers[hits.Add(1)-1])
		}))

		_, err := c.apiCall("POST", srv.URL+"/x", "", map[string]int{"a": 1})
		srv.Close()

		if hits.Load() != tc.wantHits {
			t.Errorf("%s: %d requests, want %d", name, hits.Load(), tc.wantHits)
		}
		if len(warned) != tc.wantWarned || tc.wantWarned > 0 && !strings.Contains(warned[0], "waiting") {
			t.Errorf("%s: warnings %q, want %d", name, warned, tc.wantWarned)
		}
		if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil ||
			!strings.Contains(err.Error(), tc.wantErr)) {
			t.Errorf("%s: error %v, want one with %q", name, err, tc.wantErr)
		}

		var refused *refusedError
		if tc.wantErr != "" && (!errors.As(err, &refused) || refused.status != 429) {
			t.Errorf("%s: want a refusal with status 429, got %v", name, err)
		}
	}
}

// Error bodies in the three JSON shapes KSeF answers with, and one that is not JSON.
func TestAPIError(t *testing.T) {
	cases := []struct{ body, want string }{
		{`{"exception":{"exceptionDetailList":[{"exceptionCode":21164,"exceptionDescription":` +
			`"Faktura nie istnieje.","details":["Nie została znaleziona."]}],"serviceCode":"x"}}`,
			"21164 Faktura nie istnieje. Nie została znaleziona."},
		{`{"status":{"code":429,"description":"Too Many Requests","details":["Spróbuj za 3 min."]}}`,
			"Spróbuj za 3 min."},
		{`{"title":"Forbidden","status":403,"detail":"Brak uprawnień."}`, "Forbidden: Brak uprawnień."},
		{"<html>502</html>\n", "<html>502</html>"},
	}

	for _, tc := range cases {
		if got := apiError([]byte(tc.body)); got != tc.want {
			t.Errorf("apiError(%s) = %q, want %q", tc.body, got, tc.want)
		}
	}
}

// Terminal escape sequences in an error body are removed before the text reaches an error.
func TestAPIErrorIsCleaned(t *testing.T) {
	const evil = "\x1b]0;pwned\x07\u009b2J"

	if got := apiError([]byte("<html>" + evil + "</html>")); strings.ContainsAny(got, "\x1b\x07\u009b") {
		t.Errorf("raw error body: %q", got)
	}

	body := `{"exception":{"exceptionDetailList":[{"exceptionCode":1,"exceptionDescription":"x\u001b[2J"}]}}`
	if got := apiError([]byte(body)); strings.ContainsAny(got, "\x1b") {
		t.Errorf("error description: %q", got)
	}
}

// A Client with no fields set falls back to its own HTTP client, the system clock and default waits.
func TestHTTPClientPollIntervalRetryAfterUnitNowDefaults(t *testing.T) {
	c := &Client{}

	if got := c.httpClient().Timeout; got != 30*time.Second {
		t.Errorf("HTTP timeout %v, want 30s", got)
	}
	if c.pollInterval() != time.Second || c.retryAfterUnit() != time.Second {
		t.Errorf("waits %v and %v, want a second each", c.pollInterval(), c.retryAfterUnit())
	}
	if d := time.Since(c.now()); d < 0 || d > time.Minute {
		t.Errorf("the clock is %v off the system's", d)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	body, err := (&Client{}).apiCall("GET", srv.URL, "", nil)
	if err != nil || string(body) != "ok" {
		t.Errorf("a request without an HTTP client: %q, %v", body, err)
	}
}

// The fields of a Client win over the defaults of its accessors.
func TestHTTPClientPollIntervalRetryAfterUnitNowSet(t *testing.T) {
	moment := time.Date(2030, 6, 1, 12, 0, 0, 0, time.UTC)
	httpClient := &http.Client{Timeout: time.Hour}
	c := &Client{
		HTTP:         httpClient,
		Now:          func() time.Time { return moment },
		PollInterval: time.Nanosecond,
		retryUnit:    2 * time.Nanosecond,
	}

	if c.httpClient() != httpClient || !c.now().Equal(moment) ||
		c.pollInterval() != time.Nanosecond || c.retryAfterUnit() != 2*time.Nanosecond {
		t.Errorf("the client's own values were not used: %+v", c)
	}
}

// A value of the wrong kind in an answer is reported with the method, the URL
// and the field name, not with the decoder's message.
func TestAPIJSONWrongKind(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"hasMore":"yes"}`))
	}))
	defer srv.Close()

	var out struct{ HasMore bool }

	c := &Client{}
	err := c.apiJSON("GET", srv.URL+"/list", "", nil, &out)

	want := "GET " + srv.URL + "/list: the answer has a value of the wrong kind in " +
		"hasMore (string given)"
	if err == nil || err.Error() != want {
		t.Errorf("got %v, want %s", err, want)
	}
}

// An extension whose value the details already contain is left out of the text.
func TestStatusInfoText(t *testing.T) {
	s := StatusInfo{Code: 440, Description: "Duplikat faktury",
		Details:    []string{"Faktura o numerze KSeF: K-1 w sesji: S-1"},
		Extensions: map[string]string{"originalKsefNumber": "K-1", "other": "x"}}

	want := "440 Duplikat faktury [Faktura o numerze KSeF: K-1 w sesji: S-1] other=x"
	if got := s.Text(); got != want {
		t.Errorf("got %q", got)
	}
}

// The text of an error body is cut to a few hundred runes, in whole runes.
func TestAPIErrorIsCut(t *testing.T) {
	long := strings.Repeat("ż", 5000)

	for _, body := range []string{"<html>" + long + "</html>", `{"title":"` + long + `"}`} {
		got := apiError([]byte(body))
		if n := len([]rune(got)); n > maxErrorRunes+3 || !strings.HasSuffix(got, "...") || !utf8.ValidString(got) {
			t.Errorf("%d runes, ends %q", n, got[len(got)-8:])
		}
	}
}

// A response longer than maxBody is refused, whatever its status.
func TestReadBodyRefusesALongBody(t *testing.T) {
	cases := []struct {
		name   string
		size   int
		wantOK bool
	}{
		{"empty", 0, true},
		{"the most", maxBody, true},
		{"one byte too many", maxBody + 1, false},
	}

	for _, tc := range cases {
		body, err := readBody(strings.NewReader(strings.Repeat("a", tc.size)))
		if tc.wantOK && (err != nil || len(body) != tc.size) {
			t.Errorf("%s: %d bytes, %v", tc.name, len(body), err)
		}
		if !tc.wantOK && (err == nil || !strings.Contains(err.Error(), "longer than")) {
			t.Errorf("%s: got %v, want a refusal", tc.name, err)
		}
	}
}

func TestAPICallRefusesALongAnswer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write(make([]byte, maxBody+1))
	}))
	defer srv.Close()

	_, err := (&Client{}).apiCall("GET", srv.URL, "", nil)
	if err == nil || !strings.Contains(err.Error(), "longer than") {
		t.Errorf("got %v, want a refusal of the long body", err)
	}
}

// The API never redirects, so a redirect is a refusal, and the bearer token and
// the body do not go to the address it names.
func TestAPICallDoesNotFollowRedirects(t *testing.T) {
	var arrived atomic.Int32
	elsewhere := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		arrived.Add(1)
		t.Errorf("a request arrived with Authorization %q", r.Header.Get("Authorization"))
	}))
	defer elsewhere.Close()

	redirecting := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL, http.StatusTemporaryRedirect)
	}))
	defer redirecting.Close()

	_, err := (&Client{}).apiCall("POST", redirecting.URL, "access-secret", map[string]int{"a": 1})

	var refused *refusedError
	if !errors.As(err, &refused) || refused.status != http.StatusTemporaryRedirect {
		t.Errorf("got %v, want a refusal with status 307", err)
	}
	if arrived.Load() != 0 {
		t.Error("the redirect was followed")
	}
}
