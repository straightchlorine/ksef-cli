package convert

import (
	"bytes"
	"cmp"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/fa3"
)

// num is a number that Invoify writes as a JSON number, a JSON string or XML
// text. It keeps the text, so that a number that is none can be refused by the
// name of its field.
type num string

// UnmarshalJSON takes a JSON number or string, and null, as text.
func (n *num) UnmarshalJSON(b []byte) error {
	raw := bytes.TrimSpace(b)
	if len(raw) > 0 && raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return err
		}
		raw = []byte(s)
	}

	*n = num(strings.TrimSpace(string(raw)))

	return nil
}

// numbers reads several nums and keeps the first error, so a run of reads is
// checked once.
type numbers struct{ err error }

// read is the value of n, or 0 after an error, which it keeps for err.
func (r *numbers) read(field string, n num) float64 {
	if r.err != nil {
		return 0
	}

	f, err := n.float(field)
	r.err = err

	return f
}

var isNumber = regexp.MustCompile(`^[-+]?(\d+\.?\d*|\.\d+)([eE][-+]?\d+)?$`)

// float is the value of the number, 0 for none. field names it in the error of
// a text that is no number.
func (n num) float(field string) (float64, error) {
	s := strings.TrimSpace(string(n))
	if s == "" || s == "null" {
		return 0, nil
	}

	// ParseFloat alone would take "NaN", "Inf" and hex floats
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || !isNumber.MatchString(s) {
		return 0, fmt.Errorf("%s: %q is not a number", field, s)
	}

	return f, nil
}

// The xml tags serve Invoify's XML export; its JSON export matches the field
// names without them.
type invoifyParty struct {
	Name         string `xml:"name"`
	Address      string `xml:"address"`
	ZipCode      string `xml:"zipCode"`
	City         string `xml:"city"`
	Country      string `xml:"country"`
	Email        string `xml:"email"`
	Phone        string `xml:"phone"`
	CustomInputs []struct {
		Key   string `xml:"key"`
		Value string `xml:"value"`
	} `xml:"customInputs"`
}

// custom returns the first custom field found under any of the keys, and
// whether there was one. A field that is found but empty ends the search: it
// hides the keys after it, as ryczalt-cli's customField does.
func (p invoifyParty) custom(keys ...string) (string, bool) {
	for _, key := range keys {
		for _, c := range p.CustomInputs {
			if strings.EqualFold(strings.TrimSpace(c.Key), key) {
				return strings.TrimSpace(c.Value), true
			}
		}
	}

	return "", false
}

// customText is the value of custom, "" for no field.
func (p invoifyParty) customText(keys ...string) string {
	value, _ := p.custom(keys...)

	return value
}

type invoifyAmount struct {
	Amount num `xml:"amount"`
}

type invoify struct {
	Sender   invoifyParty `xml:"sender"`
	Receiver invoifyParty `xml:"receiver"`
	Details  struct {
		InvoiceNumber       string `xml:"invoiceNumber"`
		InvoiceDate         string `xml:"invoiceDate"`
		DueDate             string `xml:"dueDate"`
		Currency            string `xml:"currency"`
		PurchaseOrderNumber string `xml:"purchaseOrderNumber"`
		PaymentTerms        string `xml:"paymentTerms"`
		AdditionalNotes     string `xml:"additionalNotes"`
		Items               []struct {
			Name        string `xml:"name"`
			Description string `xml:"description"`
			Quantity    num    `xml:"quantity"`
			UnitPrice   num    `xml:"unitPrice"`
		} `xml:"items"`
		TaxDetails struct {
			Amount     num    `xml:"amount"`
			AmountType string `xml:"amountType"` // percentage | amount
		} `xml:"taxDetails"`
		DiscountDetails invoifyAmount `xml:"discountDetails"`
		ShippingDetails struct {
			Cost num `xml:"cost"`
		} `xml:"shippingDetails"`
		PaymentInformation struct {
			BankName      string `xml:"bankName"`
			AccountName   string `xml:"accountName"`
			AccountNumber string `xml:"accountNumber"`
		} `xml:"paymentInformation"`
		TotalAmount num `xml:"totalAmount"`
	} `xml:"details"`
}

