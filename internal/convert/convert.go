// Package convert turns an Invoify export, JSON or XML, into FA(3) XML. It
// applies the convert options on top of the draft and returns the invoice with
// its head, notes and warnings. The exchange rate of a foreign currency comes
// in through a function value, so the package knows no HTTP, no terminal and no
// config file, and imports fa3 only.
package convert

import (
	"fmt"
	"time"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/fa3"
)

// Result is the FA(3) XML of an Invoify export, with notes on the optional
// values it leaves out and warnings about what may be wrong. Neither is an
// error.
type Result struct {
	XML      []byte
	Head     *fa3.Head // the XML parsed once, for the callers that show or check it
	Rate     *Rate     // the table the exchange rate was taken from, nil when no lookup was made
	Notes    []Note
	Warnings []string
}

// Draft converts an Invoify export to FA(3) XML, with the options applied on
// top of the draft. It fails on an invoice that does not pass validation.
// rates finds the exchange rate of a foreign currency, unless the draft or the
// options give one; it may be nil when no invoice needs a lookup: a PLN invoice
// or one with --rate.
func Draft(in []byte, o Options, now time.Time, rates RateLookup) (*Result, error) {
	inv, err := fromInvoify(in)
	if err != nil {
		return nil, err
	}

	return build(inv, o, now, rates)
}

// build turns an invoice of any source into a Result: it applies the options,
// takes the exchange rate, checks the invoice and renders it. Nothing in it
// knows where the invoice came from.
func build(inv *fa3.Invoice, o Options, now time.Time, rates RateLookup) (*Result, error) {
	warnings, err := o.setBuyerAndTexts(inv)
	if err != nil {
		return nil, err
	}

	// the ids and countries of the draft and of the options, before dates need them
	if err := normalise(inv); err != nil {
		return nil, err
	}

	if err := o.setPayment(inv); err != nil {
		return nil, err
	}
	if err := o.setDates(inv, now); err != nil {
		return nil, err
	}

	// the options bring dates of their own
	if err := normalise(inv); err != nil {
		return nil, err
	}

	lookup, err := o.setGivenRate(inv)
	if err != nil {
		return nil, err
	}

	// a refusal needs no NBP lookup, so the checks come first
	if err := checkInvoice(inv, now); err != nil {
		return nil, err
	}

	var rate *Rate
	if lookup {
		found, err := o.lookupRate(inv, rates)
		if err != nil {
			return nil, err
		}
		rate, inv.Rate = &found, found.Mid

		// the rate of a lookup is checked like one that was typed
		if err := checkInvoice(inv, now); err != nil {
			return nil, err
		}
	}

	warnings = append(warnings, invoiceWarnings(inv)...)

	out, err := inv.Render(now)
	if err != nil {
		return nil, err
	}

	head, err := fa3.ParseHead(out)
	if err != nil {
		return nil, fmt.Errorf("the converted invoice does not read back: %w", err)
	}

	return &Result{
		XML:      out,
		Head:     head,
		Rate:     rate,
		Notes:    convertNotes(head),
		Warnings: append(warnings, convertWarnings(head, o, rate)...),
	}, nil
}

// checkInvoice refuses an invoice that is paid after today or that fa3 finds
// wrong, in words for the command line.
func checkInvoice(inv *fa3.Invoice, now time.Time) error {
	if err := checkPaidDate(inv.PaidDate, now); err != nil {
		return err
	}
	if err := inv.Validate(); err != nil {
		return withFlags(err)
	}

	return nil
}

// checkPaidDate refuses a paid date after today, in Poland: nothing can have
// been paid on a day that has not come.
func checkPaidDate(paid string, now time.Time) error {
	today, err := fa3.InPoland(now)
	if err != nil {
		return err
	}
	if paid > today {
		return fmt.Errorf("paid date %s is after today, %s", paid, today)
	}

	return nil
}
