package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api/apitest"
)

// openedSession logs in and opens a session, the first steps of a send. It
// returns the access token, the session and the sample invoice encrypted for it.
func openedSession(t *testing.T, c *Client) (access, session string, encrypted []byte) {
	t.Helper()

	access, err := c.Authenticate()
	if err != nil {
		t.Fatal(err)
	}

	key, iv, encrypted, err := aesEncrypt([]byte(sampleInvoice))
	if err != nil {
		t.Fatal(err)
	}

	session, err = c.openSession(access, sampleForm(), key, iv)
	if err != nil {
		t.Fatal(err)
	}

	return access, session, encrypted
}

// warnings makes c collect its warnings in the returned slice.
func warnings(c *Client) *[]string {
	var said []string
	c.Warn = func(text string) { said = append(said, text) }

	return &said
}

// SendInvoice takes the invoice as bytes and returns the receipt as KSeF answered
// it, leaving the check of the receipt to the caller.
func TestSendInvoiceResult(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	res, err := c.SendInvoice([]byte(sampleInvoice), sampleForm())
	if err != nil {
		t.Fatal(err)
	}

	if res.KsefNumber != srv.KsefNumber || res.Session != srv.Session || res.Already || res.UPOErr != nil {
		t.Errorf("got %+v", res)
	}
	if want := apitest.Receipt(srv.KsefNumber, SHA256B64([]byte(sampleInvoice))); string(res.UPO) != want {
		t.Errorf("receipt %q, want %q", res.UPO, want)
	}
}

// A duplicate comes back as a result that names the original invoice and
// carries its receipt; whether the receipt is for this file is for the caller.
func TestSendInvoiceDuplicate(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 440)
	srv.OriginalHash = SHA256B64([]byte("something else"))

	res, err := c.SendInvoice([]byte(sampleInvoice), sampleForm())
	if err != nil {
		t.Fatal(err)
	}

	if !res.Already || res.KsefNumber != srv.OriginalKsefNumber || res.Session != srv.OriginalSession ||
		res.UPOErr != nil {
		t.Errorf("got %+v", res)
	}
	if !strings.Contains(string(res.UPO), srv.OriginalHash) {
		t.Errorf("the original's receipt was not handed back: %q", res.UPO)
	}
}

// The same seller, type and number sent again in another session is a duplicate
// of the first send, whose receipt is fetched from the first session.
func TestSendInvoiceDuplicateOfAnEarlierSend(t *testing.T) {
	c, _ := fakeKSeF(t, 200, 200)

	first, err := c.SendInvoice([]byte(sampleInvoice), sampleForm())
	if err != nil {
		t.Fatal(err)
	}

	second, err := c.SendInvoice([]byte(sampleInvoice), sampleForm())
	if err != nil {
		t.Fatal(err)
	}

	if !second.Already || second.KsefNumber != first.KsefNumber || second.Session != first.Session ||
		string(second.UPO) != string(first.UPO) {
		t.Errorf("first %+v, second %+v", first, second)
	}
}

// An invoice KSeF accepted is a result even when its receipt cannot be fetched;
// the reason comes with it.
func TestSendInvoiceReceiptUnavailable(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	srv.UPOFails = true

	res, err := c.SendInvoice([]byte(sampleInvoice), sampleForm())
	if err != nil {
		t.Fatal(err)
	}

	if res.KsefNumber != srv.KsefNumber || res.UPO != nil || res.UPOErr == nil {
		t.Errorf("got %+v", res)
	}
}

// A duplicate that names no usable original is an error that says so and that the
// invoice must not be sent again, and not a rejection.
func TestSendInvoiceDuplicateWithoutOriginal(t *testing.T) {
	cases := map[string]func(srv *apitest.Server){
		"no session":         func(srv *apitest.Server) { srv.DupNoSession = true },
		"nothing named":      func(srv *apitest.Server) { srv.DupNoOriginal = true },
		"number of no form":  func(srv *apitest.Server) { srv.OriginalKsefNumber = "KSEF-NUMBER" },
		"session of no form": func(srv *apitest.Server) { srv.OriginalSession = "SESSION" },
	}

	for name, setup := range cases {
		c, srv := fakeKSeF(t, 200, 440)
		setup(srv)

		res, err := c.SendInvoice([]byte(sampleInvoice), sampleForm())

		var unnamed *UnnamedDuplicateError
		if res != nil || !errors.As(err, &unnamed) || unnamed.Session != srv.Session ||
			!strings.Contains(err.Error(), "names no original") ||
			!strings.Contains(err.Error(), "must not be sent again") ||
			strings.Contains(err.Error(), "rejected") {
			t.Errorf("%s: got %+v, %v", name, res, err)
		}
	}
}

