// Package api is the client of KSeF API 2.0, with the formats KSeF owns: the
// receipt (UPO), the verification link, and the shape of its ids and token.
// It knows no config file, invoice file, terminal or command line: warnings go
// through Client.Warn, and the caller decides what to do about an error. It
// imports only internal/text from this module.
package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/text"
)

// Client talks to one KSeF environment as one taxpayer. It reads no config
// file and prints nothing: what the user should see goes through Warn.
//
// Env, NIP, Token and CacheDir must be set: they say which environment to talk
// to, who to log in as, with what, and where to keep the public keys. Every
// other field is optional. A client without UserAgent sends none, without Warn
// drops its warnings, without HTTP uses defaultHTTP, without Now reads the
// system clock, and without PollInterval waits defaultWait. BaseURL,
// PollInterval, Now and HTTP are seams for tests.
type Client struct {
	Env       string // the name of a known environment, see Lookup
	NIP       string // the context to log in as
	Token     string
	CacheDir  string            // where the environment's public keys are kept
	UserAgent string            // sent with every request
	Warn      func(text string) // takes a warning the call survives

	BaseURL      string        // replaces the environment's API URL
	PollInterval time.Duration // the wait between two tries or polls
	Now          func() time.Time
	HTTP         *http.Client

	retryUnit     time.Duration // what one second of Retry-After is worth; the tests shorten it
	loginDeadline time.Duration // how long awaitLogin polls; the tests shorten it
}

// defaultHTTP is the HTTP client of a Client that has none. The API never
// redirects, so a redirect is not followed: it would carry the bearer token and
// the body to whatever address it names.
func defaultHTTP() *http.Client {
	return &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// defaultWait is the wait of a Client that has no PollInterval.
const defaultWait = time.Second

func (c *Client) httpClient() *http.Client {
	if c.HTTP != nil {
		return c.HTTP
	}

	return defaultHTTP()
}

func (c *Client) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}

	return time.Now()
}

func (c *Client) pollInterval() time.Duration {
	if c.PollInterval != 0 {
		return c.PollInterval
	}

	return defaultWait
}

func (c *Client) retryAfterUnit() time.Duration {
	if c.retryUnit != 0 {
		return c.retryUnit
	}

	return defaultWait
}

func (c *Client) loginDeadlineOrDefault() time.Duration {
	if c.loginDeadline != 0 {
		return c.loginDeadline
	}

	return defaultLoginDeadline
}

// resolveBaseURL is the API URL of the client, or an error when its Env is
// unknown and it has no BaseURL.
func (c *Client) resolveBaseURL() (string, error) {
	if c.BaseURL != "" {
		return c.BaseURL, nil
	}

	env, ok := Lookup(c.Env)
	if !ok {
		return "", errUnknownEnvironment(c.Env)
	}

	return env.API, nil
}

func (c *Client) warn(text string) {
	if c.Warn != nil {
		c.Warn(text)
	}
}

// maxRetryAfter is the longest Retry-After, in seconds, that apiCall waits out.
const maxRetryAfter = 60

// apiCall sends in as a JSON body (nil for none) and returns the response body.
// Any non-2xx status is an error carrying KSeF's own error body. A 429 that
// asks for at most maxRetryAfter seconds is waited out, with a warning, and sent
// once more; any other 429 is an error that says what KSeF asks.
func (c *Client) apiCall(method, url, bearer string, in any) ([]byte, error) {
	body, err := c.apiRequest(method, url, bearer, in)

	var refused *refusedError
	if !errors.As(err, &refused) || refused.status != http.StatusTooManyRequests {
		return body, err
	}

	if refused.retryAfter < 0 || refused.retryAfter > maxRetryAfter {
		return nil, waitError(refused)
	}

	c.warn(fmt.Sprintf("KSeF asks to wait %d s before the next request; waiting", refused.retryAfter))
	time.Sleep(time.Duration(refused.retryAfter) * c.retryAfterUnit())

	body, err = c.apiRequest(method, url, bearer, in)
	if errors.As(err, &refused) && refused.status == http.StatusTooManyRequests {
		return nil, waitError(refused)
	}

	return body, err
}

// waitError is a 429 with what KSeF asks of the caller added.
func waitError(refused *refusedError) error {
	return &refusedError{msg: refused.msg + " - " + waitAdvice(refused.retryAfter),
		status: refused.status, retryAfter: refused.retryAfter}
}

// waitAdvice says what KSeF asks of the caller after a 429, given its
// Retry-After in seconds (-1 for none).
func waitAdvice(seconds int) string {
	if seconds < 0 {
		return "KSeF asks to wait before the next request but does not say for how long - try again in a few minutes"
	}
	unit := "seconds"
	if seconds == 1 {
		unit = "second"
	}

	return fmt.Sprintf("KSeF asks to wait %d %s before the next request - try again then", seconds, unit)
}

// apiRequest is one request of apiCall.
func (c *Client) apiRequest(method, url, bearer string, in any) ([]byte, error) {
	var reqBody io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return nil, err
		}
		reqBody = bytes.NewReader(b)
	}

	req, err := http.NewRequest(method, url, reqBody)
	if err != nil {
		return nil, err
	}

	// KSeF sees the tool's own name, not Go's default User-Agent
	req.Header.Set("User-Agent", c.UserAgent)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}

	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }() // the body is read in full; a close error changes nothing

	body, err := readBody(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, url, err)
	}

	if resp.StatusCode/100 != 2 {
		return nil, refusal(method, req, resp, body)
	}

	return body, nil
}

