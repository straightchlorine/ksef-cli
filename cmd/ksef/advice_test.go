package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api"
)

func TestAdvisedLoginTokenNoLongerValid(t *testing.T) {
	details := []string{"Token poza okresem ważności", "Token unieważniony"}

	for _, detail := range details {
		c, srv := fakeKSeF(t, 450, 200)
		srv.AuthDetails = []string{detail}

		_, err := c.Authenticate()
		err = advised(c, err)
		if err == nil || !strings.Contains(err.Error(), "450 desc ["+detail+"]") ||
			!strings.Contains(err.Error(), "generate a new one") ||
			!strings.Contains(err.Error(), "Tokeny") || strings.Contains(err.Error(), "whole token") {
			t.Errorf("%s: want KSeF's words and advice to generate a new token, got %v", detail, err)
		}
	}
}

func TestAdvisedLoginTokenOtherCause(t *testing.T) {
	cases := [][]string{
		{"Token nieaktywny"}, {"Token nie może być użyty w kontekście 1234567890"}, nil,
	}

	for _, details := range cases {
		c, srv := fakeKSeF(t, 450, 200)
		srv.AuthDetails = details

		want := strings.TrimSpace("450 desc " + strings.TrimPrefix(fmt.Sprint(details), "[]"))

		_, err := c.Authenticate()
		err = advised(c, err)
		if err == nil || !strings.Contains(err.Error(), want) ||
			!strings.Contains(err.Error(), "whole token") ||
			!strings.Contains(err.Error(), "NIP 1234567890 and env=test") ||
			!strings.Contains(err.Error(), "Tokeny") || strings.Contains(err.Error(), "generate a new one") {
			t.Errorf("%v: want KSeF's words and the things to check, got %v", details, err)
		}
	}
}

func TestAdvisedLoginRejected(t *testing.T) {
	c, _ := fakeKSeF(t, 403, 200)
	_, err := c.Authenticate()
	err = advised(c, err)
	if err == nil || !strings.Contains(err.Error(), "403") ||
		!strings.Contains(err.Error(), "env=test") {
		t.Errorf("want a login-rejected error carrying the status code, got %v", err)
	}
}

func TestAdvisedNeedsCredentials(t *testing.T) {
	c := newClient(Connection{Env: "test"})
	_, err := c.Authenticate()

	want := "nip and ksef_token (or $KSEF_TOKEN) must be set"
	if err = advised(c, err); err == nil || err.Error() != want {
		t.Errorf("got %v, want %q", err, want)
	}
}

func TestAdvisedSendErrors(t *testing.T) {
	cause := errors.New("POST host/path: 502 Bad Gateway")
	c := newClient(Connection{Env: "test", NIP: "1234567890"})

	cases := []struct {
		name string
		err  error
		want string
	}{
		{"maybe sent", &api.MaybeSentError{Session: "S-1", Err: cause},
			"POST host/path: 502 Bad Gateway - the invoice may have reached KSeF: " +
				"before sending it again, check with: ksef status S-1"},
		{"still processing", &api.NoVerdictError{Session: "S-1"},
			"sent, but KSeF is still processing it - wait a while, then check with: " +
				"ksef status S-1; do not resend until it has a verdict"},
		{"status unreadable", &api.NoVerdictError{Session: "S-1", Err: cause},
			"sent, but its status could not be read: POST host/path: 502 Bad Gateway - " +
				"wait a while, then check with: ksef status S-1; do not resend until it has a verdict"},
		{"another error", cause, cause.Error()},
	}

	for _, tc := range cases {
		if got := advised(c, tc.err); got == nil || got.Error() != tc.want {
			t.Errorf("%s: got %v, want %q", tc.name, got, tc.want)
		}
	}

	if advised(c, nil) != nil {
		t.Error("no error is no error")
	}
}

func TestAdvisedKeepsTheCause(t *testing.T) {
	cause := errors.New("connection reset")
	c := newClient(Connection{Env: "test"})

	got := advised(c, fmt.Errorf("KSeF login: %w", &api.MaybeSentError{Session: "S-1", Err: cause}))
	if !errors.Is(got, cause) || !strings.HasPrefix(got.Error(), "KSeF login: connection reset - ") {
		t.Errorf("got %v", got)
	}
}

// An invoice KSeF accepted whose receipt is not saved can be sent again: KSeF
// answers it as a duplicate and the receipt is saved then.
func TestNoReceiptAdvice(t *testing.T) {
	err := noReceipt("K-1", "S-1", "inv.upo.xml", errors.New("permission denied"))

	want := "KSeF holds the invoice as K-1, but its receipt is missing: permission denied - " +
		"fetch the receipt later with: ksef status S-1 inv.upo.xml, or send the same file again: " +
		"KSeF answers it as a duplicate and the receipt is saved"
	if err.Error() != want {
		t.Errorf("got %q, want %q", err, want)
	}
}