// A status that is neither accepted nor a duplicate is a rejection that names
// the status and the session.
func TestSendInvoiceRejected(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 450)

	res, err := c.SendInvoice([]byte(sampleInvoice), sampleForm())
	if res != nil || err == nil || !strings.HasPrefix(err.Error(), "invoice rejected: 450 desc") ||
		!strings.Contains(err.Error(), "(session "+srv.Session+")") {
		t.Errorf("got %+v, %v", res, err)
	}
}

// A 440 is a duplicate to fetch the receipt of only when it names a number and a
// session of the forms KSeF gives them, with the control characters taken out.
func TestDuplicateOf(t *testing.T) {
	const number, session = "1234567890-20260101-0123456789AB-CD", "20260101-SO-0000000002-0000000002-AA"

	named := func(code int, number, session string) InvoiceState {
		ext := map[string]string{}
		if number != "" {
			ext["originalKsefNumber"] = number
		}
		if session != "" {
			ext["originalSessionReferenceNumber"] = session
		}

		return InvoiceState{Status: StatusInfo{Code: code, Extensions: ext}}
	}

	cases := []struct {
		name            string
		inv             InvoiceState
		number, session string
		ok              bool
	}{
		{"both named", named(440, number, session), number, session, true},
		{"line break in the session", named(440, number, session+"\n"), number, session + " ", false},
		{"escape in the number", named(440, number[:6]+"\x1b"+number[6:], session), number, session, true},
		{"no extensions", InvoiceState{Status: StatusInfo{Code: 440}}, "", "", false},
		{"no number", named(440, "", session), "", session, false},
		{"no session", named(440, number, ""), number, "", false},
		{"number of no form", named(440, "KSEF-NUMBER-1", session), "KSEF-NUMBER-1", session, false},
		{"session of no form", named(440, number, "20260101-SO"), number, "20260101-SO", false},
		{"not a duplicate", named(200, number, session), number, session, false},
	}

	for _, tc := range cases {
		number, session, ok := duplicateOf(tc.inv)
		if number != tc.number || session != tc.session || ok != tc.ok {
			t.Errorf("%s: got %q, %q, %v; want %q, %q, %v", tc.name, number, session, ok,
				tc.number, tc.session, tc.ok)
		}
	}
}

// An answer whose status cannot be read is a NoVerdictError that says which
// field is of the wrong kind, in words and not in the names of Go types.
func TestAwaitInvoiceUnreadableStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status":{"code":"x"}}`))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL, PollInterval: time.Nanosecond}
	_, err := c.awaitInvoice("access", "session", "invoice")

	var noVerdict *NoVerdictError
	if !errors.As(err, &noVerdict) || noVerdict.Session != "session" || noVerdict.Err == nil ||
		!strings.HasPrefix(err.Error(), "sent, but its status could not be read: ") ||
		!strings.Contains(err.Error(), "the answer has a value of the wrong kind in status.code (string given)") ||
		strings.Contains(err.Error(), "Go ") {
		t.Errorf("got %v", err)
	}
}

