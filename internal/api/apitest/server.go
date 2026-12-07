// Package apitest is a fake KSeF server for tests of the API client and of the
// commands that use it. It serves the auth, session, query and download
// endpoints in the shapes the specification gives, checks what the client sends
// against them, and lets a test inject faults. It imports no code of the tool,
// so the tests of every package can use it.
package apitest

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Faults are the ways a test can make the server misbehave. A zero Faults is a
// server that answers as KSeF does when nothing is wrong.
type Faults struct {
	DropsSend     bool         // the invoice request is cut without an answer
	SendCode      int          // the invoice request is answered with this HTTP status
	CloseFails    bool         // closing a session is answered with 500
	UPOFails      bool         // both receipt endpoints answer 404
	DupNoSession  bool         // a duplicate's status names no original session
	DupNoOriginal bool         // a duplicate's status names neither original number nor session
	SessionEmpty  bool         // the session holds no invoice
	Escapes       bool         // the numbers KSeF sends back carry a terminal escape
	UPOBody       *string      // what the sent invoice's receipt endpoint answers, instead of a receipt
	OriginalUPO   *string      // what the original invoice's receipt endpoint answers, instead of a receipt
	StatusCode    atomic.Int32 // when set, the status the sent invoice ends with, over the one the server was made with
	NoRev2        bool         // the rev2 login status endpoint answers 404
	AuthDetails   []string     // the details KSeF gives a failed login
	RefusesKeys   bool         // every key is refused with 21470

	// The number of invoice status calls that fail with 502, of logins whose
	// first request gets no answer, and of requests to the session and query
	// endpoints that are answered with 429 and a Retry-After of RetryAfter seconds.
	StatusFailures, LoginDrops, Throttles atomic.Int32
	RetryAfter                            int

	// The metadata query fails with 502 from this request on, counting from 1.
	QueriesFailFrom atomic.Int32

	// The most records the metadata query reaches. When set, the server answers
	// from a stored archive, one invoice a day of 2025, and cuts it there with
	// isTruncated, as KSeF does at 10 000.
	TruncateAt int
}

// Server is a fake KSeF. The fields are set after New and before the first
// request, except the counters, which a test may also change while it runs.
type Server struct {
	URL string // the base URL of the API, to hand to the client under test

	// the NIP a token login must name; a test that sends the invoice of
	// another seller sets it
	NIP string

	Faults

	// the key ids KSeF accepts for the token and for the session's symmetric key
	TokenKeyID, SessionKeyID string

	// the window the key list gives for both keys; zero for the whole of
	// 2000 to 2100, so that the certificate is valid whatever day a test's
	// clock stands on
	KeysValidFrom, KeysValidTo time.Time
	Invoice                    string // the invoice a send must carry; empty for any
	OriginalHash               string // the document hash in the original invoice's receipt

	// The ids the server hands out, made when it starts. The first session it
	// opens, and the first invoice posted, get these; later ones get new ids.
	Session, InvoiceRef, KsefNumber string

	// The invoice a status of 440 names as the original when no earlier send
	// has put an invoice of the same seller, type and number into KSeF.
	OriginalSession, OriginalKsefNumber string

	// What the server recorded.
	SentHash    string       // the hash of the invoice it last took, which its receipt names
	Rev2Polls   atomic.Int32 // calls to the rev2 login status endpoint
	Queries     atomic.Int32 // metadata queries
	KeyFetches  atomic.Int32 // fetches of the public key list
	StatusPolls atomic.Int32 // calls to the invoice status endpoint, the failed ones too

	authRef, challenge string
	stored             string // the invoice a pull answers with

	mu     sync.Mutex
	bodies map[string][][]byte // the request bodies, by request name

	state    sync.Mutex
	sessions map[string]*session
	accepted map[string]*invoice // the accepted invoices, by seller, type and number
	posted   int                 // the invoices made so far

	invoiceCode int // the status the sent invoice ends with
}

