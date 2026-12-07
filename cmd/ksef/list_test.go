package main

import (
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api"
)

func TestParsePeriod(t *testing.T) {
	now := time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
	for in, want := range map[string][2]string{
		"":        {"2026-01-01", "2027-01-01"},
		"2025":    {"2025-01-01", "2026-01-01"},
		"2026-11": {"2026-11-01", "2026-12-01"},
		"2025-12": {"2025-12-01", "2026-01-01"},
	} {
		from, to, err := parsePeriod(in, now)
		got := [2]string{from.Format(time.DateOnly), to.Format(time.DateOnly)}
		if err != nil || got != want {
			t.Errorf("parsePeriod(%q) = %v, %v; want %v", in, got, err, want)
		}
	}

	for _, bad := range []string{"1999", "2027", "2026-12", "2026-1", "2026-13", "11-2026", "last"} {
		if _, _, err := parsePeriod(bad, now); err == nil {
			t.Errorf("parsePeriod(%q) should fail", bad)
		}
	}
}

func TestPrintList(t *testing.T) {
	inv := func(date, number, gross, buyer, mode string) api.InvoiceMeta {
		m := api.InvoiceMeta{IssueDate: date, InvoiceNumber: number, Currency: "EUR",
			GrossAmount: json.Number(gross), InvoicingMode: mode, KsefNumber: "K-" + number}
		m.Buyer.Name = buyer
		return m
	}

	got := captured(t, func(w *os.File) {
		printList(w, []api.InvoiceMeta{
			inv("2026-04-02", "FV/1", "3333", "Müller GmbH", "Online"),
			inv("2026-11-01", "FV/10", "120.5",
				"A very long buyer name that runs past the limit", "Offline"),
		}, false)
	})

	want := "" +
		"DATE        NUMBER        GROSS  BUYER                             MODE     KSEF NUMBER\n" +
		"2026-04-02  FV/1    3333.00 EUR  Müller GmbH                       Online   K-FV/1\n" +
		"2026-11-01  FV/10    120.50 EUR  A very long buyer name that r...  Offline  K-FV/10\n"
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestParseListArgs(t *testing.T) {
	cases := map[string]struct {
		args     []string
		received bool
		when     string
	}{
		"none":            {nil, false, ""},
		"year":            {[]string{"2025"}, false, "2025"},
		"received month":  {[]string{"--received", "2025-03"}, true, "2025-03"},
		"month, received": {[]string{"2025-03", "--received"}, true, "2025-03"},
	}

	for name, tc := range cases {
		received, when, err := parseListArgs(tc.args)
		if err != nil || received != tc.received || when != tc.when {
			t.Errorf("%s: got %v, %q, %v", name, received, when, err)
		}
	}

	bad := map[string][]string{
		"unknown flag": {"--all"}, "two periods": {"2025", "2026"}, "short flag": {"-r"},
	}

	for name, args := range bad {
		var usage *usageError
		if _, _, err := parseListArgs(args); !errors.As(err, &usage) ||
			!strings.Contains(err.Error(), "(usage: ksef list ") {
			t.Errorf("%s: got %v, want a usage error with the synopsis", name, err)
		}
	}
}

// A year is asked for in quarters, and a quarter's answer can run over more
// than one page: the list holds the invoices of every page.
func TestCmdListPages(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	useFake(t, c)

	cases := map[string]struct {
		args []string
		want []string
	}{
		// the fake gives two pages for a range that starts in January
		"issued":   {[]string{"2025"}, []string{"issued by 1234567890 in 2025", ": 2\n", "FV/0", "FV/1"}},
		"received": {[]string{"--received", "2025-01"}, []string{"received by", "in 2025-01", ": 2\n", "IN/0", "IN/1"}},
		"none":     {[]string{"2025-05"}, []string{"in 2025-05", ": 0\n"}},
	}

	for name, tc := range cases {
		var err error
		out := capturing(t, &os.Stdout, func() { err = cmdList(tc.args) })
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}

		for _, want := range tc.want {
			if !strings.Contains(out, want) {
				t.Errorf("%s: missing %q in\n%s", name, want, out)
			}
		}
	}

	if srv.Queries.Load() == 0 {
		t.Error("the fake was never asked")
	}

	refused := map[string][]string{
		"unknown flag": {"--all"}, "two periods": {"2025", "2026"},
		"not a period": {"last"}, "too early": {"1999"},
	}

	for name, args := range refused {
		if err := cmdList(args); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

// The hint names a KSeF number that came over the network, so only one of the right
// shape gets into it, and nothing in it can steer the terminal.
func TestPullHint(t *testing.T) {
	const number = "5265877635-20260301-0100A0B1C2D3-E4"

	if got, want := pullHint(number), "Fetch one with: ksef pull "+number+" [FILE.xml]"; got != want {
		t.Errorf("pullHint = %q, want %q", got, want)
	}

	for _, bad := range []string{"", "K-1", number + "\x1b]0;pwned\x07", "\x1b" + number, number + "\n"} {
		if got := pullHint(bad); got != "" {
			t.Errorf("pullHint(%q) = %q, want no hint", bad, got)
		}
	}
}
