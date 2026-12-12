package fa3

import (
	"errors"
	"math"
	"strings"
	"testing"
)

func TestValidNIPChecksumAndPattern(t *testing.T) {
	cases := map[string]bool{
		"1234563218": true, "1111111111": true, "1234567890": false, "1234563219": false,
		"123456321": false, "12345632180": false, "123456321X": false, "": false,
		// the checksum holds, the schema's pattern does not: no 0 first, no 00 after it
		"0123000003": false, "1000000006": false, "9001000001": false, "1012000006": true,
	}

	for nip, want := range cases {
		if got := validNIP(nip); got != want {
			t.Errorf("validNIP(%q) = %v, want %v", nip, got, want)
		}
	}
}

// validBase is an invoice that passes Normalise and Validate.
func validBase() *Invoice {
	return &Invoice{Number: "FV/1", Currency: "PLN", Issued: "2026-03-01",
		Seller: Party{Name: "S", Addr1: "A 1", NIP: "1234563218"},
		Buyer:  Party{Name: "B", Addr1: "B 2", NIP: "9999999999"},
		Lines:  []Line{{Name: "U", Quantity: 1, UnitPrice: 10}}}
}

// normaliseAndValidate is what a caller does before it renders.
func normaliseAndValidate(inv *Invoice) error {
	if err := inv.Normalise(); err != nil {
		return err
	}

	return inv.Validate()
}