// The custom fields the reader understands, by party. Any other custom field
// goes onto the invoice as an extra.
var (
	vatKeys      = []string{"NrVatUE", "VAT UE", "VAT-UE", "VAT ID", "VAT"}
	swiftKeys    = []string{"SWIFT", "BIC"}
	senderKeys   = append([]string{"NIP", "REGON", "KodKraju"}, swiftKeys...)
	receiverKeys = append([]string{"NIP", "NrID", "KodKraju"}, vatKeys...)
)

// decodeInvoify reads a draft, JSON or XML. A JSON file of another shape is
// described in plain words, without the Go types of this program.
func decodeInvoify(in []byte) (invoify, error) {
	// a file saved by some editors starts with a UTF-8 byte order mark
	in = bytes.TrimPrefix(in, []byte("\xef\xbb\xbf"))

	var inv invoify
	decode := json.Unmarshal
	if bytes.HasPrefix(bytes.TrimSpace(in), []byte("<")) {
		decode = xml.Unmarshal
	}

	err := decode(in, &inv)

	var wrong *json.UnmarshalTypeError
	if errors.As(err, &wrong) {
		err = draftShapeError(wrong)
	}

	return inv, err
}

// draftShapeError says what is wrong with a draft that is not a JSON object of
// the shape Invoify exports: the file as a whole, or one field of it.
func draftShapeError(e *json.UnmarshalTypeError) error {
	if e.Field == "" {
		return fmt.Errorf("not an Invoify draft: a JSON object is expected, but the file holds %s",
			jsonValue(e.Value))
	}

	return fmt.Errorf("not an Invoify draft: the field %s is of the wrong kind (%s given)",
		e.Field, jsonValue(e.Value))
}

// jsonValue names a kind of JSON value as the json package reports it, such as
// "array" or "number 1.5", in a few words.
func jsonValue(kind string) string {
	kind, _, _ = strings.Cut(kind, " ")

	switch kind {
	case "array", "object":
		return "an " + kind
	case "bool":
		return "true or false"
	}

	return "a " + kind
}

// invoifyVATRate is the VAT rate Invoify's tax stands for. Invoify adds its tax
// on top of the items, so a percentage is a VAT rate on net prices. A fixed
// amount says nothing about the rate. It returns 0 for no tax, and refuses a
// fixed amount, a rate that is not a whole number and one outside 0 to 100.
func invoifyVATRate(vat float64, amountType string) (int, error) {
	switch {
	case vat == 0:
	case amountType != "percentage":
		return 0, errors.New("tax as a fixed amount is not supported - give it as a percentage")
	case vat != math.Trunc(vat) || vat < 0 || vat > 100:
		return 0, fmt.Errorf("tax of %v%% is not a VAT rate", vat)
	}

	return int(vat), nil
}

// party converts an Invoify sender or receiver. A custom field "KodKraju"
// takes precedence over the country field.
func (p invoifyParty) party() fa3.Party {
	return fa3.Party{
		Name:    fa3.Text(p.Name),
		Addr1:   fa3.Text(p.Address),
		Addr2:   fa3.Text(strings.TrimSpace(p.ZipCode + " " + p.City)),
		Email:   fa3.Text(p.Email),
		Phone:   fa3.Text(p.Phone),
		Country: cmp.Or(p.customText("KodKraju"), p.Country),
		NIP:     p.customText("NIP"),
		VAT:     p.customText(vatKeys...),
		OtherID: fa3.Text(p.customText("NrID")),
	}
}

