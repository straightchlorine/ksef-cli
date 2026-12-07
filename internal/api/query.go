package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"time"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/text"
)

// InvoiceMeta is what a KSeF query says about one invoice, without the invoice.
type InvoiceMeta struct {
	KsefNumber    string      `json:"ksefNumber"`
	InvoiceNumber string      `json:"invoiceNumber"`
	IssueDate     string      `json:"issueDate"`
	GrossAmount   json.Number `json:"grossAmount"`
	Currency      string      `json:"currency"`
	InvoicingMode string      `json:"invoicingMode"` // Online | Offline
	Seller        struct {
		Name string `json:"name"`
	} `json:"seller"`
	Buyer struct {
		Name string `json:"name"`
	} `json:"buyer"`
}

// ListInvoices returns the invoices issued from `from` up to `to` (exclusive)
// with c.NIP as the seller, or as the buyer when received is set, oldest first.
// KSeF accepts at most 100 days (UTC) in one query, so it asks in chunks of
// 3 months, and skips any chunk that begins after the client's now.
//
// A failure after some invoices were read is returned with their number, not
// as a short list.
func (c *Client) ListInvoices(received bool, from, to time.Time) ([]InvoiceMeta, error) {
	access, err := c.Authenticate()
	if err != nil {
		return nil, err
	}

	base, err := c.resolveBaseURL()
	if err != nil {
		return nil, err
	}

	q := metadataQuery{access: access, url: base + "/invoices/query/metadata", subject: "Subject1"}
	if received {
		q.subject = "Subject2"
	}

	now := c.now()
	var all []InvoiceMeta
	for start := from; start.Before(to) && !start.After(now); start = start.AddDate(0, 3, 0) {
		end := start.AddDate(0, 3, 0)
		if end.After(to) {
			end = to
		}

		got, err := c.queryChunk(q, start, end)
		all = append(all, got...)

		if err != nil && len(all) > 0 {
			return nil, fmt.Errorf("%w (%d invoices were read before this)", err, len(all))
		}
		if err != nil {
			return nil, err
		}
	}

	return all, nil
}

// metadataQuery is what the pages of every range of one listing share.
type metadataQuery struct {
	access  string
	url     string // of the metadata endpoint
	subject string // Subject1 for the seller, Subject2 for the buyer
}

// queryChunk reads every invoice of the range from start up to end, oldest
// first. KSeF reaches at most 10 000 records of one query: when a page says
// isTruncated, the rest is asked for from the date of the last record on, at the
// first page again. An invoice returned by both queries is kept once.
func (c *Client) queryChunk(q metadataQuery, start, end time.Time) ([]InvoiceMeta, error) {
	var got []InvoiceMeta
	seen := map[string]bool{}

	from, page := start, 0
	for {
		resp, err := c.queryPage(q, from, end, page)
		if err != nil {
			return got, err
		}

		for _, inv := range resp.Invoices {
			if !seen[inv.KsefNumber] {
				seen[inv.KsefNumber] = true
				got = append(got, inv)
			}
		}

		if resp.IsTruncated {
			if from, err = restartAfter(resp.Invoices, from); err != nil {
				return got, err
			}

			page = 0

			continue
		}

		if !resp.HasMore {
			return got, nil
		}

		page++
	}
}

// metadataPage is one answer of the metadata query.
type metadataPage struct {
	HasMore     bool          `json:"hasMore"`
	IsTruncated bool          `json:"isTruncated"`
	Invoices    []InvoiceMeta `json:"invoices"`
}

// queryPage asks for one page of the invoices issued from `from` up to `end`
// (exclusive).
func (c *Client) queryPage(q metadataQuery, from, end time.Time, page int) (metadataPage, error) {
	u := fmt.Sprintf("%s?sortOrder=Asc&pageSize=250&pageOffset=%d", q.url, page)

	var resp metadataPage
	err := c.apiJSON("POST", u, q.access, map[string]any{
		"subjectType": q.subject,
		"dateRange": map[string]string{
			"dateType": "Issue",
			"from":     from.Format(time.RFC3339),
			"to":       end.Add(-time.Second).Format(time.RFC3339),
		},
	}, &resp)

	return resp, err
}

// restartAfter is the start of the range that reads on after a truncated page:
// the issue date of its last invoice, which must lie after the start of the range
// just read, or the range cannot be narrowed and the list would never end.
func restartAfter(page []InvoiceMeta, from time.Time) (time.Time, error) {
	if len(page) == 0 {
		return time.Time{}, errors.New("KSeF says the list is cut short but sent no invoice to continue from")
	}

	issued := page[len(page)-1].IssueDate

	day, err := time.ParseInLocation(time.DateOnly, issued, from.Location())
	if err != nil {
		day, err = time.Parse(time.RFC3339, issued)
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("KSeF cut the list short, and the issue date of its last invoice (%q) "+
			"cannot be read to continue from", text.Printable(issued))
	}

	if !day.After(from) {
		return time.Time{}, fmt.Errorf("KSeF cut the list short within the issue date %s, "+
			"so it cannot be narrowed further", day.Format(time.DateOnly))
	}

	return day, nil
}

// PullInvoice fetches an invoice as KSeF stored it, by its KSeF number.
func (c *Client) PullInvoice(ksefNumber string) ([]byte, error) {
	access, err := c.Authenticate()
	if err != nil {
		return nil, err
	}

	base, err := c.resolveBaseURL()
	if err != nil {
		return nil, err
	}

	return c.apiCall("GET", base+"/invoices/ksef/"+url.PathEscape(ksefNumber), access, nil)
}