// Each fault is refused with a message that says what it is.
func TestValidateRefusesWithTheProblemInTheMessage(t *testing.T) {
	cases := map[string]struct {
		edit func(*Invoice)
		want string
	}{
		"no number":         {func(i *Invoice) { i.Number = "" }, "invoice number missing"},
		"bad currency":      {func(i *Invoice) { i.Currency = "złoty" }, `currency "ZŁOTY" is not a code FA(3) takes`},
		"short seller NIP":  {func(i *Invoice) { i.Seller.NIP = "123" }, `seller NIP "123" is not a valid NIP`},
		"unknown country":   {func(i *Invoice) { i.Buyer.NIP, i.Buyer.Country = "", "Atlantis" }, `buyer country "Atlantis" is not a code or a known name`},
		"short buyer NIP":   {func(i *Invoice) { i.Buyer.NIP = "123" }, `buyer NIP "123" is not a valid NIP`},
		"nameless buyer":    {func(i *Invoice) { i.Buyer.Name = " " }, "the buyer needs a name and an address"},
		"no seller address": {func(i *Invoice) { i.Seller.Addr1 = "" }, "the seller needs a name and an address"},
		"infinite rate":     {func(i *Invoice) { i.Currency, i.Rate = "EUR", "Inf" }, `rate "Inf" is not a positive number`},
		"exponent rate":     {func(i *Invoice) { i.Currency, i.Rate = "EUR", "1e3" }, `rate "1e3" is not a positive number`},
		"zero rate":         {func(i *Invoice) { i.Currency, i.Rate = "EUR", "0.0" }, `rate "0.0" is not a positive number`},
		"NaN quantity":      {func(i *Invoice) { i.Lines[0].Quantity = math.NaN() }, "item 1 needs a name, a quantity and a unit price"},
		"infinite price":    {func(i *Invoice) { i.Lines[0].UnitPrice = math.Inf(1) }, "item 1 needs a name, a quantity and a unit price"},
		"vanishing line":    {func(i *Invoice) { i.Lines[0].Quantity = 0.0000001 }, "item 1 comes to nothing: 0 x 10.00"},
		"NaN total":         {func(i *Invoice) { i.DeclaredTotal = math.NaN() }, "items and VAT add up to 10.00 but the invoice total is NaN"},
		"odd VAT rate":      {func(i *Invoice) { i.VATRate = 7 }, "VAT rate 7% is not supported, only 23, 8 and 5"},
		"VAT in euro":       {func(i *Invoice) { i.VATRate, i.Currency, i.Rate = 23, "EUR", "4.2" }, "VAT on a non-PLN invoice is not supported yet"},
		"VAT and exemption": {func(i *Invoice) { i.VATRate, i.Exemption = 23, "art. 43" }, "an invoice with VAT cannot carry an exemption basis"},
		"total without VAT": {func(i *Invoice) { i.VATRate, i.DeclaredTotal = 23, 10 }, "items and VAT add up to 12.30 but the invoice total is 10"},
		"bad seller NIP":    {func(i *Invoice) { i.Seller.NIP = "1234567890" }, `seller NIP "1234567890" is not a valid NIP`},
		"letters in NIP":    {func(i *Invoice) { i.Buyer.NIP = "SK2020123456" }, `buyer NIP "SK2020123456" is not a valid NIP`},
		"PL VAT, bad NIP":   {func(i *Invoice) { i.Buyer.NIP, i.Buyer.VAT = "", "PLABCDEFGHIJ" }, `buyer NIP "ABCDEFGHIJ" is not a valid NIP`},
		"no lines":          {func(i *Invoice) { i.Lines = nil }, "the invoice has no items"},
		"free line":         {func(i *Invoice) { i.Lines[0].UnitPrice = 0 }, "item 1 needs a name, a quantity and a unit price"},
		"total mismatch":    {func(i *Invoice) { i.DeclaredTotal = 11 }, "items and VAT add up to 10.00 but the invoice total is 11"},
		"rate on PLN":       {func(i *Invoice) { i.Rate = "4.2" }, "an exchange rate makes no sense for a PLN invoice"},
		"bad date":          {func(i *Invoice) { i.DueDate = "15.03.2026" }, `due date: date "15.03.2026": want YYYY-MM-DD`},
		"bad VAT number":    {func(i *Invoice) { i.Buyer.VAT = "143/153" }, `VAT number "143/153" is not a country prefix and a number`},
		"NIP with 00":       {func(i *Invoice) { i.Seller.NIP = "1000000006" }, `seller NIP "1000000006" is not a valid NIP`},
		"NIP with 0 first":  {func(i *Invoice) { i.Buyer.NIP = "0123000003" }, `buyer NIP "0123000003" is not a valid NIP`},
		"unlisted currency": {func(i *Invoice) { i.Currency, i.Rate = "ABC", "4.2" }, `currency "ABC" is not a code FA(3) takes`},
		"country XX":        {func(i *Invoice) { i.Buyer.NIP, i.Buyer.Country = "", "XX" }, `buyer country "XX" is not a code or a known name`},
		"country UK":        {func(i *Invoice) { i.Buyer.NIP, i.Buyer.Country = "", "UK" }, `buyer country "UK" is not a code or a known name`},
		"bad payment form":  {func(i *Invoice) { i.PaymentForm = "9" }, `payment form "9" is not a code from 1 to 7`},
		"17 digits": {func(i *Invoice) {
			i.Lines[0].Quantity, i.Lines[0].UnitPrice = 10001, 999999999999
		}, "the invoice comes to more than FA(3) takes"},
		"a line past int64": {func(i *Invoice) {
			i.Lines[0].Quantity, i.Lines[0].UnitPrice = 1e11, 1e11
		}, "the invoice comes to more than FA(3) takes"},
		"lines adding up past 17 digits": {func(i *Invoice) {
			i.Lines = nil
			for range 20 {
				i.Lines = append(i.Lines, Line{Name: "U", Quantity: 10000, UnitPrice: 999999999999})
			}
		}, "the invoice comes to more than FA(3) takes"},
		"VAT on top makes 17 digits": {func(i *Invoice) {
			i.VATRate, i.Lines[0].Quantity, i.Lines[0].UnitPrice = 23, 9000, 999999999999
		}, "the invoice comes to more than FA(3) takes"},
	}

	for name, tc := range cases {
		inv := validBase()
		tc.edit(inv)

		err := normaliseAndValidate(inv)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want one with %q", name, err, tc.want)
		}
	}

	if err := normaliseAndValidate(validBase()); err != nil {
		t.Errorf("the base invoice should pass: %v", err)
	}
}