// unreadFields returns the custom fields of a party that are not in known, as
// extras whose key starts with who.
func unreadFields(p invoifyParty, known []string, who string) []fa3.Extra {
	var extras []fa3.Extra
	for _, c := range p.CustomInputs {
		key := strings.TrimSpace(c.Key)
		if key != "" && !slices.ContainsFunc(known, func(k string) bool {
			return strings.EqualFold(k, key)
		}) {
			extras = append(extras, fa3.Extra{Key: fa3.Text(who + ": " + key), Value: fa3.Text(c.Value)})
		}
	}

	return extras
}

// fromInvoify reads an Invoify JSON or XML export. It refuses a discount,
// shipping, a tax given as a fixed amount, a number that is none and a sender
// without a NIP.
func fromInvoify(in []byte) (*fa3.Invoice, error) {
	src, err := decodeInvoify(in)
	if err != nil {
		return nil, err
	}

	inv, err := src.header()
	if err != nil {
		return nil, err
	}

	if inv.Lines, err = src.lines(); err != nil {
		return nil, err
	}

	inv.Extras = src.extras()

	return inv, nil
}

// header is the invoice without its lines and extras: the parties, the dates,
// the tax and the payment details.
func (src invoify) header() (*fa3.Invoice, error) {
	d := src.Details

	var n numbers
	discount := n.read("discountDetails.amount", d.DiscountDetails.Amount)
	shipping := n.read("shippingDetails.cost", d.ShippingDetails.Cost)
	tax := n.read("taxDetails.amount", d.TaxDetails.Amount)
	total := n.read("totalAmount", d.TotalAmount)
	if n.err != nil {
		return nil, n.err
	}

	if discount != 0 || shipping != 0 {
		return nil, errors.New("discount and shipping are not supported yet")
	}

	vat, err := invoifyVATRate(tax, d.TaxDetails.AmountType)
	if err != nil {
		return nil, err
	}

	if src.Sender.customText("NIP") == "" {
		return nil, errors.New(`the sender needs a custom field "NIP" with a 10-digit NIP`)
	}

	return &fa3.Invoice{
		Number:        fa3.Text(d.InvoiceNumber),
		Currency:      d.Currency,
		Issued:        d.InvoiceDate,
		DueDate:       d.DueDate,
		OrderNumber:   fa3.Text(strings.TrimSpace(d.PurchaseOrderNumber)),
		Seller:        src.Sender.party(),
		Buyer:         src.Receiver.party(),
		REGON:         fa3.Text(src.Sender.customText("REGON")),
		DeclaredTotal: total,
		VATRate:       vat,
		Account:       fa3.Text(strings.ReplaceAll(d.PaymentInformation.AccountNumber, " ", "")),
		SWIFT:         fa3.Text(src.Sender.customText(swiftKeys...)),
		BankName:      fa3.Text(d.PaymentInformation.BankName),
		AccountName:   fa3.Text(d.PaymentInformation.AccountName),
		Footer:        fa3.Text(d.AdditionalNotes),
	}, nil
}

// lines are the items of the draft, with their quantities and prices read.
func (src invoify) lines() ([]fa3.Line, error) {
	var lines []fa3.Line
	for i, it := range src.Details.Items {
		var n numbers
		line := fa3.Line{
			Name:        fa3.Text(it.Name),
			Description: fa3.Text(it.Description),
			Quantity:    n.read(fmt.Sprintf("items[%d].quantity", i+1), it.Quantity),
			UnitPrice:   n.read(fmt.Sprintf("items[%d].unitPrice", i+1), it.UnitPrice),
		}
		if n.err != nil {
			return nil, n.err
		}

		lines = append(lines, line)
	}

	return lines, nil
}

// extras are what the draft carries that FA(3) has no field for: the payment
// terms and the custom fields the reader does not use.
func (src invoify) extras() []fa3.Extra {
	var extras []fa3.Extra
	if terms := src.Details.PaymentTerms; terms != "" {
		extras = append(extras, fa3.Extra{Key: "Warunki płatności", Value: fa3.Text(terms)})
	}

	extras = append(extras, unreadFields(src.Sender, senderKeys, "Sprzedawca")...)

	return append(extras, unreadFields(src.Receiver, receiverKeys, "Nabywca")...)
}
