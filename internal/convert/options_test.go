package convert

import (
	"errors"
	"strings"
	"testing"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/fa3"
)

// replace is an edit of a draft that replaces the first old with new.
func replace(old, new string) func(string) string {
	return func(s string) string { return strings.Replace(s, old, new, 1) }
}

// euroDraft is the sample draft in euros for a buyer in country, with custom as
// the buyer's custom fields in place of its NIP.
func euroDraft(country, custom string) []byte {
	return invoifyJSON(func(s string) string {
		s = strings.Replace(s, `"PLN"`, `"EUR"`, 1)
		s = strings.Replace(s, `"Polska"`, `"`+country+`"`, 1)

		return strings.Replace(s, `{"key": "nip", "value": "9999999999"}`, custom, 1)
	})
}

// withVAT is an edit that gives a draft 23% tax and the gross total.
func withVAT(s string) string {
	s = strings.Replace(s, `"taxDetails": {"amount": 0}`,
		`"taxDetails": {"amount": 23, "amountType": "percentage"}`, 1)

	return strings.Replace(s, `"totalAmount": 250`, `"totalAmount": 307.5`, 1)
}

// germanBuyer is an edit that makes the buyer a German business with a VAT
// number.
func germanBuyer(edit func(string) string) []byte {
	return invoifyJSON(func(s string) string {
		s = strings.Replace(s, `"Polska"`, `"Germany"`, 1)
		s = strings.Replace(s, `{"key": "nip", "value": "9999999999"}`,
			`{"key": "VAT", "value": "DE 450511115"}`, 1)

		return edit(s)
	})
}

// A foreign buyer: country and VAT number come from the invoice, the rate from
// NBP for the day before the invoice date.
func TestBuildForeignBuyer(t *testing.T) {
	rates, _ := rateOf("4.3955")

	cases := map[string]struct {
		in   []byte
		opts Options
		want []string
	}{
		"VAT number from the invoice": {
			euroDraft("Germany", `{"key": "VAT", "value": "DE 450511115"}`), Options{},
			[]string{"<KodUE>DE</KodUE>\n      <NrVatUE>450511115</NrVatUE>",
				"<KodKraju>DE</KodKraju>\n      <AdresL1>Krzywa 2", "<KursWaluty>4.3955<"},
		},
		"buyer id and unit as options": {
			euroDraft("Niemcy", ""),
			Options{BuyerID: "HRB 1", Unit: "szt.", RateDate: "2026-02-28"},
			[]string{"<KodKraju>DE</KodKraju>\n      <NrID>HRB 1</NrID>", "<P_8A>szt.</P_8A>"},
		},
		"explicit rate, unknown country as option": {
			euroDraft("Atlantis", ""), Options{BuyerCountry: "ch", Rate: "4,5"},
			[]string{"<KodKraju>CH</KodKraju>", "<BrakID>1</BrakID>", "<KursWaluty>4.5<"},
		},
	}

	for name, tc := range cases {
		out, err := convertXML(tc.in, tc.opts, testNow, rates)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}

		for _, want := range tc.want {
			if !strings.Contains(string(out), want) {
				t.Errorf("%s: missing %s\n%s", name, want, out)
			}
		}
	}
}

