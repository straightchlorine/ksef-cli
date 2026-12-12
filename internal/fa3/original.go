package fa3

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// Original is an exempt FA(3) invoice read back to be corrected: the invoice
// as the model holds it, and each item as it was written.
type Original struct {
	Invoice Invoice
	Before  []BeforeLine
	// HadPayment: the original had payment details or terms of the transaction,
	// which the correction does not repeat
	HadPayment bool
}

// originalParts is what ParseHead does not read and a correction needs, and the
// elements that a correction cannot carry over, which ParseOriginal refuses.
// A []string field only counts how often its element is there.
type originalParts struct {
	Seller originalParty `xml:"Podmiot1"`
	Buyer  originalParty `xml:"Podmiot2"`
	Third  []string      `xml:"Podmiot3"`
	Extras []struct {
		Line  int    `xml:"NrWiersza"`
		Key   string `xml:"Klucz"`
		Value string `xml:"Wartosc"`
	} `xml:"Fa>DodatkowyOpis"`
	TP         []string `xml:"Fa>TP"`
	Payment    []string `xml:"Fa>Platnosc"`
	Terms      []string `xml:"Fa>WarunkiTransakcji"`
	Annotation struct {
		P16  string `xml:"P_16"`
		P17  string `xml:"P_17"`
		P18A string `xml:"P_18A"`
		P23  string `xml:"P_23"`
	} `xml:"Fa>Adnotacje"`
	Lines []struct {
		Number    string   `xml:"NrWierszaFa"`
		P6A       []string `xml:"P_6A"`
		UUID      []string `xml:"UU_ID"`
		GTU       []string `xml:"GTU"`
		Procedure []string `xml:"Procedura"`
	} `xml:"Fa>FaWiersz"`
	Footers []struct {
		Text string `xml:"StopkaFaktury"`
	} `xml:"Stopka>Informacje"`
	Registers []struct {
		REGON string   `xml:"REGON"`
		Name  []string `xml:"PelnaNazwa"`
		KRS   []string `xml:"KRS"`
		BDO   []string `xml:"BDO"`
	} `xml:"Stopka>Rejestry"`
}

type originalParty struct {
	IDCountry string   `xml:"DaneIdentyfikacyjne>KodKraju"` // of a foreign id, NrID
	Country   string   `xml:"Adres>KodKraju"`
	Addr1     string   `xml:"Adres>AdresL1"`
	Addr2     string   `xml:"Adres>AdresL2"`
	Mail      []string `xml:"AdresKoresp"`
	Customer  []string `xml:"NrKlienta"`
	JST       string
	GV        string
	Contacts  []struct {
		Email string `xml:"Email"`
		Phone string `xml:"Telefon"`
	} `xml:"DaneKontaktowe"`
}

func (p originalParty) party() Party {
	out := Party{Country: p.Country, Addr1: Text(p.Addr1), Addr2: Text(p.Addr2)}
	if len(p.Contacts) > 0 {
		out.Email, out.Phone = Text(p.Contacts[0].Email), Text(p.Contacts[0].Phone)
	}

	return out
}

var isAmount = regexp.MustCompile(`^-?\d+(\.\d+)?$`)

// amountCents reads an FA(3) amount as grosze; ok is false for text that is
// no amount or has a fraction of a grosz.
func amountCents(s string) (cents int64, ok bool) {
	s = strings.TrimSpace(s)
	if !isAmount.MatchString(s) {
		return 0, false
	}

	whole, frac, _ := strings.Cut(s, ".")
	if len(frac) > 2 && strings.Trim(frac[2:], "0") != "" {
		return 0, false
	}

	n, err := strconv.ParseInt(whole+(frac + "00")[:2], 10, 64)
	return n, err == nil
}

