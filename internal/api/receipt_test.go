package api

import (
	"strings"
	"testing"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api/apitest"
)

// the namespace of the UPO schema, as an attribute
const upoNS = ` xmlns="http://upo.schematy.mf.gov.pl/KSeF/v4-3"`

// A receipt covers a file when one document has the file's number and hash:
// the two must be in the same document.
func TestReceiptCovers(t *testing.T) {
	split := "<Potwierdzenie" + upoNS + ">" +
		"<Dokument><NumerKSeFDokumentu>K-1</NumerKSeFDokumentu><SkrotDokumentu>x</SkrotDokumentu></Dokument>" +
		"<Dokument><NumerKSeFDokumentu>K-2</NumerKSeFDokumentu><SkrotDokumentu>h</SkrotDokumentu></Dokument>" +
		"</Potwierdzenie>"
	padded := "<Potwierdzenie" + upoNS + "><Dokument><NumerKSeFDokumentu>\n K-1 \n</NumerKSeFDokumentu>" +
		"<SkrotDokumentu> h </SkrotDokumentu></Dokument></Potwierdzenie>"

	cases := []struct {
		name              string
		upo, number, hash string
		want              bool
	}{
		{"number and hash", apitest.Receipt("K-1", "h"), "K-1", "h", true},
		{"other hash", apitest.Receipt("K-1", "h"), "K-1", "other", false},
		{"other number", apitest.Receipt("K-1", "h"), "K-2", "h", false},
		{"split over two", split, "K-1", "h", false},
		{"second document", split, "K-2", "h", true},
		{"blanks are trimmed", padded, "K-1", "h", true},
	}

	for _, tc := range cases {
		got, err := ReceiptCovers([]byte(tc.upo), tc.number, tc.hash)
		if err != nil || got != tc.want {
			t.Errorf("%s: got %v, %v; want %v", tc.name, got, err, tc.want)
		}
	}
}

// Whatever the number, a receipt covers a file when any document has its hash.
func TestReceiptCoversHash(t *testing.T) {
	cases := []struct {
		name string
		hash string
		want bool
	}{
		{"the hash", "h", true},
		{"another hash", "other", false},
	}

	for _, tc := range cases {
		got, err := ReceiptCoversHash([]byte(apitest.Receipt("K-1", "h")), tc.hash)
		if err != nil || got != tc.want {
			t.Errorf("%s: got %v, %v; want %v", tc.name, got, err, tc.want)
		}
	}
}

// An empty hash or number is a mistake of the caller, not a receipt that covers
// whatever has none: even a receipt with an empty hash does not match it.
func TestReceiptCoversRefusesEmptyAsks(t *testing.T) {
	empty := apitest.Receipt("K-1", "")

	cases := []struct {
		name string
		ask  func() (bool, error)
	}{
		{"empty hash", func() (bool, error) { return ReceiptCovers([]byte(empty), "K-1", "") }},
		{"empty hash, any number", func() (bool, error) { return ReceiptCoversHash([]byte(empty), "") }},
		{"empty number", func() (bool, error) { return ReceiptCovers([]byte(apitest.Receipt("K-1", "h")), "", "h") }},
	}

	for _, tc := range cases {
		if got, err := tc.ask(); got || err == nil || !strings.Contains(err.Error(), "empty") {
			t.Errorf("%s: got %v, %v", tc.name, got, err)
		}
	}
}

// What is not a receipt is an error, not a "does not cover".
func TestReadReceiptRefusesWhatIsNoReceipt(t *testing.T) {
	cases := []struct {
		name, body, want string
	}{
		{"empty", "", ""},
		{"web page", "<html><body>maintenance</body></html>", "not Potwierdzenie"},
		{"no document", "<Potwierdzenie" + upoNS + "></Potwierdzenie>", "names no document"},
		{"not xml", "{}", ""},
		{"no namespace", "<Potwierdzenie><Dokument><NumerKSeFDokumentu>K-1</NumerKSeFDokumentu>" +
			"<SkrotDokumentu>h</SkrotDokumentu></Dokument></Potwierdzenie>", "namespace"},
		{"foreign namespace", strings.Replace(apitest.Receipt("K-1", "h"),
			"http://upo.schematy.mf.gov.pl/KSeF/v4-3", "http://example.com/KSeF/v4-3", 1), "namespace"},
		{"no version", strings.Replace(apitest.Receipt("K-1", "h"), "/v4-3", "/", 1), "namespace"},
		{"another document", `<Faktura xmlns="http://crd.gov.pl/wzor/2025/06/25/13775/"/>`, "not Potwierdzenie"},
	}

	for _, tc := range cases {
		documents, err := readReceipt([]byte(tc.body))
		if err == nil || len(documents) > 0 || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: read %v, %v", tc.name, documents, err)
		}

		if _, err := ReceiptCovers([]byte(tc.body), "K-1", "h"); err == nil {
			t.Errorf("%s: want an error", tc.name)
		}
	}
}

// A later version of the schema is still a receipt.
func TestReadReceiptTakesAnyVersionOfTheSchema(t *testing.T) {
	body := strings.Replace(apitest.Receipt("K-1", "h"), "v4-3", "v5-0", 1)

	documents, err := readReceipt([]byte(body))
	if err != nil || len(documents) != 1 {
		t.Errorf("got %+v, %v", documents, err)
	}
}

func TestReadReceipt(t *testing.T) {
	documents, err := readReceipt([]byte(apitest.Receipt("K-1", "h")))
	if err != nil || len(documents) != 1 || documents[0] != (receiptDocument{KsefNumber: "K-1", Hash: "h"}) {
		t.Errorf("got %+v, %v", documents, err)
	}
}

// A receipt names a KSeF number when one of its documents has it, whatever the
// hash. What is no receipt, or an empty number, is an error.
func TestReceiptNames(t *testing.T) {
	two := "<Potwierdzenie" + upoNS + ">" +
		"<Dokument><NumerKSeFDokumentu>K-1</NumerKSeFDokumentu><SkrotDokumentu>x</SkrotDokumentu></Dokument>" +
		"<Dokument><NumerKSeFDokumentu> K-2 </NumerKSeFDokumentu><SkrotDokumentu>h</SkrotDokumentu></Dokument>" +
		"</Potwierdzenie>"

	cases := []struct {
		name         string
		upo, number  string
		wantInReason string
	}{
		{"the number", apitest.Receipt("K-1", "h"), "K-1", ""},
		{"the second document", two, "K-2", ""},
		{"another number", apitest.Receipt("K-1", "h"), "K-3", "names no document with the KSeF number K-3"},
		{"empty body", "", "K-1", "EOF"},
		{"web page", "<html>maintenance</html>", "K-1", "Potwierdzenie"},
		{"empty number", apitest.Receipt("K-1", "h"), "", "empty"},
	}

	for _, tc := range cases {
		err := ReceiptNames([]byte(tc.upo), tc.number)
		if tc.wantInReason == "" && err != nil ||
			tc.wantInReason != "" && (err == nil || !strings.Contains(err.Error(), tc.wantInReason)) {
			t.Errorf("%s: got %v, want %q", tc.name, err, tc.wantInReason)
		}
	}
}
