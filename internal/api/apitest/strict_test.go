package apitest

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

// The fake holds the client to the spelling of the specification: encoding/json
// would let "FormCode" pass for "formCode".
func TestBodyProblem(t *testing.T) {
	good := `{"formCode":{"systemCode":"a","schemaVersion":"b","value":"c"},` +
		`"encryption":{"encryptedSymmetricKey":"d","initializationVector":"e","publicKeyId":"f"}}`
	send := `{"invoiceHash":"a","invoiceSize":1,"encryptedInvoiceHash":"b","encryptedInvoiceSize":2,` +
		`"encryptedInvoiceContent":"c"}`

	cases := []struct {
		name string
		body string
		want shape
		with string // what the problem must say; empty for none
	}{
		{"exact", good, openSessionShape, ""},
		{"no body", "", nil, ""},
		{"unwanted body", `{}`, nil, "no request body"},
		{"capital", strings.Replace(good, `"formCode"`, `"FormCode"`, 1), openSessionShape, "FormCode"},
		{"nested capital", strings.Replace(good, `"systemCode"`, `"SystemCode"`, 1), openSessionShape,
			"formCode.systemCode"},
		{"extra", strings.Replace(good, `"encryption"`, `"extra":1,"encryption"`, 1), openSessionShape, "extra"},
		{"missing", `{"formCode":{"systemCode":"a","schemaVersion":"b","value":"c"}}`, openSessionShape,
			"encryption"},
		{"not json", `nope`, openSessionShape, "not JSON"},
		{"integers", send, sendInvoiceShape, ""},
		{"number as string", strings.Replace(send, `"invoiceSize":1`, `"invoiceSize":"x"`, 1), sendInvoiceShape,
			"invoiceSize is a string, the specification has an integer"},
		{"fraction as integer", strings.Replace(send, `"invoiceSize":1`, `"invoiceSize":1.5`, 1), sendInvoiceShape,
			"invoiceSize is a number, the specification has an integer"},
		{"string as number", strings.Replace(send, `"invoiceHash":"a"`, `"invoiceHash":7`, 1), sendInvoiceShape,
			"invoiceHash is an integer, the specification has a string"},
		{"object as string", strings.Replace(good, `"value":"c"`, `"value":{}`, 1), openSessionShape,
			"formCode.value is an object, the specification has a string"},
		{"string as object", strings.Replace(good, `"formCode":{"systemCode":"a","schemaVersion":"b","value":"c"}`,
			`"formCode":"x"`, 1), openSessionShape, "formCode is a string, the specification has an object"},
		{"array as string", strings.Replace(send, `"invoiceHash":"a"`, `"invoiceHash":["a"]`, 1), sendInvoiceShape,
			"invoiceHash is an array, the specification has a string"},
		{"null as string", strings.Replace(send, `"invoiceHash":"a"`, `"invoiceHash":null`, 1), sendInvoiceShape,
			"invoiceHash is null, the specification has a string"},
	}

	for _, tc := range cases {
		got := bodyProblem([]byte(tc.body), tc.want)
		if tc.with == "" && got != "" || tc.with != "" && !strings.Contains(got, tc.with) {
			t.Errorf("%s: problem %q, want one that says %q", tc.name, got, tc.with)
		}
	}
}

// The query parameters are the names of the specification, with values it
// allows: a page size of 10 to 250, a page offset of 0 or more, and a sort order
// of Asc or Desc.
func TestQueryProblem(t *testing.T) {
	cases := []struct {
		name  string
		query string
		with  string // what the problem must say; empty for none
	}{
		{"exact", "pageOffset=0&pageSize=250&sortOrder=Asc", ""},
		{"smallest page", "pageOffset=3&pageSize=10&sortOrder=Desc", ""},
		{"page too small", "pageOffset=0&pageSize=9&sortOrder=Asc", "pageSize"},
		{"page too large", "pageOffset=0&pageSize=251&sortOrder=Asc", "pageSize"},
		{"page not a number", "pageOffset=0&pageSize=x&sortOrder=Asc", "pageSize"},
		{"negative offset", "pageOffset=-1&pageSize=10&sortOrder=Asc", "pageOffset"},
		{"sort order of other case", "pageOffset=0&pageSize=10&sortOrder=asc", "sortOrder"},
		{"unknown sort order", "pageOffset=0&pageSize=10&sortOrder=Newest", "sortOrder"},
		{"missing", "pageOffset=0&pageSize=10", "sortOrder"},
		{"extra", "pageOffset=0&pageSize=10&sortOrder=Asc&x=1", "x"},
		{"twice", "pageOffset=0&pageOffset=1&pageSize=10&sortOrder=Asc", "more than once"},
	}

	for _, tc := range cases {
		values, err := url.ParseQuery(tc.query)
		if err != nil {
			t.Fatal(err)
		}

		got := queryProblem(values, metadataQuery)
		if tc.with == "" && got != "" || tc.with != "" && !strings.Contains(got, tc.with) {
			t.Errorf("%s: problem %q, want one that says %q", tc.name, got, tc.with)
		}
	}
}