// VAT of 23% on a net sum that fits the schema but whose tax would wrap int64
// is refused, and a sum just under the limit is let through with a sound VAT.
func TestValidateKeepsVATInsideInt64(t *testing.T) {
	over := vatInvoice()
	over.DeclaredTotal = 0
	over.Lines = []Line{{Name: "U", Quantity: 5000, UnitPrice: 999999999999}}

	err := normaliseAndValidate(over)
	if err == nil || !strings.Contains(err.Error(), "more than FA(3) takes") {
		t.Errorf("5000 x 999999999999 at 23%%: got %v, want a refusal", err)
	}

	under := vatInvoice()
	under.DeclaredTotal = 0
	under.Lines = []Line{{Name: "U", Quantity: 4000, UnitPrice: 999999999999}}

	if err := normaliseAndValidate(under); err != nil {
		t.Fatalf("4000 x 999999999999 at 23%%: %v", err)
	}
	if net, vat := under.cents(), under.vatCents(); vat <= 0 || vat >= net {
		t.Errorf("net %d, VAT %d: the VAT should be about 23%% of the net", net, vat)
	}
}

// Every rate keeps its net, VAT and gross inside int64 for any sum Validate
// lets through.
func TestValidateLimitHoldsForEveryRate(t *testing.T) {
	rates := []int{0, 5, 8, 23}

	for _, rate := range rates {
		inv := vatInvoice()
		inv.VATRate, inv.DeclaredTotal = rate, 0

		limit := maxCents / int64(100+rate) * 100
		if rate > 0 {
			limit = min(limit, math.MaxInt64/int64(rate))
		}

		// the quantity at which the net sum reaches the limit, at the highest price
		qty := float64(limit) / 100 / 999999999999
		inv.Lines = []Line{{Name: "U", Quantity: qty * 0.999, UnitPrice: 999999999999}}

		if err := normaliseAndValidate(inv); err != nil {
			t.Errorf("rate %d: just under the limit: %v", rate, err)
		}
		if inv.cents() < 0 || inv.vatCents() < 0 || inv.cents()+inv.vatCents() < 0 {
			t.Errorf("rate %d: a sum wrapped: net %d, VAT %d", rate, inv.cents(), inv.vatCents())
		}

		inv.Lines[0].Quantity = qty * 1.001
		if err := normaliseAndValidate(inv); err == nil {
			t.Errorf("rate %d: just over the limit should be refused", rate)
		}
	}
}

// An invoice that is not an EU service says why, and each reason is a sentinel
// the caller can test. No message names a flag.
func TestVATProblemAndItsSentinels(t *testing.T) {
	eu := func(edit func(*Invoice)) *Invoice {
		inv := euServiceInvoice()
		_ = inv.Normalise()
		edit(inv)

		return inv
	}

	cases := map[string]struct {
		inv   *Invoice
		want  string  // part of the message, "" for no problem
		is    error   // the sentinel it must match
		group []error // the groups it must match as well
	}{
		"exempt":     {inv: exemptInvoice()},
		"23% in PLN": {inv: vatInvoice()},
		"EU service": {inv: eu(func(*Invoice) {})},
		"odd rate": {inv: func() *Invoice { i := vatInvoice(); i.VATRate = 7; return i }(),
			want: "VAT rate 7% is not supported, only 23, 8 and 5"},
		"VAT in euro": {inv: func() *Invoice { i := vatInvoice(); i.Currency = "EUR"; return i }(),
			want: "VAT on a non-PLN invoice is not supported yet"},
		"VAT and exemption": {inv: func() *Invoice { i := vatInvoice(); i.Exemption = "x"; return i }(),
			want: "an invoice with VAT cannot carry an exemption basis"},
		"EU service with tax": {inv: eu(func(i *Invoice) { i.VATRate = 23 }),
			want: "an EU service is for an invoice without VAT, but this one has a tax",
			is:   ErrEUServiceTax, group: []error{ErrEUService}},
		"EU service with exemption": {inv: eu(func(i *Invoice) { i.Exemption = "x" }),
			want: "an EU service cannot go with an exemption basis",
			is:   ErrEUServiceExemption, group: []error{ErrEUService}},
		"EU service without VAT number": {inv: eu(func(i *Invoice) { i.Buyer.VAT = "" }),
			want: "an EU service needs the buyer's EU VAT number",
			is:   ErrEUServiceBuyer, group: []error{ErrEUService}},
		"EU service with a NIP": {inv: eu(func(i *Invoice) { i.Buyer.NIP = "9999999999" }),
			want: "an EU service needs the buyer's EU VAT number",
			is:   ErrEUServiceBuyer, group: []error{ErrEUService}},
		"EU service in Northern Ireland": {inv: eu(func(i *Invoice) { i.Buyer.VAT = "XI123456789" }),
			want: "an EU service is not for a buyer in Northern Ireland (prefix XI)",
			is:   ErrEUServiceNorthernIreland, group: []error{ErrEUService}},
	}

	for name, tc := range cases {
		err := tc.inv.VATProblem()

		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%s: %v", name, err)
			continue
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%s: got %v, want one with %q", name, err, tc.want)
			continue
		case err == nil:
			continue
		}

		if strings.Contains(err.Error(), "--") {
			t.Errorf("%s: the message names a flag: %v", name, err)
		}
		if tc.is != nil && !errors.Is(err, tc.is) {
			t.Errorf("%s: %v is not %v", name, err, tc.is)
		}
		for _, g := range tc.group {
			if !errors.Is(err, g) {
				t.Errorf("%s: %v is not in the group %v", name, err, g)
			}
		}
		if tc.is == nil && errors.Is(err, ErrEUService) {
			t.Errorf("%s: %v should not be an EU service problem", name, err)
		}
	}
}