// ParseOriginal reads an exempt FA(3) invoice that can be corrected into an EU
// service. It returns ErrNothingToCorrect for an invoice that already is one; it
// refuses, naming the element, an invoice whose correction would drop or change
// what it holds, and any element that is not in carried. Payment details and
// terms of the transaction are accepted and not repeated, which
// Original.HadPayment says, and a period of sale (OkresFa) is carried over like
// a date of sale.
func ParseOriginal(invoice []byte) (*Original, error) {
	h, err := ParseHead(invoice)
	if err != nil {
		return nil, err
	}

	if err := checkOriginalKind(h); err != nil {
		return nil, err
	}

	var parts originalParts
	if err := xml.Unmarshal(invoice, &parts); err != nil {
		return nil, err
	}

	if err := parts.refuseDropped(h); err != nil {
		return nil, err
	}

	if err := refuseUnknown(invoice); err != nil {
		return nil, err
	}

	inv := Invoice{
		Number: Text(h.Number), Currency: h.Currency, Issued: h.IssueDate, SaleDate: h.SaleDate,
		SaleFrom: h.SaleFrom, SaleTo: h.SaleTo,
		PlaceOfIssue: Text(h.Place), Seller: parts.Seller.party(), Buyer: parts.Buyer.party(),
	}

	inv.Seller.NIP, inv.Seller.Name = h.SellerNIP, Text(h.SellerName)
	inv.Buyer.NIP, inv.Buyer.Name = h.Buyer.NIP, Text(h.Buyer.Name)
	inv.Buyer.OtherID = Text(h.Buyer.NrID)

	if h.Buyer.KodUE != "" {
		inv.Buyer.VAT = h.Buyer.KodUE + h.Buyer.NrVatUE
	}
	if h.Buyer.NrID != "" && parts.Buyer.IDCountry != parts.Buyer.Country {
		return nil, fmt.Errorf("the buyer's id is of %s but its address is in %s: "+
			"this is not supported", parts.Buyer.IDCountry, parts.Buyer.Country)
	}

	if len(parts.Registers) == 1 {
		inv.REGON = Text(parts.Registers[0].REGON)
	}
	if len(parts.Footers) == 1 {
		inv.Footer = Text(parts.Footers[0].Text)
	}

	for _, e := range parts.Extras {
		inv.Extras = append(inv.Extras, Extra{Line: e.Line, Key: Text(e.Key), Value: Text(e.Value)})
	}

	o := &Original{Invoice: inv, HadPayment: len(parts.Payment)+len(parts.Terms) > 0}
	if err := o.readLines(h); err != nil {
		return nil, err
	}

	if err := o.checkAmounts(h); err != nil {
		return nil, err
	}

	return o, nil
}

// refuseDropped refuses an original that holds what the correction would drop or
// change, naming the element.
func (p *originalParts) refuseDropped(h *Head) error {
	if h.Reverse == "1" {
		return errors.New("P_18 is 1 (reverse charge): the correction would change it")
	}

	a := p.Annotation
	for _, n := range []struct{ name, value string }{
		{"P_16", a.P16}, {"P_17", a.P17}, {"P_18A", a.P18A}, {"P_23", a.P23},
	} {
		if n.value != "2" {
			return fmt.Errorf("%s is %q, not 2: the correction would change it", n.name, n.value)
		}
	}

	for _, n := range []struct {
		name  string
		count int
	}{
		{"Podmiot3", len(p.Third)}, {"TP", len(p.TP)},
		{"Podmiot1 AdresKoresp", len(p.Seller.Mail)}, {"Podmiot2 AdresKoresp", len(p.Buyer.Mail)},
		{"Podmiot2 NrKlienta", len(p.Buyer.Customer)},
	} {
		if n.count > 0 {
			return fmt.Errorf("the invoice has %s, which the correction would drop", n.name)
		}
	}

	for _, n := range []struct {
		name  string
		count int
	}{
		{"DaneKontaktowe of Podmiot1", len(p.Seller.Contacts)},
		{"DaneKontaktowe of Podmiot2", len(p.Buyer.Contacts)},
		{"Stopka Informacje", len(p.Footers)}, {"Stopka Rejestry", len(p.Registers)},
	} {
		if n.count > 1 {
			return fmt.Errorf("the invoice has %d %s, the correction keeps one", n.count, n.name)
		}
	}

	for _, r := range p.Registers {
		if len(r.KRS)+len(r.BDO)+len(r.Name) > 0 {
			return errors.New("the Rejestry of the Stopka has a KRS, BDO or PelnaNazwa, which the " +
				"correction would drop")
		}
	}

	if p.Buyer.JST != "2" || p.Buyer.GV != "2" {
		return fmt.Errorf("Podmiot2 has JST %q and GV %q, not 2 and 2: the correction would "+
			"change them", p.Buyer.JST, p.Buyer.GV)
	}

	return p.refuseLines()
}

