package fa3

import (
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // embeds the zone database, so Europe/Warsaw loads on a system without one
)

var (
	nipNoise = regexp.MustCompile(`[\s-]`)
	notPhone = regexp.MustCompile(`[^0-9+]`)
	isVatUE  = regexp.MustCompile(`^[A-Z]{2}[0-9A-Z+*]{1,12}$`)
)

// normalise brings the ids, the phone number and the country of a party to
// their canonical form. keepPhone leaves the phone number as it is.
func (p *Party) normalise(keepPhone bool) error {
	if !keepPhone {
		p.Phone = Text(notPhone.ReplaceAllString(string(p.Phone), ""))
	}

	// only separators and a PL prefix go: a foreign number typed here must not turn into a NIP
	p.NIP = strings.TrimPrefix(strings.ToUpper(nipNoise.ReplaceAllString(p.NIP, "")), "PL")

	if err := p.normaliseVAT(); err != nil {
		return err
	}
	p.normaliseCountry()

	return nil
}

// normaliseVAT brings the VAT number to its canonical form and moves what is
// not an EU VAT number to the field it belongs in: a Polish one to the NIP, a
// foreign one to the other id.
func (p *Party) normaliseVAT() error {
	p.VAT = strings.ToUpper(strings.ReplaceAll(p.VAT, " ", ""))
	if strings.HasPrefix(p.VAT, "GR") {
		// the country is GR, its VAT prefix is EL
		p.VAT = "EL" + p.VAT[2:]
	}
	if p.VAT != "" && !isVatUE.MatchString(p.VAT) {
		return fmt.Errorf("VAT number %q is not a country prefix and a number", p.VAT)
	}

	switch {
	case p.VAT == "":
	case strings.HasPrefix(p.VAT, "PL"):
		if p.NIP == "" {
			p.NIP = p.VAT[2:]
		}
		p.VAT = ""
	case !euVATPrefixes[p.VAT[:2]]:
		// a tax id from outside the EU is an "other id" with its country
		if p.OtherID == "" {
			p.OtherID = Text(p.VAT)
		}
		if _, ok := CountryCode(p.Country); !ok {
			p.Country = p.VAT[:2]
		}
		p.VAT = ""
	}

	return nil
}

// normaliseCountry sets the country to its code. A country that is none is
// taken from the NIP or the VAT number, and stays as it was when they give none.
func (p *Party) normaliseCountry() {
	code, ok := CountryCode(p.Country)

	switch {
	case ok:
		p.Country = code
	case p.NIP != "":
		p.Country = "PL"
	case p.VAT != "":
		p.Country = p.VAT[:2]
		if p.Country == "EL" {
			p.Country = "GR"
		}
	}
}

// Normalise brings ids, countries and the currency to their canonical form and
// checks that every date is a day, YYYY-MM-DD. A buyer country that cannot be
// resolved is left as it was, for Validate. A seller country that cannot be
// resolved becomes PL. A correction keeps the phone numbers as its original has
// them, as the original was accepted with them.
func (inv *Invoice) Normalise() error {
	inv.Currency = strings.ToUpper(strings.TrimSpace(inv.Currency))

	for _, p := range []*Party{&inv.Seller, &inv.Buyer} {
		if err := p.normalise(inv.Correction != nil); err != nil {
			return err
		}
	}

	if _, ok := CountryCode(inv.Seller.Country); !ok {
		inv.Seller.Country = "PL"
	}

	inv.Number = Text(strings.TrimSpace(string(inv.Number)))
	inv.Footer = Text(strings.TrimSpace(string(inv.Footer)))

	dates := []struct {
		name     string
		value    *string
		required bool
	}{
		{"invoice date", &inv.Issued, true}, {"sale date", &inv.SaleDate, false},
		{"start of the period of sale", &inv.SaleFrom, false},
		{"end of the period of sale", &inv.SaleTo, false},
		{"due date", &inv.DueDate, false}, {"paid date", &inv.PaidDate, false},
	}

	for _, d := range dates {
		if *d.value == "" && !d.required {
			continue
		}

		day, err := isoDay(*d.value)
		if err != nil {
			return fmt.Errorf("%s: %w", d.name, err)
		}
		*d.value = day
	}

	return nil
}

// isoDay is s as a calendar day, YYYY-MM-DD, with the blanks around it dropped.
// This is the only form of a date the package takes.
func isoDay(s string) (string, error) {
	s = strings.TrimSpace(s)
	if _, err := time.Parse(time.DateOnly, s); err != nil {
		return "", fmt.Errorf("date %q: want YYYY-MM-DD", s)
	}

	return s, nil
}

// warsawZone loads the time zone of Poland on the first call.
var warsawZone = sync.OnceValues(func() (*time.Location, error) {
	return time.LoadLocation("Europe/Warsaw")
})

// InPoland is the calendar day of t in Poland.
func InPoland(t time.Time) (string, error) {
	warsaw, err := warsawZone()
	if err != nil {
		return "", err
	}
	return t.In(warsaw).Format(time.DateOnly), nil
}