// An unknown buyer country is ErrUnknownCountry, in words without a flag.
func TestValidateUnknownCountryIsASentinel(t *testing.T) {
	inv := validBase()
	inv.Buyer.NIP, inv.Buyer.Country = "", "Atlantis"

	err := normaliseAndValidate(inv)
	if !errors.Is(err, ErrUnknownCountry) {
		t.Fatalf("got %v, want ErrUnknownCountry", err)
	}
	if want := `buyer country "Atlantis" is not a code or a known name`; err.Error() != want {
		t.Errorf("message %q, want %q", err, want)
	}
}

// A message that quotes a text shows it as typed, not escaped for XML.
func TestValidateQuotesTextsPlain(t *testing.T) {
	cases := map[string]struct {
		edit func(*Invoice)
		want string
	}{
		"SWIFT": {func(i *Invoice) { i.SWIFT = "x&y" }, `SWIFT code "x&y" is not`},
		"REGON": {func(i *Invoice) { i.REGON = "a<b" }, `REGON "a<b" is not 9 or 14 digits`},
	}

	for name, tc := range cases {
		inv := foreignInvoice()
		tc.edit(inv)

		err := normaliseAndValidate(inv)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want one with %q", name, err, tc.want)
		}
	}
}

// textFieldEdits set one Text field of a normalised foreignInvoice to a value,
// by the name Validate gives the field.
var textFieldEdits = map[string]func(*Invoice, Text){
	"invoice number":           func(i *Invoice, v Text) { i.Number = v },
	"place of issue":           func(i *Invoice, v Text) { i.PlaceOfIssue = v },
	"order number":             func(i *Invoice, v Text) { i.OrderNumber = v },
	"exemption text":           func(i *Invoice, v Text) { i.Exemption = v },
	"footer":                   func(i *Invoice, v Text) { i.Footer = v },
	"REGON":                    func(i *Invoice, v Text) { i.REGON = v },
	"account number":           func(i *Invoice, v Text) { i.Account = v },
	"SWIFT code":               func(i *Invoice, v Text) { i.SWIFT = v },
	"bank name":                func(i *Invoice, v Text) { i.BankName = v },
	"account description":      func(i *Invoice, v Text) { i.AccountName = v },
	"seller name":              func(i *Invoice, v Text) { i.Seller.Name = v },
	"seller address line 1":    func(i *Invoice, v Text) { i.Seller.Addr1 = v },
	"seller address line 2":    func(i *Invoice, v Text) { i.Seller.Addr2 = v },
	"seller email":             func(i *Invoice, v Text) { i.Seller.Email = v },
	"seller phone number":      func(i *Invoice, v Text) { i.Seller.Phone = v },
	"seller identifier (NrID)": func(i *Invoice, v Text) { i.Seller.OtherID = v },
	"buyer name":               func(i *Invoice, v Text) { i.Buyer.Name = v },
	"buyer address line 1":     func(i *Invoice, v Text) { i.Buyer.Addr1 = v },
	"buyer address line 2":     func(i *Invoice, v Text) { i.Buyer.Addr2 = v },
	"buyer email":              func(i *Invoice, v Text) { i.Buyer.Email = v },
	"buyer phone number":       func(i *Invoice, v Text) { i.Buyer.Phone = v },
	"buyer identifier (NrID)":  func(i *Invoice, v Text) { i.Buyer.OtherID = v },
	"item 1 name":              func(i *Invoice, v Text) { i.Lines[0].Name = v },
	"item 1 unit":              func(i *Invoice, v Text) { i.Lines[0].Unit = v },
	"item 1 description":       func(i *Invoice, v Text) { i.Lines[0].Description = v },
	"extra 1 key":              func(i *Invoice, v Text) { i.Extras[0].Key = v },
	"extra 1 value":            func(i *Invoice, v Text) { i.Extras[0].Value = v },
}