// The country of a --buyer-id comes from the draft or from --buyer-country,
// and never from the NIP the id replaces.
func TestBuildBuyerIDCountry(t *testing.T) {
	const nip = `{"key": "nip", "value": "9999999999"}`

	cases := map[string]struct {
		in   []byte
		opts Options
		want string // the KodKraju of the NrID, or "" for a refusal
	}{
		"country of the draft":  {euroDraft("Germany", ""), Options{BuyerID: "DE450511115"}, "DE"},
		"country as an option":  {euroDraft("", ""), Options{BuyerID: "DE450511115", BuyerCountry: "DE"}, "DE"},
		"option over the draft": {euroDraft("Germany", ""), Options{BuyerID: "X1", BuyerCountry: "AT"}, "AT"},
		"Polish draft":          {euroDraft("Polska", nip), Options{BuyerID: "HRB 1"}, "PL"},
		"NIP gave the country":  {euroDraft("", nip), Options{BuyerID: "DE450511115"}, ""},
		"VAT gave the country": {
			euroDraft("", `{"key": "VAT", "value": "DE 450511115"}`), Options{BuyerID: "HRB 1"}, ""},
	}

	for name, tc := range cases {
		tc.opts.Rate = "4.2"

		out, err := convertXML(tc.in, tc.opts, testNow, noRates)
		if tc.want == "" {
			if err == nil {
				t.Errorf("%s: converted, want a refusal", name)
			}
			continue
		}

		want := "<KodKraju>" + tc.want + "</KodKraju>\n      <NrID>"
		if err != nil || !strings.Contains(string(out), want) {
			t.Errorf("%s: want %q, got %v\n%s", name, want, err, out)
		}
	}
}

// --buyer-id names what it replaces from the draft, and says nothing when the
// draft has no id.
func TestBuildBuyerIDReplacement(t *testing.T) {
	cases := map[string]struct {
		in   []byte
		want string // the warning, or "" for none
	}{
		"NIP": {euroDraft("Polska", `{"key": "nip", "value": "9999999999"}`),
			"--buyer-id replaces the buyer's NIP 9999999999 from the draft"},
		"VAT number": {euroDraft("Germany", `{"key": "VAT", "value": "DE 450511115"}`),
			"--buyer-id replaces the buyer's VAT number DE 450511115 from the draft"},
		"no id in the draft": {euroDraft("Germany", ""), ""},
	}

	for name, tc := range cases {
		res, err := Draft(tc.in, Options{BuyerID: "HRB 1", Rate: "4.2"}, testNow, noRates)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}

		var got string
		for _, w := range res.Warnings {
			if strings.HasPrefix(w, "--buyer-id") {
				got = w
			}
		}
		if got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", name, got, tc.want)
		}
	}
}

// The default rate day is the day before the revenue day: the earliest of the
// day the service was done, the invoice date and the day it was paid.
func TestBuildRateDate(t *testing.T) {
	cases := map[string]struct {
		issued string // the invoice date as Invoify writes it
		opts   Options
		want   string
	}{
		"no sale date":      {"", Options{}, "EUR 2026-02-28"},
		"sale before issue": {"", Options{SaleDate: "2026-01-31"}, "EUR 2026-01-30"},
		"sale month end":    {"", Options{SaleDate: "prev-month-end"}, "EUR 2026-02-27"},
		"sale after issue":  {"", Options{SaleDate: "2026-03-15"}, "EUR 2026-02-28"},
		"rate date wins": {
			"", Options{SaleDate: "2026-01-31", RateDate: "2026-02-10"}, "EUR 2026-02-10"},
		"paid before issue and sale": {
			"", Options{SaleDate: "2026-03-01", PaidDate: "2026-02-20"}, "EUR 2026-02-19"},
		"paid after issue": {"", Options{PaidDate: "2026-03-02"}, "EUR 2026-02-28"},
		"sold the day before an October invoice": {
			"2026-09-30T22:00:00.000Z", Options{SaleDate: "2026-09-30"}, "EUR 2026-09-29"},
		"October invoice, no sale date": {"2026-09-30T22:00:00.000Z", Options{}, "EUR 2026-09-30"},
	}

	for name, tc := range cases {
		in := euroDraft("Germany", "")
		if tc.issued != "" {
			in = invoifyJSON(func(s string) string {
				return strings.Replace(euroString(s), "2026-02-28T23:00:00.000Z", tc.issued, 1)
			})
		}

		rates, asked := rateOf("4.3955")
		if _, err := convertXML(in, tc.opts, testNow, rates); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if *asked != tc.want {
			t.Errorf("%s: NBP asked %q, want %q", name, *asked, tc.want)
		}
	}
}

