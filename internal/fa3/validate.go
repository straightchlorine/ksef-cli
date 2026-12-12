package fa3

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// problem is an error with its own text that errors.Is takes for its group.
type problem struct {
	msg   string
	group error
}

func (p *problem) Error() string { return p.msg }

func (p *problem) Is(target error) bool { return target == p.group }

// ErrEUService is any reason an invoice cannot be an EU service. The more
// specific errors below match it too.
var ErrEUService = errors.New("the invoice cannot be an EU service")

var (
	// ErrEUServiceTax: the invoice has a VAT rate.
	ErrEUServiceTax error = &problem{"an EU service is for an invoice without VAT, " +
		"but this one has a tax", ErrEUService}

	// ErrEUServiceExemption: the invoice has an exemption basis.
	ErrEUServiceExemption error = &problem{"an EU service cannot go with an exemption " +
		"basis: the sale is outside Polish VAT, not exempt", ErrEUService}

	// ErrEUServiceBuyer: the buyer has no EU VAT number, or has a Polish NIP.
	ErrEUServiceBuyer error = &problem{"an EU service needs the buyer's EU VAT number, " +
		"with its country prefix, and no Polish NIP", ErrEUService}

	// ErrEUServiceNorthernIreland: the buyer's VAT number has the prefix XI.
	ErrEUServiceNorthernIreland error = &problem{"an EU service is not for a buyer in " +
		"Northern Ireland (prefix XI): the EU VAT prefix XI covers goods only, and a " +
		"service there is not an art. 100 ust. 1 pkt 4 service", ErrEUService}
)

// ErrUnknownCountry: the buyer country is neither a code FA(3) takes nor a
// known country name.
var ErrUnknownCountry = errors.New("unknown country")

// VATProblem says why this invoice cannot carry VAT, or the EU service mark,
// if it cannot.
func (inv *Invoice) VATProblem() error {
	if inv.EUService {
		return inv.euServiceProblem()
	}

	switch {
	case inv.VATRate == 0:
		return nil
	case vatBuckets[inv.VATRate] == 0:
		return fmt.Errorf("VAT rate %d%% is not supported, only 23, 8 and 5", inv.VATRate)
	case inv.Currency != "PLN":
		return errors.New("VAT on a non-PLN invoice is not supported yet")
	case inv.Exemption != "":
		return errors.New("an invoice with VAT cannot carry an exemption basis")
	}

	return nil
}

// euServiceProblem says why this invoice cannot be an EU service: it has no
// VAT and no exemption basis, the buyer is known by its EU VAT number alone,
// and the buyer is not in Northern Ireland (prefix XI).
func (inv *Invoice) euServiceProblem() error {
	switch {
	case inv.VATRate != 0:
		return ErrEUServiceTax
	case inv.Exemption != "":
		return ErrEUServiceExemption
	case inv.Buyer.VAT == "" || inv.Buyer.NIP != "":
		return ErrEUServiceBuyer
	case strings.HasPrefix(inv.Buyer.VAT, "XI"):
		return ErrEUServiceNorthernIreland
	}

	return nil
}

var (
	isNIP   = regexp.MustCompile(`^[1-9]((\d[1-9])|([1-9]\d))\d{7}$`)
	isRate  = regexp.MustCompile(`^(0|[1-9]\d{0,15})(\.\d{1,6})?$`)
	isSWIFT = regexp.MustCompile(`^[A-Z]{6}[A-Z0-9]{2}([A-Z0-9]{3})?$`)
	isREGON = regexp.MustCompile(`^(\d{9}|\d{14})$`)
	isEmail = regexp.MustCompile(`^.+@.+$`)
	blanks  = regexp.MustCompile(`[ \t\r\n]+`)
)

// validNIP checks the 10 digits and the check digit of a Polish tax id, and
// the pattern the schema holds it to: no 0 first, no 00 after it. It is the
// algorithm of ryczalt-cli's config.ValidNIP and must stay the same.
func validNIP(nip string) bool {
	if !isNIP.MatchString(nip) {
		return false
	}

	sum := 0
	for i, w := range []int{6, 5, 7, 2, 3, 4, 5, 6, 7} {
		if nip[i] < '0' || nip[i] > '9' {
			return false
		}
		sum += w * int(nip[i]-'0')
	}

	return sum%11 == int(nip[9]-'0')
}

