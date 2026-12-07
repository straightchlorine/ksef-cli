package api

import (
	"bytes"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api/apitest"
)

func TestAuthenticate(t *testing.T) {
	c, _ := fakeKSeF(t, 200, 200)
	got, err := c.Authenticate()
	if err != nil {
		t.Fatal(err)
	}
	if got != "access-token" {
		t.Errorf("got %q", got)
	}
}

// An environment without the rev2 status endpoint answers its first poll with 404,
// and the client polls /auth/{referenceNumber} instead.
func TestAuthenticateWithoutRev2(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	srv.NoRev2 = true
	if got, err := c.Authenticate(); err != nil || got != "access-token" {
		t.Errorf("a 404 from rev2 should fall back to the old endpoint, got %q, %v", got, err)
	}
	if n := srv.Rev2Polls.Load(); n != 1 {
		t.Errorf("rev2 was asked %d times, want once before the fallback", n)
	}
}

// A token KSeF refuses comes back as a LoginRejectedError that carries KSeF's
// words and says whether the token is expired or revoked.
func TestAuthenticateTokenRefused(t *testing.T) {
	cases := []struct {
		details []string
		expired bool
	}{
		{[]string{"Token poza okresem ważności"}, true},
		{[]string{"Token unieważniony"}, true},
		{[]string{"Token nieaktywny"}, false},
		{[]string{"Token nie może być użyty w kontekście 1234567890"}, false},
		{nil, false},
	}

	for _, tc := range cases {
		c, srv := fakeKSeF(t, 450, 200)
		srv.AuthDetails = tc.details

		_, err := c.Authenticate()
		var rejected *LoginRejectedError
		if !errors.As(err, &rejected) || !rejected.TokenRefused() || rejected.TokenExpired() != tc.expired ||
			rejected.Status.Code != 450 || !slices.Equal(rejected.Status.Details, tc.details) {
			t.Errorf("%v: got %#v", tc.details, err)
		}
		if want := "login rejected: " + rejected.Status.Text(); err.Error() != want {
			t.Errorf("%v: message %q, want %q", tc.details, err, want)
		}
	}
}

// Any other rejection is a LoginRejectedError that does not blame the token.
func TestAuthenticateRejected(t *testing.T) {
	c, _ := fakeKSeF(t, 403, 200)
	_, err := c.Authenticate()

	var rejected *LoginRejectedError
	if !errors.As(err, &rejected) || rejected.Status.Code != 403 || rejected.TokenRefused() ||
		rejected.TokenExpired() || err.Error() != "login rejected: 403 desc" {
		t.Errorf("want a login-rejected error carrying the status code, got %v", err)
	}
}

// A login that gets no answer is tried again, three times in all.
func TestAuthenticateRetries(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	srv.LoginDrops.Store(2)
	if got, err := c.Authenticate(); err != nil || got != "access-token" {
		t.Errorf("two unanswered logins should be ridden out, got %q, %v", got, err)
	}

	srv.LoginDrops.Store(3)
	if _, err := c.Authenticate(); err == nil {
		t.Error("three unanswered logins should be an error")
	}
	if n := srv.LoginDrops.Load(); n != 0 {
		t.Errorf("%d unanswered logins were never tried", n)
	}
}

func TestAuthenticateNeedsCredentials(t *testing.T) {
	if _, err := (&Client{Env: "test"}).Authenticate(); !errors.Is(err, ErrNoCredentials) {
		t.Errorf("missing nip/token should be ErrNoCredentials before any request is made, got %v", err)
	}
}

// The NIP is read only from a "|nip-" part with exactly ten digits.
func TestTokenNIP(t *testing.T) {
	cases := []struct {
		token string
		want  string
		ok    bool
	}{
		{"20260101-EC-AAAA|nip-1234567890|deadbeef", "1234567890", true},
		{"20260101-EC-AAAA|nip-123456789|deadbeef", "", false},
		{"20260101-EC-AAAA|nip-12345678901|deadbeef", "", false},
		{"20260101-EC-AAAA|pesel-1234567890|deadbee", "", false},
		{"nip-1234567890", "", false},
		{"", "", false},
	}

	for _, tc := range cases {
		got, ok := TokenNIP(tc.token)
		if got != tc.want || ok != tc.ok {
			t.Errorf("TokenNIP(%q) = %q, %v; want %q, %v", tc.token, got, ok, tc.want, tc.ok)
		}
	}
}

// A login to an environment the tool does not know is one clear error. It is
// not tried again, because a second try fails the same way.
func TestAuthenticateUnknownEnvironment(t *testing.T) {
	var warned []string
	c := &Client{Env: "typo", NIP: "1234567890", Token: "secret-token", PollInterval: time.Nanosecond,
		Warn: func(text string) { warned = append(warned, text) }}

	_, err := c.Authenticate()

	want := `unknown KSeF environment "typo"; known: test, demo, prod`
	if err == nil || err.Error() != want {
		t.Errorf("got %v, want %s", err, want)
	}
	if len(warned) != 0 {
		t.Errorf("warnings %q, want none", warned)
	}
}

