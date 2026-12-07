package fa3

import (
	"strings"
	"testing"
)

// The three numbers on a line agree: printed quantity x printed price, as
// exact decimals rounded half up, is the printed sum.
func TestLineQtyPriceAndSum(t *testing.T) {
	cases := []struct {
		qty, price            float64
		wantQty, wantP, wantS string
	}{
		{1, 1.005, "1", "1.005", "1.01"},
		{3, 0.335, "3", "0.335", "1.01"},
		{0.1234567, 1000000, "0.123457", "1000000.00", "123457.00"},
		{0.1 + 0.2, 33.3333, "0.3", "33.3333", "10.00"},
		{1.5, 100, "1.5", "100.00", "150.00"},
		{7, 0.01, "7", "0.01", "0.07"},
		{123456789, 12345.67, "123456789", "12345.67", "1524156776253.63"},
	}

	for _, tc := range cases {
		l := Line{Quantity: tc.qty, UnitPrice: tc.price}
		if l.Qty() != tc.wantQty || l.Price() != tc.wantP || l.Sum() != tc.wantS {
			t.Errorf("%v x %v: got %s x %s = %s, want %s x %s = %s", tc.qty, tc.price,
				l.Qty(), l.Price(), l.Sum(), tc.wantQty, tc.wantP, tc.wantS)
		}
	}
}

// The net sum adds the line sums as cents, so floats do not drift.
func TestInvoiceNetAndGrossWithoutVAT(t *testing.T) {
	inv := Invoice{Lines: []Line{{Quantity: 1, UnitPrice: 0.1}, {Quantity: 1, UnitPrice: 0.2}}}
	if inv.Net() != "0.30" || inv.Gross() != "0.30" {
		t.Errorf("net %s, gross %s", inv.Net(), inv.Gross())
	}
}

// An invoice with VAT renders net prices, the VAT on their sum and the gross
// total: 43.60, 10.03 and 53.63 for the two items of vatInvoice.
func TestRenderInvoiceWithVAT(t *testing.T) {
	inv := vatInvoice()

	if err := inv.Normalise(); err != nil {
		t.Fatal(err)
	}
	if err := inv.Validate(); err != nil {
		t.Fatal(err)
	}

	out, err := inv.Render(testNow)
	if err != nil {
		t.Fatal(err)
	}

	wanted := []string{
		"<P_13_1>43.60</P_13_1>\n    <P_14_1>10.03</P_14_1>\n    <P_15>53.63</P_15>",
		"<Zwolnienie>\n        <P_19N>1</P_19N>\n      </Zwolnienie>",
		"<P_8B>20</P_8B>\n      <P_9A>0.90</P_9A>\n      <P_11>18.00</P_11>\n      <P_12>23</P_12>",
	}
	unwanted := []string{"P_13_7", "P_19A", "P_9B", "P_11A", ">zw<"}

	for _, want := range wanted {
		if !strings.Contains(string(out), want) {
			t.Errorf("missing %s\n%s", want, out)
		}
	}

	for _, unwanted := range unwanted {
		if strings.Contains(string(out), unwanted) {
			t.Errorf("an invoice with VAT should not have %s", unwanted)
		}
	}
}

// Each rate has its own pair of total fields; VAT is rounded half up.
func TestInvoiceVATBucketAndTotals(t *testing.T) {
	cases := []struct {
		rate       int
		net        float64
		bucket     int
		vat, gross string
	}{
		{23, 1200, 1, "276.00", "1476.00"},
		{8, 100, 2, "8.00", "108.00"},
		{5, 19.99, 3, "1.00", "20.99"},
		{23, 0.50, 1, "0.12", "0.62"}, // 0.115 rounds up
		{23, 0.02, 1, "0.00", "0.02"}, // 0.0046 rounds down
		{0, 100, 0, "0.00", "100.00"},
		{7, 100, 0, "7.00", "107.00"}, // a rate without a pair of fields has no bucket
	}

	for _, tc := range cases {
		inv := Invoice{VATRate: tc.rate, Lines: []Line{{Quantity: 1, UnitPrice: tc.net}}}
		if inv.VATBucket() != tc.bucket || inv.VAT() != tc.vat || inv.Gross() != tc.gross {
			t.Errorf("%d%% of %v: bucket %d, VAT %s, gross %s", tc.rate, tc.net,
				inv.VATBucket(), inv.VAT(), inv.Gross())
		}
	}
}

// Form is the payment form that was set, a transfer when only an account is
// given, and empty when neither is.
func TestInvoiceForm(t *testing.T) {
	cases := map[string]struct {
		form, account Text
		want          string
	}{
		"nothing":                 {"", "", ""},
		"account only":            {"", "PL61109010140000071219812874", "6"},
		"form with an account":    {"1", "PL61109010140000071219812874", "1"},
		"form without an account": {"2", "", "2"},
		"form is a plain string":  {"7", "", "7"},
	}

	for name, tc := range cases {
		inv := Invoice{PaymentForm: string(tc.form), Account: tc.account}
		if got := inv.Form(); got != tc.want {
			t.Errorf("%s: Form() = %q, want %q", name, got, tc.want)
		}
	}
}

// KodUE is the two-letter prefix and NrVatUE the rest; a value shorter than a
// prefix gives no prefix and the value whole.
func TestPartyKodUEAndNrVatUE(t *testing.T) {
	cases := map[string]struct{ kod, nr string }{
		"DE123456789": {"DE", "123456789"},
		"EL1":         {"EL", "1"},
		"PL":          {"PL", ""},
		"D":           {"", "D"},
		"":            {"", ""},
	}

	for vat, want := range cases {
		p := Party{VAT: vat}
		if p.KodUE() != want.kod || p.NrVatUE() != want.nr {
			t.Errorf("VAT %q: KodUE %q, NrVatUE %q; want %q, %q",
				vat, p.KodUE(), p.NrVatUE(), want.kod, want.nr)
		}
	}
}

// A Text prints escaped for XML, and a character XML cannot hold becomes U+FFFD.
func TestTextString(t *testing.T) {
	cases := map[Text]string{
		"":             "",
		"plain":        "plain",
		"Kupiec & Co":  "Kupiec &amp; Co",
		"<a href='x'>": "&lt;a href=&#39;x&#39;&gt;",
		`say "hi"`:     "say &#34;hi&#34;",
		"zażółć":       "zażółć",
		"a\tb\nc\rd":   "a&#x9;b&#xA;c&#xD;d",
		"a\x00b":       "a\ufffdb",
		"a\xffb":       "a\ufffdb",
		"a\uffffb":     "a\ufffdb",
	}

	for in, want := range cases {
		if got := in.String(); got != want {
			t.Errorf("Text(%q).String() = %q, want %q", string(in), got, want)
		}
	}
}