// euroString is the sample draft text with its currency in euros.
func euroString(s string) string { return strings.Replace(s, `"PLN"`, `"EUR"`, 1) }

// The default rate day is a guess about the revenue day, and the invoice says
// so, with the table it used.
func TestBuildNoSaleDateWarning(t *testing.T) {
	cases := map[string]struct {
		opts Options
		want string // "" for no warning
	}{
		"no sale date": {Options{},
			"no --sale-date: the rate is NBP's table up to 2026-02-28, the working day before the " +
				"invoice date; a service finished earlier needs --sale-date"},
		"paid before the invoice": {Options{PaidDate: "2026-02-20"},
			"no --sale-date: the rate is NBP's table up to 2026-02-19, the working day before the " +
				"paid date; a service finished earlier needs --sale-date"},
		"sale date":      {Options{SaleDate: "2026-02-20"}, ""},
		"rate date":      {Options{RateDate: "2026-02-20"}, ""},
		"rate typed":     {Options{Rate: "4.2"}, ""},
		"another Polish": {Options{}, ""},
	}

	for name, tc := range cases {
		in := euroDraft("Germany", "")
		if name == "another Polish" {
			in = invoifyJSON(nil)
		}

		rates, _ := rateOf("4.3955")
		res, err := Draft(in, tc.opts, testNow, rates)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}

		var got string
		for _, w := range res.Warnings {
			if strings.HasPrefix(w, "no --sale-date") {
				got = w
			}
		}
		if got != tc.want {
			t.Errorf("%s:\n got %q\nwant %q", name, got, tc.want)
		}
	}
}

// The lookup says which table the rate came from, and the Result keeps it.
func TestBuildKeepsTheRateTable(t *testing.T) {
	lookup := func(currency, date string) (Rate, error) {
		return Rate{Mid: "4.3955", Table: "40/A/NBP/2026", Date: "2026-02-27"}, nil
	}

	res, err := Draft(euroDraft("Germany", ""), Options{}, testNow, lookup)
	if err != nil {
		t.Fatal(err)
	}

	if want := (Rate{Mid: "4.3955", Table: "40/A/NBP/2026", Date: "2026-02-27"}); res.Rate == nil || *res.Rate != want {
		t.Errorf("rate %+v, want %+v", res.Rate, want)
	}

	res, err = Draft(euroDraft("Germany", ""), Options{Rate: "4.2"}, testNow, nil)
	if err != nil || res.Rate != nil {
		t.Errorf("a typed rate: %+v, %v", res.Rate, err)
	}
}

// A lookup that answers with no rate, or one that is not positive, is an error,
// not an invoice with a rate of nothing.
func TestBuildRefusesAnUnusableRate(t *testing.T) {
	cases := map[string]struct {
		mid  string
		want string
	}{
		"empty":    {"", `the rate lookup gave "", which is not a positive number - or pass --rate`},
		"zero":     {"0", `the rate lookup gave "0", which is not a positive number - or pass --rate`},
		"negative": {"-4.2", `the rate lookup gave "-4.2", which is not a positive number - or pass --rate`},
		"text":     {"abc", `the rate lookup gave "abc", which is not a positive number - or pass --rate`},
	}

	for name, tc := range cases {
		lookup := func(currency, date string) (Rate, error) { return Rate{Mid: tc.mid}, nil }

		_, err := Draft(euroDraft("Germany", ""), Options{}, testNow, lookup)
		if err == nil || err.Error() != tc.want {
			t.Errorf("%s: got %v, want %q", name, err, tc.want)
		}
	}
}