// refusal is the error for a response with a status that is not 2xx.
func refusal(method string, req *http.Request, resp *http.Response, body []byte) *refusedError {
	msg := fmt.Sprintf("%s %s%s: %s: %s", method, req.URL.Host, req.URL.Path, resp.Status,
		apiError(body))

	wait := -1
	if n, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && n >= 0 {
		wait = n
	}

	return &refusedError{msg: msg, status: resp.StatusCode, body: body, retryAfter: wait}
}

// maxBody is the most bytes of a response that readBody takes. It is far more
// than a receipt or a page of a list, which are the largest answers of KSeF.
const maxBody = 10 << 20

// readBody reads all of r, which is a response body, and fails with an error
// that says so when it holds more than maxBody bytes. Every response is read
// through it, so that a server cannot make the client hold what it sends
// without end.
func readBody(r io.Reader) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(r, maxBody+1))
	if err != nil {
		return nil, err
	}

	if len(body) > maxBody {
		return nil, fmt.Errorf("the response is longer than %d MB, refusing to read it", maxBody>>20)
	}

	return body, nil
}

// refusedError is an answer from the server that says no. A transport error,
// unlike this one, does not show whether the request got through.
type refusedError struct {
	msg        string
	status     int    // the HTTP status
	body       []byte // what the server said
	retryAfter int    // seconds, -1 when the server gave none
}

// Error is the message of the refusal, with KSeF's own words in it.
func (e *refusedError) Error() string { return e.msg }

// keyRejected says KSeF does not know the public key id of the request or has
// withdrawn that key (code 21470).
func (e *refusedError) keyRejected() bool {
	for _, x := range parseAPIError(e.body).Exception.List {
		if x.Code == 21470 {
			return true
		}
	}

	return false
}

// StatusInfo is the status object KSeF returns for an asynchronous operation.
// 100 and 150 mean it is in progress, 200 success, 440 a duplicate invoice,
// and anything else a failure.
type StatusInfo struct {
	Code        int      `json:"code"`
	Description string   `json:"description"`
	Details     []string `json:"details"`
	// set on some failures, e.g. originalKsefNumber for a duplicate invoice
	Extensions map[string]string `json:"extensions"`
}

// Pending says KSeF is still working on the operation.
func (s StatusInfo) Pending() bool { return s.Code == 100 || s.Code == 150 }

// Text is the status on one line, with the extras KSeF adds to some failures.
func (s StatusInfo) Text() string {
	out := fmt.Sprintf("%d %s", s.Code, s.Description)
	if len(s.Details) > 0 {
		out += fmt.Sprint(" ", s.Details)
	}

	for _, k := range slices.Sorted(maps.Keys(s.Extensions)) {
		// a duplicate's details already name the original invoice and session
		if v := s.Extensions[k]; !strings.Contains(out, v) {
			out += fmt.Sprintf(" %s=%s", k, v)
		}
	}

	return text.Printable(out)
}

type apiErrorBody struct {
	Exception struct {
		List []struct {
			Code    int      `json:"exceptionCode"`
			Text    string   `json:"exceptionDescription"`
			Details []string `json:"details"`
		} `json:"exceptionDetailList"`
	} `json:"exception"`
	Status json.RawMessage `json:"status"`
	Title  string          `json:"title"`
	Detail string          `json:"detail"`
}

func parseAPIError(body []byte) apiErrorBody {
	var e apiErrorBody
	_ = json.Unmarshal(body, &e)

	return e
}

// maxErrorRunes is the longest text apiError returns, in runes.
const maxErrorRunes = 300

// apiError picks the message out of a KSeF error body, or returns the body as
// is, without the control characters a terminal would act on. It cuts the text
// to maxErrorRunes, because a proxy's error page can be long.
func apiError(body []byte) string {
	e := parseAPIError(body)

	var parts []string
	for _, x := range e.Exception.List {
		parts = append(parts, text.Joined(" ", strconv.Itoa(x.Code), x.Text, strings.Join(x.Details, " ")))
	}

	// an object for rate limits; a bare number in problem details
	var st StatusInfo
	if json.Unmarshal(e.Status, &st) == nil {
		parts = append(parts, strings.Join(st.Details, " "))
	}

	parts = append(parts, text.Joined(": ", e.Title, e.Detail))
	if msg := text.Joined("; ", parts...); msg != "" {
		return cut(text.Printable(msg))
	}

	return cut(text.Printable(strings.TrimSpace(string(body))))
}

// cut shortens s to maxErrorRunes runes and marks the cut with an ellipsis.
func cut(s string) string {
	runes := []rune(s)
	if len(runes) <= maxErrorRunes {
		return s
	}

	return string(runes[:maxErrorRunes]) + "..."
}

// apiJSON is apiCall with the response decoded into out.
func (c *Client) apiJSON(method, url, bearer string, in, out any) error {
	body, err := c.apiCall(method, url, bearer, in)
	if err != nil {
		return err
	}

	if err := json.Unmarshal(body, out); err != nil {
		// name the field and the kind of value given, not the decoder's message
		var wrong *json.UnmarshalTypeError
		if errors.As(err, &wrong) {
			return fmt.Errorf("%s %s: the answer has a value of the wrong kind in %s (%s given)",
				method, url, wrong.Field, wrong.Value)
		}

		return fmt.Errorf("%s %s: %w", method, url, err)
	}

	return nil
}