// Validate returns the first problem that would make the file invalid against
// the FA(3) schema or that does not add up. Call Normalise first.
func (inv *Invoice) Validate() error {
	if inv.Number == "" {
		return errors.New("invoice number missing")
	}
	if !IsCurrency(inv.Currency) {
		return fmt.Errorf("currency %q is not a code FA(3) takes", inv.Currency)
	}

	if err := inv.checkParties(); err != nil {
		return err
	}
	if err := inv.checkLines(); err != nil {
		return err
	}
	if err := inv.checkCorrection(); err != nil {
		return err
	}
	if err := inv.checkExtras(); err != nil {
		return err
	}
	if err := inv.checkPaymentAndRate(); err != nil {
		return err
	}

	return inv.checkLimits()
}

// checkParties refuses a seller or a buyer that is not identified or not
// named, and a buyer country that is none.
func (inv *Invoice) checkParties() error {
	if !validNIP(inv.Seller.NIP) {
		return fmt.Errorf("seller NIP %q is not a valid NIP", inv.Seller.NIP)
	}
	if n := inv.Buyer.NIP; n != "" && !validNIP(n) {
		return fmt.Errorf("buyer NIP %q is not a valid NIP - "+
			"a foreign number goes in the VAT or NrID field", n)
	}

	for _, p := range []struct {
		who string
		Party
	}{{"seller", inv.Seller}, {"buyer", inv.Buyer}} {
		if strings.TrimSpace(string(p.Name)) == "" || strings.TrimSpace(string(p.Addr1)) == "" {
			return fmt.Errorf("the %s needs a name and an address", p.who)
		}
	}

	if !isCountry(inv.Buyer.Country) {
		return &problem{
			fmt.Sprintf("buyer country %q is not a code or a known name", inv.Buyer.Country),
			ErrUnknownCountry,
		}
	}

	return nil
}

// checkLines refuses an invoice without items, an item that is not fully given
// or comes to nothing, a VAT rate it cannot carry, and totals that do not fit
// the schema or the total the source declared.
func (inv *Invoice) checkLines() error {
	if len(inv.Lines) == 0 {
		return errors.New("the invoice has no items")
	}
	if len(inv.Lines) > maxOccurs {
		return fmt.Errorf("the invoice has %d items, FA(3) takes at most %d",
			len(inv.Lines), maxOccurs)
	}

	for i, l := range inv.Lines {
		// written so that NaN fails too; 1e12 keeps the arithmetic far from overflow
		if l.Name == "" || !(l.Quantity > 0 && l.Quantity < 1e12) ||
			!(l.UnitPrice > 0 && l.UnitPrice < 1e12) {
			return fmt.Errorf("item %d needs a name, a quantity and a unit price", i+1)
		}
		if l.cents() <= 0 {
			return fmt.Errorf("item %d comes to nothing: %s x %s", i+1, l.Qty(), l.Price())
		}
	}

	if err := inv.VATProblem(); err != nil {
		return err
	}
	if err := inv.checkAmounts(); err != nil {
		return err
	}

	// the source may carry its total unrounded, so allow half a grosz and a hair
	gross := float64(inv.cents()+inv.vatCents()) / 100
	if d := inv.DeclaredTotal; d != 0 && !(math.Abs(gross-d) <= 0.0051) {
		return fmt.Errorf("items and VAT add up to %s but the invoice total is %v", inv.Gross(), d)
	}

	return nil
}

// checkPaymentAndRate refuses a payment form that is no code and an exchange
// rate that is not a positive number, or is given for a PLN invoice.
func (inv *Invoice) checkPaymentAndRate() error {
	if f := inv.PaymentForm; f != "" && (len(f) != 1 || f < "1" || f > "7") {
		return fmt.Errorf("payment form %q is not a code from 1 to 7", f)
	}

	if inv.Rate == "" {
		return nil
	}
	if inv.Currency == "PLN" {
		return errors.New("an exchange rate makes no sense for a PLN invoice")
	}

	// ParseFloat alone would let "Inf" and "1e3" through
	if r, _ := strconv.ParseFloat(inv.Rate, 64); !isRate.MatchString(inv.Rate) || r <= 0 {
		return fmt.Errorf("rate %q is not a positive number with up to 6 decimals", inv.Rate)
	}

	return nil
}

// maxOccurs is how many FaWiersz items and DodatkowyOpis entries the schema
// takes.
const maxOccurs = 10000

