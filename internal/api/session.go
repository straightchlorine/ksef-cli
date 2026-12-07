package api

import (
	"crypto/rsa"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/text"
)

// The patterns the two kinds of id must match.
var (
	KsefNumberPattern = regexp.MustCompile(`^\d{10}-\d{8}-[0-9A-F]{6}-?[0-9A-F]{6}-[0-9A-F]{2}$`)
	ReferencePattern  = regexp.MustCompile(`^[0-9A-Z-]{36}$`)
)

// An example of each id, made of counting digits so that it cannot be mistaken
// for a real one.
const (
	KsefNumberForm = "1234567890-12345678-123456789012-12"
	ReferenceForm  = "12345678-SO-1234567890-1234567890-12"
)

// fetchUPO downloads a receipt with get, trying again a few times: the invoice
// is already in KSeF, so a failed call says nothing about the send.
func (c *Client) fetchUPO(get func() ([]byte, error)) ([]byte, error) {
	var upo []byte
	var err error
	for try := 0; try < 3; try++ {
		if upo, err = get(); err == nil {
			break
		}

		if try < 2 {
			time.Sleep(c.pollInterval())
		}
	}

	return upo, err
}

// FormCode is the form an invoice declares in its header, which a session is
// opened for.
type FormCode struct {
	SystemCode, SchemaVersion, Value string
}

// SendResult is what KSeF made of one invoice. For a duplicate it names the
// invoice KSeF already held, with the receipt of that one.
type SendResult struct {
	KsefNumber string
	Session    string // the session the invoice went into
	Already    bool   // KSeF had the invoice from an earlier send; the session is that one
	UPO        []byte // the receipt, as KSeF answered; nothing is checked about it
	UPOErr     error  // why there is no receipt
}

// sessionPath is the URL of a path below /sessions. Every part is escaped, so
// that an id KSeF sent back cannot add a segment, a query or a fragment.
func (c *Client) sessionPath(parts ...string) (string, error) {
	base, err := c.resolveBaseURL()
	if err != nil {
		return "", err
	}

	u := base + "/sessions"
	for _, part := range parts {
		u += "/" + url.PathEscape(part)
	}

	return u, nil
}

// openSession opens an interactive session for invoices of the given form,
// encrypted with key and iv, and returns its reference number.
func (c *Client) openSession(access string, form FormCode, key, iv []byte) (string, error) {
	var session struct {
		ReferenceNumber string `json:"referenceNumber"`
	}

	u, err := c.sessionPath("online")
	if err != nil {
		return "", err
	}

	err = c.withPublicKey("SymmetricKeyEncryption", func(pub *rsa.PublicKey, keyID string) error {
		wrappedKey, err := RSAOAEPEncrypt(pub, key)
		if err != nil {
			return err
		}

		return c.apiJSON("POST", u, access, map[string]any{
			"formCode": map[string]string{
				"systemCode":    form.SystemCode,
				"schemaVersion": form.SchemaVersion,
				"value":         strings.TrimSpace(form.Value),
			},
			"encryption": map[string]string{
				"encryptedSymmetricKey": base64.StdEncoding.EncodeToString(wrappedKey),
				"initializationVector":  base64.StdEncoding.EncodeToString(iv),
				"publicKeyId":           keyID,
			},
		}, &session)
	})
	if err != nil {
		return "", err
	}

	// The number is printed and used in error texts, so control characters are removed.
	return text.Printable(session.ReferenceNumber), nil
}

// postInvoice puts the encrypted invoice into the session and returns the
// reference number KSeF gives it. encrypted must be the invoice encrypted with
// the key and iv the session was opened with. A failure that does not show
// whether KSeF took the invoice is a *MaybeSentError.
//
// When KSeF refuses the invoice, the session is closed before the refusal is
// returned: nothing else will be posted into it.
func (c *Client) postInvoice(access, session string, invoice, encrypted []byte) (string, error) {
	u, err := c.sessionPath("online", session, "invoices")
	if err != nil {
		return "", err
	}

	var posted struct {
		ReferenceNumber string `json:"referenceNumber"`
	}

	err = c.apiJSON("POST", u, access, map[string]any{
		"invoiceHash":             SHA256B64(invoice),
		"invoiceSize":             len(invoice),
		"encryptedInvoiceHash":    SHA256B64(encrypted),
		"encryptedInvoiceSize":    len(encrypted),
		"encryptedInvoiceContent": base64.StdEncoding.EncodeToString(encrypted),
	}, &posted)

	// A transport error, an unreadable answer or a 5xx can come after KSeF took the invoice.
	var refused *refusedError
	switch {
	case err == nil:
	case errors.As(err, &refused) && refused.status < 500:
		c.closeSession(access, session)

		return "", err
	default:
		return "", &MaybeSentError{Session: session, Err: err}
	}

	ref := text.Printable(posted.ReferenceNumber)
	if ref == "" {
		return "", &MaybeSentError{Session: session, Err: errors.New("KSeF took the invoice but gave no reference number")}
	}

	return ref, nil
}

