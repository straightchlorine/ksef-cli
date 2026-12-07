package api

import (
	"errors"
	"strings"
	"testing"
	"time"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api/apitest"
)

func TestListInvoices(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	c.Now = func() time.Time { return time.Date(2025, 8, 15, 0, 0, 0, 0, time.UTC) }
	from, to := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	got, err := c.ListInvoices(false, from, to)
	if err != nil {
		t.Fatal(err)
	}

	// The clock stands in August, so ranges start in January, April and July. The fake gives
	// two pages for the January range and one for each other.
	if srv.Queries.Load() != 4 {
		t.Errorf("%d queries for a year, want 4", srv.Queries.Load())
	}

	// both pages of the January range, in order
	if len(got) != 2 || got[0].KsefNumber != apitest.ListedKsefNumber("2025-01-10") ||
		got[1].KsefNumber != apitest.ListedKsefNumber("2025-01-11") ||
		got[1].GrossAmount.String() != "100.5" || got[1].Buyer.Name != "Buyer" ||
		got[1].InvoicingMode != "Offline" {
		t.Errorf("got %+v", got)
	}
}

// A month is one query range, and received asks for the buyer's side.
func TestListReceivedMonth(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	c.Now = func() time.Time { return time.Date(2025, 8, 15, 0, 0, 0, 0, time.UTC) }
	from, to := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC)

	got, err := c.ListInvoices(true, from, to)
	if err != nil {
		t.Fatal(err)
	}
	if srv.Queries.Load() != 2 || len(got) != 2 || got[0].InvoiceNumber != "IN/0" ||
		got[0].Seller.Name != "Seller" {
		t.Errorf("%d queries, got %+v", srv.Queries.Load(), got)
	}
}

// PullInvoice logs in itself and hands back the invoice as KSeF stored it.
func TestPullInvoice(t *testing.T) {
	c, _ := fakeKSeF(t, 200, 200)

	got, err := c.PullInvoice("1234563218-20260301-0123456789AB-CD")
	if err != nil || string(got) != sampleInvoice {
		t.Errorf("got %q, %v", got, err)
	}

	c.Token = ""
	if _, err := c.PullInvoice("1234563218-20260301-0123456789AB-CD"); !errors.Is(err, ErrNoCredentials) {
		t.Errorf("a pull without a token logs in first, got %v", err)
	}
}

// The receipt of a session comes with its state only when it was asked for and
// there is exactly one accepted invoice to ask it for.
func TestSessionStatusReceipt(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	srv.SentHash = "h"
	session := srv.Session

	state, err := c.SessionStatus(session, true)
	if err != nil || len(state.Invoices) != 1 || state.Invoices[0].KsefNumber != srv.KsefNumber ||
		string(state.UPO) != apitest.Receipt(srv.KsefNumber, "h") || state.UPOErr != nil {
		t.Errorf("got %+v, %v", state, err)
	}

	state, err = c.SessionStatus(session, false)
	if err != nil || len(state.Invoices) != 1 || state.UPO != nil || state.UPOErr != nil {
		t.Errorf("not asked for: got %+v, %v", state, err)
	}

	srv.UPOFails = true
	state, err = c.SessionStatus(session, true)
	if err != nil || len(state.Invoices) != 1 || state.UPO != nil || state.UPOErr == nil {
		t.Errorf("a receipt that cannot be fetched is in the state: got %+v, %v", state, err)
	}
}

// No receipt is fetched for a session of no invoice, of a rejected one, or of
// one KSeF is still working on.
func TestSessionStatusNoReceipt(t *testing.T) {
	cases := []struct {
		name         string
		invoiceCode  int
		empty        bool
		wantInvoices int
	}{
		{"rejected", 440, false, 1},
		{"refused", 400, false, 1},
		{"pending", 150, false, 1},
		{"empty", 200, true, 0},
	}

	for _, tc := range cases {
		c, srv := fakeKSeF(t, 200, tc.invoiceCode)
		srv.SessionEmpty = tc.empty

		state, err := c.SessionStatus(srv.Session, true)
		if err != nil || len(state.Invoices) != tc.wantInvoices || state.UPO != nil || state.UPOErr != nil {
			t.Errorf("%s: got %+v, %v", tc.name, state, err)
		}
	}
}