// checkAmounts refuses an invoice whose net sum plus VAT would pass 16 digits
// before the decimal point. The limit also keeps net times the VAT rate inside
// int64.
func (inv *Invoice) checkAmounts() error {
	limit := maxCents / int64(100+inv.VATRate) * 100
	if inv.VATRate > 0 {
		limit = min(limit, math.MaxInt64/int64(inv.VATRate))
	}

	var total int64
	for _, l := range inv.Lines {
		// a line is at most maxCents and the total below the limit, so the sum fits int64
		if total += l.cents(); total >= limit {
			return errors.New("the invoice comes to more than FA(3) takes: " +
				"an amount has at most 16 digits before the decimal point")
		}
	}

	return nil
}

// checkExtras refuses an extra without a key or for an item the invoice does
// not have, and more entries than the schema takes.
func (inv *Invoice) checkExtras() error {
	for i, e := range inv.Extras {
		if strings.Trim(string(cutKey(e.Key)), " \t\r\n") == "" {
			return fmt.Errorf("extra %d has no key", i+1)
		}
		if e.Line < 0 || e.Line > len(inv.Lines) {
			return fmt.Errorf("extra %d is for item %d, but the invoice has %d items",
				i+1, e.Line, len(inv.Lines))
		}
	}

	if n := len(inv.Descriptions()); n > maxOccurs {
		return fmt.Errorf("the invoice has %d additional descriptions, FA(3) takes at most %d",
			n, maxOccurs)
	}

	return nil
}

// textLimit is a text the template writes and the longest the FA(3) schema
// takes of it, 0 for a text that has no limit of its own. A token has its white
// space collapsed before it is measured; a plain string is measured as it
// stands. An unused text is not written, so its limit does not apply.
type textLimit struct {
	field  string
	value  Text
	max    int
	plain  bool
	unused bool
}

func (l textLimit) check() error {
	text := string(l.value)
	if !l.plain {
		text = strings.Trim(blanks.ReplaceAllString(text, " "), " ")
	}

	n := utf8.RuneCountInString(text)
	switch {
	case l.value == "" || l.max == 0 || l.unused:
		return nil
	case n == 0:
		return fmt.Errorf("%s is only white space", l.field)
	case n > l.max:
		return fmt.Errorf("%s is %d characters, FA(3) takes at most %d", l.field, n, l.max)
	}

	return nil
}

// partyTexts is every text of a party. The other id is used only when it is
// the party's one identifier.
func partyTexts(who string, p Party, idUsed bool) []textLimit {
	return []textLimit{
		{field: who + " name", value: p.Name, max: 512},
		{field: who + " address line 1", value: p.Addr1, max: 512},
		{field: who + " address line 2", value: p.Addr2, max: 512},
		{field: who + " email", value: p.Email, max: 255},
		{field: who + " phone number", value: p.Phone, max: 16},
		{field: who + " identifier (NrID)", value: p.OtherID, max: 50, plain: true, unused: !idUsed},
	}
}

// texts is every Text field of the invoice with its limit.
func (inv *Invoice) texts() []textLimit {
	hasAccount := inv.Account != ""
	buyerHasID := inv.Buyer.NIP != "" || inv.Buyer.VAT != ""

	texts := []textLimit{
		{field: "invoice number", value: inv.Number, max: 256},
		{field: "place of issue", value: inv.PlaceOfIssue, max: 256},
		{field: "order number", value: inv.OrderNumber, max: 256},
		{field: "exemption text", value: inv.Exemption, max: 256},
		{field: "footer", value: inv.Footer, max: 3500, plain: true},
	}

	if c := inv.Correction; c != nil {
		texts = append(texts,
			textLimit{field: "number of the corrected invoice", value: c.OriginalNumber, max: 256},
			textLimit{field: "reason of the correction", value: c.Reason, max: 256},
		)
	}

	texts = append(texts, partyTexts("seller", inv.Seller, false)...)
	texts = append(texts, partyTexts("buyer", inv.Buyer, !buyerHasID)...)

	for i, l := range inv.Lines {
		texts = append(texts,
			textLimit{field: fmt.Sprintf("item %d name", i+1), value: l.Name, max: 512},
			textLimit{field: fmt.Sprintf("item %d unit", i+1), value: l.Unit, max: 256},
			textLimit{field: fmt.Sprintf("item %d description", i+1), value: l.Description},
		)
	}

	texts = append(texts,
		textLimit{field: "bank name", value: inv.BankName, max: 256, unused: !hasAccount},
		textLimit{field: "account description", value: inv.AccountName, max: 256,
			unused: !hasAccount},
		textLimit{field: "REGON", value: inv.REGON},
		textLimit{field: "account number", value: inv.Account},
		textLimit{field: "SWIFT code", value: inv.SWIFT},
	)

	for i, e := range inv.Extras {
		texts = append(texts,
			textLimit{field: fmt.Sprintf("extra %d key", i+1), value: e.Key},
			textLimit{field: fmt.Sprintf("extra %d value", i+1), value: e.Value},
		)
	}

	return texts
}