// MaybeSentError is the error of an invoice that may have reached KSeF: the
// request failed in a way that does not show whether KSeF took it. The
// invoice must not be sent again before the session is looked at.
type MaybeSentError struct {
	Session string // the session the invoice went into
	Err     error  // what the request failed with
}

// Error is the failure of the request.
func (e *MaybeSentError) Error() string { return e.Err.Error() }

// Unwrap returns the failure so that errors.As and errors.Is see it.
func (e *MaybeSentError) Unwrap() error { return e.Err }

// closeSession closes the session and only warns when that fails, because the
// invoice is already in, or was refused and nothing is left to do in the session.
func (c *Client) closeSession(access, session string) {
	u, err := c.sessionPath("online", session, "close")
	if err == nil {
		_, err = c.apiCall("POST", u, access, nil)
	}

	if err != nil {
		c.warn(fmt.Sprintf("closing the session: %v", err))
	}
}

// awaitInvoice polls the invoice until KSeF has a verdict. The invoice is with
// KSeF by now, so a failing status call is tried again and does not read as a
// failed send. Too many failures or polls end in a NoVerdictError.
func (c *Client) awaitInvoice(access, session, invoiceRef string) (InvoiceState, error) {
	u, err := c.sessionPath(session, "invoices", invoiceRef)
	if err != nil {
		return InvoiceState{}, err
	}

	failures := 0
	for i := 0; ; i++ {
		var polled InvoiceState

		err := c.apiJSON("GET", u, access, nil, &polled)
		if err == nil && polled.Status.Code == 0 {
			err = errors.New("the answer carries no status")
		}

		if err == nil && !polled.Status.Pending() {
			return polled, nil
		}

		if err != nil {
			failures++
		}

		if i == pollAttempts || failures == 5 {
			return InvoiceState{}, &NoVerdictError{Session: session, Err: err}
		}

		time.Sleep(c.pollInterval())
	}
}

// NoVerdictError is the error of an invoice KSeF took but gave no verdict on
// in the time allowed. The invoice is with KSeF and must not be sent again.
type NoVerdictError struct {
	Session string // the session the invoice went into
	Err     error  // why its status could not be read; nil when KSeF is still processing it
}

// Error says why there is no verdict.
func (e *NoVerdictError) Error() string {
	if e.Err != nil {
		return "sent, but its status could not be read: " + e.Err.Error()
	}

	return "sent, but KSeF is still processing it"
}

// Unwrap is why the status could not be read, if that is why.
func (e *NoVerdictError) Unwrap() error { return e.Err }

// duplicateOf names the invoice KSeF already held when it refuses a second
// invoice with the same seller, type and number: there is nothing to send then,
// only a receipt to fetch. ok is false for any other answer, for a 440 that names
// no original, and for one whose number or session does not match its pattern.
func duplicateOf(inv InvoiceState) (number, session string, ok bool) {
	number = text.Printable(inv.Status.Extensions["originalKsefNumber"])
	session = text.Printable(inv.Status.Extensions["originalSessionReferenceNumber"])

	ok = inv.Status.Code == 440 && KsefNumberPattern.MatchString(number) &&
		ReferencePattern.MatchString(session)

	return number, session, ok
}

// UnnamedDuplicateError is the error of an invoice KSeF reports as a duplicate
// without saying of which invoice. KSeF holds an invoice with that seller, type
// and number, so this one must not be sent again, and there is no receipt to
// fetch.
type UnnamedDuplicateError struct {
	Session string     // the session the invoice went into
	Status  StatusInfo // what KSeF said
}

// Error says KSeF reports a duplicate without naming it and that the invoice must
// not be sent again.
func (e *UnnamedDuplicateError) Error() string {
	return fmt.Sprintf("KSeF reports a duplicate invoice but names no original (%s, session %s); "+
		"the invoice must not be sent again", e.Status.Text(), e.Session)
}

