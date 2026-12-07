package api

import (
	"crypto/rsa"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// tokenNIP finds the NIP a KSeF token names: a token reads like
// 20260101-EC-AAAA|nip-1234567890|deadbeef.
var tokenNIP = regexp.MustCompile(`\|nip-(\d{10})\|`)

// TokenNIP is the NIP the KSeF token names for its context, and whether it
// names one.
func TokenNIP(token string) (nip string, ok bool) {
	if m := tokenNIP.FindStringSubmatch(token); m != nil {
		return m[1], true
	}

	return "", false
}

const (
	pollAttempts  = 60
	loginAttempts = 3

	// defaultLoginDeadline is how long awaitLogin polls in all. A 429 wait
	// inside a poll counts, so the polls cannot add up to an hour.
	defaultLoginDeadline = 5 * time.Minute
)

// Authenticate logs in and returns the access token. It returns
// ErrNoCredentials when the client has no NIP or token. After a transport error
// that retrying can fix it tries again, up to loginAttempts times in all, which
// is safe because a login sends no invoice.
func (c *Client) Authenticate() (string, error) {
	for try := 1; ; try++ {
		token, err := c.login()
		if err == nil || !retryable(err) || try == loginAttempts {
			return token, err
		}

		c.warn(fmt.Sprintf("KSeF did not answer (%v) - trying again, %d of %d",
			err, try+1, loginAttempts))
		time.Sleep(c.pollInterval())
	}
}

// retryable says whether err is a transport error that a second try can fix: a
// timeout, a connection that was refused, reset or cut. A failed TLS handshake
// or a bad URL fails the same way again.
func retryable(err error) bool {
	var netErr net.Error

	return errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) ||
		errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ECONNRESET) ||
		errors.As(err, &netErr) && netErr.Timeout()
}

// ErrNoCredentials is the error of a login without a NIP or without a token:
// nothing was sent.
var ErrNoCredentials = errors.New("nip and token must be set")

// LoginRejectedError is KSeF's verdict that a login did not succeed.
type LoginRejectedError struct {
	Status StatusInfo
}

// Error is what KSeF said, in one line.
func (e *LoginRejectedError) Error() string {
	return "login rejected: " + e.Status.Text()
}

// TokenRefused says KSeF refused the token itself (status 450), as opposed to
// any other reason a login is rejected.
func (e *LoginRejectedError) TokenRefused() bool {
	return e.Status.Code == 450
}

// TokenExpired says KSeF's details name a token that is revoked or past its
// validity period.
func (e *LoginRejectedError) TokenExpired() bool {
	details := strings.ToLower(strings.Join(e.Status.Details, " "))

	return strings.Contains(details, "unieważniony") || strings.Contains(details, "poza okresem ważności")
}

// login exchanges the KSeF token for a short-lived access token:
// challenge, encrypted token submit, status poll, redeem.
//
// TODO: consider caching in c.CacheDir if it's too slow
func (c *Client) login() (string, error) {
	if c.NIP == "" || c.Token == "" {
		return "", ErrNoCredentials
	}

	base, err := c.resolveBaseURL()
	if err != nil {
		return "", err
	}

	reference, authToken, err := c.submitToken(base)
	if err != nil {
		return "", err
	}

	status, err := c.awaitLogin(base, reference, authToken)
	if err != nil {
		return "", err
	}

	if status.Code != 200 {
		return "", &LoginRejectedError{Status: status}
	}

	var tokens struct {
		AccessToken struct {
			Token string `json:"token"`
		} `json:"accessToken"`
	}
	if err := c.apiJSON("POST", base+"/auth/token/redeem", authToken, nil, &tokens); err != nil {
		return "", err
	}

	if tokens.AccessToken.Token == "" {
		return "", errors.New("login succeeded but KSeF returned no access token")
	}

	return tokens.AccessToken.Token, nil
}

// submitToken asks KSeF for a challenge and answers it with the token,
// encrypted. It returns the reference number of the login and the temporary
// token that reads its status.
func (c *Client) submitToken(base string) (reference, authToken string, err error) {
	var challenge struct {
		Challenge   string `json:"challenge"`
		TimestampMs int64  `json:"timestampMs"`
	}
	if err := c.apiJSON("POST", base+"/auth/challenge", "", nil, &challenge); err != nil {
		return "", "", err
	}

	var started struct {
		ReferenceNumber     string `json:"referenceNumber"`
		AuthenticationToken struct {
			Token string `json:"token"`
		} `json:"authenticationToken"`
	}
	err = c.withPublicKey("KsefTokenEncryption", func(pub *rsa.PublicKey, keyID string) error {
		plain := c.Token + "|" + strconv.FormatInt(challenge.TimestampMs, 10)
		encrypted, err := RSAOAEPEncrypt(pub, []byte(plain))
		if err != nil {
			return err
		}

		return c.apiJSON("POST", base+"/auth/ksef-token", "", map[string]any{
			"challenge":         challenge.Challenge,
			"contextIdentifier": map[string]string{"type": "Nip", "value": c.NIP},
			"encryptedToken":    base64.StdEncoding.EncodeToString(encrypted),
			"publicKeyId":       keyID,
		}, &started)
	})
	if err != nil {
		return "", "", err
	}

	return started.ReferenceNumber, started.AuthenticationToken.Token, nil
}

// awaitLogin polls the status of a login until KSeF has a verdict and returns
// it, whatever it is. It gives up with an error after pollAttempts polls or
// defaultLoginDeadline.
func (c *Client) awaitLogin(base, reference, authToken string) (StatusInfo, error) {
	var op struct {
		Status StatusInfo `json:"status"`
	}
	statusURL := base + "/auth/rev2/" + reference

	deadline := time.Now().Add(c.loginDeadlineOrDefault())
	for i := 0; ; i++ {
		err := c.apiJSON("GET", statusURL, authToken, nil, &op)

		var refused *refusedError
		if i == 0 && errors.As(err, &refused) && refused.status == http.StatusNotFound {
			// NOTE: an environment that does not serve rev2 yet answers 404, in such case - ask the old endpoint.
			// After 15 June 2027 this can go.
			statusURL = base + "/auth/" + reference
			err = c.apiJSON("GET", statusURL, authToken, nil, &op)
		}
		if err != nil {
			return StatusInfo{}, err
		}

		if op.Status.Code != 100 {
			return op.Status, nil
		}

		if i == pollAttempts || time.Now().After(deadline) {
			return StatusInfo{}, errors.New("login still in progress, giving up - try again in a moment")
		}

		time.Sleep(c.pollInterval())
	}
}
