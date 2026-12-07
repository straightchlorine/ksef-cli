package convert

import (
	"strings"
	"testing"
)

// A paid date after today is an error; one after the invoice date is a warning,
// as is --paid on a later day.
func TestConvertWarningsPaidDate(t *testing.T) {
	cases := map[string]struct {
		opts Options
		err  bool
		warn bool
	}{
		"tomorrow":                 {Options{PaidDate: "2026-03-03"}, true, false},
		"far ahead":                {Options{PaidDate: "2049-01-01"}, true, false},
		"today, invoice dated 1st": {Options{PaidDate: "2026-03-02"}, false, true},
		"paid today":               {Options{Paid: true}, false, true},
		"on the invoice date":      {Options{PaidDate: "2026-03-01"}, false, false},
		"before the invoice":       {Options{PaidDate: "2026-02-20"}, false, false},
		"not paid":                 {Options{}, false, false},
	}

	for name, tc := range cases {
		out, err := convertXML(invoifyJSON(nil), tc.opts, testNow, noRates)
		if (err != nil) != tc.err {
			t.Errorf("%s: err %v", name, err)
			continue
		}
		if err != nil {
			continue
		}

		warnings := convertWarnings(headOf(t, out), tc.opts, nil)
		if tc.warn != (len(warnings) > 0) {
			t.Errorf("%s: warnings %q", name, warnings)
		}
		if tc.warn && !isASCII(warnings[0]) {
			t.Errorf("%s: warning %q is not ASCII", name, warnings[0])
		}
		if tc.warn && (!strings.Contains(warnings[0], "Zaplacono") ||
			!strings.Contains(warnings[0], "2026-03-01")) {
			t.Errorf("%s: warning %q", name, warnings[0])
		}
	}
}

func TestConvertNotesBuyerID(t *testing.T) {
	noID := func(s string) string {
		s = strings.Replace(s, `"Polska"`, `"Germany"`, 1)
		return strings.Replace(s, `{"key": "nip", "value": "9999999999"}`, ``, 1)
	}

	cases := map[string]struct {
		in   []byte
		opts Options
		want bool
	}{
		"Polish NIP":       {invoifyJSON(nil), Options{}, false},
		"no identifier":    {invoifyJSON(noID), Options{}, true},
		"other identifier": {invoifyJSON(noID), Options{BuyerID: "HRB 1"}, false},
		"EU VAT number":    {euroJSON(true), Options{Rate: "4.2"}, false},
	}

	for name, tc := range cases {
		out, err := convertXML(tc.in, tc.opts, testNow, noRates)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}

		if got := convertNotes(headOf(t, out))[0].Text; strings.Contains(got, "buyer tax id") != tc.want {
			t.Errorf("%s: notes %q", name, got)
		}
	}
}

// Nothing left out is no note at all, not a note with no text.
func TestConvertNotesNothingLeftOut(t *testing.T) {
	res, err := Draft(invoifyJSON(nil), Options{SaleDate: "2026-02-27", PaidDate: "2026-02-28"}, testNow, noRates)
	if err != nil {
		t.Fatal(err)
	}

	if res.Notes != nil {
		t.Errorf("notes %q, want none", res.Notes)
	}
}

// A draft with no total, or a zero one, is converted with a warning that its
// lines were not checked against one.
func TestBuildNoTotalWarning(t *testing.T) {
	const want = "the draft has no total; the sum of the lines was not checked against one"

	cases := map[string]struct {
		edit func(string) string
		warn bool
	}{
		"total given": {nil, false},
		"zero total":  {replace(`"totalAmount": 250`, `"totalAmount": 0`), true},
		"no total":    {replace(`, "totalAmount": 250`, ``), true},
		"null total":  {replace(`"totalAmount": 250`, `"totalAmount": null`), true},
	}

	for name, tc := range cases {
		res, err := Draft(invoifyJSON(tc.edit), Options{}, testNow, noRates)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}

		found := false
		for _, w := range res.Warnings {
			found = found || w == want
		}
		if found != tc.warn {
			t.Errorf("%s: warnings %q, want the warning: %v", name, res.Warnings, tc.warn)
		}
	}
}