// record keeps the raw body of a request for Bodies.
func (s *Server) record(name string, body []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.bodies == nil {
		s.bodies = map[string][][]byte{}
	}
	s.bodies[name] = append(s.bodies[name], body)
}

// Bodies returns the raw bodies the server took for the named request, in
// order. The names are "token" (POST /auth/ksef-token), "open session",
// "send invoice" and "metadata query"; "challenge", "redeem" and "close" are
// requests the specification gives no body, and their bodies are empty.
func (s *Server) Bodies(name string) [][]byte {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.bodies[name])
}

// publicKeyCert is one entry of the public key list.
type publicKeyCert struct {
	Certificate string    `json:"certificate"`
	PublicKeyID string    `json:"publicKeyId"`
	Usage       []string  `json:"usage"`
	ValidFrom   time.Time `json:"validFrom"`
	ValidTo     time.Time `json:"validTo"`
}

// statusInfo is the status object of an asynchronous answer.
type statusInfo struct {
	Code        int               `json:"code"`
	Description string            `json:"description"`
	Details     []string          `json:"details"`
	Extensions  map[string]string `json:"extensions"`
}

// invoiceState is one invoice of a session.
type invoiceState struct {
	ReferenceNumber string     `json:"referenceNumber"`
	InvoiceNumber   string     `json:"invoiceNumber"`
	KsefNumber      any        `json:"ksefNumber"` // null until KSeF has given one
	Status          statusInfo `json:"status"`
}

// hangUp takes the request and cuts the line without answering.
func hangUp(w http.ResponseWriter) {
	conn, _, _ := w.(http.Hijacker).Hijack()
	_ = conn.Close() // the point is to cut the line
}

// Receipt returns a receipt reduced to the one document the client reads.
func Receipt(number, hash string) string {
	return fmt.Sprintf(`<Potwierdzenie xmlns="http://upo.schematy.mf.gov.pl/KSeF/v4-3"><Dokument>`+
		`<NumerKSeFDokumentu>%s</NumerKSeFDokumentu>`+
		`<SkrotDokumentu>%s</SkrotDokumentu></Dokument></Potwierdzenie>`, number, hash)
}

// sha256B64 is the base64 SHA-256 digest KSeF request bodies carry.
func sha256B64(b []byte) string {
	sum := sha256.Sum256(b)
	return base64.StdEncoding.EncodeToString(sum[:])
}

// aesDecrypt undoes AES-256-CBC with PKCS7 padding, as a KSeF session does.
// It answers an error, not a panic, for a key or an IV of the wrong length.
func aesDecrypt(key, iv, ciphertext []byte) ([]byte, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("the AES-256 key is %d bytes, want 32", len(key))
	}
	if len(iv) != aes.BlockSize {
		return nil, fmt.Errorf("the IV is %d bytes, want %d", len(iv), aes.BlockSize)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	if len(ciphertext) == 0 || len(ciphertext)%aes.BlockSize != 0 {
		return nil, errors.New("ciphertext is not a multiple of the AES block size")
	}

	plain := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(plain, ciphertext)

	n := int(plain[len(plain)-1])
	if n == 0 || n > aes.BlockSize || !bytes.HasSuffix(plain, bytes.Repeat([]byte{byte(n)}, n)) {
		return nil, errors.New("invalid PKCS7 padding")
	}

	return plain[:len(plain)-n], nil
}

// randomHex is n random upper-case hexadecimal digits.
func randomHex(n int) string {
	b := make([]byte, (n+1)/2)
	_, _ = rand.Read(b) // it never fails

	return strings.ToUpper(hex.EncodeToString(b))[:n]
}

// reference is a reference number of the form KSeF gives: 36 characters, with
// the kind of the thing in the middle (SO a session, AU a login).
func reference(date, kind string) string {
	return fmt.Sprintf("%s-%s-%s-%s-%s", date, kind, randomHex(10), randomHex(10), randomHex(2))
}

// ksefNumber is a KSeF number of the 35-character form of KSeF 2.0.
func ksefNumber(date string) string {
	return fmt.Sprintf("1234567890-%s-%s-%s", date, randomHex(12), randomHex(2))
}

