package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/fa3"
	"codeberg.org/piotrkrzysztof/ksef-cli/internal/text"
)

type correctFlags struct {
	Yes                            bool // answer yes to the question whether to replace OUT.xml
	Reason, Number, Date, BuyerVAT string
	ReasonGiven                    bool // --reason was on the command line, also as ""
}

func correctFlagSet(o *correctFlags) *flag.FlagSet {
	fs := commandFlags("correct")

	fs.BoolVar(&o.Yes, "yes", false, "answer yes to the question before replacing a differing OUT.xml")
	fs.BoolVar(&o.Yes, "y", false, "short for --yes")
	fs.StringVar(&o.Reason, "reason", "", "set the reason of the correction to `TEXT` (default: "+
		"says what the correction changes; \"\" for none)")
	fs.StringVar(&o.Number, "number", "", "set the number of the correction to `NUMBER` "+
		"(default: the original's number and -KOR)")
	fs.StringVar(&o.Date, "date", "", "set the issue date of the correction to `DATE`, not after "+
		"today (default: today; an earlier date makes KSeF record it as Offline)")
	fs.StringVar(&o.BuyerVAT, "buyer-vat", "", "set the buyer's EU VAT number to `CC123...`, "+
		"of the country of the buyer's address; required when the original names the buyer by "+
		"another id or none")

	return fs
}

// correctedInvoice is the correcting invoice for the original, checked and
// ready to render. The date is today in Poland unless given.
func correctedInvoice(orig *fa3.Original, ksefNumber string, o correctFlags) (*fa3.Invoice, error) {
	inv, err := orig.Correct(ksefNumber, o.BuyerVAT)
	if errors.Is(err, fa3.ErrBuyerVATNeeded) {
		return nil, usageErr("correct", "%v - give it with --buyer-vat, such as DE123456789", err)
	}
	if errors.Is(err, fa3.ErrBuyerVAT) {
		return nil, usageErr("correct", "--buyer-vat: %v", err)
	}
	if err != nil {
		return nil, err
	}

	today, err := fa3.InPoland(timeNow())
	if err != nil {
		return nil, err
	}

	inv.Number, inv.Issued = inv.Correction.OriginalNumber+"-KOR", today
	if o.Number != "" {
		inv.Number = fa3.Text(o.Number)
	}
	if o.Date != "" {
		inv.Issued = o.Date
	}
	if o.ReasonGiven {
		inv.Correction.Reason = fa3.Text(o.Reason)
	}

	if err := inv.Normalise(); err != nil {
		return nil, err
	}
	if inv.Issued > today {
		return nil, fmt.Errorf("--date %s is after today, %s: KSeF rejects an invoice dated "+
			"later than the day it arrives", inv.Issued, today)
	}

	return inv, inv.Validate()
}

// printCorrection says what the correction names and what it changes, on
// stderr, and what to do next.
func printCorrection(inv *fa3.Invoice, out string) {
	c := inv.Correction

	field(os.Stderr, "fixes", text.Joined(", ", string(c.OriginalNumber), "issued "+c.OriginalIssued,
		"KSeF "+c.KsefNumber))
	field(os.Stderr, "writes", text.Joined(", ", string(inv.Number), "issued "+inv.Issued))
	field(os.Stderr, "changes", "zw to np II (art. 100 ust. 1 pkt 4), the sum "+inv.Net()+" "+
		inv.Currency+" from P_13_7 to P_13_9, reverse charge (P_18), P_19N: no exempt supply")

	if p := c.PriorBuyer; p != nil {
		was := "no id"
		if p.OtherID != "" {
			was = "id " + string(p.OtherID)
		}

		field(os.Stderr, "buyer", was+" to EU VAT "+inv.Buyer.VAT)
	}

	field(os.Stderr, "amounts", "unchanged, P_15 0.00")

	if c.PaymentNotRepeated {
		field(os.Stderr, "not repeated", "payment details")
	}

	field(os.Stderr, "period", "the correction is dated in the period of the original invoice, "+
		c.OriginalIssued+" (TypKorekty 1), not in that of today")
	fmt.Fprintln(os.Stderr, paint(os.Stderr, dim, "Review it, then: ksef send "+out))
}

// cmdCorrect writes the correcting invoice of an exempt invoice that is in
// KSeF, to be sent with ksef send. It reads no config and calls no server.
func cmdCorrect(args []string) error {
	var o correctFlags
	flags := correctFlagSet(&o)

	if err := parseFlags(flags, args); err != nil {
		return err
	}
	if flags.NArg() != 3 {
		return usageErr("correct", "correct needs ORIGINAL.xml, KSEF_NUMBER and OUT.xml")
	}

	original, ksefNumber, out := flags.Arg(0), flags.Arg(1), flags.Arg(2)
	if err := ksefNumberArg.check(ksefNumber); err != nil {
		return err
	}

	if err := checkOutputFile(correctWords, original, out); err != nil {
		return err
	}

	in, err := os.ReadFile(original)
	if err != nil {
		return err
	}

	orig, err := fa3.ParseOriginal(in)
	if err != nil {
		return fmt.Errorf("%s: %w", original, err)
	}

	// KSeF numbers an invoice by its seller: the first ten characters are the NIP
	if nip := orig.Invoice.Seller.NIP; ksefNumber[:10] != nip {
		return usageErr("correct", "the KSeF number %s is of the seller %s, the seller of %s is %s",
			ksefNumber, ksefNumber[:10], original, nip)
	}

	o.ReasonGiven = givenFlags(flags)["reason"]
	inv, err := correctedInvoice(orig, ksefNumber, o)
	if err != nil {
		return err
	}

	kor, err := inv.Render(timeNow())
	if err != nil {
		return err
	}

	if _, err := settleOutputFile(correctWords, out, kor, o.Yes); err != nil {
		return err
	}

	// the file is written, so a date KSeF takes as Offline is a warning only
	if head, err := fa3.ParseHead(kor); err == nil {
		if warning, warned, err := checkIssueDate(head, timeNow()); err == nil && warned {
			warn(warning)
		}
	}

	printCorrection(inv, out)

	return nil
}
