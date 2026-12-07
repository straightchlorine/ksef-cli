package convert

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Every kind of invoice the tool writes is checked against the official FA(3)
// schema, when xmllint is there to do it.
func TestInvoiceSchema(t *testing.T) {
	if _, err := exec.LookPath("xmllint"); err != nil {
		t.Skip("xmllint not installed; schema not checked")
	}

	converted := func(in []byte, o Options) func() ([]byte, error) {
		return func() ([]byte, error) { return convertXML(in, o, testNow, noRates) }
	}

	euros := invoifyJSON(func(s string) string { return strings.Replace(s, `"PLN"`, `"EUR"`, 1) })
	dued := invoifyJSON(func(s string) string {
		return strings.Replace(s, `"currency":`, `"dueDate": "2026-03-15", "currency":`, 1)
	})

	noID := invoifyJSON(replace(`{"key": "nip", "value": "9999999999"}`, ``))
	greek := euroDraft("Greece", `{"key": "VAT", "value": "GR 123456789"}`)

	cases := map[string]func() ([]byte, error){
		"exempt, PLN, NIP buyer":   converted(invoifyJSON(nil), Options{}),
		"unpaid with a due date":   converted(dued, Options{Payment: "transfer"}),
		"paid, with the extras":    converted(extrasJSON(), Options{Paid: true, Place: "Wrocław"}),
		"euros at a given rate":    converted(euros, Options{Rate: "4.2", Unit: "szt."}),
		"EU service":               converted(euroJSON(true), Options{EUService: true, Rate: "4.2"}),
		"23% VAT":                  converted(invoifyJSON(withVAT), Options{}),
		"Greek VAT typed with GR":  converted(greek, Options{Rate: "4.2"}),
		"other buyer identifier":   converted(euroJSON(true), Options{Rate: "4.2", BuyerID: "HRB 1"}),
		"buyer without identifier": converted(noID, Options{BuyerCountry: "DE"}),
	}

	for name, build := range cases {
		out, err := build()
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}

		f := filepath.Join(t.TempDir(), "invoice.xml")
		if err := os.WriteFile(f, out, 0o600); err != nil {
			t.Fatal(err)
		}

		schema := filepath.Join("..", "fa3", "testdata", "fa3", "schemat_FA(3)_v1-0E.xsd")
		if b, err := exec.Command("xmllint", "--noout", "--nonet", "--schema", schema, f).CombinedOutput(); err != nil {
			t.Errorf("%s does not validate:\n%s\n%s", name, b, out)
		}
	}
}
