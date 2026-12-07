package convert

import (
	"fmt"
	"strings"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/fa3"
)

// Note is a line of information about a converted invoice, under a label.
type Note struct {
	Label, Text string
}

// convertNotes names the optional values the result leaves out, or returns nil
// when none is left out.
func convertNotes(head *fa3.Head) []Note {
	var unset []string
	if head.SaleDate == "" && head.SaleFrom == "" {
		unset = append(unset, "sale date (--sale-date)")
	}
	if head.PaidDate == "" {
		unset = append(unset, "paid (--paid)")
	}
	if b := head.Buyer; b.NIP == "" && b.KodUE == "" && b.NrID == "" {
		unset = append(unset, "buyer tax id (--buyer-id)")
	}

	if len(unset) == 0 {
		return nil
	}

	return []Note{{"not set", strings.Join(unset, ", ")}}
}

// invoiceWarnings names what the invoice itself may get wrong without any
// error: no total to check the lines against, and a service to an EU business
// that is written with no VAT but not as an EU service.
func invoiceWarnings(inv *fa3.Invoice) []string {
	var warnings []string

	// fa3 takes a declared total of 0 for none
	if inv.DeclaredTotal == 0 {
		warnings = append(warnings, "the draft has no total; the sum of the lines was not "+
			"checked against one")
	}

	if code := inv.Buyer.KodUE(); inv.VATRate == 0 && !inv.EUService && code != "" &&
		code != "PL" && code != "XI" {
		warnings = append(warnings, "the buyer has an EU VAT number: a service to a business in "+
			"another EU country is supplied where the buyer is (art. 28b ustawy o VAT) and is "+
			"outside Polish VAT; --eu-service writes that invoice (np II, odwrotne obciążenie)")
	}

	return warnings
}

// convertWarnings names what a converted invoice may get wrong without any
// error: a paid mark on an invoice paid after it was issued, and an exchange
// rate day that is a guess. rate is the table the rate came from, nil when
// there was no lookup.
func convertWarnings(head *fa3.Head, o Options, rate *Rate) []string {
	var warnings []string
	if head.PaidDate > head.IssueDate {
		warnings = append(warnings, fmt.Sprintf("paid on %s, after the invoice date %s: the "+
			"paid mark (Zaplacono) is for an invoice that was already paid when it was "+
			"issued, and the schema defines the payment date that way",
			head.PaidDate, head.IssueDate))
	}

	if rate != nil && o.SaleDate == "" && o.RateDate == "" {
		warnings = append(warnings, fmt.Sprintf("no --sale-date: the rate is NBP's table up to "+
			"%s, the working day before the %s; a service finished earlier needs --sale-date",
			rate.Date, firstDay(head)))
	}

	return warnings
}

// firstDay names the date the default rate day counts back from: the paid date
// when it comes before the invoice date, else the invoice date.
func firstDay(head *fa3.Head) string {
	if head.PaidDate != "" && head.PaidDate < head.IssueDate {
		return "paid date"
	}

	return "invoice date"
}
