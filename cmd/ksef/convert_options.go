package main

import (
	"flag"
	"fmt"
	"strings"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/convert"
	"codeberg.org/piotrkrzysztof/ksef-cli/internal/fa3"
)

// splitArgs splits a line into arguments the way a shell does, with single
// and double quotes: --unit "" gives an empty argument, "Nowy Sącz" one word.
// There are no backslash escapes. parseValue in internal/config has its own
// rules on purpose: it keeps quotes inside an unquoted value for this function
// to read, and it reads "#" as a comment, which is no part of an argument.
func splitArgs(line string) ([]string, error) {
	var args []string
	var cur strings.Builder
	quote, open := rune(0), false
	for _, r := range line {
		switch {
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			cur.WriteRune(r)
		case r == '"' || r == '\'':
			quote, open = r, true
		case r == ' ' || r == '\t':
			if open {
				args = append(args, cur.String())
				cur.Reset()
				open = false
			}
		default:
			cur.WriteRune(r)
			open = true
		}
	}

	if quote != 0 {
		return nil, fmt.Errorf("unclosed %c quote", quote)
	}
	if open {
		args = append(args, cur.String())
	}

	return args, nil
}

// convertFlags are the options of ksef convert: those applied to the invoice
// and the command's own.
type convertFlags struct {
	convert.Options
	Send bool // after converting, ask and then send
	Yes  bool // answer yes to the question whether to replace OUT.xml
}

// defaultUnit is the unit of measure of every line, unless --unit says other.
// Only this command applies it: convert.Options leaves an empty unit out.
const defaultUnit = "m-c"

// perRunFlags are the flags that stand for one run, not for a default: convert_options
// may not hold them.
var perRunFlags = []string{"send", "yes", "y"}

// perInvoiceFlags are the flags whose value is right for one invoice only. In
// convert_options they apply to every draft.
var perInvoiceFlags = []string{"buyer-id", "due-date", "exemption", "place", "sale-date", "rate",
	"paid-date"}

// convertFlagSet is the flag set of ksef convert, with the defaults of a
// command line that gives no option.
func convertFlagSet(o *convertFlags) *flag.FlagSet {
	fs := flag.NewFlagSet("convert", flag.ContinueOnError)
	quiet(fs)

	fs.StringVar(&o.SaleDate, "sale-date", "", "set the date of sale (P_6) to `DATE`, when it differs from the invoice "+
		"date; prev-month-end for the last day of the month before it")
	fs.StringVar(&o.Rate, "rate", "", "set the exchange rate to `N`, instead of NBP's; not with --rate-date "+
		"(on the command line either one replaces both from convert_options)")
	fs.StringVar(&o.RateDate, "rate-date", "", "NBP's rate for that `DATE` or the last before "+
		"(default: the last table before the earliest of the sale, invoice and paid dates)")
	fs.StringVar(&o.BuyerCountry, "buyer-country", "", "the buyer's country as a code `XX` or a name, "+
		"when it is not recognised")
	fs.StringVar(&o.BuyerID, "buyer-id", "", "set the buyer's foreign tax or register number to `TEXT`; "+
		"replaces the NIP or VAT number of the draft")
	fs.StringVar(&o.Unit, "unit", defaultUnit, "set the unit of measure of the lines that have "+
		"none to `TEXT` (default: "+defaultUnit+", a month; \"\" for none)")
	fs.StringVar(&o.Exemption, "exemption", "", "set the legal basis to `TEXT` (default: art. 113 ust. 1)")
	fs.BoolVar(&o.Paid, "paid", false, "mark as paid today")
	fs.StringVar(&o.PaidDate, "paid-date", "", "mark as paid on `DATE`, not after today; a warning "+
		"when it is after the invoice date (the mark is for an invoice paid by the time it is "+
		"issued)")
	fs.StringVar(&o.DueDate, "due-date", "", "set the payment due date to `DATE`, instead of the invoice's")
	fs.StringVar(&o.Place, "place", "", "set the place of issue to `TEXT`")
	fs.StringVar(&o.Payment, "payment", "", "set the form of payment to `FORM`: "+paymentChoices()+" (default: "+
		"transfer when the invoice has a bank account)")
	fs.BoolVar(&o.Send, "send", false, "after converting, ask and then send (OUT.xml defaults to "+
		"INVOICE's name with .xml); an invoice dated after today is not written")
	fs.BoolVar(&o.Yes, "yes", false, "answer yes to the question before replacing a differing "+
		"OUT.xml; not to \"Send it to KSeF?\"")
	fs.BoolVar(&o.Yes, "y", false, "short for --yes")
	fs.BoolVar(&o.EUService, "eu-service", false, "a service to a business in another EU country, "+
		"outside Polish VAT (art. 100 ust. 1 pkt 4): np II, P_13_9, reverse charge, PL prefix; "+
		"needs the buyer's EU VAT number; not with --exemption or VAT")

	return fs
}