// A foreign-currency invoice with no rate and no lookup is an error, not a
// panic; a PLN invoice and one with a rate need no lookup.
func TestBuildWithoutRateLookup(t *testing.T) {
	_, err := Draft(euroDraft("Germany", ""), Options{}, testNow, nil)
	if err == nil || err.Error() != "a foreign-currency invoice needs --rate or a rate lookup" {
		t.Errorf("got %v", err)
	}

	for name, opts := range map[string]Options{"PLN": {}, "rate typed": {Rate: "4.2"}} {
		in := invoifyJSON(nil)
		if name == "rate typed" {
			in = euroDraft("Germany", "")
		}

		if _, err := Draft(in, opts, testNow, nil); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// An invoice that is refused anyway does not reach NBP.
func TestBuildChecksBeforeTheLookup(t *testing.T) {
	eur := func(edit func(string) string) []byte {
		return invoifyJSON(func(s string) string { return euroString(edit(s)) })
	}

	cases := map[string]struct {
		in   []byte
		opts Options
	}{
		"VAT on euros":   {eur(withVAT), Options{}},
		"total mismatch": {eur(replace(`"totalAmount": 250`, `"totalAmount": 300`)), Options{}},
		"NIP typo":       {eur(replace(`"123-456-32-18"`, `"1234563219"`)), Options{}},
		"EU service, Polish buyer": {
			eur(func(s string) string { return s }), Options{EUService: true}},
		"paid tomorrow": {eur(func(s string) string { return s }), Options{PaidDate: "2026-03-03"}},
	}

	for name, tc := range cases {
		lookup := func(currency, date string) (Rate, error) {
			t.Errorf("%s: NBP was asked for %s on %s", name, currency, date)

			return Rate{Mid: "4.3955"}, nil
		}

		if _, err := Draft(tc.in, tc.opts, testNow, lookup); err == nil {
			t.Errorf("%s: converted, want a refusal", name)
		}
	}
}

// A lookup that fails is an error that points at --rate.
func TestBuildRateLookupError(t *testing.T) {
	lookup := func(currency, date string) (Rate, error) { return Rate{}, errors.New("NBP is down") }

	_, err := Draft(euroDraft("Germany", ""), Options{}, testNow, lookup)
	if err == nil || err.Error() != "NBP is down - or pass --rate" {
		t.Errorf("got %v", err)
	}
}

// A buyer with an EU VAT number on an invoice without VAT gets a warning that
// there is a layout for it; the invoice is still written.
func TestBuildEUBuyerWarning(t *testing.T) {
	same := func(s string) string { return s }

	cases := map[string]struct {
		in   []byte
		opts Options
		warn bool
	}{
		"EU buyer, no VAT":  {germanBuyer(same), Options{}, true},
		"EU service":        {germanBuyer(same), Options{EUService: true}, false},
		"with VAT":          {germanBuyer(withVAT), Options{}, false},
		"Polish buyer":      {invoifyJSON(nil), Options{}, false},
		"buyer id instead":  {germanBuyer(same), Options{BuyerID: "HRB 1"}, false},
		"Polish VAT number": {germanBuyer(replace(`DE 450511115`, `PL 9999999999`)), Options{}, false},
		"Northern Ireland":  {germanBuyer(replace(`DE 450511115`, `XI 123456789`)), Options{}, false},
	}

	const want = "the buyer has an EU VAT number: a service to a business in another EU country is " +
		"supplied where the buyer is (art. 28b ustawy o VAT) and is outside Polish VAT; " +
		"--eu-service writes that invoice (np II, odwrotne obciążenie)"

	for name, tc := range cases {
		res, err := Draft(tc.in, tc.opts, testNow, noRates)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}

		found := false
		for _, w := range res.Warnings {
			found = found || w == want
		}
		if found != tc.warn {
			t.Errorf("%s: warnings %q, want the EU warning: %v", name, res.Warnings, tc.warn)
		}
	}
}

// Without VAT, a refusal for the flags names the flags.
func TestBuildUnknownBuyerCountry(t *testing.T) {
	rates, _ := rateOf("4.3955")

	if _, err := convertXML(euroDraft("Atlantis", ""), Options{Rate: "4.5"}, testNow, rates); err == nil {
		t.Error("an unknown country without --buyer-country should be refused")
	}
}

// A code of two capital letters is not yet a code of the schema's list; EL is
// the VAT prefix of Greece, its country is GR.
func TestBuildBuyerCountryOption(t *testing.T) {
	cases := map[string]string{"XX": "", "UK": "", "EL": "GR", "gr": "GR"}

	for code, want := range cases {
		out, err := convertXML(euroDraft("Germany", ""), Options{BuyerCountry: code, Rate: "4.5"}, testNow, noRates)
		switch {
		case want == "" && err == nil:
			t.Errorf("--buyer-country %s should be refused", code)
		case want != "" && (err != nil ||
			!strings.Contains(string(out), "<KodKraju>"+want+"</KodKraju>\n      <AdresL1>")):
			t.Errorf("--buyer-country %s: want %s, got %v\n%s", code, want, err, out)
		}
	}
}

func TestBuildBadBuyerVAT(t *testing.T) {
	bad := euroDraft("Germany", `{"key": "VAT", "value": "143/153/21302"}`)

	if _, err := convertXML(bad, Options{Rate: "4.5"}, testNow, noRates); err == nil {
		t.Error("a VAT field that is not an EU VAT number should be refused")
	}
}

// A seller's custom field "VAT" that is no VAT number is refused as the
// seller's.
func TestBuildBadSellerVAT(t *testing.T) {
	in := invoifyJSON(replace(`{"key": "NIP", "value": "123-456-32-18"}`,
		`{"key": "NIP", "value": "123-456-32-18"}, {"key": "VAT", "value": "143/153"}`))

	_, err := convertXML(in, Options{}, testNow, noRates)
	if want := `the seller's VAT field: VAT number "143/153" is not a country prefix and a number`; err == nil || err.Error() != want {
		t.Errorf("got %v, want %q", err, want)
	}

	// the buyer's own is refused without it
	bad := euroDraft("Germany", `{"key": "VAT", "value": "143/153"}`)
	if _, err := convertXML(bad, Options{Rate: "4.2"}, testNow, noRates); err == nil ||
		strings.Contains(err.Error(), "seller") {
		t.Errorf("buyer: got %v", err)
	}
}

func TestBuildDateAndPaymentOptions(t *testing.T) {
	due := func(date string) []byte {
		return invoifyJSON(func(s string) string {
			return strings.Replace(s, `"currency":`, `"dueDate": "`+date+`", "currency":`, 1)
		})
	}

	cases := map[string]struct {
		in   []byte
		opts Options
		want string
	}{
		"sale date": {
			invoifyJSON(nil), Options{SaleDate: "prev-month-end"}, "<P_6>2026-02-28</P_6>"},
		"paid today": {
			due("2026-03-01"), Options{Paid: true}, "<DataZaplaty>2026-03-02<"},
		"due date as an option": {
			due("2026-03-15"), Options{DueDate: "2026-03-20"}, "<Termin>2026-03-20</Termin>"},
		"payment form": {
			invoifyJSON(nil), Options{Payment: "Cash"},
			"<Platnosc>\n      <FormaPlatnosci>1</FormaPlatnosci>\n    </Platnosc>"},
		"paid on a date": {
			due("2026-03-15"), Options{PaidDate: "2026-03-02"},
			"<Zaplacono>1</Zaplacono>\n      <DataZaplaty>2026-03-02<"},
	}

	for name, tc := range cases {
		out, err := convertXML(tc.in, tc.opts, testNow, noRates)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		} else if !strings.Contains(string(out), tc.want) {
			t.Errorf("%s: missing %s\n%s", name, tc.want, out)
		}
	}
}