// A character XML 1.0 forbids, or one a terminal would act on, is refused in
// every Text field, and the message names the field.
func TestValidateRefusesControlCharactersInEveryTextField(t *testing.T) {
	for field, set := range textFieldEdits {
		inv := foreignInvoice()
		if err := inv.Normalise(); err != nil {
			t.Fatal(err)
		}

		set(inv, "ab\x00cd")

		want := "the " + field + " has a control character in it"
		if err := inv.Validate(); err == nil || err.Error() != want {
			t.Errorf("%s: got %v, want %q", field, err, want)
		}
	}
}

// The characters that are refused, and the ones that stay.
func TestValidateControlCharacterSet(t *testing.T) {
	cases := map[string]bool{
		"NUL": false, "bell": false, "backspace": false, "vertical tab": false,
		"form feed": false, "escape": false, "unit separator": false, "DEL": false,
		"C1 start": false, "next line": false, "C1 end": false, "U+FFFE": false, "U+FFFF": false,
		"invalid UTF-8": false, "truncated UTF-8": false,
		"tab": true, "new line": true, "carriage return": true, "space": true,
		"U+00A0": true, "U+00A1": true, "U+FFFD": true, "Polish": true, "astral": true,
	}
	values := map[string]Text{
		"NUL": "a\x00b", "bell": "a\x07b", "backspace": "a\x08b", "vertical tab": "a\x0bb",
		"form feed": "a\x0cb", "escape": "a\x1bb", "unit separator": "a\x1fb", "DEL": "a\x7fb",
		"C1 start": "a\u0080b", "next line": "a\u0085b", "C1 end": "a\u009fb",
		"U+FFFE": "a\ufffeb", "U+FFFF": "a\uffffb", "invalid UTF-8": "a\xffb",
		"truncated UTF-8": "a\xe2\x82", "tab": "a\tb", "new line": "a\nb",
		"carriage return": "a\rb", "space": "a b", "U+00A0": "a\u00a0b", "U+00A1": "a\u00a1b",
		"U+FFFD": "a\ufffdb", "Polish": "zażółć gęślą jaźń", "astral": "a\U0001F600b",
	}

	for name, ok := range cases {
		inv := foreignInvoice()
		if err := inv.Normalise(); err != nil {
			t.Fatal(err)
		}

		inv.Buyer.Name = values[name]

		err := inv.Validate()
		if ok && err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if !ok && (err == nil || !strings.Contains(err.Error(), "the buyer name has a control character")) {
			t.Errorf("%s: got %v, want a refusal", name, err)
		}
	}
}