// Only a failure that a second try can fix is tried again.
func TestRetryable(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"cut line", &url.Error{Op: "Post", URL: "http://x", Err: io.EOF}, true},
		{"cut body", fmt.Errorf("read: %w", io.ErrUnexpectedEOF), true},
		{"refused", &url.Error{Op: "Post", URL: "http://x", Err: syscall.ECONNREFUSED}, true},
		{"reset", &url.Error{Op: "Post", URL: "http://x", Err: syscall.ECONNRESET}, true},
		{"timeout", &url.Error{Op: "Post", URL: "http://x", Err: os.ErrDeadlineExceeded}, true},
		{"unknown scheme", &url.Error{Op: "Post", URL: "x", Err: errors.New("unsupported protocol scheme")}, false},
		{"bad certificate", &url.Error{Op: "Post", URL: "https://x", Err: x509.UnknownAuthorityError{}}, false},
		{"refusal", &refusedError{msg: "no", status: 403}, false},
		{"none", nil, false},
	}

	for _, tc := range cases {
		if got := retryable(tc.err); got != tc.want {
			t.Errorf("%s: retryable = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// A login that stays in progress ends at the deadline, before pollAttempts polls.
func TestAuthenticateDeadline(t *testing.T) {
	c, srv := fakeKSeF(t, 100, 200)
	c.PollInterval = time.Millisecond
	c.loginDeadline = 20 * time.Millisecond

	_, err := c.Authenticate()
	if err == nil || !strings.Contains(err.Error(), "still in progress") {
		t.Errorf("got %v, want a login still in progress", err)
	}
	if n := srv.Rev2Polls.Load(); n >= pollAttempts {
		t.Errorf("%d polls, want the deadline to stop them before %d", n, pollAttempts)
	}
}

// Nothing a failed login, a refused request or a failed send says contains the
// KSeF token, the access token or the session key.
func TestFailuresDoNotLeakSecrets(t *testing.T) {
	// the token the fake accepts, see fakeKSeF
	const token = "secret-token"

	// The session key is the first 32 bytes aesEncrypt asks the random source for.
	sessionKey := bytes.Repeat([]byte{0x5a}, 32)
	secrets := map[string]string{
		"token":        token,
		"access token": "access-token",
		"session key":  string(sessionKey),
		"key in hex":   hex.EncodeToString(sessionKey),
		"key in b64":   base64.StdEncoding.EncodeToString(sessionKey),
	}

	cases := []struct {
		name  string
		setup func(srv *apitest.Server)
		run   func(c *Client) error
	}{
		{"rejected login", func(srv *apitest.Server) { srv.AuthDetails = []string{"Token nieaktywny"} },
			func(c *Client) error { _, err := c.Authenticate(); return err }},
		{"refused key", func(srv *apitest.Server) { srv.RefusesKeys = true },
			func(c *Client) error { _, err := c.Authenticate(); return err }},
		{"cut send", func(srv *apitest.Server) { srv.DropsSend = true },
			func(c *Client) error { _, err := c.SendInvoice([]byte(sampleInvoice), sampleForm()); return err }},
		{"refused send", func(srv *apitest.Server) { srv.SendCode = 400 },
			func(c *Client) error { _, err := c.SendInvoice([]byte(sampleInvoice), sampleForm()); return err }},
	}

	for _, tc := range cases {
		authCode := 200
		if tc.name == "rejected login" {
			authCode = 450
		}

		c, srv := fakeKSeF(t, authCode, 200)
		tc.setup(srv)

		var said []string
		c.Warn = func(text string) { said = append(said, text) }

		deterministicRandom(t, 0x5a)
		if key, _, _, err := aesEncrypt(nil); err != nil || !bytes.Equal(key, sessionKey) {
			t.Fatalf("the session key is not the known one: %v", err)
		}

		var err error
		func() {
			defer func() {
				if r := recover(); r != nil {
					said = append(said, fmt.Sprint(r))
				}
			}()

			err = tc.run(c)
		}()

		if err == nil {
			t.Errorf("%s: want an error", tc.name)
		} else {
			said = append(said, err.Error(), fmt.Sprintf("%v %+v %#v", err, err, err))
		}

		for _, msg := range said {
			for what, secret := range secrets {
				if strings.Contains(msg, secret) {
					t.Errorf("%s: a message contains the %s: %q", tc.name, what, msg)
				}
			}
		}
	}
}

// deterministicRandom makes crypto/rand answer with the byte b, so that a test
// knows the session key. It puts the real source back when the test ends.
func deterministicRandom(t *testing.T, b byte) {
	t.Helper()

	saved := rand.Reader
	rand.Reader = constReader(b)
	t.Cleanup(func() { rand.Reader = saved })
}

// constReader is a reader of one repeated byte.
type constReader byte

func (r constReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = byte(r)
	}

	return len(p), nil
}