// carried is every element the correction writes again from the original or
// replaces on purpose.
var carried = codeSet("Faktura Naglowek KodFormularza WariantFormularza DataWytworzeniaFa SystemInfo " +
	"Podmiot1 Podmiot2 PrefiksPodatnika DaneIdentyfikacyjne NIP KodUE NrVatUE KodKraju NrID BrakID Nazwa " +
	"Adres AdresL1 AdresL2 DaneKontaktowe Email Telefon JST GV " +
	"Fa KodWaluty P_1 P_1M P_2 P_6 OkresFa P_6_Od P_6_Do P_13_7 P_15 " +
	"Adnotacje P_16 P_17 P_18 P_18A Zwolnienie P_19 P_19A P_19B P_19C P_19N " +
	"NoweSrodkiTransportu P_22N P_23 PMarzy P_PMarzyN RodzajFaktury " +
	"DodatkowyOpis NrWiersza Klucz Wartosc " +
	"FaWiersz NrWierszaFa P_7 P_8A P_8B P_9A P_9B P_11 P_11A P_12 KursWaluty " +
	"Stopka Informacje StopkaFaktury Rejestry REGON")

// refuseUnknown refuses an original with any element that is not carried,
// naming it and the element it is in. Payment details and terms of the
// transaction are passed over whole: the correction does not repeat them.
func refuseUnknown(invoice []byte) error {
	dec := xml.NewDecoder(bytes.NewReader(invoice))
	parent := []string{"the invoice"}

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}

		switch el := tok.(type) {
		case xml.StartElement:
			name := el.Name.Local
			if name == "Platnosc" || name == "WarunkiTransakcji" {
				if err := dec.Skip(); err != nil {
					return err
				}

				continue
			}

			if !carried[name] {
				return fmt.Errorf("%s has %s, which the correction would drop",
					parent[len(parent)-1], name)
			}

			parent = append(parent, name)

		case xml.EndElement:
			parent = parent[:len(parent)-1]
		}
	}
}

// refuseLines refuses items numbered other than 1 to n in order, and items with
// an element the correction would drop.
func (p *originalParts) refuseLines() error {
	for i, l := range p.Lines {
		if n, err := strconv.Atoi(strings.TrimSpace(l.Number)); err != nil || n != i+1 {
			return fmt.Errorf("item %d has NrWierszaFa %q, the correction needs 1 to n in order",
				i+1, l.Number)
		}

		for _, e := range []struct {
			name  string
			count int
		}{
			{"P_6A", len(l.P6A)}, {"UU_ID", len(l.UUID)}, {"GTU", len(l.GTU)},
			{"Procedura", len(l.Procedure)},
		} {
			if e.count > 0 {
				return fmt.Errorf("item %d has %s, which the correction would drop", i+1, e.name)
			}
		}
	}

	return nil
}