// A service to an EU business: outside Polish VAT, reverse charge, the seller
// with its PL prefix, the buyer by its EU VAT number.
func TestBuildEUService(t *testing.T) {
	out, err := convertXML(euroJSON(true), Options{EUService: true, Rate: "4.2"}, testNow, noRates)
	if err != nil {
		t.Fatal(err)
	}

	wanted := []string{
		"<Podmiot1>\n    <PrefiksPodatnika>PL</PrefiksPodatnika>\n    <DaneIdentyfikacyjne>\n" +
			"      <NIP>1234563218</NIP>",
		"<KodUE>DE</KodUE>\n      <NrVatUE>450511115</NrVatUE>",
		"<P_13_9>250.00</P_13_9>\n    <P_15>250.00</P_15>",
		"<P_18>1</P_18>\n      <P_18A>2</P_18A>\n      <Zwolnienie>\n        <P_19N>1</P_19N>\n" +
			"      </Zwolnienie>",
		// art. 106e ust. 5 pkt 1: the net price and the net value stay on the line
		"<P_9A>100.50</P_9A>\n      <P_11>201.00</P_11>\n      <P_12>np II</P_12>",
		"<P_9A>49.00</P_9A>\n      <P_11>49.00</P_11>\n      <P_12>np II</P_12>",
	}

	for _, want := range wanted {
		if !strings.Contains(string(out), want) {
			t.Errorf("missing %s\n%s", want, out)
		}
	}

	unwanted := []string{
		"P_13_7", "<P_19>", "<P_19A>", "<P_12>zw<", "P_14_", "<P_18>2<", "P_9B", "P_11A"}

	for _, text := range unwanted {
		if strings.Contains(string(out), text) {
			t.Errorf("unexpected %s", text)
		}
	}

	head, err := fa3.ParseHead(out)
	if err != nil || head.EUNet != "250.00" || head.Reverse != "1" {
		t.Errorf("head: err %v, %+v", err, head)
	}
}

