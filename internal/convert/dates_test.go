package convert

import (
	"strings"
	"testing"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/fa3"
)

// Invoify stamps a date as local midnight in UTC; a plain date stays as it is.
func TestDayOf(t *testing.T) {
	cases := map[string]string{
		"2026-03-01":                 "2026-03-01",
		"2026-02-28T23:00:00.000Z":   "2026-03-01", // Warsaw midnight, winter
		"2026-06-30T22:00:00.000Z":   "2026-07-01", // Warsaw midnight, summer
		"2026-11-01T00:00:00.000Z":   "2026-11-01", // UTC midnight
		"2026-11-01T14:30:00.000Z":   "2026-11-01",
		"November 1, 2026":           "2026-11-01",
		"December 1, 2026 ":          "2026-12-01", // blanks around a form
		" 2026-02-28T23:00:00.000Z ": "2026-03-01",
	}

	for in, want := range cases {
		if got, err := dayOf(in); err != nil || got != want {
			t.Errorf("dayOf(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

// A date in no known form comes back trimmed of blanks, for fa3 to refuse.
func TestDayOfOtherForms(t *testing.T) {
	cases := map[string]string{
		"": "", " 2026-12-01": "2026-12-01", "2026-12-01 ": "2026-12-01",
		"01.03.2026": "01.03.2026", "2026-13-01": "2026-13-01", "  ": "",
	}

	for in, want := range cases {
		if got, err := dayOf(in); err != nil || got != want {
			t.Errorf("dayOf(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

// A date the draft or an option writes in a form of Invoify's reaches the
// invoice as a day, and one that is no date is refused by name and value.
func TestBuildDateOptions(t *testing.T) {
	out, err := convertXML(invoifyJSON(nil), Options{
		SaleDate: "November 1, 2026", DueDate: "2026-03-15T23:00:00.000Z", PaidDate: " 2026-03-02 ",
	}, testNow, noRates)
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{"<P_6>2026-11-01</P_6>", "<Termin>2026-03-16</Termin>",
		"<DataZaplaty>2026-03-02</DataZaplaty>"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("missing %s\n%s", want, out)
		}
	}

	_, err = convertXML(invoifyJSON(nil), Options{DueDate: "1.3.2026"}, testNow, noRates)
	if err == nil || err.Error() != `due date: date "1.3.2026": want YYYY-MM-DD` {
		t.Errorf("got %v", err)
	}
}

func TestReadDatesOfAnEmptyInvoice(t *testing.T) {
	var inv fa3.Invoice
	if err := readDates(&inv); err != nil || inv.Issued != "" {
		t.Errorf("an empty invoice: %q, %v", inv.Issued, err)
	}
}

// Blanks around a plain date in an option are trimmed, so the invoice holds
// the same dates as when they are typed without.
func TestBuildDateOptionsWithBlanks(t *testing.T) {
	out, err := convertXML(invoifyJSON(nil), Options{
		SaleDate: " 2026-02-27 ", DueDate: " 2026-03-16 ", PaidDate: "\t2026-03-02 ",
	}, testNow, noRates)
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{"<P_6>2026-02-27</P_6>", "<Termin>2026-03-16</Termin>",
		"<DataZaplaty>2026-03-02</DataZaplaty>"} {
		if !strings.Contains(string(out), want) {
			t.Errorf("missing %s\n%s", want, out)
		}
	}
}