// Extras need a key and an item that exists, and the counts stay inside what
// the schema takes.
func TestValidateRefusesBadExtrasAndCounts(t *testing.T) {
	manyLines := func(n int) []Line {
		lines := make([]Line, n)
		for i := range lines {
			lines[i] = Line{Name: "U", Quantity: 1, UnitPrice: 1}
		}

		return lines
	}

	manyExtras := func(n int) []Extra {
		extras := make([]Extra, n)
		for i := range extras {
			extras[i] = Extra{Key: "k", Value: "v"}
		}

		return extras
	}

	cases := map[string]struct {
		edit func(*Invoice)
		want string // "" when the invoice must pass
	}{
		"empty key":      {func(i *Invoice) { i.Extras = []Extra{{Value: "v"}} }, "extra 1 has no key"},
		"blank key":      {func(i *Invoice) { i.Extras = []Extra{{Key: " \t\n", Value: "v"}} }, "extra 1 has no key"},
		"second no key":  {func(i *Invoice) { i.Extras = []Extra{{Key: "k"}, {Key: "", Value: "v"}} }, "extra 2 has no key"},
		"blank once cut": {func(i *Invoice) { i.Extras = []Extra{{Key: Text(strings.Repeat(" ", 256) + "x")}} }, "extra 1 has no key"},
		"item too high":  {func(i *Invoice) { i.Extras = []Extra{{Key: "k", Line: 2}} }, "extra 1 is for item 2, but the invoice has 1 items"},
		"item negative":  {func(i *Invoice) { i.Extras = []Extra{{Key: "k", Line: -1}} }, "extra 1 is for item -1"},
		"whole invoice":  {func(i *Invoice) { i.Extras = []Extra{{Key: "k", Value: "v", Line: 0}} }, ""},
		"last item":      {func(i *Invoice) { i.Extras = []Extra{{Key: "k", Value: "v", Line: 1}} }, ""},
		"10001 items":    {func(i *Invoice) { i.Lines = manyLines(10001) }, "the invoice has 10001 items, FA(3) takes at most 10000"},
		"10000 items":    {func(i *Invoice) { i.Lines = manyLines(10000) }, ""},
		"10001 extras":   {func(i *Invoice) { i.Extras = manyExtras(10001) }, "the invoice has 10001 additional descriptions, FA(3) takes at most 10000"},
		"10000 extras":   {func(i *Invoice) { i.Extras = manyExtras(10000) }, ""},
		"extras split by a long value": {func(i *Invoice) {
			i.Extras = []Extra{{Key: "k", Value: Text(strings.Repeat("x", 256*10001))}}
		}, "10001 additional descriptions"},
	}

	for name, tc := range cases {
		inv := validBase()
		tc.edit(inv)

		err := normaliseAndValidate(inv)
		switch {
		case tc.want == "" && err != nil:
			t.Errorf("%s: %v", name, err)
		case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
			t.Errorf("%s: got %v, want one with %q", name, err, tc.want)
		}
	}
}

// atLimits fills every field the schema limits to the longest it takes, except
// the exemption basis.
func atLimits() *Invoice {
	long := func(n int) Text { return Text(strings.Repeat("ż", n)) }

	inv := foreignInvoice()
	inv.Number, inv.PlaceOfIssue, inv.OrderNumber = long(256), long(256), long(256)
	inv.BankName, inv.AccountName, inv.Footer = long(256), long(256), long(3500)
	inv.Account, inv.SWIFT, inv.REGON = Text(strings.Repeat("1", 34)), "BREXPLPWMBK", "12345678901234"
	inv.Issued, inv.SaleDate, inv.DueDate, inv.PaidDate = "2006-01-01", "2050-01-01", "2016-07-01", "2050-01-01"
	inv.Lines = []Line{{Name: long(512), Unit: long(256), Quantity: 1, UnitPrice: 10}}
	inv.Extras = []Extra{{Key: long(256), Value: long(256)}}

	inv.Seller.Name, inv.Seller.Addr1, inv.Seller.Addr2 = long(512), long(512), long(512)
	inv.Seller.Email = Text(strings.Repeat("x", 255-len("@e.pl")) + "@e.pl")
	inv.Seller.Phone = "+123456789012345"

	inv.Buyer = Party{Name: long(512), Addr1: long(512), Addr2: long(512), Country: "DE",
		OtherID: Text(strings.Repeat("9", 50)), Email: inv.Seller.Email, Phone: "1234567890123456"}

	return inv
}

