package main

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestSplitArgs(t *testing.T) {
	cases := map[string][]string{
		``:                                 nil,
		`--paid  --unit szt.`:              {"--paid", "--unit", "szt."},
		`--unit ""`:                        {"--unit", ""},
		`--place "Nowy Sącz" --paid`:       {"--place", "Nowy Sącz", "--paid"},
		`--exemption 'art. 43 "x"' --paid`: {"--exemption", `art. 43 "x"`, "--paid"},
		`--buyer-id HRB" 1"`:               {"--buyer-id", "HRB 1"},
		`--place a\b`:                      {"--place", `a\b`},
	}

	for in, want := range cases {
		got, err := splitArgs(in)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("splitArgs(%q) = %q, %v; want %q", in, got, err, want)
		}
	}

	if _, err := splitArgs(`--place "Nowy`); err == nil {
		t.Error("an unclosed quote should be an error")
	}
}

// flagsWith returns the options of a command that gave none, changed by edit.
func flagsWith(edit func(o *convertFlags)) convertFlags {
	o := convertFlags{}
	o.Unit = defaultUnit
	edit(&o)

	return o
}

func TestMergeConvertOptions(t *testing.T) {
	cases := map[string]struct {
		configured string
		args       []string
		want       convertFlags
		wantFiles  []string
		warns      string // what the warning names, empty for none
	}{
		"nothing at all": {"", []string{"a.json"}, flagsWith(func(*convertFlags) {}),
			[]string{"a.json"}, ""},
		"only the file": {"--paid --unit szt.", []string{"a.json"},
			flagsWith(func(o *convertFlags) { o.Paid, o.Unit = true, "szt." }), []string{"a.json"}, ""},
		"the line over the file": {"--place Kraków", []string{"--place", "Łódź", "a.json"},
			flagsWith(func(o *convertFlags) { o.Place = "Łódź" }), []string{"a.json"}, ""},
		"--paid=false over the file": {"--paid", []string{"--paid=false", "a.json"},
			flagsWith(func(*convertFlags) {}), []string{"a.json"}, ""},
		"--paid over a paid date": {"--paid-date 2026-02-27", []string{"--paid", "a.json"},
			flagsWith(func(o *convertFlags) { o.Paid = true }), []string{"a.json"}, ""},
		"--rate empty over the file": {"--rate 4.2", []string{"--rate", "", "a.json"},
			flagsWith(func(*convertFlags) {}), []string{"a.json"}, ""},
		"a rate date over a rate": {"--rate 4.2", []string{"--rate-date", "2026-02-27", "a.json"},
			flagsWith(func(o *convertFlags) { o.RateDate = "2026-02-27" }), []string{"a.json"}, ""},
		"--buyer-id empty over the file": {"--buyer-id HRB1", []string{"--buyer-id", "", "a.json"},
			flagsWith(func(*convertFlags) {}), []string{"a.json"}, ""},
		"--unit empty over the default": {"", []string{"--unit", "", "a.json"},
			flagsWith(func(o *convertFlags) { o.Unit = "" }), []string{"a.json"}, ""},
		"--unit empty in the file": {`--unit ""`, []string{"a.json"},
			flagsWith(func(o *convertFlags) { o.Unit = "" }), []string{"a.json"}, ""},
		"-y and the files": {"", []string{"-y", "a.json", "b.xml"},
			flagsWith(func(o *convertFlags) { o.Yes = true }), []string{"a.json", "b.xml"}, ""},
		"--yes and --send": {"", []string{"--yes", "--send", "a.json"},
			flagsWith(func(o *convertFlags) { o.Yes, o.Send = true, true }), []string{"a.json"}, ""},
		"per-invoice options in the file": {
			"--buyer-id HRB1 --due-date 2026-04-01 --exemption x --place Kraków --sale-date 2026-02-27 " +
				"--rate 4.2 --paid-date 2026-03-01",
			[]string{"a.json"},
			flagsWith(func(o *convertFlags) {
				o.BuyerID, o.DueDate, o.Exemption, o.Place = "HRB1", "2026-04-01", "x", "Kraków"
				o.SaleDate, o.Rate, o.PaidDate = "2026-02-27", "4.2", "2026-03-01"
			}),
			[]string{"a.json"},
			"--buyer-id, --due-date, --exemption, --place, --sale-date, --rate, --paid-date",
		},
		"the line replaces the warned option": {"--place Kraków --rate 4.2",
			[]string{"--place", "Łódź", "a.json"},
			flagsWith(func(o *convertFlags) { o.Place, o.Rate = "Łódź", "4.2" }), []string{"a.json"}, "--rate"},
		"a rate date on the line replaces the rate": {"--rate 4.2",
			[]string{"--rate-date", "2026-02-27", "a.json"},
			flagsWith(func(o *convertFlags) { o.RateDate = "2026-02-27" }), []string{"a.json"}, ""},
		"a relative sale date is no warning": {"--sale-date prev-month-end --paid", []string{"a.json"},
			flagsWith(func(o *convertFlags) { o.SaleDate, o.Paid = "prev-month-end", true }),
			[]string{"a.json"}, ""},
	}

	for name, tc := range cases {
		var got convertFlags
		var files []string
		var err error

		stderr := capturing(t, &os.Stderr, func() {
			got, files, err = mergeConvertOptions(tc.configured, tc.args)
		})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}

		if got != tc.want || !slices.Equal(files, tc.wantFiles) {
			t.Errorf("%s: got %+v %q, want %+v %q", name, got, files, tc.want, tc.wantFiles)
		}

		if want := "[ WARN ] convert_options sets " + tc.warns + ", which applies to every invoice converted"; tc.warns != "" &&
			!strings.Contains(stderr, want) {
			t.Errorf("%s: stderr %q lacks %q", name, stderr, want)
		}
		if tc.warns == "" && stderr != "" {
			t.Errorf("%s: unexpected stderr %q", name, stderr)
		}
	}
}

func TestMergeConvertOptionsErrors(t *testing.T) {
	cases := map[string]struct {
		configured string
		args       []string
		want       string
	}{
		"--send in the file": {"--send", nil, "convert_options: --send is for one run, not a default"},
		"--send=false in the file": {"--send=false", nil,
			"convert_options: --send is for one run"},
		"--yes in the file":    {"--paid --yes", nil, "convert_options: --yes is for one run"},
		"-y in the file":       {"-y", nil, "convert_options: -y is for one run"},
		"a stray word":         {"4.2", nil, `convert_options: "4.2" is not an option`},
		"an unknown option":    {"--colour red", nil, "convert_options: flag provided but not defined"},
		"an unclosed quote":    {`--place "Nowy`, nil, "convert_options: unclosed"},
		"an unknown on a line": {"", []string{"--colour", "x"}, "flag provided but not defined"},
	}

	for name, tc := range cases {
		_, _, err := mergeConvertOptions(tc.configured, tc.args)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err %v, want %q", name, err, tc.want)
		}
	}
}
