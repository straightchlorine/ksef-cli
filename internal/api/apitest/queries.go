package apitest

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// queries serves the metadata query and the download of a stored invoice.
func (rt *router) queries() {
	s := rt.s

	rt.on("POST /invoices/query/metadata", accessToken, rt.metadataQuery)

	stored := "GET /invoices/ksef/1234563218-20260301-0123456789AB-CD"
	rt.on(stored, accessToken, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(s.stored))
	})
}

// metadataQuery answers the metadata query. A range that starts in January has
// two pages and any other none, unless the TruncateAt fault gives the server an
// archive to cut.
func (rt *router) metadataQuery(w http.ResponseWriter, r *http.Request) {
	t, s := rt.t, rt.s

	var req struct {
		SubjectType string
		DateRange   struct{ DateType, From, To string }
	}

	body, ok := s.body(t, w, r, "metadata query", metadataShape)
	if !ok || !query(t, w, r, "metadata query", metadataQuery) {
		return
	}

	if err := json.Unmarshal(body, &req); err != nil {
		t.Errorf("metadata query body: %v", err)
	}

	n := s.Queries.Add(1)
	if failFrom := s.QueriesFailFrom.Load(); failFrom > 0 && n >= failFrom {
		w.WriteHeader(http.StatusBadGateway)
		return
	}

	from, fromErr := time.Parse(time.RFC3339, req.DateRange.From)
	to, toErr := time.Parse(time.RFC3339, req.DateRange.To)

	received := req.SubjectType == "Subject2"
	if !received && req.SubjectType != "Subject1" || req.DateRange.DateType != "Issue" ||
		fromErr != nil || toErr != nil || rangeProblem(from, to) != "" {
		t.Errorf("metadata query: %+v (%s)", req, rangeProblem(from, to))
		refuse(w, 21405, "Błąd walidacji danych wejściowych.")

		return
	}

	page, _ := strconv.Atoi(r.URL.Query().Get("pageOffset"))
	size, _ := strconv.Atoi(r.URL.Query().Get("pageSize"))

	if s.TruncateAt > 0 {
		reply(w, 200, archivePage(from, to, page, size, s.TruncateAt))
		return
	}

	resp := map[string]any{"hasMore": false, "isTruncated": false, "invoices": []any{}}
	if from.Month() == time.January {
		number := strconv.Itoa(page)

		resp["hasMore"] = page == 0
		date := "2025-01-1" + number
		resp["invoices"] = []map[string]any{meta(ListedKsefNumber(date), "FV/"+number, date)}

		if received {
			resp["invoices"].([]map[string]any)[0]["invoiceNumber"] = "IN/" + number
		}
	}

	reply(w, 200, resp)
}

// ListedKsefNumber is the KSeF number the metadata answers give the invoice
// issued on date (YYYY-MM-DD). It is the same every time, so that an invoice
// listed twice can be told from two.
func ListedKsefNumber(date string) string {
	sum := sha256.Sum256([]byte(date))

	return fmt.Sprintf("1234567890-%s-%X-%X", strings.ReplaceAll(date, "-", ""), sum[:6], sum[6:7])
}

// meta is one invoice of a metadata answer.
func meta(ksefNumber, invoiceNumber, issueDate string) map[string]any {
	return map[string]any{
		"ksefNumber": ksefNumber, "invoiceNumber": invoiceNumber, "issueDate": issueDate,
		"grossAmount": 100.50, "currency": "PLN", "invoicingMode": "Offline",
		"buyer":  map[string]string{"name": "Buyer"},
		"seller": map[string]string{"name": "Seller"},
	}
}

// archivePage answers a query from the archive of one invoice a day of 2025,
// oldest first. KSeF reaches at most limit records of one filter set: past
// that the page says isTruncated, and the caller has to ask again from the date
// of the last record.
func archivePage(from, to time.Time, page, size, limit int) map[string]any {
	found := []map[string]any{}
	for day := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC); day.Year() == 2025; day = day.AddDate(0, 0, 1) {
		if day.Before(from) || day.After(to) {
			continue
		}

		date := day.Format("2006-01-02")
		found = append(found, meta(ListedKsefNumber(date), "FV/"+date, date))
	}

	reachable := min(len(found), limit)
	start, end := min(page*size, reachable), min((page+1)*size, reachable)

	return map[string]any{
		"hasMore":     len(found) > (page+1)*size,
		"isTruncated": len(found) > limit && (page+1)*size >= limit,
		"invoices":    found[start:end],
	}
}