// What the schema does not take is refused with the field and the limit, and
// what it takes at its limit is let through.
func TestValidateTextLimitsAndPatterns(t *testing.T) {
	long := func(n int) Text { return Text(strings.Repeat("ż", n)) }

	cases := map[string]struct {
		edit func(*Invoice)
		want string
	}{
		"seller name":         {func(i *Invoice) { i.Seller.Name = long(513) }, "seller name is 513 characters, FA(3) takes at most 512"},
		"seller address 1":    {func(i *Invoice) { i.Seller.Addr1 = long(513) }, "seller address line 1 is 513"},
		"buyer address 2":     {func(i *Invoice) { i.Buyer.Addr2 = long(513) }, "buyer address line 2 is 513"},
		"buyer name":          {func(i *Invoice) { i.Buyer.Name = long(513) }, "buyer name is 513"},
		"item name":           {func(i *Invoice) { i.Lines[0].Name = long(513) }, "item 1 name is 513 characters, FA(3) takes at most 512"},
		"item name blank":     {func(i *Invoice) { i.Lines[0].Name = " \t " }, "item 1 name is only white space"},
		"item unit":           {func(i *Invoice) { i.Lines[0].Unit = long(257) }, "item 1 unit is 257"},
		"invoice number":      {func(i *Invoice) { i.Number = long(257) }, "invoice number is 257 characters, FA(3) takes at most 256"},
		"order number":        {func(i *Invoice) { i.OrderNumber = long(257) }, "order number is 257"},
		"place of issue":      {func(i *Invoice) { i.PlaceOfIssue = long(257) }, "place of issue is 257"},
		"place blank":         {func(i *Invoice) { i.PlaceOfIssue = "  " }, "place of issue is only white space"},
		"exemption":           {func(i *Invoice) { i.Exemption = long(257) }, "exemption text is 257"},
		"bank name":           {func(i *Invoice) { i.BankName = long(257) }, "bank name is 257"},
		"account description": {func(i *Invoice) { i.AccountName = long(257) }, "account description is 257"},
		"footer":              {func(i *Invoice) { i.Footer = long(3501) }, "footer is 3501 characters, FA(3) takes at most 3500"},
		"buyer identifier": {func(i *Invoice) {
			i.Buyer.VAT, i.Buyer.OtherID = "", Text(strings.Repeat("9", 51))
		}, "buyer identifier (NrID) is 51 characters, FA(3) takes at most 50"},
		"account too long":  {func(i *Invoice) { i.Account = Text(strings.Repeat("1", 35)) }, "account number has 35 characters, FA(3) takes 10 to 34"},
		"account too short": {func(i *Invoice) { i.Account = "PL12345" }, "account number has 7 characters, FA(3) takes 10 to 34"},
		"SWIFT":             {func(i *Invoice) { i.SWIFT = "wbkppl" }, `SWIFT code "wbkppl"`},
		"SWIFT of 9":        {func(i *Invoice) { i.SWIFT = "WBKPPLPPX" }, `SWIFT code "WBKPPLPPX"`},
		"phone":             {func(i *Invoice) { i.Buyer.Phone = "+48 600 100 200 300 400" }, "buyer phone number is 18 characters, FA(3) takes at most 16"},
		"email":             {func(i *Invoice) { i.Seller.Email = "nobody" }, `seller email "nobody"`},
		"REGON":             {func(i *Invoice) { i.REGON = "12345" }, `REGON "12345" is not 9 or 14 digits`},
		"issue date":        {func(i *Invoice) { i.Issued = "2005-12-31" }, "invoice date 2005-12-31 is outside 2006-01-01 to 2050-01-01"},
		"paid date":         {func(i *Invoice) { i.PaidDate = "2051-01-01" }, "paid date 2051-01-01 is outside"},
		// TData of the schema: 2016-07-01 to 2050-01-01
		"due date late":   {func(i *Invoice) { i.DueDate = "2050-01-02" }, "due date 2050-01-02 is outside 2016-07-01 to 2050-01-01"},
		"due date early":  {func(i *Invoice) { i.DueDate = "2016-06-30" }, "due date 2016-06-30 is outside 2016-07-01 to 2050-01-01"},
		"paid date late":  {func(i *Invoice) { i.PaidDate = "2050-12-31" }, "paid date 2050-12-31 is outside 2016-07-01 to 2050-01-01"},
		"paid date early": {func(i *Invoice) { i.PaidDate = "2016-06-30" }, "paid date 2016-06-30 is outside"},
		"half a period of sale": {func(i *Invoice) {
			i.SaleDate, i.SaleFrom = "", "2026-04-01"
		}, "a period of sale needs its start and its end"},
		"a period and a date of sale": {func(i *Invoice) {
			i.SaleDate, i.SaleFrom, i.SaleTo = "2026-04-30", "2026-04-01", "2026-04-30"
		}, "a date of sale or a period of sale, not both"},
		"a period of sale too early": {func(i *Invoice) {
			i.SaleDate, i.SaleFrom, i.SaleTo = "", "2005-12-31", "2026-04-30"
		}, "start of the period of sale 2005-12-31 is outside"},
	}

	for name, tc := range cases {
		inv := foreignInvoice()
		tc.edit(inv)

		err := inv.Normalise()
		if err == nil {
			err = inv.Validate()
		}
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want one with %q", name, err, tc.want)
		}
	}

	inv := atLimits()
	if err := inv.Normalise(); err != nil || inv.Validate() != nil {
		t.Errorf("every field at its limit should pass: %v %v", err, inv.Validate())
	}

	// white space is collapsed before a token is measured, a plain string is not
	inv = foreignInvoice()
	inv.Number = Text(strings.Repeat("a  ", 100))
	inv.Buyer.Phone = "+48 600 100 200"
	if err := inv.Normalise(); err != nil || inv.Validate() != nil {
		t.Errorf("a long run of blanks should not count: %v %v", err, inv.Validate())
	}
}

