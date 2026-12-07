package main

import (
	"errors"
	"fmt"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api"
)

// advised adds to an error of the API client what the user should do about it,
// in terms of this tool: its commands, its config keys and $KSEF_TOKEN. The
// client names none of them. Any other error comes back as it is.
func advised(c *api.Client, err error) error {
	var rejected *api.LoginRejectedError
	var maybeSent *api.MaybeSentError
	var noVerdict *api.NoVerdictError
	var unnamed *api.UnnamedDuplicateError

	switch {
	case err == nil:
		return nil
	case errors.Is(err, api.ErrNoCredentials):
		return errors.New("nip and ksef_token (or $KSEF_TOKEN) must be set")
	case errors.As(err, &rejected):
		return fmt.Errorf("%w - %s", err, loginAdvice(c, rejected))
	case errors.As(err, &maybeSent):
		return fmt.Errorf("%w - the invoice may have reached KSeF: before sending it "+
			"again, check with: ksef status %s", err, maybeSent.Session)
	case errors.As(err, &unnamed):
		return fmt.Errorf("%w - look at the session with: ksef status %s", err, unnamed.Session)
	case errors.As(err, &noVerdict):
		return fmt.Errorf("%w - wait a while, then check with: ksef status %s; "+
			"do not resend until it has a verdict", err, noVerdict.Session)
	}

	return err
}

// loginAdvice is what to do about a login KSeF rejected. When the token itself
// was refused, KSeF names the cause in the details: only a token that is
// revoked or past its validity period needs a new one.
func loginAdvice(c *api.Client, rejected *api.LoginRejectedError) string {
	switch {
	case rejected.TokenRefused() && rejected.TokenExpired():
		return "the token is no longer valid - generate a new one in Aplikacja Podatnika " +
			"(the Tokeny tab) and put it in KSEF_TOKEN"
	case rejected.TokenRefused():
		return fmt.Sprintf("check that KSEF_TOKEN holds the whole token, that it was made for NIP %s "+
			"and env=%s, and that it is active in Aplikacja Podatnika (the Tokeny tab)", c.NIP, c.Env)
	}

	return fmt.Sprintf("check that the token was created for env=%s", c.Env)
}