func TestBuildEUServiceRefusals(t *testing.T) {
	same := func(s string) string { return s }

	cases := map[string]struct {
		in   []byte
		opts Options
		want string
	}{
		"Polish buyer": {invoifyJSON(nil), Options{}, "EU VAT number"},
		"no identifier": {
			invoifyJSON(replace(`{"key": "nip", "value": "9999999999"}`, ``)), Options{},
			"EU VAT number"},
		"buyer id from option": {germanBuyer(same), Options{BuyerID: "HRB 1"}, "EU VAT number"},
		"outside the EU": {
			germanBuyer(replace(`DE 450511115`, `CH 123456`)), Options{}, "EU VAT number"},
		"Polish VAT number": {
			germanBuyer(replace(`DE 450511115`, `PL 9999999999`)), Options{}, "EU VAT number"},
		"NIP as well": {
			germanBuyer(replace(`{"key": "VAT"`, `{"key": "NIP", "value": "9999999999"}, {"key": "VAT"`)),
			Options{}, "EU VAT number"},
		"with --exemption": {germanBuyer(same), Options{Exemption: "art. 43"}, "--exemption"},
		"with VAT":         {germanBuyer(withVAT), Options{}, "without VAT"},
		"Northern Ireland": {
			germanBuyer(replace(`DE 450511115`, `XI 123456789`)), Options{}, "Northern Ireland"},
	}

	for name, tc := range cases {
		tc.opts.EUService, tc.opts.Rate = true, "4.2"

		_, err := convertXML(tc.in, tc.opts, testNow, noRates)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err %v, want %q", name, err, tc.want)
		}
	}
}

// A date option in any form the draft is read in is a day before it is used:
// the sale date picks the rate day, and the rate date goes to the lookup.
func TestBuildRateDateFromOptionDates(t *testing.T) {
	cases := map[string]struct {
		opts Options
		want string
	}{
		"sale date as a day":       {Options{SaleDate: "2026-02-20"}, "EUR 2026-02-19"},
		"sale date as words":       {Options{SaleDate: "February 20, 2026"}, "EUR 2026-02-19"},
		"sale date as a timestamp": {Options{SaleDate: "2026-02-19T23:00:00.000Z"}, "EUR 2026-02-19"},
		"sale date with blanks":    {Options{SaleDate: " 2026-02-20 "}, "EUR 2026-02-19"},
		"rate date with blanks":    {Options{RateDate: " 2026-02-20 "}, "EUR 2026-02-20"},
		"rate date as words":       {Options{RateDate: "February 20, 2026"}, "EUR 2026-02-20"},
		"rate date as a timestamp": {Options{RateDate: "2026-02-19T23:00:00.000Z"}, "EUR 2026-02-20"},
	}

	for name, tc := range cases {
		rates, asked := rateOf("4.3955")

		if _, err := convertXML(euroDraft("Germany", ""), tc.opts, testNow, rates); err != nil {
			t.Errorf("%s: %v", name, err)
		} else if *asked != tc.want {
			t.Errorf("%s: asked for %q, want %q", name, *asked, tc.want)
		}
	}
}

