package main

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api"
	"codeberg.org/piotrkrzysztof/ksef-cli/internal/fa3"
)

func TestPrintSummary(t *testing.T) {
	head, err := fa3.ParseHead([]byte(sampleInvoice))
	if err != nil {
		t.Fatal(err)
	}

	head.Number, head.Total, head.Currency, head.VAT1 = "FV/1", "10.00", "EUR", "1.87"
	head.Buyer.KodUE, head.Buyer.NrVatUE, head.Buyer.Name = "DE", "123", "Kupiec"
	head.Buyer.NIP = ""
	head.SaleFrom, head.SaleTo = "2026-01-01", "2026-01-31"
	head.Lines = []fa3.HeadLine{
		{Name: "Usługa", Quantity: "2", Price: "5.00", Rate: "4.2", VATRate: "23"},
		{Name: "Dojazd", Quantity: "1", Unit: "szt."}, {}, {}, {}}
	got := captured(t, func(w *os.File) { printSummary(w, head) })

	want := "" +
		"  invoice: FV/1, issued 2026-02-01, sale 2026-01-01 to 2026-01-31\n" +
		"  seller:  NIP 1234567890\n" +
		"  buyer:   Kupiec, VAT DE123\n" +
		"  item:    Usługa, 2 x 5.00, net + 23% VAT\n" +
		"  item:    Dojazd, 1 szt.\n" +
		"  item:    ... and 2 more\n" +
		"  total:   10.00 EUR at 4.2, of which VAT 1.87\n"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestPrintSummaryLabelsTheItemsOfACorrection(t *testing.T) {
	head, err := fa3.ParseHead([]byte(sampleInvoice))
	if err != nil {
		t.Fatal(err)
	}

	head.Lines = []fa3.HeadLine{
		{Name: "Usługa", Quantity: "1", Price: "5.00", Before: "1"},
		{Name: "Usługa", Quantity: "1", Price: "5.00"},
		{Name: "Dojazd", Quantity: "1", Before: "1"}, {Name: "Dojazd", Quantity: "1"},
	}

	got := captured(t, func(w *os.File) { printSummary(w, head) })
	for _, want := range []string{"  before:  Usługa, 1 x 5.00\n", "  after:   Usługa, 1 x 5.00\n",
		"  before:  Dojazd, 1\n", "  item:    ... and 1 more\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q:\n%s", want, got)
		}
	}
}

var ansiCode = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func TestColourXML(t *testing.T) {
	in := sampleInvoice + `<a x="1 > 0" y='2'/><!-- c --><b>t &amp; u</b>`
	got := colourXML([]byte(in))
	if plain := regexp.MustCompile(`\x1b\[[0-9;]*m`).ReplaceAll(got, nil); string(plain) != in {
		t.Errorf("colouring changed the text:\n%s", plain)
	}

	want := "\x1b[2m<\x1b[0m\x1b[36mKodFormularza\x1b[0m " +
		"\x1b[33mkodSystemowy\x1b[0m\x1b[2m=\x1b[0m\x1b[32m\"FA (3)\"\x1b[0m"
	if !bytes.Contains(got, []byte(want)) {
		t.Errorf("tag name, attribute and value are not coloured as expected:\n%q", got)
	}
}

func TestForeignTextIsCleaned(t *testing.T) {
	const evil = "\x1b]0;pwned\x07\u009b2J"

	head, err := fa3.ParseHead([]byte(sampleInvoice))
	if err != nil {
		t.Fatal(err)
	}

	head.SellerName = "Seller" + evil
	if got := captured(t, func(w *os.File) { printSummary(w, head) }); strings.ContainsAny(got, "\x1b\x07\u009b") {
		t.Errorf("summary: %q", got)
	}

	inv := api.InvoiceMeta{IssueDate: "2026-04-02", InvoiceNumber: "FV/1" + evil, Currency: "EUR",
		GrossAmount: "1", InvoicingMode: "Online", KsefNumber: "K-1"}
	inv.Buyer.Name = "Buyer" + evil
	if got := captured(t, func(w *os.File) { printList(w, []api.InvoiceMeta{inv}, false) }); strings.ContainsAny(got, "\x1b\x07\u009b") {
		t.Errorf("list: %q", got)
	}

	xml := []byte("<a>x" + evil + "y\r\n\t<b c=\"v" + evil + "\"/></a>\n")
	for _, colour := range []bool{false, true} {
		got := ansiCode.ReplaceAll(forTerminal(xml, colour), nil)
		if strings.ContainsAny(string(got), "\x1b\x07\u009b\r\t") {
			t.Errorf("invoice on a terminal, colour %v: %q", colour, got)
		}
		if !strings.Contains(string(got), "x]0;pwned2Jy\n  <") {
			t.Errorf("invoice on a terminal, colour %v: the text changed too much: %q", colour, got)
		}
	}

	number := "5265877635-20260301-0100A0B1C2D3-E4"
	if got := pullHint(number + evil); got != "" {
		t.Errorf("hint: %q", got)
	}
	if got := pullHint(number); strings.ContainsAny(got, "\x1b\x07\u009b") || got == "" {
		t.Errorf("hint: %q", got)
	}

	st := api.StatusInfo{Code: 440, Description: "Duplikat" + evil, Details: []string{"a" + evil},
		Extensions: map[string]string{"k": evil}}
	if got := st.Text(); strings.ContainsAny(got, "\x1b\x07\u009b") {
		t.Errorf("status text: %q", got)
	}
}

// To a file or a pipe the invoice is written byte for byte, whatever it holds: that is
// the contract of ksef pull and of convert to stdout.
func TestShowInvoiceToAPipeIsUntouched(t *testing.T) {
	xml := "<a>\t<b>x\x1b]0;pwned\x07y\r</b></a>"

	var err error
	got := capturing(t, &os.Stdout, func() { err = showInvoice([]byte(xml), nil, "status", nil) })

	if err != nil || got != xml {
		t.Errorf("err %v, wrote %q, want %q", err, got, xml)
	}
}

func TestForeignTextStaysOnItsLine(t *testing.T) {
	const fake = "x\n  total:   0.01 PLN\r\n\tnote"

	head, err := fa3.ParseHead([]byte(sampleInvoice))
	if err != nil {
		t.Fatal(err)
	}

	plain := captured(t, func(w *os.File) { printSummary(w, head) })
	head.SellerName = fake
	if got := captured(t, func(w *os.File) { printSummary(w, head) }); strings.Count(got, "\n") != strings.Count(plain, "\n") ||
		!strings.Contains(got, "seller:  x   total:   0.01 PLN  note") {
		t.Errorf("summary: %q", got)
	}

	inv := api.InvoiceMeta{IssueDate: "2026-04-02", InvoiceNumber: fake, Currency: "EUR",
		GrossAmount: "1", InvoicingMode: "Online", KsefNumber: "K-1"}
	if got := captured(t, func(w *os.File) { printList(w, []api.InvoiceMeta{inv}, false) }); strings.Count(got, "\n") != 2 {
		t.Errorf("list: %q", got)
	}

	st := api.StatusInfo{Code: 440, Description: fake}
	if got := st.Text(); strings.ContainsAny(got, "\n\t") {
		t.Errorf("status text: %q", got)
	}
}