// A date range is at most 100 days in UTC, whatever zone its ends are written in.
func TestRangeProblem(t *testing.T) {
	from := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	warsaw := time.FixedZone("CET", 3600)

	cases := []struct {
		name     string
		from, to time.Time
		with     string // what the problem must say; empty for none
	}{
		{"three months", from, time.Date(2025, 3, 31, 23, 59, 59, 0, time.UTC), ""},
		{"100 days", from, from.AddDate(0, 0, 100), ""},
		{"a second more", from, from.AddDate(0, 0, 100).Add(time.Second), "100 days"},
		{"four months", from, from.AddDate(0, 4, 0), "100 days"},
		{"zone of the end counts as UTC", from, from.AddDate(0, 0, 100).In(warsaw), ""},
		{"zone of the start counts as UTC", from.In(warsaw), from.AddDate(0, 0, 100).Add(30 * time.Minute), "100 days"},
		{"empty", from, from, "not after"},
		{"backwards", from, from.Add(-time.Hour), "not after"},
	}

	for _, tc := range cases {
		got := rangeProblem(tc.from, tc.to)
		if tc.with == "" && got != "" || tc.with != "" && !strings.Contains(got, tc.with) {
			t.Errorf("%s: problem %q, want one that says %q", tc.name, got, tc.with)
		}
	}
}

// A wrong key or IV is an error, not a panic.
func TestAESDecryptRefusesWhatItCannotUse(t *testing.T) {
	key, iv := make([]byte, 32), make([]byte, 16)
	block := make([]byte, 16)

	cases := []struct {
		name        string
		key, iv, ct []byte
		with        string
	}{
		{"short key", key[:16], iv, block, "key is 16 bytes"},
		{"no key", nil, iv, block, "key is 0 bytes"},
		{"short IV", key, iv[:8], block, "IV is 8 bytes"},
		{"no IV", key, nil, block, "IV is 0 bytes"},
		{"ciphertext of no block", key, iv, block[:5], "block size"},
		{"padding that is no padding", key, iv, block, "padding"},
	}

	for _, tc := range cases {
		_, err := aesDecrypt(tc.key, tc.iv, tc.ct)
		if err == nil || !strings.Contains(err.Error(), tc.with) {
			t.Errorf("%s: got %v, want an error that says %q", tc.name, err, tc.with)
		}
	}
}

// The ids the fake makes have the forms KSeF gives them.
func TestIDsHaveTheFormsOfKSeF(t *testing.T) {
	s := New(t, 200, 200, "x")

	cases := []struct {
		name   string
		id     string
		length int
	}{
		{"session", s.Session, 36},
		{"invoice", s.InvoiceRef, 36},
		{"original session", s.OriginalSession, 36},
		{"login", s.authRef, 36},
		{"token key", s.TokenKeyID, 44},
		{"session key", s.SessionKeyID, 44},
		{"KSeF number", s.KsefNumber, 35},
		{"original KSeF number", s.OriginalKsefNumber, 35},
		{"listed KSeF number", ListedKsefNumber("2025-01-01"), 35},
	}

	for _, tc := range cases {
		if len(tc.id) != tc.length {
			t.Errorf("the %s is %d characters, want %d: %q", tc.name, len(tc.id), tc.length, tc.id)
		}
	}

	for _, number := range []string{s.KsefNumber, s.OriginalKsefNumber, ListedKsefNumber("2025-01-01")} {
		if number[10] != '-' || number[19] != '-' || number[32] != '-' {
			t.Errorf("a KSeF number of the wrong form: %q", number)
		}
	}
}
