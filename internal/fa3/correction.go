package fa3

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Correction makes an Invoice a correcting invoice (RodzajFaktury KOR) that
// switches an exempt invoice to the EU-service layout. The Invoice holds the
// state after the correction; this holds what the correction names and shows
// of the state before it.
//
// The layout follows the Ministry's FA(3) samples 2 and 5: each item as it was,
// marked StanPrzed, then as it is, and the totals as differences. So P_13_7 and
// P_13_9 carry the sum and P_15 is 0. A changed buyer id goes into Podmiot2K
// with the id the original had, linked by IDNabywcy.
type Correction struct {
	OriginalNumber Text
	OriginalIssued string // YYYY-MM-DD
	KsefNumber     string // the original's number in KSeF
	Reason         Text   // PrzyczynaKorekty, left out when empty
	// PriorBuyer is the buyer as the original named it, when the correction
	// changes how the buyer is identified; nil when it does not
	PriorBuyer *Party
	// PaymentNotRepeated: the original had payment details or terms of the
	// transaction, which the correction does not repeat
	PaymentNotRepeated bool
	// Before is one item of the original as it was sent, per item of the invoice
	Before []BeforeLine
}

// BeforeLine is an item of the original as it was sent. The texts are the ones
// the original held, so that the state before the correction is shown as it was.
type BeforeLine struct {
	Name, Unit      Text
	Qty, Price, Sum string
	// Gross: the original gave the price and the sum as P_9B and P_11A, not as
	// P_9A and P_11
	Gross bool
}

var (
	// ErrNothingToCorrect: the original already is an EU service (np II).
	ErrNothingToCorrect = errors.New("the invoice is already an EU service (np II): " +
		"there is nothing to correct")

	// ErrBuyerVATNeeded: the original does not name the buyer by an EU VAT number
	// and none was given.
	ErrBuyerVATNeeded = errors.New("the original does not name the buyer by an EU VAT number")

	// ErrBuyerVAT: the EU VAT number given for the buyer is no such number, or is
	// not the one the original has.
	ErrBuyerVAT = errors.New("the buyer's EU VAT number cannot be used")
)

// Correct is the correcting invoice that turns the original into an EU
// service: the same seller, buyer, items, amounts and dates of sale. It still
// needs its Number and Issued date; Normalise and Validate come after them.
// buyerVAT is the buyer's EU VAT number, required when the original names the
// buyer by another id; it must match the number the original already has.
func (o *Original) Correct(ksefNumber, buyerVAT string) (*Invoice, error) {
	inv := o.Invoice
	inv.Lines = append([]Line(nil), o.Invoice.Lines...)
	inv.Extras = append([]Extra(nil), o.Invoice.Extras...)

	// an invoice without P_6 was sold on the day it was issued, and the correction
	// is issued on another day
	if inv.SaleDate == "" && inv.SaleFrom == "" {
		inv.SaleDate = o.Invoice.Issued
	}

	reason := []string{"Korekta oznaczenia: usługa świadczona poza terytorium kraju (art. 28b), " +
		"odwrotne obciążenie"}
	corr := &Correction{
		OriginalNumber:     Text(strings.TrimSpace(string(o.Invoice.Number))),
		OriginalIssued:     strings.TrimSpace(o.Invoice.Issued),
		KsefNumber:         ksefNumber,
		Before:             o.Before,
		PaymentNotRepeated: o.HadPayment,
	}

	buyer := o.Invoice.Buyer
	given := Party{VAT: buyerVAT}

	// a buyer NIP cannot be changed by a correction: the invoice is corrected to zero and issued again
	if buyer.NIP != "" {
		return nil, fmt.Errorf("the original names the buyer by NIP %s; a buyer NIP cannot be "+
			"changed by a correction - correct the invoice to zero and issue a new one", buyer.NIP)
	}

	if buyerVAT != "" {
		// a Polish or a non-EU number is moved out of VAT by normaliseVAT
		if err := given.normaliseVAT(); err != nil || given.VAT == "" {
			return nil, fmt.Errorf("%w: %q is not an EU VAT number, a country prefix and a number",
				ErrBuyerVAT, buyerVAT)
		}
	}

	if given.VAT != "" && vatCountry(given.VAT) != buyer.Country {
		return nil, fmt.Errorf("%w: %s is a number of %s, the buyer's address is in %s",
			ErrBuyerVAT, given.VAT, vatCountry(given.VAT), buyer.Country)
	}

	switch {
	case buyer.VAT != "" && given.VAT != "" && given.VAT != buyer.VAT:
		return nil, fmt.Errorf("%w: the original names the buyer by %s, and a wrong number "+
			"cannot be corrected here", ErrBuyerVAT, buyer.VAT)
	case buyer.VAT == "" && given.VAT == "":
		return nil, ErrBuyerVATNeeded
	case buyer.VAT == "":
		prior := buyer
		corr.PriorBuyer = &prior

		inv.Buyer.NIP, inv.Buyer.OtherID, inv.Buyer.VAT = "", "", given.VAT
		reason = append(reason, "dane nabywcy (numer VAT UE)")
	}

	if slices.ContainsFunc(o.Before, func(l BeforeLine) bool { return l.Gross }) {
		reason = append(reason, "kwoty netto w P_9A i P_11")
	}

	corr.Reason = Text(strings.Join(reason, "; "))
	inv.Correction = corr
	inv.EUService = true
	inv.Exemption = ""

	return &inv, nil
}

// vatCountry is the country of a VAT number: its prefix, except EL for Greece,
// whose country code is GR.
func vatCountry(vat string) string {
	if strings.HasPrefix(vat, "EL") {
		return "GR"
	}

	return vat[:2]
}

// checkCorrection refuses a correction that does not hold together: one that is
// not an EU service, that does not show every item as it was, that is dated
// before the invoice it corrects or numbered like it.
func (inv *Invoice) checkCorrection() error {
	c := inv.Correction
	if c == nil {
		return nil
	}

	switch {
	case !inv.EUService:
		return errors.New("a correction is written in the EU-service layout")
	case c.OriginalNumber == "":
		return errors.New("the number of the corrected invoice is missing")
	case c.KsefNumber == "":
		return errors.New("the KSeF number of the corrected invoice is missing")
	case len(c.Before) != len(inv.Lines):
		return fmt.Errorf("the correction shows %d items as they were, the invoice has %d",
			len(c.Before), len(inv.Lines))
	case inv.Number == c.OriginalNumber:
		return errors.New("a correction needs a number of its own, other than that of the " +
			"invoice it corrects")
	}

	if _, err := isoDay(c.OriginalIssued); err != nil {
		return fmt.Errorf("date of the corrected invoice: %w", err)
	}
	if inv.Issued < c.OriginalIssued {
		return fmt.Errorf("the correction is dated %s, before the invoice it corrects, %s",
			inv.Issued, c.OriginalIssued)
	}

	return nil
}
