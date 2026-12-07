package fa3

import (
	"bytes"
	"strings"
	"testing"
)

// fa2Invoice is the head of an FA(2) invoice: another namespace and form code,
// the same element names.
const fa2Invoice = `<?xml version="1.0" encoding="UTF-8"?>
<Faktura xmlns="http://crd.gov.pl/wzor/2023/06/29/12648/">
  <Naglowek><KodFormularza kodSystemowy="FA (2)" wersjaSchemy="1-0E">FA</KodFormularza></Naglowek>
  <Podmiot1><DaneIdentyfikacyjne><NIP>1234563218</NIP><Nazwa>S</Nazwa></DaneIdentyfikacyjne></Podmiot1>
  <Fa><P_1>2025-01-02</P_1><P_2>FV/9</P_2></Fa>
</Faktura>`

// ParseHead reads the head of an invoice of any FA version, with a byte order
// mark or a comment before the root, and fails with a message that says what
// is wrong.
func TestParseHead(t *testing.T) {
	rendered, err := vatInvoice().Render(testNow)
	if err != nil {
		t.Fatal(err)
	}

	noAttr := func(attr string) string {
		return strings.Replace(fa2Invoice, attr, "", 1)
	}

	cases := map[string]struct {
		in      []byte
		wantErr string // empty when the head must be read
		number  string
	}{
		"FA(3) as rendered": {in: rendered, number: "FV/1"},
		"FA(2)":             {in: []byte(fa2Invoice), number: "FV/9"},
		"byte order mark":   {in: append([]byte("\xef\xbb\xbf"), fa2Invoice...), number: "FV/9"},
		"comment first": {
			in:     []byte("<!-- from KSeF -->\n" + fa2Invoice),
			number: "FV/9",
		},
		"root not Faktura": {
			in:      []byte(`<?xml version="1.0"?><Other><Naglowek/></Other>`),
			wantErr: `the root element is "Other", not "Faktura"`,
		},
		"receipt as root": {
			in:      []byte(`<Potwierdzenie xmlns="urn:x"><Faktura/></Potwierdzenie>`),
			wantErr: `the root element is "Potwierdzenie"`,
		},
		"no kodSystemowy": {
			in:      []byte(noAttr(` kodSystemowy="FA (2)"`)),
			wantErr: "KodFormularza has no kodSystemowy",
		},
		"no wersjaSchemy": {
			in:      []byte(noAttr(` wersjaSchemy="1-0E"`)),
			wantErr: "KodFormularza has no wersjaSchemy",
		},
		"no seller NIP": {
			in:      []byte(noAttr(`<NIP>1234563218</NIP>`)),
			wantErr: "the seller NIP is missing",
		},
		"malformed": {
			in:      []byte(`<Faktura><Naglowek>`),
			wantErr: "unexpected EOF",
		},
		"not XML": {
			in:      []byte(`{"json": true}`),
			wantErr: "there is no XML element",
		},
		"empty": {
			wantErr: "there is no XML element",
		},
		"too large": {
			in:      bytes.Repeat([]byte(" "), maxHeadBytes+1),
			wantErr: "more than the 10485760 that are read",
		},
	}

	for name, tc := range cases {
		head, err := ParseHead(tc.in)

		switch {
		case tc.wantErr == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case tc.wantErr == "" && head.Number != tc.number:
			t.Errorf("%s: number %q, want %q", name, head.Number, tc.number)
		case tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)):
			t.Errorf("%s: got %v, want an error with %q", name, err, tc.wantErr)
		}
	}
}

// The head of a rendered invoice holds what the invoice said.
func TestParseHeadReadsTheFields(t *testing.T) {
	out, err := vatInvoice().Render(testNow)
	if err != nil {
		t.Fatal(err)
	}

	head, err := ParseHead(out)
	if err != nil {
		t.Fatal(err)
	}

	if head.Form.SystemCode != "FA (3)" || head.Form.SchemaVersion != "1-0E" ||
		head.SellerNIP != "1234563218" || head.Buyer.NIP != "9999999999" ||
		head.VAT1 != "10.03" || head.Total != "53.63" || len(head.Lines) != 2 {
		t.Errorf("head: %+v", head)
	}
}
