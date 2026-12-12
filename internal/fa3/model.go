// Package fa3 owns the FA(3) invoice, the e-invoice format of KSeF: the model,
// normalising its ids and countries, checking it against the limits, patterns
// and code lists of the schema, rendering it as XML, and reading the head of a
// rendered invoice back. Its dates are YYYY-MM-DD, nothing else. It knows no
// Invoify, no HTTP, no terminal and no command-line flags.
package fa3

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"math"
	"math/big"
	"strconv"
)

// Text is a string that escapes itself as XML text when the template prints it.
// Validate refuses the characters XML 1.0 forbids, so none of them reach it.
type Text string

// String is the text escaped for XML.
func (s Text) String() string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// Invoice is an exempt invoice, one with a single VAT rate, or an EU service.
// The caller fills it, Normalise and Validate prepare and check it, and Render
// writes it as FA(3).
type Invoice struct {
	Number, PlaceOfIssue, OrderNumber, Exemption Text
	Currency                                     string
	// YYYY-MM-DD once normalised; only Issued is required
	Issued, SaleDate, DueDate, PaidDate string
	// SaleFrom and SaleTo are a period of sale (OkresFa), in place of SaleDate.
	// Only a correction has one, carried over from its original.
	SaleFrom, SaleTo                      string
	Rate                                  string // exchange rate of a non-PLN invoice
	Seller, Buyer                         Party
	REGON                                 Text
	Lines                                 []Line
	DeclaredTotal                         float64 // the source's own total, 0 for none
	Account, SWIFT, BankName, AccountName Text
	PaymentForm                           string // FA(3) code 1-7, see PaymentCode
	// VATRate is 0 for an exempt invoice, else the one rate of every line.
	// Prices are then net and VAT is added on top.
	VATRate int
	// EUService marks a service to a business in another EU country, outside
	// Polish VAT (art. 100 ust. 1 pkt 4): the buyer settles the tax.
	EUService bool
	// Correction, when set, makes this a correcting invoice (KOR) that shows the
	// state after the correction; see Correction
	Correction *Correction
	Footer     Text
	Extras     []Extra
	Created    string // the time of rendering, set by Render in its own copy
}

// Party is the seller or the buyer of an invoice.
type Party struct {
	Name, Addr1, Addr2, Email, Phone Text
	Country                          string // 2-letter code, or a name CountryCode knows
	NIP                              string // Polish tax id
	VAT                              string // EU VAT number with its country prefix
	OtherID                          Text   // any other foreign id
}

// KodUE is the country prefix of the party's EU VAT number. VAT has its
// two-letter prefix; a shorter value gives "".
func (p Party) KodUE() string {
	if len(p.VAT) < 2 {
		return ""
	}

	return p.VAT[:2]
}

// NrVatUE is the party's EU VAT number without its country prefix. VAT has its
// two-letter prefix; a shorter value is returned whole.
func (p Party) NrVatUE() string {
	if len(p.VAT) < 2 {
		return p.VAT
	}

	return p.VAT[2:]
}

// Line is one item of an invoice.
type Line struct {
	Name, Description, Unit Text
	Quantity, UnitPrice     float64
}

// Qty is the quantity as FA(3) text, rounded to the 6 decimals P_8B takes.
func (l Line) Qty() string {
	return strconv.FormatFloat(math.Round(l.Quantity*1e6)/1e6, 'f', -1, 64)
}

// Price is the unit price as FA(3) text: two decimals, or up to 8 when it is
// finer than a grosz.
func (l Line) Price() string {
	p := math.Round(l.UnitPrice*1e8) / 1e8
	if math.Round(p*100)/100 == p {
		return money(p)
	}
	return strconv.FormatFloat(p, 'f', -1, 64)
}

// maxCents is where an amount no longer fits the schema: 16 digits before the
// decimal point. A larger line sum is replaced by it, so that sums of lines
// cannot overflow int64.
const maxCents int64 = 1e18

// cents is the line sum: the printed quantity times the printed price, as
// exact decimals, rounded half up. Sum prints it, so it can be recomputed from
// the other two numbers on the line.
func (l Line) cents() int64 {
	q, okQ := new(big.Rat).SetString(l.Qty())
	p, okP := new(big.Rat).SetString(l.Price())
	if !okQ || !okP {
		return 0
	}

	c := q.Mul(q, p)
	c.Mul(c, big.NewRat(100, 1)).Add(c, big.NewRat(1, 2))
	n := new(big.Int).Quo(c.Num(), c.Denom())
	if !n.IsInt64() || n.Int64() > maxCents {
		return maxCents
	}

	return n.Int64()
}

// Sum is the line sum, net, as FA(3) text.
func (l Line) Sum() string { return centsText(l.cents()) }

func centsText(c int64) string { return fmt.Sprintf("%d.%02d", c/100, c%100) }

// Extra is a key/value pair shown on the invoice (DodatkowyOpis). Key must not
// be empty. Line is a 1-based line number, or 0 for the whole invoice.
type Extra struct {
	Line       int
	Key, Value Text
}

func (inv *Invoice) cents() int64 {
	var t int64
	for _, l := range inv.Lines {
		t += l.cents()
	}
	return t
}

// vatBuckets maps a VAT rate to its pair of total fields, P_13_n and P_14_n.
var vatBuckets = map[int]int{23: 1, 8: 2, 5: 3}

// vatCents is the VAT on the sum of the lines, rounded half up.
func (inv *Invoice) vatCents() int64 {
	return (inv.cents()*int64(inv.VATRate) + 50) / 100
}

// Net is the sum of the lines as FA(3) text. Call Validate first; sums of
// unchecked lines can overflow.
func (inv *Invoice) Net() string { return centsText(inv.cents()) }

// VAT is the tax on the net sum as FA(3) text. Call Validate first; sums of
// unchecked lines can overflow.
func (inv *Invoice) VAT() string { return centsText(inv.vatCents()) }

// Gross is the net sum plus the VAT as FA(3) text. Call Validate first; sums of
// unchecked lines can overflow.
func (inv *Invoice) Gross() string { return centsText(inv.cents() + inv.vatCents()) }

// VATBucket is the number n of the total fields P_13_n and P_14_n that take
// this invoice's rate. 0 means the invoice has no rate of its own: it is exempt
// or an EU service, or the rate is one FA(3) has no pair of fields for.
func (inv *Invoice) VATBucket() int { return vatBuckets[inv.VATRate] }

func money(f float64) string {
	return strconv.FormatFloat(math.Round(f*100)/100, 'f', 2, 64)
}

// Form is the payment form to print: the one set, or a transfer when a bank
// account is given. "" means none to print.
func (inv *Invoice) Form() string {
	if inv.PaymentForm == "" && inv.Account != "" {
		transfer, _ := PaymentCode("transfer")
		return transfer
	}
	return inv.PaymentForm
}
