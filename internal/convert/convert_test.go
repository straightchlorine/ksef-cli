package convert

import (
	"reflect"
	"strings"
	"testing"
)

func TestDraftCarriesHeadAndNotes(t *testing.T) {
	res, err := Draft(invoifyJSON(nil), Options{}, testNow, noRates)
	if err != nil {
		t.Fatal(err)
	}

	if res.Head == nil || res.Head.Number != "FV/1" || res.Head.IssueDate != "2026-03-01" {
		t.Errorf("head %+v", res.Head)
	}
	if !reflect.DeepEqual(res.Head, headOf(t, res.XML)) {
		t.Error("the head is not what the XML says")
	}

	want := []Note{{Label: "not set", Text: "sale date (--sale-date), paid (--paid)"}}
	if !reflect.DeepEqual(res.Notes, want) {
		t.Errorf("notes %q, want %q", res.Notes, want)
	}
}

// Another source than Invoify builds an invoice and hands it to the same step:
// options, rate, checks and rendering.
func TestBuildFromAnInvoice(t *testing.T) {
	res, err := build(vatInvoice(), Options{}, testNow, nil)
	if err != nil {
		t.Fatal(err)
	}

	if res.Head.Number != "FV/1" || !strings.Contains(string(res.XML), "<P_15>53.63</P_15>") {
		t.Errorf("head %+v\n%s", res.Head, res.XML)
	}

	rates, asked := rateOf("4.3955")
	inv := foreignInvoice()
	inv.Rate = ""

	res, err = build(inv, Options{}, testNow, rates)
	if err != nil || *asked != "EUR 2026-02-28" || res.Rate == nil {
		t.Errorf("asked %q, rate %+v, %v", *asked, res.Rate, err)
	}
}
