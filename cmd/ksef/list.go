package main

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api"
	"codeberg.org/piotrkrzysztof/ksef-cli/internal/text"
)

// parsePeriod reads YEAR or YYYY-MM as a time range; empty means this year.
func parsePeriod(s string, now time.Time) (from, to time.Time, err error) {
	if s == "" {
		s = strconv.Itoa(now.Year())
	}

	if t, e := time.Parse("2006-01", s); e == nil {
		from, to = t, t.AddDate(0, 1, 0)
	} else if t, e := time.Parse("2006", s); e == nil {
		from, to = t, t.AddDate(1, 0, 0)
	} else {
		return from, to, fmt.Errorf("want YEAR or YYYY-MM, got %q", s)
	}

	if from.Year() < 2000 || from.After(now) {
		return from, to, fmt.Errorf("%s is not between 2000 and %s", s, now.Format("2006-01"))
	}

	return from, to, nil
}

// parseListArgs reads the arguments of list: the --received flag and the
// period, YEAR or YYYY-MM, which is empty for this year.
func parseListArgs(args []string) (received bool, when string, err error) {
	flags := commandFlags("list")
	flags.BoolVar(&received, "received", false, "list the invoices issued to you instead of the "+
		"ones you issued")

	if err := parseFlags(flags, args); err != nil {
		return false, "", err
	}

	switch flags.NArg() {
	case 0:
		return received, "", nil
	case 1:
		return received, flags.Arg(0), nil
	}

	return false, "", usageErr("list", "list takes one YEAR or YYYY-MM, got %q", flags.Args())
}

func cmdList(args []string) error {
	now := timeNow().UTC()

	received, when, err := parseListArgs(args)
	if err != nil {
		return err
	}

	from, to, err := parsePeriod(when, now)
	if err != nil {
		return err
	}

	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	c := newClient(cfg.Connection)
	invoices, err := c.ListInvoices(received, from, to)
	if err != nil {
		return advised(c, err)
	}

	what, period := "issued by", from.Format("2006")
	if received {
		what = "received by"
	}
	if to.Equal(from.AddDate(0, 1, 0)) {
		period = from.Format("2006-01")
	}

	fmt.Printf("Invoices %s %s in %s (%s): %d\n", what, cfg.NIP, period,
		envTag(os.Stdout, cfg.Env), len(invoices))

	if len(invoices) > 0 {
		printList(os.Stdout, invoices, received)
		hint(pullHint(invoices[len(invoices)-1].KsefNumber))
	}

	return nil
}

// pullHint is the next step after a list, for the KSeF number of its last invoice. It is
// empty for a number that KSeF could not have given: it came over the network and goes
// to the terminal.
func pullHint(ksefNumber string) string {
	if !api.KsefNumberPattern.MatchString(ksefNumber) {
		return ""
	}

	return text.Printable("Fetch one with: ksef pull " + ksefNumber + " [FILE.xml]")
}

// printList prints the invoices as a table, with late arrivals standing out.
// The other party is the buyer, or the seller for received invoices.
func printList(w *os.File, invoices []api.InvoiceMeta, received bool) {
	party := "BUYER"
	if received {
		party = "SELLER"
	}

	rows := [][]string{{"DATE", "NUMBER", "GROSS", party, "MODE", "KSEF NUMBER"}}
	for _, inv := range invoices {
		gross := inv.GrossAmount.String()
		if f, err := inv.GrossAmount.Float64(); err == nil {
			gross = strconv.FormatFloat(f, 'f', 2, 64)
		}

		name := []rune(inv.Buyer.Name)
		if received {
			name = []rune(inv.Seller.Name)
		}
		if len(name) > 32 {
			name = append(name[:29], '.', '.', '.')
		}

		row := []string{inv.IssueDate, inv.InvoiceNumber, gross + " " + inv.Currency,
			string(name), inv.InvoicingMode, inv.KsefNumber}
		for i := range row {
			row[i] = text.Printable(row[i])
		}

		rows = append(rows, row)
	}

	printTable(w, rows, 2, func(row, col int) string {
		switch {
		case row == 0:
			return bold
		case col == 4 && rows[row][col] == "Offline":
			return yellow
		case col == 4:
			return green
		case col == 5:
			return dim
		}

		return ""
	})
}