// The refusals that name a command line flag read the same whatever fa3 says
// in its own words.
func TestWithFlags(t *testing.T) {
	cases := map[string]struct {
		in   []byte
		opts Options
		want string
	}{
		"with VAT": {
			germanBuyer(withVAT), Options{EUService: true},
			"--eu-service is for an invoice without VAT, but this one has a tax"},
		"with an exemption": {
			germanBuyer(replace("", "")), Options{EUService: true, Exemption: "art. 43"},
			"--eu-service cannot go with --exemption: the sale is outside Polish VAT, not exempt"},
		"Polish buyer": {
			invoifyJSON(nil), Options{EUService: true},
			"--eu-service needs the buyer's EU VAT number (the receiver's VAT field, with its " +
				"country prefix) and no Polish NIP"},
		"Northern Ireland": {
			germanBuyer(replace(`DE 450511115`, `XI 123456789`)), Options{EUService: true},
			"--eu-service is not for a buyer in Northern Ireland (prefix XI): the EU VAT prefix " +
				"XI covers goods only, and a service there is not an art. 100 ust. 1 pkt 4 service"},
		"unknown buyer country": {
			invoifyJSON(func(s string) string {
				s = strings.Replace(s, `"Polska"`, `"Atlantis"`, 1)
				return strings.Replace(s, `{"key": "nip", "value": "9999999999"}`, ``, 1)
			}), Options{},
			`buyer country "Atlantis" is not a code or a known name - pass --buyer-country`},
		"unknown country option": {
			invoifyJSON(nil), Options{BuyerCountry: "Atlantis"},
			`--buyer-country "Atlantis" is not a country code FA(3) takes or a known name`},
	}

	for name, tc := range cases {
		_, err := convertXML(tc.in, tc.opts, testNow, noRates)
		if err == nil || err.Error() != tc.want {
			t.Errorf("%s:\n got %v\nwant %s", name, err, tc.want)
		}
	}
}

func TestDefaultRateDate(t *testing.T) {
	cases := map[string]struct {
		issued, sold, paid string
		want               string
	}{
		"issue date only":      {"2026-03-01", "", "", "2026-02-28"},
		"sold before issue":    {"2026-03-01", "2026-02-10", "", "2026-02-09"},
		"sold after issue":     {"2026-03-01", "2026-03-10", "", "2026-02-28"},
		"paid before issue":    {"2026-03-01", "", "2026-02-20", "2026-02-19"},
		"paid after issue":     {"2026-03-01", "", "2026-03-05", "2026-02-28"},
		"paid before sale":     {"2026-03-01", "2026-03-01", "2026-02-20", "2026-02-19"},
		"sold before paid":     {"2026-03-01", "2026-02-10", "2026-02-20", "2026-02-09"},
		"over a month":         {"2026-03-01", "2026-03-01", "", "2026-02-28"},
		"over a year":          {"2026-01-01", "", "", "2025-12-31"},
		"first of October":     {"2026-10-01", "", "", "2026-09-30"},
		"sold on 30 September": {"2026-10-01", "2026-09-30", "", "2026-09-29"},
	}

	for name, tc := range cases {
		inv := &fa3.Invoice{Issued: tc.issued, SaleDate: tc.sold, PaidDate: tc.paid}

		if got := defaultRateDate(inv); got != tc.want {
			t.Errorf("%s: got %s, want %s", name, got, tc.want)
		}
	}
}
