package convert

import (
	"errors"
	"strings"
	"testing"
	"time"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/fa3"
)

// noRates is a rate lookup for a test that needs none: it finds nothing.
func noRates(currency, date string) (Rate, error) {
	return Rate{}, errors.New("no exchange rates in this test")
}

// rateOf is a lookup that answers every question with the same table and
// remembers the last question as "CURRENCY DATE".
func rateOf(mid string) (lookup RateLookup, asked *string) {
	asked = new(string)
	lookup = func(currency, date string) (Rate, error) {
		*asked = currency + " " + date
		return Rate{Mid: mid, Table: "40/A/NBP/2026", Date: date}, nil
	}

	return lookup, asked
}

// convertXML is the FA(3) XML of a draft converted with the options.
func convertXML(in []byte, o Options, now time.Time, rates RateLookup) ([]byte, error) {
	res, err := Draft(in, o, now, rates)
	if err != nil {
		return nil, err
	}

	return res.XML, nil
}

// invoifyJSON is a two-line PLN invoice the way Invoify exports it: numbers as
// strings or JSON numbers, which the reader takes alike, and the date as local
// midnight in UTC (1 March in Poland).
func invoifyJSON(edit func(string) string) []byte {
	s := `{
  "sender": {"name": "Jan & Syn <sp. j.>", "address": "Prosta 1", "zipCode": "00-001",
    "city": "Warszawa", "country": "Poland", "email": "", "phone": "+48 600 100 200",
    "customInputs": [{"key": "NIP", "value": "123-456-32-18"}]},
  "receiver": {"name": "Kupiec", "address": "Krzywa 2", "zipCode": "00-002",
    "city": "Kraków", "country": "Polska", "email": "", "phone": "",
    "customInputs": [{"key": "nip", "value": "9999999999"}]},
  "details": {"invoiceNumber": "FV/1", "invoiceDate": "2026-02-28T23:00:00.000Z",
    "currency": "PLN",
    "items": [{"name": "Usługa", "quantity": "2", "unitPrice": "100.50"},
              {"name": "Dojazd", "quantity": 1, "unitPrice": 49}],
    "taxDetails": {"amount": 0}, "discountDetails": {"amount": 0},
    "shippingDetails": {"cost": 0}, "totalAmount": 250}
}`

	if edit != nil {
		s = edit(s)
	}

	return []byte(s)
}

// headOf reads back the head of a converted invoice.
func headOf(t *testing.T, out []byte) *fa3.Head {
	t.Helper()

	head, err := fa3.ParseHead(out)
	if err != nil {
		t.Fatal(err)
	}

	return head
}

var testNow = time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC)

// extrasJSON carries what Invoify offers beyond the basics.
func extrasJSON() []byte {
	return invoifyJSON(func(s string) string {
		s = strings.Replace(s, `{"key": "nip", "value": "9999999999"}`,
			`{"key": "nip", "value": "9999999999"}, {"key": "Steuernummer", "value": "12/3"}`, 1)
		s = strings.Replace(s, `{"key": "NIP", "value": "123-456-32-18"}`,
			`{"key": "NIP", "value": "123-456-32-18"}, {"key": "swift", "value": "ALBPPLPW"}`, 1)
		s = strings.Replace(s, `"name": "Usługa",`, `"name": "Usługa", "description": "Opis <1>",`, 1)
		return strings.Replace(s, `"currency":`,
			`"purchaseOrderNumber": "PO-1", "paymentTerms": "7 dni", "currency":`, 1)
	})
}

// euroJSON is the sample invoice in euros, for a buyer with an EU VAT number
// when withVAT is set.
func euroJSON(withVAT bool) []byte {
	return invoifyJSON(func(s string) string {
		s = strings.Replace(s, `"PLN"`, `"EUR"`, 1)
		if withVAT {
			s = strings.Replace(s, `"Polska"`, `"Germany"`, 1)
			s = strings.Replace(s, `{"key": "nip", "value": "9999999999"}`,
				`{"key": "VAT", "value": "DE 450511115"}`, 1)
		}

		return s
	})
}

// foreignInvoice is built by hand, with no Invoify involved: euros at a rate,
// an EU buyer, an account with SWIFT, and the optional blocks.
func foreignInvoice() *fa3.Invoice {
	return &fa3.Invoice{
		Number: "FV/1", Currency: "eur", Issued: "2026-03-01", Rate: "4.25",
		PlaceOfIssue: "Kraków", OrderNumber: "PO-7",
		Seller: fa3.Party{Name: "Jan", Addr1: "Prosta 1", Addr2: "00-001 Warszawa", NIP: "123-456-32-18"},
		Buyer: fa3.Party{Name: "Kupiec & Co", Addr1: "Str. 1", Addr2: "Berlin", VAT: "de 123",
			Country: "Niemcy"},
		Lines: []fa3.Line{{Name: "Usługa", Unit: "godz.", Quantity: 1.5, UnitPrice: 100},
			// 0.1+0.2 is 0.30000000000000004 as a float; a price finer than a grosz
			{Name: "Drobne", Quantity: 0.1 + 0.2, UnitPrice: 33.3333}},
		Account: "PL61109010140000071219812874", SWIFT: "WBKPPLPP",
		Extras: []fa3.Extra{{Key: "Uwagi", Value: fa3.Text(strings.Repeat("ż", 300))}},
	}
}

// vatInvoice is a PLN invoice with 23% VAT on two items: 20 kWh at 0.90 and one
// piece at 25.60, with a declared total that is not rounded.
func vatInvoice() *fa3.Invoice {
	return &fa3.Invoice{
		Number: "FV/1", Currency: "PLN", Issued: "2026-03-01", VATRate: 23,
		Seller: fa3.Party{Name: "S", Addr1: "A 1", NIP: "1234563218"},
		Buyer:  fa3.Party{Name: "B", Addr1: "B 2", NIP: "9999999999"},
		Lines: []fa3.Line{{Name: "Energia", Unit: "kWh", Quantity: 20, UnitPrice: 0.90},
			{Name: "Dystrybucja", Quantity: 1, UnitPrice: 25.60}},
		DeclaredTotal: 53.628, // unrounded, as Invoify may carry it
	}
}

func isASCII(s string) bool {
	for _, r := range s {
		if r > 0x7f {
			return false
		}
	}

	return true
}
