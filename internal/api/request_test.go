package api

import (
	"encoding/json"
	"slices"
	"sort"
	"testing"
	"time"
)

// keyPaths lists every key of a raw JSON object as a dotted path, sorted. It
// decodes into a map, which keeps the case of the keys. Decoding into a struct
// would accept a key of the wrong case.
func keyPaths(t *testing.T, raw []byte) []string {
	t.Helper()

	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("not a JSON object: %v: %q", err, raw)
	}

	var walk func(prefix string, obj map[string]any) []string
	walk = func(prefix string, obj map[string]any) []string {
		var out []string
		for k, v := range obj {
			out = append(out, prefix+k)
			if sub, ok := v.(map[string]any); ok {
				out = append(out, walk(prefix+k+".", sub)...)
			}
		}

		return out
	}

	out := walk("", decoded)
	sort.Strings(out)

	return out
}

// wantKeys fails the test unless the raw body has exactly the keys given, which
// are written out by hand from KSeF's OpenAPI specification (open-api.json).
func wantKeys(t *testing.T, what string, raw []byte, want ...string) {
	t.Helper()
	sort.Strings(want)

	if got := keyPaths(t, raw); !slices.Equal(got, want) {
		t.Errorf("%s sends the keys\n  %v\nthe specification names\n  %v", what, got, want)
	}
}

// onlyBody is the one body the fake recorded under name.
func onlyBody(t *testing.T, bodies [][]byte, name string) []byte {
	t.Helper()

	if len(bodies) != 1 {
		t.Fatalf("%d %s requests, want 1", len(bodies), name)
	}

	return bodies[0]
}

// The keys of the requests of a send are those of the specification: POST /auth/ksef-token
// (InitTokenAuthenticationRequest), POST /sessions/online (OpenOnlineSessionRequest)
// and the invoice (SendInvoiceRequest).
func TestRequestKeysOfASend(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	if _, err := c.SendInvoice([]byte(sampleInvoice), sampleForm()); err != nil {
		t.Fatal(err)
	}

	wantKeys(t, "the token request", onlyBody(t, srv.Bodies("token"), "token"),
		"challenge", "contextIdentifier", "contextIdentifier.type", "contextIdentifier.value",
		"encryptedToken", "publicKeyId")

	wantKeys(t, "the open session request",
		onlyBody(t, srv.Bodies("open session"), "open session"),
		"formCode", "formCode.systemCode", "formCode.schemaVersion", "formCode.value",
		"encryption", "encryption.encryptedSymmetricKey", "encryption.initializationVector",
		"encryption.publicKeyId")

	wantKeys(t, "the send invoice request",
		onlyBody(t, srv.Bodies("send invoice"), "send invoice"),
		"invoiceHash", "invoiceSize", "encryptedInvoiceHash", "encryptedInvoiceSize",
		"encryptedInvoiceContent")
}

// POST /auth/challenge, POST /auth/token/redeem and POST .../close have no
// request body in the specification.
func TestRequestsWithoutBody(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	if _, err := c.SendInvoice([]byte(sampleInvoice), sampleForm()); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"challenge", "redeem", "close"} {
		bodies := srv.Bodies(name)
		if len(bodies) != 1 || len(bodies[0]) != 0 {
			t.Errorf("the %s request carries %q, the specification gives it no body", name, bodies)
		}
	}
}

// POST /invoices/query/metadata: InvoiceQueryFilters.
func TestRequestKeysOfAQuery(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	c.Now = func() time.Time { return time.Date(2025, 8, 15, 0, 0, 0, 0, time.UTC) }
	from, to := time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC), time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC)
	if _, err := c.ListInvoices(false, from, to); err != nil {
		t.Fatal(err)
	}

	wantKeys(t, "the metadata query", onlyBody(t, srv.Bodies("metadata query"), "metadata query"),
		"subjectType", "dateRange", "dateRange.dateType", "dateRange.from", "dateRange.to")
}