// forbidden says whether s holds a character XML 1.0 cannot carry, or one a
// terminal would act on: C0 other than tab, new line and carriage return, DEL,
// C1, U+FFFE, U+FFFF, and bytes that are not UTF-8.
func forbidden(s string) bool {
	if !utf8.ValidString(s) {
		return true
	}

	for _, r := range s {
		switch {
		case r < ' ' && r != '\t' && r != '\n' && r != '\r':
			return true
		case r >= 0x7f && r <= 0x9f, r == 0xfffe, r == 0xffff:
			return true
		}
	}

	return false
}

// checkLimits refuses a text that is longer than the schema takes or only white
// space, and an email without an @.
func (inv *Invoice) checkLimits() error {
	texts := inv.texts()

	for _, l := range texts {
		if forbidden(string(l.value)) {
			return fmt.Errorf("the %s has a control character in it", l.field)
		}
	}

	if err := inv.checkEmails(); err != nil {
		return err
	}

	for _, l := range texts {
		if err := l.check(); err != nil {
			return err
		}
	}

	return inv.checkPatterns()
}

// checkEmails refuses an email without an @, which the schema's pattern needs.
func (inv *Invoice) checkEmails() error {
	for _, p := range []struct {
		who string
		Party
	}{{"seller", inv.Seller}, {"buyer", inv.Buyer}} {
		e := string(p.Email)
		if e != "" && !isEmail.MatchString(blanks.ReplaceAllString(e, " ")) {
			return fmt.Errorf("%s email %q is not an address with an @", p.who, e)
		}
	}

	return nil
}

// checkPatterns refuses an account number, SWIFT code, REGON or date that the
// schema's patterns and ranges do not take.
func (inv *Invoice) checkPatterns() error {
	if n := utf8.RuneCountInString(string(inv.Account)); inv.Account != "" && (n < 10 || n > 34) {
		return fmt.Errorf("account number has %d characters, FA(3) takes 10 to 34", n)
	}
	if inv.Account != "" && inv.SWIFT != "" && !isSWIFT.MatchString(string(inv.SWIFT)) {
		return fmt.Errorf("SWIFT code %q is not 8 or 11 capital letters and digits "+
			"(4 letters of the bank, 2 of the country, 2 of the place, 3 optional of the branch)",
			string(inv.SWIFT))
	}
	if inv.REGON != "" && !isREGON.MatchString(string(inv.REGON)) {
		return fmt.Errorf("REGON %q is not 9 or 14 digits", string(inv.REGON))
	}

	// the schema takes P_6 or an OkresFa with both of its dates
	switch {
	case (inv.SaleFrom == "") != (inv.SaleTo == ""):
		return errors.New("a period of sale needs its start and its end (P_6_Od and P_6_Do)")
	case inv.SaleFrom != "" && inv.SaleDate != "":
		return errors.New("an invoice has a date of sale or a period of sale, not both")
	}

	dates := []struct {
		name, value, from, to string
	}{
		{"invoice date", inv.Issued, "2006-01-01", "2050-01-01"},
		{"sale date", inv.SaleDate, "2006-01-01", "2050-01-01"},
		{"start of the period of sale", inv.SaleFrom, "2006-01-01", "2050-01-01"},
		{"end of the period of sale", inv.SaleTo, "2006-01-01", "2050-01-01"},
		{"due date", inv.DueDate, "2016-07-01", "2050-01-01"},
		{"paid date", inv.PaidDate, "2016-07-01", "2050-01-01"},
	}

	for _, d := range dates {
		if d.value != "" && (d.value < d.from || d.value > d.to) {
			return fmt.Errorf("%s %s is outside %s to %s, which FA(3) takes",
				d.name, d.value, d.from, d.to)
		}
	}

	return nil
}