// checkOriginalKind refuses an invoice that is not a basic FA(3) invoice for
// exempt sales only.
func checkOriginalKind(h *Head) error {
	if h.Form.SystemCode != "FA (3)" {
		return fmt.Errorf("the invoice is %q, only an FA (3) invoice can be corrected here",
			h.Form.SystemCode)
	}

	for _, l := range h.Lines {
		if l.VATRate == "np II" {
			return ErrNothingToCorrect
		}
	}

	switch {
	case h.EUNet != "":
		return ErrNothingToCorrect
	case h.Kind != "VAT":
		return fmt.Errorf("the invoice is of kind %q, only a basic invoice (VAT) can be corrected here",
			h.Kind)
	case len(h.Lines) == 0:
		return errors.New("the invoice has no items")
	}

	for i, l := range h.Lines {
		if l.VATRate != "zw" {
			return fmt.Errorf("item %d has VAT rate %q: only an exempt invoice (zw) can be "+
				"corrected into an EU service", i+1, l.VATRate)
		}
	}

	return nil
}

// readLines takes the items of the invoice as the model holds them and as they
// were written. Every item must have the same exchange rate.
func (o *Original) readLines(h *Head) error {
	for i, l := range h.Lines {
		line := BeforeLine{Name: Text(l.Name), Unit: Text(l.Unit), Qty: l.Quantity,
			Price: l.NetPrice, Sum: l.Sum}

		if (l.NetPrice != "" && l.Price != "") || (l.Sum != "" && l.GrossSum != "") {
			return fmt.Errorf("item %d has net and gross fields (P_9A and P_9B, or P_11 and P_11A): "+
				"the correction keeps one kind", i+1)
		}

		if l.NetPrice == "" {
			line.Gross, line.Price, line.Sum = true, l.Price, l.GrossSum
		}

		// the pattern first: ParseFloat would also take hex floats, Inf and NaN
		if !isAmount.MatchString(strings.TrimSpace(line.Qty)) ||
			!isAmount.MatchString(strings.TrimSpace(line.Price)) {
			return fmt.Errorf("item %d has no quantity or price (P_8B, P_9A or P_9B)", i+1)
		}
		if !isAmount.MatchString(strings.TrimSpace(line.Sum)) {
			sum := "P_11"
			if line.Gross {
				sum = "P_11A"
			}

			return fmt.Errorf("line %d has no %s", i+1, sum)
		}

		qty, _ := strconv.ParseFloat(strings.TrimSpace(line.Qty), 64)
		price, _ := strconv.ParseFloat(strings.TrimSpace(line.Price), 64)
		if i > 0 && l.Rate != h.Lines[0].Rate {
			return fmt.Errorf("item %d has the exchange rate %q, item 1 has %q: "+
				"this is not supported", i+1, l.Rate, h.Lines[0].Rate)
		}

		o.Before = append(o.Before, line)
		o.Invoice.Lines = append(o.Invoice.Lines, Line{Name: Text(l.Name), Unit: Text(l.Unit),
			Quantity: qty, UnitPrice: price})
	}

	o.Invoice.Rate = h.Lines[0].Rate

	return nil
}

// checkAmounts refuses an invoice whose sums are not those of its items, as
// the correction writes the sums again from quantity and price and must not
// change an amount.
func (o *Original) checkAmounts(h *Head) error {
	for i, l := range o.Invoice.Lines {
		if sum, ok := amountCents(o.Before[i].Sum); !ok || sum != l.cents() {
			return fmt.Errorf("item %d: the sum %q is not quantity times price, %s - "+
				"the correction would change an amount", i+1, o.Before[i].Sum, l.Sum())
		}
	}

	total := o.Invoice.cents()
	if net, ok := amountCents(h.ExemptNet); !ok || net != total {
		return fmt.Errorf("P_13_7 is %q, the items come to %s - the correction would change "+
			"an amount", h.ExemptNet, o.Invoice.Net())
	}
	if gross, ok := amountCents(h.Total); !ok || gross != total {
		return fmt.Errorf("P_15 is %q, the items come to %s - the correction would change "+
			"an amount", h.Total, o.Invoice.Net())
	}

	return nil
}
