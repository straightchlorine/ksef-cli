package convert

import (
	"fmt"
	"strings"
	"time"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/fa3"
)

// dayOf turns a date into YYYY-MM-DD, as a calendar day in Poland. Invoify's
// JSON holds local midnight in UTC, which is the previous day's evening; its
// XML holds "November 1, 2026". Any other date comes back trimmed of blanks,
// for fa3 to refuse.
func dayOf(s string) (string, error) {
	trimmed := strings.TrimSpace(s)

	if t, err := time.Parse("January 2, 2006", trimmed); err == nil {
		return t.Format(time.DateOnly), nil
	}
	if t, err := time.Parse(time.RFC3339, trimmed); err == nil {
		return fa3.InPoland(t)
	}

	return trimmed, nil
}

// readDates turns the dates of the invoice into YYYY-MM-DD, whichever form
// the draft or the options wrote them in.
func readDates(inv *fa3.Invoice) error {
	for _, date := range []*string{&inv.Issued, &inv.SaleDate, &inv.DueDate, &inv.PaidDate} {
		day, err := dayOf(*date)
		if err != nil {
			return err
		}
		*date = day
	}

	return nil
}

// normalise reads the dates of the invoice, then has fa3 bring the rest to its
// canonical form and refuse a date that is no day.
func normalise(inv *fa3.Invoice) error {
	if err := readDates(inv); err != nil {
		return err
	}

	err := inv.Normalise()
	if err == nil {
		return nil
	}

	// fa3 does not say whose VAT number is none; the seller's is not read to be used
	alone := fa3.Invoice{Seller: inv.Seller, Issued: "2000-01-01"}
	if alone.Normalise() != nil {
		return fmt.Errorf("the seller's VAT field: %w", err)
	}

	return err
}