// paymentChoices lists the names --payment takes, "card, cash, ... or voucher".
func paymentChoices() string {
	names := fa3.PaymentNames()
	last := len(names) - 1

	return strings.Join(names[:last], ", ") + " or " + names[last]
}

// givenFlags returns the names of the flags that fs has parsed.
func givenFlags(fs *flag.FlagSet) map[string]bool {
	given := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { given[f.Name] = true })

	return given
}

// mergeConvertOptions reads the options of convert_options and then those of
// the command line, and returns them with the files the command line names. A
// flag given on the command line always wins, even with its zero value:
// --paid=false and --rate "" undo what convert_options says. It refuses
// per-run flags in convert_options, and warns about per-invoice ones that the
// command line does not replace.
func mergeConvertOptions(configured string, args []string) (convertFlags, []string, error) {
	var o convertFlags
	conf := convertFlagSet(&o)

	defaults, err := splitArgs(configured)
	if err != nil {
		return o, nil, fmt.Errorf("convert_options: %w", err)
	}

	if err := conf.Parse(defaults); err != nil {
		return o, nil, fmt.Errorf("convert_options: %w", err)
	}
	if conf.NArg() > 0 {
		return o, nil, fmt.Errorf("convert_options: %q is not an option", conf.Arg(0))
	}

	set := givenFlags(conf)
	for _, name := range perRunFlags {
		if set[name] {
			return o, nil, fmt.Errorf("convert_options: %s is for one run, not a default - "+
				"give it on the command line", dashed(name))
		}
	}

	// the command line is parsed apart, so that the flags it names are known
	var typedFlags convertFlags
	line := convertFlagSet(&typedFlags)
	if err := parseOptions(line, args); err != nil {
		return o, nil, err
	}

	typed := givenFlags(line)

	// --rate and --rate-date exclude each other, and --paid-date makes --paid
	// redundant. One option of a pair on the command line therefore replaces
	// both of convert_options.
	if typed["rate"] || typed["rate-date"] {
		o.Rate, o.RateDate = "", ""
		delete(set, "rate")
		delete(set, "rate-date")
	}
	if typed["paid"] || typed["paid-date"] {
		o.Paid, o.PaidDate = false, ""
		delete(set, "paid")
		delete(set, "paid-date")
	}

	var setErr error
	line.Visit(func(f *flag.Flag) {
		delete(set, f.Name)

		if err := conf.Set(f.Name, f.Value.String()); err != nil {
			setErr = err
		}
	})
	if setErr != nil {
		return o, nil, setErr
	}

	warnPerInvoice(set, o)

	return o, line.Args(), nil
}

// warnPerInvoice warns about the per-invoice flags that convert_options still
// sets, in set: they apply to every draft converted.
func warnPerInvoice(set map[string]bool, o convertFlags) {
	var names []string
	for _, name := range perInvoiceFlags {
		if !set[name] {
			continue
		}

		// a relative sale date is meant as a default
		if name == "sale-date" && o.SaleDate == "prev-month-end" {
			continue
		}

		names = append(names, dashed(name))
	}

	if len(names) > 0 {
		warn(fmt.Sprintf("convert_options sets %s, which applies to every invoice converted - "+
			"give per-invoice options on the command line", strings.Join(names, ", ")))
	}
}

// dashed writes a flag name the way it is typed: -y, --yes.
func dashed(name string) string {
	if len(name) == 1 {
		return "-" + name
	}

	return "--" + name
}
