package convert

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/fa3"
)

// Options are values that go on top of what the draft says. The caller fills
// them in; this package only applies them.
type Options struct {
	// SaleDate is a date, or "prev-month-end" for the last day of the month before
	// the invoice date.
	SaleDate                                               string
	Rate, RateDate, BuyerCountry, BuyerID, Unit, Exemption string
	Paid                                                   bool
	PaidDate, DueDate, Place, Payment                      string
	EUService                                              bool
}

// Rate is an exchange rate and the NBP table it comes from.
type Rate struct {
	Mid   string // as the table writes it
	Table string // the number of the table, such as 212/A/NBP/2026
	Date  string // the day the table took effect, YYYY-MM-DD
}

// RateLookup finds the exchange rate of a currency in the last table up to a
// date, YYYY-MM-DD.
type RateLookup func(currency, date string) (Rate, error)

// setBuyerAndTexts sets the buyer's country and id, the exemption basis, the
// place of issue, the line units and the EU-service mark from the options. It
// returns a warning for a tax id of the draft that --buyer-id replaces.
func (o Options) setBuyerAndTexts(inv *fa3.Invoice) ([]string, error) {
	if o.BuyerCountry != "" {
		code, ok := fa3.CountryCode(o.BuyerCountry)
		if !ok {
			return nil, fmt.Errorf("--buyer-country %q is not a country code FA(3) takes or a known name",
				o.BuyerCountry)
		}
		inv.Buyer.Country = code
	}

	var warnings []string
	if o.BuyerID != "" {
		warnings = replacedID(inv.Buyer)
		inv.Buyer.NIP, inv.Buyer.VAT, inv.Buyer.OtherID = "", "", fa3.Text(o.BuyerID)
	}
	if o.Exemption != "" {
		inv.Exemption = fa3.Text(o.Exemption)
	}
	if o.Place != "" {
		inv.PlaceOfIssue = fa3.Text(o.Place)
	}

	inv.EUService = o.EUService

	for i := range inv.Lines {
		if inv.Lines[i].Unit == "" {
			inv.Lines[i].Unit = fa3.Text(o.Unit)
		}
	}

	return warnings, nil
}

// replacedID warns about the NIP and the VAT number of the buyer that
// --buyer-id is about to replace, if the draft has any.
func replacedID(buyer fa3.Party) []string {
	var found []string
	if nip := strings.TrimSpace(buyer.NIP); nip != "" {
		found = append(found, "NIP "+nip)
	}
	if vat := strings.TrimSpace(buyer.VAT); vat != "" {
		found = append(found, "VAT number "+vat)
	}
	if len(found) == 0 {
		return nil
	}

	return []string{fmt.Sprintf("--buyer-id replaces the buyer's %s from the draft",
		strings.Join(found, " and "))}
}

// setPayment sets the form of payment, when the options name one.
func (o Options) setPayment(inv *fa3.Invoice) error {
	if o.Payment == "" {
		return nil
	}

	code, ok := fa3.PaymentCode(strings.ToLower(o.Payment))
	if !ok {
		return fmt.Errorf("payment %q is not one of: %s", o.Payment,
			strings.Join(fa3.PaymentNames(), ", "))
	}
	inv.PaymentForm = code

	return nil
}

// setDates sets the due, sale and paid dates the options give.
func (o Options) setDates(inv *fa3.Invoice, now time.Time) error {
	if o.DueDate != "" {
		due, err := dayOf(o.DueDate)
		if err != nil {
			return err
		}
		inv.DueDate = due
	}

	issued, _ := time.Parse(time.DateOnly, inv.Issued)
	switch o.SaleDate {
	case "":
	case "prev-month-end":
		inv.SaleDate = issued.AddDate(0, 0, -issued.Day()).Format(time.DateOnly)
	default:
		sold, err := dayOf(o.SaleDate)
		if err != nil {
			return err
		}
		inv.SaleDate = sold
	}

	switch {
	case o.PaidDate != "":
		paid, err := dayOf(o.PaidDate)
		if err != nil {
			return err
		}
		inv.PaidDate = paid
	case o.Paid:
		today, err := fa3.InPoland(now)
		if err != nil {
			return err
		}
		inv.PaidDate = today
	}

	return nil
}

