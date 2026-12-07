package fa3

import (
	"encoding/xml"
	"io"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// Every layout writes the net price and value in P_9A and P_11. P_9B and P_11A
// are for the gross method of art. 106e ust. 7 i 8, which computes tax from
// the gross value; none of these invoices does.
func TestRenderLinesShowNetPrices(t *testing.T) {
	cases := map[string]*Invoice{
		"exempt":     exemptInvoice(),
		"vat":        vatInvoice(),
		"eu service": euServiceInvoice(),
	}

	for name, inv := range cases {
		if err := inv.Normalise(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		out, err := inv.Render(testNow)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		s := string(out)
		if !strings.Contains(s, "<P_9A>") || !strings.Contains(s, "<P_11>") ||
			strings.Contains(s, "<P_9B>") || strings.Contains(s, "<P_11A>") {
			t.Errorf("%s: want P_9A and P_11, not P_9B or P_11A:\n%s", name, s)
		}
	}
}

// An invoice built by hand renders to FA(3).
func TestRenderForeignInvoice(t *testing.T) {
	inv := foreignInvoice()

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
		"<NIP>1234563218</NIP>",
		"<KodUE>DE</KodUE>\n      <NrVatUE>123</NrVatUE>\n      <Nazwa>Kupiec &amp; Co</Nazwa>",
		"<KodKraju>DE</KodKraju>\n      <AdresL1>Str. 1",
		"<KodWaluty>EUR</KodWaluty>\n    <P_1>2026-03-01</P_1>\n    <P_1M>Kraków</P_1M>",
		"<P_15>160.00</P_15>",
		"<P_8B>0.3</P_8B>\n      <P_9A>33.3333</P_9A>\n      <P_11>10.00</P_11>",
		// a value over 256 characters is split into two entries
		"<Wartosc>" + strings.Repeat("ż", 256) + "</Wartosc>",
		"<Wartosc>" + strings.Repeat("ż", 44) + "</Wartosc>",
		"<P_8A>godz.</P_8A>\n      <P_8B>1.5</P_8B>\n      <P_9A>100.00</P_9A>",
		"<KursWaluty>4.25</KursWaluty>",
		"<NrRB>PL61109010140000071219812874</NrRB>\n        <SWIFT>WBKPPLPP</SWIFT>",
		"<NrZamowienia>PO-7</NrZamowienia>",
		"<P_19A>art. 113 ust. 1 ",
	}

	for _, want := range wanted {
		if !strings.Contains(string(out), want) {
			t.Errorf("missing %s\n%s", want, out)
		}
	}

	if _, err := ParseHead(out); err != nil {
		t.Errorf("the result does not read back as an FA invoice: %v", err)
	}
}

// Rendering leaves the invoice as it was: the creation time and the default
// exemption basis go into a copy, so a second render gives the same answer.
func TestRenderDoesNotChangeTheInvoice(t *testing.T) {
	inv := &Invoice{
		Number: "FV/1", Currency: "PLN", Issued: "2026-03-01",
		Seller: Party{Name: "S", Addr1: "A 1", NIP: "1234563218"},
		Buyer:  Party{Name: "B", Addr1: "B 2", NIP: "9999999999"},
		Lines:  []Line{{Name: "Usługa", Quantity: 1, UnitPrice: 100}},
	}
	before := *inv

	first, err := inv.Render(testNow)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(first), "<P_19A>art. 113") {
		t.Errorf("the default exemption basis is missing:\n%s", first)
	}
	if !reflect.DeepEqual(*inv, before) {
		t.Errorf("Render changed the invoice:\nbefore %+v\nafter  %+v", before, *inv)
	}

	second, err := inv.Render(testNow.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}

	if !SameInvoice(first, second) || string(first) == string(second) {
		t.Errorf("two renderings should differ in the creation time only:\n%s\n%s", first, second)
	}
	if !reflect.DeepEqual(*inv, before) {
		t.Errorf("the second Render changed the invoice: %+v", *inv)
	}
}

