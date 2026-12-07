package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api"
	"codeberg.org/piotrkrzysztof/ksef-cli/internal/fa3"
)

// invoifyJSON is a two-line PLN invoice the way Invoify exports it: some numbers
// as strings, and the date as local midnight in UTC (1 March in Poland).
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

var testNow = time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC)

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

const sampleInvoice = `<?xml version="1.0" encoding="UTF-8"?>
<Faktura xmlns="http://crd.gov.pl/wzor/2025/06/25/13775/">
  <Naglowek>
    <KodFormularza kodSystemowy="FA (3)" wersjaSchemy="1-0E">FA</KodFormularza>
  </Naglowek>
  <Podmiot1><DaneIdentyfikacyjne><NIP>1234567890</NIP></DaneIdentyfikacyjne></Podmiot1>
  <Podmiot2><DaneIdentyfikacyjne><NIP>9999999999</NIP></DaneIdentyfikacyjne></Podmiot2>
  <Fa><P_1>2026-02-01</P_1></Fa>
</Faktura>
`

func writeInvoice(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "faktura.xml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// sendPath reads the invoice file and sends it, the way cmdSend does.
func sendPath(c *api.Client, path string) (*sent, error) {
	f, err := readInvoice(path)
	if err != nil {
		return nil, err
	}

	return sendFile(c, f)
}

// reportPath is sendPath with the outcome printed.
func reportPath(c *api.Client, path string, afterAccepted func(*fa3.Head)) error {
	f, err := readInvoice(path)
	if err != nil {
		return err
	}

	return sendAndReport(c, f, afterAccepted)
}