// SendInvoice submits one invoice in an interactive session of its own and
// waits for KSeF's verdict. The receipt comes back as unchecked bytes, with the
// reason when it could not be fetched.
//
// A duplicate is no failure: KSeF names the invoice it already holds, and the
// result carries that one's number, session and receipt.
//
// An error before the invoice was posted means it was not sent. A *MaybeSentError
// or a *NoVerdictError means it may be, or is, in KSeF, and so does an
// *UnnamedDuplicateError. Any other later error means KSeF refused it.
func (c *Client) SendInvoice(invoice []byte, form FormCode) (*SendResult, error) {
	access, err := c.Authenticate()
	if err != nil {
		return nil, err
	}

	key, iv, encrypted, err := aesEncrypt(invoice)
	if err != nil {
		return nil, err
	}

	session, err := c.openSession(access, form, key, iv)
	if err != nil {
		return nil, err
	}

	invoiceRef, err := c.postInvoice(access, session, invoice, encrypted)
	if err != nil {
		return nil, err
	}

	c.closeSession(access, session)

	inv, err := c.awaitInvoice(access, session, invoiceRef)
	if err != nil {
		return nil, err
	}

	if number, original, ok := duplicateOf(inv); ok {
		res := &SendResult{KsefNumber: number, Session: original, Already: true}
		res.UPO, res.UPOErr = c.fetchUPO(func() ([]byte, error) {
			return c.upoByKsefNumber(access, original, number)
		})

		return res, nil
	}

	if inv.Status.Code == 440 {
		return nil, &UnnamedDuplicateError{Session: session, Status: inv.Status}
	}

	if inv.Status.Code != 200 {
		return nil, fmt.Errorf("invoice rejected: %s (session %s)", inv.Status.Text(), session)
	}

	res := &SendResult{KsefNumber: text.Printable(inv.KsefNumber), Session: session}
	res.UPO, res.UPOErr = c.fetchUPO(func() ([]byte, error) {
		return c.upoByReference(access, session, invoiceRef)
	})

	return res, nil
}

// InvoiceState is what KSeF says about one invoice sent in a session.
type InvoiceState struct {
	ReferenceNumber string     `json:"referenceNumber"`
	InvoiceNumber   string     `json:"invoiceNumber"`
	KsefNumber      string     `json:"ksefNumber"`
	Status          StatusInfo `json:"status"`
}

// SessionState is what KSeF says about a session: its invoices and, for a
// session that holds none, its own status. When the receipt was asked for and
// the session holds one accepted invoice, it also carries that invoice's
// receipt, or the reason it could not be fetched.
type SessionState struct {
	Invoices []InvoiceState
	Status   StatusInfo
	UPO      []byte // the receipt as KSeF answered; nothing is checked about it
	UPOErr   error  // why there is no receipt although it was asked for
}

// SessionStatus logs in and asks KSeF what became of the invoices sent in a
// session. With receipt set it also fetches the receipt when the session holds
// exactly one invoice and KSeF accepted it; a failing fetch is in the state,
// not the error, because the invoices were read.
func (c *Client) SessionStatus(session string, receipt bool) (*SessionState, error) {
	access, err := c.Authenticate()
	if err != nil {
		return nil, err
	}

	state, err := c.sessionInvoices(access, session)
	if err != nil {
		return nil, err
	}

	if receipt && len(state.Invoices) == 1 && state.Invoices[0].Status.Code == 200 {
		state.UPO, state.UPOErr = c.upoByReference(access, session, state.Invoices[0].ReferenceNumber)
	}

	return state, nil
}

// sessionInvoices reads the first page of the session's invoices, or the
// session's own status when it holds none.
func (c *Client) sessionInvoices(access, session string) (*SessionState, error) {
	u, err := c.sessionPath(session)
	if err != nil {
		return nil, err
	}

	var list struct {
		Invoices []InvoiceState `json:"invoices"`
	}
	if err := c.apiJSON("GET", u+"/invoices?pageSize=100", access, nil, &list); err != nil {
		return nil, err
	}

	state := &SessionState{Invoices: list.Invoices}
	if len(list.Invoices) > 0 {
		return state, nil
	}

	var s struct {
		Status StatusInfo `json:"status"`
	}
	if err := c.apiJSON("GET", u, access, nil, &s); err != nil {
		return nil, err
	}
	state.Status = s.Status

	return state, nil
}

// upoByReference fetches the receipt of an invoice of a session by the
// reference the session gave it.
func (c *Client) upoByReference(access, session, invoiceRef string) ([]byte, error) {
	u, err := c.sessionPath(session, "invoices", invoiceRef, "upo")
	if err != nil {
		return nil, err
	}

	return c.apiCall("GET", u, access, nil)
}

// upoByKsefNumber fetches the receipt of an invoice of a session by its KSeF
// number, which is how the receipt of a duplicate's original is found.
func (c *Client) upoByKsefNumber(access, session, number string) ([]byte, error) {
	u, err := c.sessionPath(session, "invoices", "ksef", number, "upo")
	if err != nil {
		return nil, err
	}

	return c.apiCall("GET", u, access, nil)
}
