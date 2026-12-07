// Package nbp looks up the exchange rates of the National Bank of Poland, table
// A. It is a plain HTTP call to NBP and knows nothing else: no invoices, no KSeF
// and no terminal, and it imports nothing of this module but internal/text.
package nbp

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/text"
)

const (
	// defaultURL is where NBP serves the rates of table A.
	defaultURL = "https://api.nbp.pl/api/exchangerates/rates/a"

	// lookbackDays is how far before the asked day the query reaches, so that a
	// weekend or a run of holidays still holds a table.
	lookbackDays = 10

	// maxBody is the most of an answer that is read; the answer to a lookup is
	// a few hundred bytes.
	maxBody = 1 << 20

	// maxErrorText is how much of an error body goes into the error message.
	maxErrorText = 200
)

// Client asks NBP for rates. The zero value talks to NBP itself through
// defaultHTTP and sets no User-Agent of its own.
type Client struct {
	BaseURL   string // empty for NBP's own address
	UserAgent string // sent as the User-Agent header when set
}

// defaultHTTP is the HTTP client of every Client.
var defaultHTTP = &http.Client{Timeout: 30 * time.Second}

// Rate is a mid rate of table A and where it comes from.
type Rate struct {
	Mid   string // as NBP writes it
	Table string // the number of the table, such as 212/A/NBP/2026
	Date  string // the day the table took effect, YYYY-MM-DD
}

// Rate returns the table A mid rate of currency on date, or of the last table
// up to 10 days before it. The date must be YYYY-MM-DD; a day whose table is
// not out yet gives the previous table. It does not retry; a 429 is an error
// like any other.
func (c *Client) Rate(currency, date string) (Rate, error) {
	end, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return Rate{}, fmt.Errorf("rate date %q: want YYYY-MM-DD", date)
	}

	base := c.BaseURL
	if base == "" {
		base = defaultURL
	}

	// a range, so a weekend or holiday resolves to the table before it
	u := fmt.Sprintf("%s/%s/%s/%s/?format=json", base, url.PathEscape(strings.ToLower(currency)),
		end.AddDate(0, 0, -lookbackDays).Format(time.DateOnly), date)

	var resp struct {
		Rates []struct {
			No, EffectiveDate string
			Mid               json.Number
		}
	}

	if err := c.get(u, &resp); err != nil {
		return Rate{}, fmt.Errorf("NBP rate lookup: %w", err)
	}
	if len(resp.Rates) == 0 {
		return Rate{}, fmt.Errorf("NBP has no %s rate up to %s", currency, date)
	}

	var latest Rate
	for _, r := range resp.Rates {
		day, err := time.Parse(time.DateOnly, r.EffectiveDate)
		if err != nil {
			return Rate{}, fmt.Errorf("NBP rate lookup: table %q has the date %q, not YYYY-MM-DD",
				r.No, r.EffectiveDate)
		}
		if day.After(end) {
			return Rate{}, fmt.Errorf("NBP rate lookup: table %s is dated %s, after the asked day %s",
				r.No, r.EffectiveDate, date)
		}
		if r.Mid == "" {
			return Rate{}, fmt.Errorf("NBP rate lookup: table %s has no mid rate", r.No)
		}

		if r.EffectiveDate > latest.Date {
			latest = Rate{Mid: r.Mid.String(), Table: r.No, Date: r.EffectiveDate}
		}
	}

	return latest, nil
}

// get fetches u and decodes the JSON answer into out. A status other than 2xx
// is an error that carries the printable start of the body.
func (c *Client) get(u string, out any) error {
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	if c.UserAgent != "" {
		req.Header.Set("User-Agent", c.UserAgent)
	}

	resp, err := defaultHTTP.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }() // the body is read up to the cap; a close error changes nothing

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return fmt.Errorf("GET %s: %w", u, err)
	}

	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("GET %s%s: %s: %s", req.URL.Host, req.URL.Path, resp.Status,
			errorText(body))
	}
	if len(body) > maxBody {
		return errors.New("the answer is longer than 1 MB")
	}

	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("GET %s: %w", u, err)
	}

	return nil
}

// errorText is the start of an error body, as printable text.
func errorText(body []byte) string {
	s := text.Printable(strings.TrimSpace(string(body)))

	if r := []rune(s); len(r) > maxErrorText {
		return string(r[:maxErrorText]) + "..."
	}

	return s
}