// A status that stays pending is a NoVerdictError with no cause.
func TestAwaitInvoiceStillProcessing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"status":{"code":150}}`))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL, PollInterval: time.Nanosecond}
	_, err := c.awaitInvoice("access", "session", "invoice")

	var noVerdict *NoVerdictError
	if !errors.As(err, &noVerdict) || noVerdict.Session != "session" || noVerdict.Err != nil ||
		err.Error() != "sent, but KSeF is still processing it" {
		t.Errorf("got %v", err)
	}
}

// A status call that fails with 5xx is tried again, and does not make the send
// look failed; a status that never comes is a NoVerdictError that names it.
func TestAwaitInvoiceRidesOutServerErrors(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	srv.StatusFailures.Store(3)

	res, err := c.SendInvoice([]byte(sampleInvoice), sampleForm())
	if err != nil || res.KsefNumber != srv.KsefNumber {
		t.Fatalf("a few failed polls should be ridden out: %+v, %v", res, err)
	}

	c, srv = fakeKSeF(t, 200, 200)
	srv.StatusFailures.Store(100)

	_, err = c.SendInvoice([]byte(sampleInvoice), sampleForm())

	var noVerdict *NoVerdictError
	if !errors.As(err, &noVerdict) || noVerdict.Session != srv.Session || !strings.Contains(err.Error(), "502") {
		t.Errorf("got %v", err)
	}
}

// The first status call of every invoice answers that it is in progress, not
// only the first of the server: two invoices take four calls.
func TestAwaitInvoiceFirstPollOfEachInvoice(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	srv.Invoice = ""

	other := strings.Replace(sampleInvoice, "<Fa>", "<Fa><P_2>FV/2</P_2>", 1)
	for _, invoice := range []string{sampleInvoice, other} {
		if _, err := c.SendInvoice([]byte(invoice), sampleForm()); err != nil {
			t.Fatal(err)
		}
	}

	if n := srv.StatusPolls.Load(); n != 4 {
		t.Errorf("%d status calls for two invoices, want 4", n)
	}
}

// A failure that does not show whether KSeF took the invoice is a MaybeSentError,
// and the refusal of a 4xx is not.
func TestSendInvoiceMaybeSentAfter5xxAndNotAfter4xx(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	srv.SendCode = http.StatusBadGateway

	_, err := c.SendInvoice([]byte(sampleInvoice), sampleForm())

	var maybeSent *MaybeSentError
	if !errors.As(err, &maybeSent) || maybeSent.Session != srv.Session ||
		!strings.Contains(err.Error(), "502") || strings.Contains(err.Error(), "ksef status") {
		t.Errorf("a 502: got %v", err)
	}

	srv.SendCode = http.StatusBadRequest
	_, err = c.SendInvoice([]byte(sampleInvoice), sampleForm())
	if err == nil || errors.As(err, &maybeSent) {
		t.Errorf("a 400 is KSeF saying no, not a maybe: %v", err)
	}
}

// When KSeF refuses the invoice, the session is closed before the refusal is
// returned; when it may have taken it, the session is left alone.
func TestPostInvoiceClosesSessionOnRefusal(t *testing.T) {
	cases := []struct {
		name       string
		code       int
		wantCloses int
	}{
		{"a 400", http.StatusBadRequest, 1},
		{"a 403", http.StatusForbidden, 1},
		{"a 502", http.StatusBadGateway, 0},
	}

	for _, tc := range cases {
		c, srv := fakeKSeF(t, 200, 200)
		srv.SendCode = tc.code

		_, err := c.SendInvoice([]byte(sampleInvoice), sampleForm())
		if err == nil || len(srv.Bodies("close")) != tc.wantCloses {
			t.Errorf("%s: %d closes, want %d; err %v", tc.name, len(srv.Bodies("close")), tc.wantCloses, err)
		}
	}
}

// A failure to close the session after a refusal is a warning, and the refusal
// is still what comes back.
func TestPostInvoiceRefusalSurvivesFailedClose(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	srv.SendCode = http.StatusBadRequest
	srv.CloseFails = true
	said := warnings(c)

	_, err := c.SendInvoice([]byte(sampleInvoice), sampleForm())

	var maybeSent *MaybeSentError
	if err == nil || errors.As(err, &maybeSent) || !strings.Contains(err.Error(), "400") ||
		len(*said) != 1 || !strings.HasPrefix((*said)[0], "closing the session: ") {
		t.Errorf("err %v, warnings %q", err, *said)
	}
}

// A 429 on the invoice request that is still there after the wait is a refusal,
// not a maybe: KSeF did not take the invoice. The session is closed.
func TestPostInvoiceTooManyRequestsIsRefused(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	access, session, encrypted := openedSession(t, c)
	srv.Throttles.Store(2)

	_, err := c.postInvoice(access, session, []byte(sampleInvoice), encrypted)

	var refused *refusedError
	var maybeSent *MaybeSentError
	if !errors.As(err, &refused) || refused.status != http.StatusTooManyRequests ||
		errors.As(err, &maybeSent) {
		t.Errorf("got %v", err)
	}
	if n := len(srv.Bodies("close")); n != 1 {
		t.Errorf("%d closes, want 1", n)
	}
	if n := len(srv.Bodies("send invoice")); n != 0 {
		t.Errorf("the throttled request was taken %d times", n)
	}
}

// A 429 with a short Retry-After on a session endpoint is waited out with a
// warning, and the send goes through.
func TestSendInvoiceWaitsOutTooManyRequests(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	srv.Throttles.Store(1)
	said := warnings(c)

	res, err := c.SendInvoice([]byte(sampleInvoice), sampleForm())
	if err != nil || res.KsefNumber != srv.KsefNumber {
		t.Fatalf("got %+v, %v", res, err)
	}

	if len(*said) != 1 || !strings.Contains((*said)[0], "KSeF asks to wait 0 s") {
		t.Errorf("warnings %q", *said)
	}
}

// A session whose close fails is a warning; the invoice is in, so the send is a
// success.
func TestSendInvoiceWarnsWhenTheSessionDoesNotClose(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	srv.CloseFails = true
	said := warnings(c)

	res, err := c.SendInvoice([]byte(sampleInvoice), sampleForm())
	if err != nil || res.KsefNumber != srv.KsefNumber {
		t.Fatalf("got %+v, %v", res, err)
	}

	if len(*said) != 1 || !strings.HasPrefix((*said)[0], "closing the session: ") ||
		!strings.Contains((*said)[0], "500") {
		t.Errorf("warnings %q", *said)
	}
}

// KSeF takes no invoice into a closed session, and no file twice into one
// session: the fake refuses both with 21180, as the specification says.
func TestPostInvoiceRefusedByTheSessionsStatus(t *testing.T) {
	c, _ := fakeKSeF(t, 200, 200)
	access, session, encrypted := openedSession(t, c)

	if _, err := c.postInvoice(access, session, []byte(sampleInvoice), encrypted); err != nil {
		t.Fatal(err)
	}

	_, err := c.postInvoice(access, session, []byte(sampleInvoice), encrypted)
	if err == nil || !strings.Contains(err.Error(), "21180") {
		t.Errorf("the same invoice twice in a session: got %v", err)
	}

	c, _ = fakeKSeF(t, 200, 200)
	access, session, encrypted = openedSession(t, c)
	c.closeSession(access, session)

	_, err = c.postInvoice(access, session, []byte(sampleInvoice), encrypted)
	if err == nil || !strings.Contains(err.Error(), "21180") {
		t.Errorf("an invoice into a closed session: got %v", err)
	}
}

// The status of an invoice KSeF has not accepted carries no KSeF number, and its
// receipt is not there to fetch.
func TestInvoiceNotAccepted(t *testing.T) {
	for _, code := range []int{150, 440, 450} {
		c, srv := fakeKSeF(t, 200, code)
		srv.DupNoOriginal = true
		_, _ = c.SendInvoice([]byte(sampleInvoice), sampleForm())

		access, err := c.Authenticate()
		if err != nil {
			t.Fatal(err)
		}

		u, _ := c.sessionPath(srv.Session, "invoices", srv.InvoiceRef)
		body, err := c.apiCall("GET", u, access, nil)
		if err != nil || !strings.Contains(string(body), `"ksefNumber":null`) {
			t.Errorf("status %d: body %q, err %v", code, body, err)
		}

		if upo, err := c.upoByReference(access, srv.Session, srv.InvoiceRef); err == nil {
			t.Errorf("status %d: a receipt of an invoice that is not accepted: %q", code, upo)
		}
	}
}

// fetchUPO tries again, three calls at most, and stops at the first that works.
func TestFetchUPORetries(t *testing.T) {
	cases := []struct {
		name      string
		failures  int // the calls that fail before one works
		wantCalls int
		wantErr   bool
	}{
		{"works at once", 0, 1, false},
		{"works at the third", 2, 3, false},
		{"never works", 10, 3, true},
	}

	for _, tc := range cases {
		c := &Client{PollInterval: time.Nanosecond}

		calls := 0
		upo, err := c.fetchUPO(func() ([]byte, error) {
			if calls++; calls <= tc.failures {
				return nil, errors.New("down")
			}

			return []byte("upo"), nil
		})

		if calls != tc.wantCalls || (err != nil) != tc.wantErr || !tc.wantErr && string(upo) != "upo" {
			t.Errorf("%s: %d calls, %q, %v", tc.name, calls, upo, err)
		}
	}
}

// Every part of a session path is escaped, and an environment nobody knows is an
// error, not a path at no host.
func TestSessionPath(t *testing.T) {
	c := &Client{BaseURL: "http://host"}

	got, err := c.sessionPath("a/b", "c?d", "e#f", "")
	if want := "http://host/sessions/a%2Fb/c%3Fd/e%23f/"; err != nil || got != want {
		t.Errorf("got %q, %v; want %q", got, err, want)
	}

	if got, err := (&Client{Env: "nowhere"}).sessionPath("x"); err == nil {
		t.Errorf("an unknown environment gave %q", got)
	}
}

func TestKsefNumberPattern(t *testing.T) {
	// the form shown in error messages must itself pass
	if !KsefNumberPattern.MatchString(KsefNumberForm) {
		t.Error("the example form does not match its own check")
	}

	cases := map[string]bool{
		"1234563218-20260301-0123456789AB-CD":  true,
		"1234567890-20240101-ABCDEF-123456-0F": true, // the 36-character form of KSeF 1.0
		"KSEF_NUMBER":                          false,
		"563218-20260301-0123456789AB-CD":      false,
		"":                                     false,
	}

	for id, want := range cases {
		if got := KsefNumberPattern.MatchString(id); got != want {
			t.Errorf("KsefNumberPattern(%q) = %v", id, got)
		}
	}
}

func TestReferencePattern(t *testing.T) {
	// the form shown in error messages must itself pass
	if !ReferencePattern.MatchString(ReferenceForm) {
		t.Error("the example form does not match its own check")
	}

	cases := map[string]bool{
		"20260301-SO-0000000001-0000000001-AA": true,
		"SESSION":                              false,
		"20260301-SO-0000000001-0000000001":    false,
	}

	for id, want := range cases {
		if got := ReferencePattern.MatchString(id); got != want {
			t.Errorf("ReferencePattern(%q) = %v", id, got)
		}
	}
}
