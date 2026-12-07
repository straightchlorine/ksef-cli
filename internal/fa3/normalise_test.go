package fa3

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// Tax ids land in the right field whatever they were typed as.
func TestNormalisePutsIDsInTheirFields(t *testing.T) {
	cases := map[string]struct {
		in                       Party
		nip, vat, other, country string
	}{
		"NIP with separators": {Party{NIP: "123-456 32-18"}, "1234563218", "", "", "PL"},
		"NIP with PL prefix":  {Party{NIP: "pl1234563218"}, "1234563218", "", "", "PL"},
		"PL VAT number":       {Party{VAT: "PL 1234563218"}, "1234563218", "", "", "PL"},
		"EU VAT number":       {Party{VAT: "de 123456789"}, "", "DE123456789", "", "DE"},
		"Greek VAT number": {
			Party{VAT: "EL123456789", Country: "Greece"}, "", "EL123456789", "", "GR"},
		"Greece as EL": {Party{Country: "el"}, "", "", "", "GR"},
		"Greek VAT number typed with GR": {
			Party{VAT: "gr 123456789", Country: "Greece"}, "", "EL123456789", "", "GR"},
		"Greek VAT number, no country": {Party{VAT: "GR123456789"}, "", "EL123456789", "", "GR"},
		"non-EU tax number":            {Party{VAT: "GB123456789"}, "", "", "GB123456789", "GB"},
		"non-EU, country set": {
			Party{VAT: "CHE123456", Country: "Szwajcaria"}, "", "", "CHE123456", "CH"},
	}

	for name, tc := range cases {
		inv := Invoice{Issued: "2026-03-01", Buyer: tc.in}
		if err := inv.Normalise(); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}

		b := inv.Buyer
		if b.NIP != tc.nip || b.VAT != tc.vat || string(b.OtherID) != tc.other ||
			b.Country != tc.country {
			t.Errorf("%s: got NIP %q VAT %q other %q country %q",
				name, b.NIP, b.VAT, b.OtherID, b.Country)
		}
	}
}

// The package takes a day as YYYY-MM-DD, blanks around it dropped, and nothing
// else: any other form is for the caller to convert.
func TestNormaliseAcceptsOnlyISODays(t *testing.T) {
	inv := &Invoice{
		Issued: " 2026-12-01", SaleDate: "2026-11-30\t", DueDate: "2026-12-15", PaidDate: "",
	}

	if err := inv.Normalise(); err != nil {
		t.Fatal(err)
	}

	if inv.Issued != "2026-12-01" || inv.SaleDate != "2026-11-30" || inv.DueDate != "2026-12-15" ||
		inv.PaidDate != "" {
		t.Errorf("got %q %q %q %q", inv.Issued, inv.SaleDate, inv.DueDate, inv.PaidDate)
	}

	badDays := []string{
		"", "01.03.2026", "2026-13-01", "2026-02-30", "2026-3-1", "  ",
		"November 1, 2026", "2026-02-28T23:00:00.000Z",
	}
	fields := map[string]func(*Invoice, string){
		"invoice date": func(i *Invoice, s string) { i.Issued = s },
		"sale date":    func(i *Invoice, s string) { i.SaleDate = s },
		"due date":     func(i *Invoice, s string) { i.DueDate = s },
		"paid date":    func(i *Invoice, s string) { i.PaidDate = s },
	}

	for _, bad := range badDays {
		for field, set := range fields {
			if bad == "" && field != "invoice date" {
				continue // the optional dates may be empty
			}

			inv := &Invoice{Issued: "2026-03-01"}
			set(inv, bad)

			err := inv.Normalise()
			want := field + fmt.Sprintf(": date %q: want YYYY-MM-DD", strings.TrimSpace(bad))
			if err == nil || err.Error() != want {
				t.Errorf("%s %q: got %v, want %q", field, bad, err, want)
			}
		}
	}
}

// The day is the one in Poland, and the zone is loaded once, not on every date.
func TestInPolandGivesTheWarsawDay(t *testing.T) {
	first, err := warsawZone()
	if err != nil {
		t.Fatal(err)
	}

	if second, _ := warsawZone(); second != first {
		t.Error("the zone was loaded again")
	}

	cases := map[time.Time]string{
		time.Date(2026, 3, 1, 23, 30, 0, 0, time.UTC):  "2026-03-02",
		time.Date(2026, 3, 1, 22, 30, 0, 0, time.UTC):  "2026-03-01",
		time.Date(2026, 7, 1, 22, 30, 0, 0, time.UTC):  "2026-07-02", // summer time
		time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC): "2027-01-01",
	}

	for at, want := range cases {
		if day, err := InPoland(at); err != nil || day != want {
			t.Errorf("InPoland(%s) = %q, %v; want %q", at, day, err, want)
		}
	}
}
