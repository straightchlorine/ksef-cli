package apitest

import (
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
)

// unknownKey is KSeF's answer to a key id it does not know or has withdrawn.
func unknownKey(w http.ResponseWriter) {
	refuse(w, 21470, "Przesłany identyfikator klucza jest nieznany lub wskazuje na wycofany klucz.")
}

// keys serves the list of public keys: the certificate der for the token and
// for the session's symmetric key, valid for the window the certificate has
// unless the test set one.
func (rt *router) keys(der []byte) {
	s := rt.s

	rt.on("GET /security/public-key-certificates", "", func(w http.ResponseWriter, _ *http.Request) {
		s.KeyFetches.Add(1)

		from, to := certFrom, certTo
		if !s.KeysValidFrom.IsZero() {
			from, to = s.KeysValidFrom, s.KeysValidTo
		}

		cert := func(id, usage string) publicKeyCert {
			return publicKeyCert{
				Certificate: base64.StdEncoding.EncodeToString(der),
				PublicKeyID: id,
				Usage:       []string{usage},
				ValidFrom:   from,
				ValidTo:     to,
			}
		}

		reply(w, 200, []publicKeyCert{
			cert(s.TokenKeyID, "KsefTokenEncryption"),
			cert(s.SessionKeyID, "SymmetricKeyEncryption"),
		})
	})
}

// login serves the endpoints of a login: challenge, token, status and redeem.
// authCode is the status the login ends with, after one poll that says it is
// in progress.
func (rt *router) login(authCode int) {
	t, s := rt.t, rt.s

	rt.on("POST /auth/challenge", "", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := s.body(t, w, r, "challenge", nil); !ok {
			return
		}

		if s.LoginDrops.Load() > 0 {
			s.LoginDrops.Add(-1)
			hangUp(w)
			return
		}
		reply(w, 200, map[string]any{"challenge": s.challenge, "timestampMs": 1700000000123})
	})

	rt.on("POST /auth/ksef-token", "", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Challenge         string
			ContextIdentifier struct{ Type, Value string }
			EncryptedToken    string
			PublicKeyID       string `json:"publicKeyId"`
		}

		body, ok := s.body(t, w, r, "token", tokenShape)
		if !ok {
			return
		}

		if err := json.Unmarshal(body, &req); err != nil {
			t.Errorf("ksef-token body: %v", err)
		}
		if s.RefusesKeys || req.PublicKeyID != s.TokenKeyID {
			unknownKey(w)
			return
		}
		if req.Challenge != s.challenge || req.ContextIdentifier.Type != "Nip" ||
			req.ContextIdentifier.Value != "1234567890" {
			t.Errorf("ksef-token request: %+v", req)
		}

		ct, _ := base64.StdEncoding.DecodeString(req.EncryptedToken)
		plain, err := rsa.DecryptOAEP(sha256.New(), nil, rt.key, ct, nil)
		if err != nil || string(plain) != "secret-token|1700000000123" {
			t.Errorf("encryptedToken decrypts to %q, err %v", plain, err)
		}

		reply(w, 202, map[string]any{
			"referenceNumber":     s.authRef,
			"authenticationToken": map[string]string{"token": "auth-token"},
		})
	})

	authPolls := 0
	authStatus := func(w http.ResponseWriter, _ *http.Request) {
		code := authCode
		if authPolls++; authPolls == 1 {
			code = 100
		}
		reply(w, 200, map[string]any{"status": statusInfo{Code: code, Description: "desc",
			Details: s.AuthDetails}})
	}

	rt.on("GET /auth/rev2/"+s.authRef, "auth-token", func(w http.ResponseWriter, r *http.Request) {
		s.Rev2Polls.Add(1)
		if s.NoRev2 {
			http.NotFound(w, r)
			return
		}
		authStatus(w, r)
	})

	rt.on("GET /auth/"+s.authRef, "auth-token", func(w http.ResponseWriter, r *http.Request) {
		if !s.NoRev2 {
			t.Error("the old status endpoint was used although rev2 answers")
		}
		authStatus(w, r)
	})

	rt.on("POST /auth/token/redeem", "auth-token", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := s.body(t, w, r, "redeem", nil); !ok {
			return
		}

		reply(w, 200, map[string]any{"accessToken": map[string]string{"token": accessToken}})
	})
}
