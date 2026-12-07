package api

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// publicKeyCert is one entry of GET /security/public-key-certificates (unauthenticated).
// Certificate is base64 DER; Usage says what the key is for:
// "KsefTokenEncryption" for the auth flow,
// "SymmetricKeyEncryption" for the AES key of a session.
type publicKeyCert struct {
	Certificate string    `json:"certificate"`
	PublicKeyID string    `json:"publicKeyId"`
	Usage       []string  `json:"usage"`
	ValidFrom   time.Time `json:"validFrom"`
	ValidTo     time.Time `json:"validTo"`
}

// certCacheTTL is how long a cached certificate list is used without asking
// KSeF.
const certCacheTTL = 24 * time.Hour

// fetchPublicKeyCerts returns the environment's certificate list, cached in
// c.CacheDir for certCacheTTL. When the fetch fails it falls back to an older
// cache with a warning; pickCert still rejects a key that has expired.
func (c *Client) fetchPublicKeyCerts() ([]publicKeyCert, error) {
	certs, _, err := c.certList(true)

	return certs, err
}

// certList is fetchPublicKeyCerts with a choice: useCache false skips the
// fresh cache and asks KSeF. cached says the list came from a cache that was
// still within certCacheTTL.
func (c *Client) certList(useCache bool) (certs []publicKeyCert, cached bool, err error) {
	cache := c.certCachePath()
	if st, err := os.Stat(cache); useCache && err == nil && c.now().Sub(st.ModTime()) < certCacheTTL {
		if certs, err := readCerts(cache); err == nil {
			return certs, true, nil
		}
	}

	base, err := c.resolveBaseURL()
	if err != nil {
		return nil, false, err
	}

	url := base + "/security/public-key-certificates"
	body, err := c.apiCall("GET", url, "", nil)
	if err != nil {
		if certs, cacheErr := readCerts(cache); cacheErr == nil {
			c.warn(fmt.Sprintf("%v - using cached public keys", err))
			return certs, false, nil
		}

		return nil, false, err
	}

	if err := json.Unmarshal(body, &certs); err != nil {
		return nil, false, fmt.Errorf("%s: %w", url, err)
	}

	if err := os.MkdirAll(c.CacheDir, 0o700); err == nil {
		_ = os.WriteFile(cache, body, 0o600)
	}

	return certs, false, nil
}

func (c *Client) certCachePath() string {
	return filepath.Join(c.CacheDir, "public-keys-"+c.Env+".json")
}

func readCerts(path string) ([]publicKeyCert, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var certs []publicKeyCert
	if err := json.Unmarshal(b, &certs); err != nil {
		return nil, err
	}

	return certs, nil
}

// pickCert returns the certificate with the given usage that is valid at now.
// When several are valid, as during a planned rotation, it takes the one with
// the latest ValidFrom, as KSeF's documentation advises.
//
// See sections 3.2.1 and 4.1 at
// https://github.com/CIRFMF/ksef-api/blob/main/bezpieczenstwo/klucze-publiczne-do-szyfrowania.md
func pickCert(certs []publicKeyCert, usage string, now time.Time) (*publicKeyCert, error) {
	var best *publicKeyCert
	for i := range certs {
		c := &certs[i]
		if !slices.Contains(c.Usage, usage) {
			continue
		}
		if now.Before(c.ValidFrom) || now.After(c.ValidTo) {
			continue
		}

		if best == nil || c.ValidFrom.After(best.ValidFrom) {
			best = c
		}
	}

	if best == nil {
		return nil, fmt.Errorf("no currently-valid certificate with usage=%s", usage)
	}

	return best, nil
}

// PublicKeyFor picks the environment's RSA public key for the given usage,
// with the publicKeyId that tells KSeF which key was used. When a cached list
// has no valid key for the usage, the list is fetched once more, because KSeF may have published a successor since.
func (c *Client) PublicKeyFor(usage string) (*rsa.PublicKey, string, error) {
	certs, cached, err := c.certList(true)
	if err != nil {
		return nil, "", err
	}

	picked, err := pickCert(certs, usage, c.now())
	if err != nil && cached {
		if certs, _, err = c.certList(false); err != nil {
			return nil, "", err
		}

		picked, err = pickCert(certs, usage, c.now())
	}
	if err != nil {
		return nil, "", err
	}

	der, err := base64.StdEncoding.DecodeString(picked.Certificate)
	if err != nil {
		return nil, "", fmt.Errorf("certificate %s: %w", picked.PublicKeyID, err)
	}

	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, "", fmt.Errorf("certificate %s: %w", picked.PublicKeyID, err)
	}

	pub, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok {
		return nil, "", fmt.Errorf(
			"certificate %s: not an RSA key (%T)", picked.PublicKeyID, cert.PublicKey,
		)
	}

	return pub, picked.PublicKeyID, nil
}

// withPublicKey runs op with the environment's key for the usage. When KSeF
// answers that it does not know the key or has withdrawn it (21470), the cached
// list may be out of date. It is then dropped, fetched again, and op runs once
// more. op must be safe to run twice: KSeF refused the first run before acting
// on it.
func (c *Client) withPublicKey(usage string, op func(pub *rsa.PublicKey, keyID string) error) error {
	for try := 0; ; try++ {
		pub, keyID, err := c.PublicKeyFor(usage)
		if err != nil {
			return err
		}

		err = op(pub, keyID)

		var refused *refusedError
		if try == 0 && errors.As(err, &refused) && refused.keyRejected() {
			_ = os.Remove(c.certCachePath()) // a missing file is as good as a removed one
			continue
		}

		return err
	}
}