// setGivenRate sets the exchange rate the options give and says whether the
// invoice still needs one from a lookup. It refuses the options that exclude
// each other.
func (o Options) setGivenRate(inv *fa3.Invoice) (lookup bool, err error) {
	switch {
	case o.Rate != "" && o.RateDate != "":
		return false, errors.New("pass --rate or --rate-date, not both")
	case o.RateDate != "" && inv.Currency == "PLN":
		return false, errors.New("an exchange rate makes no sense for a PLN invoice")
	case o.Rate != "":
		inv.Rate = strings.ReplaceAll(o.Rate, ",", ".")
		return false, nil
	}

	return inv.Currency != "PLN" && inv.Rate == "", nil
}

// lookupRate finds the exchange rate of a non-PLN invoice with the lookup: for
// the day before the revenue day, or for --rate-date.
func (o Options) lookupRate(inv *fa3.Invoice, rates RateLookup) (Rate, error) {
	if rates == nil {
		return Rate{}, errors.New("a foreign-currency invoice needs --rate or a rate lookup")
	}

	// the currency goes into NBP's URL, so check it before it is used
	if !fa3.IsCurrency(inv.Currency) {
		return Rate{}, fmt.Errorf("currency %q is not a code FA(3) takes", inv.Currency)
	}

	rateDate := defaultRateDate(inv)
	if o.RateDate != "" {
		var err error
		if rateDate, err = dayOf(o.RateDate); err != nil {
			return Rate{}, err
		}
	}

	rate, err := rates(inv.Currency, rateDate)
	if err != nil {
		return Rate{}, fmt.Errorf("%w - or pass --rate", err)
	}

	if mid, err := strconv.ParseFloat(rate.Mid, 64); err != nil || !(mid > 0) {
		return Rate{}, fmt.Errorf("the rate lookup gave %q, which is not a positive number - or pass --rate",
			rate.Mid)
	}

	return rate, nil
}

// defaultRateDate is the day before the revenue day of the invoice, for a
// lookup of the last table up to it. The revenue day of a service is the
// earliest of the day it was done (the sale date), the invoice date and the day
// it was paid (art. 14 ust. 1c PIT), and the rate is that of the last table
// before it (art. 11a ust. 1 PIT). A service with settlement periods has another
// revenue day: pass --rate-date.
func defaultRateDate(inv *fa3.Invoice) string {
	day, _ := time.Parse(time.DateOnly, inv.Issued)

	for _, date := range []string{inv.SaleDate, inv.PaidDate} {
		if d, err := time.Parse(time.DateOnly, date); err == nil && d.Before(day) {
			day = d
		}
	}

	return day.AddDate(0, 0, -1).Format(time.DateOnly)
}

// flagError is an fa3 error worded for the command line. It keeps the fa3 error
// for errors.Is.
type flagError struct {
	msg string
	err error
}

func (e *flagError) Error() string { return e.msg }

func (e *flagError) Unwrap() error { return e.err }

// euServiceAdvice is what the user sees for each reason an invoice cannot be an
// EU service: the same problem, with the flags that cause or cure it.
var euServiceAdvice = []struct {
	err error
	msg string
}{
	{fa3.ErrEUServiceTax, "--eu-service is for an invoice without VAT, but this one has a tax"},
	{fa3.ErrEUServiceExemption, "--eu-service cannot go with --exemption: the sale is outside " +
		"Polish VAT, not exempt"},
	{fa3.ErrEUServiceBuyer, "--eu-service needs the buyer's EU VAT number (the receiver's VAT " +
		"field, with its country prefix) and no Polish NIP"},
	{fa3.ErrEUServiceNorthernIreland, "--eu-service is not for a buyer in Northern Ireland " +
		"(prefix XI): the EU VAT prefix XI covers goods only, and a service there is not an " +
		"art. 100 ust. 1 pkt 4 service"},
}

// withFlags words an fa3 refusal for the command line, naming the flags that
// bear on it. Any other error passes through.
func withFlags(err error) error {
	if errors.Is(err, fa3.ErrUnknownCountry) {
		return &flagError{err.Error() + " - pass --buyer-country", err}
	}

	for _, a := range euServiceAdvice {
		if errors.Is(err, a.err) {
			return &flagError{a.msg, err}
		}
	}

	return err
}
