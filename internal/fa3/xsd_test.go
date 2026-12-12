package fa3

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Every kind of invoice Render writes validates against the official FA(3)
// schema, when xmllint is there to do it.
func TestRenderedInvoicesValidateAgainstTheSchema(t *testing.T) {
	if _, err := exec.LookPath("xmllint"); err != nil {
		t.Skip("xmllint not installed; schema not checked")
	}

	withRate := func(rate int) func() *Invoice {
		return func() *Invoice {
			inv := vatInvoice()
			inv.VATRate, inv.DeclaredTotal = rate, 0

			return inv
		}
	}

	cases := map[string]func() *Invoice{
		"exempt":                exemptInvoice,
		"VAT 23%":               withRate(23),
		"VAT 8%":                withRate(8),
		"VAT 5%":                withRate(5),
		"EU service":            euServiceInvoice,
		"euros, EU VAT buyer":   foreignInvoice,
		"every field at limits": atLimits,
	}

	for name, build := range cases {
		inv := build()
		if err := inv.Normalise(); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if err := inv.Validate(); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}

		out, err := inv.Render(testNow)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}

		if problems := schemaProblems(t, out); problems != "" {
			t.Errorf("%s does not validate:\n%s\n%s", name, problems, out)
		}
	}
}

// schemaProblems is what xmllint says of the invoice against the official
// FA(3) schema, empty when it validates. The test is skipped without xmllint.
func schemaProblems(t *testing.T, invoice []byte) string {
	t.Helper()

	if _, err := exec.LookPath("xmllint"); err != nil {
		t.Skip("xmllint not installed; schema not checked")
	}

	schema, err := filepath.Abs(filepath.Join("testdata", "fa3", "schemat_FA(3)_v1-0E.xsd"))
	if err != nil {
		t.Fatal(err)
	}

	file := filepath.Join(t.TempDir(), "invoice.xml")
	if err := os.WriteFile(file, invoice, 0o600); err != nil {
		t.Fatal(err)
	}

	b, err := exec.Command("xmllint", "--noout", "--nonet", "--schema", schema, file).CombinedOutput()
	if err != nil {
		return string(b)
	}

	return ""
}