// Render escapes the plain string fields too, so that even an invoice nobody
// normalised or validated comes out as well-formed XML.
func TestRenderEscapesEveryField(t *testing.T) {
	cases := map[string]struct {
		inv  func() *Invoice
		want []string
	}{
		"seller and buyer NIP": {func() *Invoice {
			inv := exemptInvoice()
			inv.Seller.NIP, inv.Buyer.NIP = "1<2", "3&4"
			return inv
		}, []string{"<NIP>1&lt;2</NIP>", "<NIP>3&amp;4</NIP>"}},
		"EU VAT number": {func() *Invoice {
			inv := foreignInvoice()
			inv.Buyer.VAT = "D<&1"
			return inv
		}, []string{"<KodUE>D&lt;</KodUE>", "<NrVatUE>&amp;1</NrVatUE>"}},
		"countries": {func() *Invoice {
			inv := foreignInvoice()
			inv.Seller.Country, inv.Buyer.Country = "P<L", "D&E"
			return inv
		}, []string{"<KodKraju>P&lt;L</KodKraju>", "<KodKraju>D&amp;E</KodKraju>"}},
		"buyer other id": {func() *Invoice {
			inv := foreignInvoice()
			inv.Buyer.VAT, inv.Buyer.OtherID, inv.Buyer.Country = "", "id", "X<"
			return inv
		}, []string{"<KodKraju>X&lt;</KodKraju>\n      <NrID>id</NrID>"}},
		"currency and rate": {func() *Invoice {
			inv := foreignInvoice()
			inv.Currency, inv.Rate = "E<R", `4"2`
			return inv
		}, []string{"<KodWaluty>E&lt;R</KodWaluty>", "<KursWaluty>4&#34;2</KursWaluty>"}},
		"dates": {func() *Invoice {
			inv := exemptInvoice()
			inv.Issued, inv.SaleDate, inv.DueDate, inv.PaidDate = "1<", "2&", "3>", "4'"
			return inv
		}, []string{"<P_1>1&lt;</P_1>", "<P_6>2&amp;</P_6>", "<Termin>3&gt;</Termin>",
			"<DataZaplaty>4&#39;</DataZaplaty>"}},
		"payment form": {func() *Invoice {
			inv := exemptInvoice()
			inv.PaymentForm = "6<"
			return inv
		}, []string{"<FormaPlatnosci>6&lt;</FormaPlatnosci>"}},
	}

	for name, tc := range cases {
		out, err := tc.inv().Render(testNow)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}

		if err := wellFormed(out); err != nil {
			t.Errorf("%s: the XML is malformed: %v\n%s", name, err, out)
		}
		for _, want := range tc.want {
			if !strings.Contains(string(out), want) {
				t.Errorf("%s: missing %s\n%s", name, want, out)
			}
		}
	}
}

// wellFormed reads every token of the XML.
func wellFormed(b []byte) error {
	dec := xml.NewDecoder(strings.NewReader(string(b)))
	for {
		if _, err := dec.Token(); err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
	}
}

// Descriptions lists the line descriptions, then the extras; blanks collapse,
// a key is cut at 256 characters and a value over 256 is split.
func TestDescriptions(t *testing.T) {
	long := Text(strings.Repeat("ż", 300))

	cases := map[string]struct {
		inv  Invoice
		want []Extra
	}{
		"none": {Invoice{Lines: []Line{{Name: "U"}}}, nil},
		"line description": {
			Invoice{Lines: []Line{{Name: "A"}, {Name: "B", Description: "opis"}}},
			[]Extra{{Line: 2, Key: "Opis", Value: "opis"}},
		},
		"extras after the descriptions": {
			Invoice{
				Lines:  []Line{{Name: "A", Description: "d"}},
				Extras: []Extra{{Key: "k", Value: "v"}, {Line: 1, Key: "k2", Value: "v2"}},
			},
			[]Extra{{1, "Opis", "d"}, {0, "k", "v"}, {1, "k2", "v2"}},
		},
		"blanks collapse": {
			Invoice{Extras: []Extra{{Key: "k", Value: " a \t b\n\nc "}}},
			[]Extra{{0, "k", "a b c"}},
		},
		"empty value": {Invoice{Extras: []Extra{{Key: "k", Value: " \t"}}}, nil},
		"long value is split": {
			Invoice{Extras: []Extra{{Key: "k", Value: long}}},
			[]Extra{{0, "k", Text(strings.Repeat("ż", 256))}, {0, "k", Text(strings.Repeat("ż", 44))}},
		},
		"long key is cut": {
			Invoice{Extras: []Extra{{Key: Text(strings.Repeat("ż", 300)), Value: "v"}}},
			[]Extra{{0, Text(strings.Repeat("ż", 256)), "v"}},
		},
	}

	for name, tc := range cases {
		if got := tc.inv.Descriptions(); !slices.Equal(got, tc.want) && len(got)+len(tc.want) != 0 {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}
}

// Two renderings are one invoice when only the creation time differs.
func TestSameInvoice(t *testing.T) {
	const a = "<Faktura><DataWytworzeniaFa>2026-03-02T10:00:00Z</DataWytworzeniaFa><P_2>1</P_2></Faktura>"

	cases := map[string]struct {
		a, b string
		want bool
	}{
		"identical": {a, a, true},
		"other time": {
			a, strings.Replace(a, "10:00:00", "11:30:00", 1), true},
		"other number": {a, strings.Replace(a, "<P_2>1<", "<P_2>2<", 1), false},
		"time missing in one": {
			a, "<Faktura><P_2>1</P_2></Faktura>", true},
		"no time in either, equal":   {"<a/>", "<a/>", true},
		"no time in either, differs": {"<a/>", "<b/>", false},
		"empty":                      {"", "", true},
	}

	for name, tc := range cases {
		if got := SameInvoice([]byte(tc.a), []byte(tc.b)); got != tc.want {
			t.Errorf("%s: SameInvoice = %v, want %v", name, got, tc.want)
		}
	}
}
