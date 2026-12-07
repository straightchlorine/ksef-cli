package fa3

import (
	"encoding/xml"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// schemaEnumeration returns the enumeration values of the simple type typeName in testdata/fa3/file.
func schemaEnumeration(t *testing.T, file, typeName string) []string {
	t.Helper()

	b, err := os.ReadFile(filepath.Join("testdata", "fa3", file))
	if err != nil {
		t.Fatal(err)
	}

	var schema struct {
		Types []struct {
			Name string `xml:"name,attr"`
			Enum []struct {
				Value string `xml:"value,attr"`
			} `xml:"restriction>enumeration"`
		} `xml:"simpleType"`
	}
	if err := xml.Unmarshal(b, &schema); err != nil {
		t.Fatal(err)
	}

	for _, typ := range schema.Types {
		if typ.Name != typeName {
			continue
		}

		var values []string
		for _, e := range typ.Enum {
			values = append(values, e.Value)
		}

		return values
	}

	t.Fatalf("%s has no type %s", file, typeName)
	return nil
}

// The lists in the code are the schema's own.
func TestCodeListsMatchSchema(t *testing.T) {
	cases := []struct {
		name, file, typeName string
		list                 []string
		sorted               bool // a set: compared in sorted order
	}{
		{"countries", "KodyKrajow_v10-0E.xsd", "TKodKraju", strings.Fields(countryCodes), false},
		{"currencies", "schemat_FA(3)_v1-0E.xsd", "TKodWaluty", strings.Fields(currencyCodes),
			false},
		{"EU VAT prefixes", "schemat_FA(3)_v1-0E.xsd", "TKodyKrajowUE",
			slices.Sorted(maps.Keys(euVATPrefixes)), true},
		{"payment forms", "schemat_FA(3)_v1-0E.xsd", "TFormaPlatnosci", paymentCodes(), true},
	}

	for _, tc := range cases {
		want := schemaEnumeration(t, tc.file, tc.typeName)
		got := tc.list

		if tc.sorted {
			want = slices.Sorted(slices.Values(want))
		}

		if !slices.Equal(got, want) {
			t.Errorf("%s: the code lists %d values, %s lists %d; differing: %v", tc.name, len(got),
				tc.typeName, len(want), symmetricDiff(got, want))
		}
	}
}

// paymentCodes are the codes of the payment form table, in order.
func paymentCodes() []string {
	var codes []string
	for _, f := range paymentForms {
		codes = append(codes, f.code)
	}

	return slices.Sorted(slices.Values(codes))
}

// symmetricDiff is what only one of the two lists holds.
func symmetricDiff(a, b []string) []string {
	var out []string
	for _, v := range a {
		if !slices.Contains(b, v) {
			out = append(out, v)
		}
	}
	for _, v := range b {
		if !slices.Contains(a, v) {
			out = append(out, v)
		}
	}

	return out
}

func TestIsCountry(t *testing.T) {
	cases := map[string]bool{
		"PL": true, "GR": true, "XI": true, "EL": false, "UK": false, "XX": false, "": false,
		"pl": false, "P": false, "PLN": false,
	}

	for code, want := range cases {
		if got := isCountry(code); got != want {
			t.Errorf("isCountry(%q) = %v, want %v", code, got, want)
		}
	}
}

func TestIsCurrency(t *testing.T) {
	cases := map[string]bool{
		"PLN": true, "EUR": true, "ABC": false, "": false, "eur": false, "PL": false,
	}

	for code, want := range cases {
		if got := IsCurrency(code); got != want {
			t.Errorf("IsCurrency(%q) = %v, want %v", code, got, want)
		}
	}
}

// A prefix is a whole entry of the list: a letter or two letters across a
// boundary of the list are none.
func TestEUVATPrefixesAreWholeEntries(t *testing.T) {
	cases := map[string]bool{
		"DE": true, "EL": true, "XI": true, "PL": true, "GR": false, "GB": false,
		"E": false, "D": false, "": false, "TB": false, "AT BE": false, "de": false,
	}

	for prefix, want := range cases {
		if got := euVATPrefixes[prefix]; got != want {
			t.Errorf("euVATPrefixes[%q] = %v, want %v", prefix, got, want)
		}
	}
}

// A code or a known name, in any case, gives the code; anything else does not.
func TestCountryCode(t *testing.T) {
	cases := map[string]struct {
		code string
		ok   bool
	}{
		"PL":              {"PL", true},
		" pl ":            {"PL", true},
		"Polska":          {"PL", true},
		"germany":         {"DE", true},
		"Wielka Brytania": {"GB", true},
		"Szwajcaria":      {"CH", true},
		"XI":              {"XI", true},
		"EL":              {"GR", true},
		"el":              {"GR", true},
		"GR":              {"GR", true},
		"Atlantis":        {"", false},
		"XX":              {"", false},
		"UK":              {"", false},
		"":                {"", false},
		"  ":              {"", false},
	}

	for in, want := range cases {
		code, ok := CountryCode(in)
		if code != want.code || ok != want.ok {
			t.Errorf("CountryCode(%q) = %q, %v; want %q, %v", in, code, ok, want.code, want.ok)
		}
	}
}

// The payment forms answer by name and by code, and the table is not the
// caller's to change.
func TestPaymentCodeNameAndNames(t *testing.T) {
	names := PaymentNames()
	want := []string{"card", "cash", "cheque", "credit", "mobile", "transfer", "voucher"}
	if !slices.Equal(names, want) {
		t.Fatalf("names %q, want %q", names, want)
	}

	seen := map[string]bool{}
	for _, name := range names {
		code, ok := PaymentCode(name)
		if !ok || len(code) != 1 || code < "1" || code > "7" || seen[code] {
			t.Errorf("PaymentCode(%q) = %q, %v", name, code, ok)
		}
		seen[code] = true

		if back, ok := PaymentName(code); !ok || back != name {
			t.Errorf("PaymentName(%q) = %q, %v; want %q", code, back, ok, name)
		}
	}

	notCodes := []string{"", "0", "8", "cash"}
	for _, code := range notCodes {
		if name, ok := PaymentName(code); ok || name != "" {
			t.Errorf("PaymentName(%q) = %q, %v", code, name, ok)
		}
	}

	if code, ok := PaymentCode("Cash"); ok || code != "" {
		t.Errorf("a name is lower case: PaymentCode(\"Cash\") = %q, %v", code, ok)
	}

	// the names come back as a copy
	names[0] = "changed"
	if again := PaymentNames(); again[0] != "card" {
		t.Errorf("the table changed: %q", again)
	}
}
