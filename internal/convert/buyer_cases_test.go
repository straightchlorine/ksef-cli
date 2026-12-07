package convert

import (
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"
)

var (
	buyerBlock   = regexp.MustCompile(`(?s)<Podmiot2>(.*?)</Podmiot2>`)
	buyerIDBlock = regexp.MustCompile(`(?s)<DaneIdentyfikacyjne>(.*?)</DaneIdentyfikacyjne>`)
)

// tagText is the text of the first tag of that name in s, or "".
func tagText(s, tag string) string {
	m := regexp.MustCompile("<" + tag + ">([^<]*)</" + tag + ">").FindStringSubmatch(s)
	if m == nil {
		return ""
	}

	return m[1]
}

// buyerCase is one row of testdata/buyer-cases.tsv.
type buyerCase struct {
	name, country, fields, kind, code, id string
}

func readBuyerCases(t *testing.T) []buyerCase {
	t.Helper()

	raw, err := os.ReadFile("testdata/buyer-cases.tsv")
	if err != nil {
		t.Fatal(err)
	}

	var cases []buyerCase
	header := true
	for _, line := range strings.Split(string(raw), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		cols := strings.Split(line, "\t")
		if len(cols) != 6 {
			t.Fatalf("buyer-cases.tsv: %d columns in %q, want 6", len(cols), line)
		}

		if header {
			header = false
			if cols[0] != "name" {
				t.Fatalf("buyer-cases.tsv: header is %q", line)
			}
			continue
		}

		cases = append(cases, buyerCase{cols[0], cols[1], cols[2], cols[3], cols[4], cols[5]})
	}

	return cases
}

// buyerDraft is the sample Invoify draft with the receiver's country and
// custom fields replaced.
func buyerDraft(t *testing.T, country, fields string) []byte {
	t.Helper()

	type input struct {
		Key   string `json:"key"`
		Value string `json:"value"`
	}

	inputs := []input{}
	for _, pair := range strings.Split(fields, ";") {
		if key, value, ok := strings.Cut(pair, "="); ok {
			inputs = append(inputs, input{key, value})
		}
	}

	list, err := json.Marshal(inputs)
	if err != nil {
		t.Fatal(err)
	}

	name, err := json.Marshal(country)
	if err != nil {
		t.Fatal(err)
	}

	return invoifyJSON(func(s string) string {
		s = strings.Replace(s, `"Polska"`, string(name), 1)
		return strings.Replace(s,
			`[{"key": "nip", "value": "9999999999"}]`, string(list), 1)
	})
}

// A draft's buyer is identified the way testdata/buyer-cases.tsv says. The
// ryczalt-cli repository tests a copy of that file.
func TestBuyerCases(t *testing.T) {
	cases := readBuyerCases(t)
	if len(cases) == 0 {
		t.Fatal("buyer-cases.tsv has no rows")
	}

	for _, c := range cases {
		out, err := convertXML(buyerDraft(t, c.country, c.fields), Options{}, testNow, noRates)
		if c.kind == "refused" {
			if err == nil {
				t.Errorf("%s: converted, want a refusal", c.name)
			}
			continue
		}

		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}

		buyer := buyerBlock.FindStringSubmatch(string(out))
		if buyer == nil {
			t.Errorf("%s: no Podmiot2 in the output", c.name)
			continue
		}

		ident := buyerIDBlock.FindStringSubmatch(buyer[1])[1]
		address := buyerIDBlock.ReplaceAllString(buyer[1], "")
		kind, code, id := "none", tagText(address, "KodKraju"), ""

		switch {
		case tagText(ident, "NIP") != "":
			kind, code, id = "nip", "PL", tagText(ident, "NIP")
		case tagText(ident, "KodUE") != "":
			kind, code, id = "vat", tagText(ident, "KodUE"), tagText(ident, "NrVatUE")
		case tagText(ident, "NrID") != "":
			kind, code, id = "other", tagText(ident, "KodKraju"), tagText(ident, "NrID")
		}

		if kind != c.kind || code != c.code || id != c.id {
			t.Errorf("%s: got %s %q %q, want %s %q %q",
				c.name, kind, code, id, c.kind, c.code, c.id)
		}
	}
}