// A session KSeF does not know is refused with 21173, as the specification says.
func TestSessionStatusOfAnUnknownSession(t *testing.T) {
	c, _ := fakeKSeF(t, 200, 200)

	if _, err := c.SessionStatus("20990101-SO-0000000000-0000000000-00", false); err == nil ||
		!strings.Contains(err.Error(), "21173") {
		t.Errorf("a session KSeF does not know: got %v", err)
	}
}

// KSeF reaches at most 10 000 records of one query. When a page says so, the
// rest is read by asking again from the date of the last record, and the invoice
// both queries return is kept once.
func TestListInvoicesContinuesAfterTruncation(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	c.Now = func() time.Time { return time.Date(2025, 8, 15, 0, 0, 0, 0, time.UTC) }
	srv.TruncateAt = 40
	from, to := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC)

	got, err := c.ListInvoices(false, from, to)
	if err != nil {
		t.Fatal(err)
	}

	if srv.Queries.Load() != 3 {
		t.Errorf("%d queries, want 3: January to 9 February, to 20 March, and the rest", srv.Queries.Load())
	}

	seen := map[string]bool{}
	for _, inv := range got {
		if seen[inv.KsefNumber] {
			t.Errorf("%s is listed twice", inv.KsefNumber)
		}
		seen[inv.KsefNumber] = true
	}

	if len(got) != 90 || got[0].IssueDate != "2025-01-01" || got[89].IssueDate != "2025-03-31" {
		t.Errorf("%d invoices, want the 90 days of the range; first %+v", len(got), got[0])
	}
}

// A range that holds more invoices than KSeF reaches on its first day cannot be
// narrowed: that is an error, not a list that ends early or a loop that does not.
func TestListInvoicesTruncatedWithinOneDay(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	c.Now = func() time.Time { return time.Date(2025, 8, 15, 0, 0, 0, 0, time.UTC) }
	srv.TruncateAt = 1
	from, to := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC)

	got, err := c.ListInvoices(false, from, to)
	if err == nil || got != nil || !strings.Contains(err.Error(), "cannot be narrowed") {
		t.Errorf("got %d invoices, %v", len(got), err)
	}
}

// A page that fails after others were read is an error, with the number of
// invoices read, and not a list that looks complete.
func TestListInvoicesFailureAfterSomeAreRead(t *testing.T) {
	cases := []struct {
		name     string
		failFrom int32
		wantRead string // what the error says; empty when it says nothing of it
	}{
		{"the second page", 2, "(40 invoices were read before this)"},
		{"the first page", 1, ""},
	}

	for _, tc := range cases {
		c, srv := fakeKSeF(t, 200, 200)
		c.Now = func() time.Time { return time.Date(2025, 8, 15, 0, 0, 0, 0, time.UTC) }
		srv.TruncateAt = 40
		srv.QueriesFailFrom.Store(tc.failFrom)
		from, to := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC)

		got, err := c.ListInvoices(false, from, to)
		if err == nil || got != nil || !strings.Contains(err.Error(), "502") ||
			tc.wantRead != "" && !strings.Contains(err.Error(), tc.wantRead) ||
			tc.wantRead == "" && strings.Contains(err.Error(), "were read") {
			t.Errorf("%s: got %d invoices, %v", tc.name, len(got), err)
		}
	}
}

// A 429 on a query is waited out, once, with a warning.
func TestListInvoicesWaitsOutTooManyRequests(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	c.Now = func() time.Time { return time.Date(2025, 8, 15, 0, 0, 0, 0, time.UTC) }
	srv.Throttles.Store(1)
	said := warnings(c)
	from, to := time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC), time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC)

	if _, err := c.ListInvoices(false, from, to); err != nil {
		t.Fatal(err)
	}

	if len(*said) != 1 || !strings.Contains((*said)[0], "waiting") {
		t.Errorf("warnings %q", *said)
	}
}