// An invoice with a fault in every check is refused for the first one:
// number, currency, parties, items and their sums, payment form, rate, limits.
func TestValidateReportsTheFirstProblem(t *testing.T) {
	inv := &Invoice{
		Number: "", Currency: "złoty", Rate: "Inf", PaymentForm: "9", DeclaredTotal: 11,
		Seller: Party{NIP: "123"}, Buyer: Party{NIP: "123", Country: "Atlantis"},
		Footer: Text(strings.Repeat("x", 4000)),
	}

	fixes := []struct {
		want string
		then func()
	}{
		{"invoice number missing", func() { inv.Number = "FV/1" }},
		{"currency", func() { inv.Currency = "EUR" }},
		{"seller NIP", func() { inv.Seller.NIP = "1234563218" }},
		{"buyer NIP", func() { inv.Buyer.NIP = "9999999999" }},
		{"the seller needs a name", func() { inv.Seller.Name, inv.Seller.Addr1 = "S", "A 1" }},
		{"the buyer needs a name", func() { inv.Buyer.Name, inv.Buyer.Addr1 = "B", "B 2" }},
		{"buyer country", func() { inv.Buyer.Country = "PL" }},
		{"no items", func() { inv.Lines = []Line{{Name: "U", Quantity: 1, UnitPrice: 10}} }},
		{"add up to 10.00 but the invoice total is 11", func() { inv.DeclaredTotal = 0 }},
		{"payment form", func() { inv.PaymentForm = "6" }},
		{"rate", func() { inv.Rate = "4.2" }},
		{"footer", func() { inv.Footer = "" }},
	}

	for _, fix := range fixes {
		err := inv.Validate()
		if err == nil || !strings.Contains(err.Error(), fix.want) {
			t.Fatalf("got %v, want an error with %q", err, fix.want)
		}

		fix.then()
	}

	if err := inv.Validate(); err != nil {
		t.Errorf("after every fix: %v", err)
	}
}