// KeyID is a public key id of the form KSeF gives: the base64 of 32 bytes, 44
// characters.
func KeyID() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // it never fails

	return base64.StdEncoding.EncodeToString(b)
}

// New starts a fake KSeF that fails the test when a request is malformed.
// authCode and invoiceCode are the statuses the login and the sent
// invoice end with. invoice is the invoice a send must carry, which a pull
// returns and whose hash the original's receipt names. The server is closed
// when the test ends.
func New(t *testing.T, authCode, invoiceCode int, sample string) *Server {
	t.Helper()

	s := &Server{
		NIP:                "1234567890",
		TokenKeyID:         KeyID(),
		SessionKeyID:       KeyID(),
		Invoice:            sample,
		OriginalHash:       sha256B64([]byte(sample)),
		Session:            reference("20260301", "SO"),
		InvoiceRef:         reference("20260301", "IN"),
		KsefNumber:         ksefNumber("20260301"),
		OriginalSession:    reference("20260101", "SO"),
		OriginalKsefNumber: ksefNumber("20260101"),
		authRef:            reference("20260301", "AU"),
		challenge:          reference("20260301", "CR"),
		stored:             sample,
		sessions:           map[string]*session{},
		accepted:           map[string]*invoice{},
	}

	key, der := certificate(t)
	rt := &router{t: t, s: s, mux: http.NewServeMux(), key: key}
	rt.keys(der)
	rt.login(authCode)
	rt.session(invoiceCode)
	rt.queries()

	srv := httptest.NewServer(rt.mux)
	t.Cleanup(srv.Close)
	s.URL = srv.URL

	return s
}

// The window of the certificate the key list gives, valid whatever day the
// clock of a test stands on.
var (
	certFrom = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	certTo   = time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)
)

// certificate makes the key the fake decrypts with and its self-signed
// certificate, in DER.
func certificate(t *testing.T) (*rsa.PrivateKey, []byte) {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}

	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "fake ksef"},
		NotBefore:    certFrom,
		NotAfter:     certTo,
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}

	return key, der
}

// accessToken is the bearer token of every call after the login; the endpoints
// that take it are the ones KSeF limits by rate.
const accessToken = "access-token"

// router registers the handlers of one fake server.
type router struct {
	t   *testing.T
	s   *Server
	mux *http.ServeMux
	key *rsa.PrivateKey // what the fake decrypts with
}

// on registers a handler that insists on the given bearer token ("" for none).
// A call with the access token may be answered with 429 first.
func (rt *router) on(pattern, bearer string, h http.HandlerFunc) {
	rt.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); bearer != "" && got != "Bearer "+bearer {
			rt.t.Errorf("%s: bad Authorization %q", r.URL.Path, got)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if bearer == accessToken && rt.s.throttle(w) {
			return
		}

		h(w, r)
	})
}

// throttle answers with 429 while the Throttles fault has any left, and says
// whether it did.
func (s *Server) throttle(w http.ResponseWriter) bool {
	if s.Throttles.Load() <= 0 {
		return false
	}
	s.Throttles.Add(-1)

	w.Header().Set("Retry-After", fmt.Sprint(s.RetryAfter))
	reply(w, http.StatusTooManyRequests, map[string]any{"status": statusInfo{
		Code: 429, Description: "Too Many Requests", Details: []string{"Przekroczono limit żądań."},
	}})

	return true
}

// reply answers with status and v as JSON.
func reply(w http.ResponseWriter, status int, v any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v) // a client that left is the test's problem, not the fake's
}

// refuse answers with 400 and the one exception KSeF gives for the refusal.
func refuse(w http.ResponseWriter, code int, description string, details ...string) {
	reply(w, http.StatusBadRequest, map[string]any{"exception": map[string]any{"exceptionDetailList": []map[string]any{{
		"exceptionCode":        code,
		"exceptionDescription": description,
		"details":              details,
	}}}})
}
