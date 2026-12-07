package apitest

import (
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"net/http"
	"strings"
)

// session is a session the server opened, or the one it holds from before.
type session struct {
	ref      string
	key, iv  []byte // what its invoices are encrypted with
	closed   bool
	invoices []*invoice
	hashes   map[string]bool // the hashes of the invoices in it
}

// invoice is one invoice posted into a session.
type invoice struct {
	ref, number string // the references KSeF gave it: its own and its KSeF number
	name, hash  string // the number the issuer gave it, and the hash of the file
	session     *session
	code        int      // the status it ends with, unless it duplicates an accepted invoice
	polls       int      // the status calls it has had
	original    *invoice // the accepted invoice with the same seller, type and number, if any
	earlier     bool     // it was in KSeF before the test started
}

// refuseSession is the answer to a call for a session KSeF does not know
// (21173 in the specification).
func refuseSession(w http.ResponseWriter, ref string) {
	refuse(w, 21173, "Brak sesji o wskazanym numerze referencyjnym.",
		"Sesja o numerze referencyjnym "+ref+" nie została odnaleziona.")
}

// refuseSessionState is the answer to a call a session's status forbids (21180).
func refuseSessionState(w http.ResponseWriter, why string) {
	refuse(w, 21180, "Status sesji nie pozwala na wykonanie operacji.", why)
}

// escaped is id with a terminal escape in the middle.
func escaped(id string) string { return id[:6] + "\x1b" + id[6:] }

// find returns the session with this reference. The session of the server's
// own Session id is there before any test opens it, holding the one invoice
// that `ksef status` finds in a session sent from earlier; opening a session
// then gives a new reference.
func (s *Server) find(ref string) *session {
	if sess := s.sessions[ref]; sess != nil {
		return sess
	}
	if ref != s.Session {
		return nil
	}

	sess := &session{ref: ref, closed: true, hashes: map[string]bool{}}
	i := s.newInvoice(sess)
	i.earlier = true
	i.name = "FV/1"
	s.sessions[ref] = sess

	return sess
}

// newInvoice makes the next invoice of sess. The first one has the ids the
// server was made with.
func (s *Server) newInvoice(sess *session) *invoice {
	i := &invoice{session: sess, code: s.finalCode()}
	if s.posted == 0 {
		i.ref, i.number = s.InvoiceRef, s.KsefNumber
	} else {
		i.ref, i.number = reference("20260301", "IN"), ksefNumber("20260301")
	}

	s.posted++
	sess.invoices = append(sess.invoices, i)

	return i
}

// finalCode is the status an invoice ends with.
func (s *Server) finalCode() int {
	if c := s.StatusCode.Load(); c != 0 {
		return int(c)
	}

	return s.invoiceCode
}

// verdict is the status KSeF ends up giving i: a duplicate of an accepted
// invoice is not accepted itself.
func (s *Server) verdict(i *invoice) int {
	if i.code != 200 || i.original == nil {
		return i.code
	}

	return 440
}

// status is the status object KSeF gives i with this code. A duplicate names
// the original, unless a fault takes the names out.
func (s *Server) status(i *invoice, code int) statusInfo {
	st := statusInfo{Code: code, Description: "desc"}
	if code != 440 || s.DupNoOriginal {
		return st
	}

	number, session := s.OriginalKsefNumber, s.OriginalSession
	if i.original != nil {
		number, session = i.original.number, i.original.session.ref
	}
	if s.Escapes {
		number, session = escaped(number), escaped(session)
	}

	st.Extensions = map[string]string{
		"originalKsefNumber":             number,
		"originalSessionReferenceNumber": session,
	}
	if s.DupNoSession {
		delete(st.Extensions, "originalSessionReferenceNumber")
	}

	return st
}

// ksefNumberOf is what the status of i says its KSeF number is: null until it
// is accepted.
func (s *Server) ksefNumberOf(i *invoice, code int) any {
	if code != 200 {
		return nil
	}
	if s.Escapes {
		return escaped(i.number)
	}

	return i.number
}

// hashOf is the hash its receipt names. An invoice from before the test
// has the hash the test set.
func (s *Server) hashOf(i *invoice) string {
	if i.earlier {
		return s.SentHash
	}

	return i.hash
}

// receiptFor says whether i has a receipt: KSeF gives one for an accepted
// invoice, whether or not anyone has read its status.
func (s *Server) receiptFor(i *invoice) bool {
	return s.verdict(i) == 200
}

// facts reads what the duplicate check of KSeF goes by: the seller, the type and
// the number of the invoice. The number alone comes back as the name.
func facts(invoice []byte) (key, number string) {
	var f struct {
		Seller string `xml:"Podmiot1>DaneIdentyfikacyjne>NIP"`
		Kind   string `xml:"Fa>RodzajFaktury"`
		Number string `xml:"Fa>P_2"`
	}
	_ = xml.Unmarshal(invoice, &f) // an invoice the schema would refuse still has a key

	return strings.Join([]string{f.Seller, f.Kind, f.Number}, "|"), f.Number
}

// session serves a send: open the session, post the invoice, close, the
// invoice's status, the receipts and what `ksef status` reads about the
// session. invoiceCode is the status the sent invoice ends with, after one poll
// that says it is in progress.
func (rt *router) session(invoiceCode int) {
	rt.s.invoiceCode = invoiceCode

	rt.on("POST /sessions/online", accessToken, rt.openSession)
	rt.on("POST /sessions/online/{session}/invoices", accessToken, rt.sendInvoice)
	rt.on("POST /sessions/online/{session}/close", accessToken, rt.closeSession)

	rt.invoiceStatus()
	rt.receipts()
	rt.sessionStatus()
}

// openSession opens a session with the symmetric key the client wrapped.
func (rt *router) openSession(w http.ResponseWriter, r *http.Request) {
	t, s := rt.t, rt.s

	var req struct {
		FormCode   struct{ SystemCode, SchemaVersion, Value string }
		Encryption struct{ EncryptedSymmetricKey, InitializationVector, PublicKeyID string }
	}

	body, ok := s.body(t, w, r, "open session", openSessionShape)
	if !ok {
		return
	}

	if err := json.Unmarshal(body, &req); err != nil {
		t.Errorf("open session body: %v", err)
	}
	if s.RefusesKeys || req.Encryption.PublicKeyID != s.SessionKeyID {
		unknownKey(w)
		return
	}
	if req.FormCode.SystemCode != "FA (3)" || req.FormCode.SchemaVersion != "1-0E" ||
		req.FormCode.Value != "FA" {
		t.Errorf("open session request: %+v", req)
	}

	wrapped, _ := base64.StdEncoding.DecodeString(req.Encryption.EncryptedSymmetricKey)
	key, err := rsa.DecryptOAEP(sha256.New(), nil, rt.key, wrapped, nil)
	if err != nil {
		t.Errorf("encryptedSymmetricKey: %v", err)
	}
	iv, _ := base64.StdEncoding.DecodeString(req.Encryption.InitializationVector)

	s.state.Lock()
	defer s.state.Unlock()

	ref := s.Session
	if s.sessions[ref] != nil {
		ref = reference("20260301", "SO")
	}
	s.sessions[ref] = &session{ref: ref, key: key, iv: iv, hashes: map[string]bool{}}

	reply(w, 201, map[string]string{"referenceNumber": ref})
}

// sendInvoice takes an invoice into an open session. KSeF refuses a session
// that is closed or unknown, and the same file a second time in one session.
func (rt *router) sendInvoice(w http.ResponseWriter, r *http.Request) {
	t, s := rt.t, rt.s

	body, ok := s.body(t, w, r, "send invoice", sendInvoiceShape)
	if !ok {
		return
	}

	if s.DropsSend {
		hangUp(w)
		return
	}
	if s.SendCode != 0 {
		w.WriteHeader(s.SendCode)
		return
	}

	var req struct {
		InvoiceHash, EncryptedInvoiceHash, EncryptedInvoiceContent string
		InvoiceSize, EncryptedInvoiceSize                          int
	}

	if err := json.Unmarshal(body, &req); err != nil {
		t.Errorf("send invoice body: %v", err)
	}

	s.state.Lock()
	defer s.state.Unlock()

	sess := s.find(r.PathValue("session"))
	switch {
	case sess == nil:
		refuseSession(w, r.PathValue("session"))
		return
	case sess.closed:
		refuseSessionState(w, "Status sesji 170 uniemożliwia wysyłkę faktur.")
		return
	case sess.hashes[req.InvoiceHash]:
		refuseSessionState(w, "Faktura o tym skrócie jest już w sesji.")
		return
	}

	ct, _ := base64.StdEncoding.DecodeString(req.EncryptedInvoiceContent)
	plain, err := aesDecrypt(sess.key, sess.iv, ct)
	if err != nil || s.Invoice != "" && string(plain) != s.Invoice ||
		sha256B64(plain) != req.InvoiceHash || len(plain) != req.InvoiceSize ||
		sha256B64(ct) != req.EncryptedInvoiceHash || len(ct) != req.EncryptedInvoiceSize {
		t.Errorf("invoice content, hashes or sizes are off (decrypt err %v)", err)
		refuse(w, 21405, "Błąd walidacji danych wejściowych.")

		return
	}

	i := s.newInvoice(sess)
	key, name := facts(plain)
	i.name, i.hash = name, req.InvoiceHash
	sess.hashes[req.InvoiceHash] = true

	if i.original = s.accepted[key]; i.original == nil && i.code == 200 {
		s.accepted[key] = i
	}

	s.SentHash = req.InvoiceHash
	reply(w, 202, map[string]string{"referenceNumber": i.ref})
}

// closeSession closes a session; KSeF refuses to close one twice.
func (rt *router) closeSession(w http.ResponseWriter, r *http.Request) {
	s := rt.s

	if _, ok := s.body(rt.t, w, r, "close", nil); !ok {
		return
	}
	if s.CloseFails {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	s.state.Lock()
	defer s.state.Unlock()

	sess := s.find(r.PathValue("session"))
	switch {
	case sess == nil:
		refuseSession(w, r.PathValue("session"))
	case sess.closed:
		refuseSessionState(w, "Status sesji 170 uniemożliwia zamknięcie.")
	default:
		sess.closed = true
		w.WriteHeader(http.StatusNoContent)
	}
}

// invoiceOf finds the invoice the path of r names. It answers the refusal and
// returns nil when there is none.
func (s *Server) invoiceOf(w http.ResponseWriter, r *http.Request) *invoice {
	sess := s.find(r.PathValue("session"))
	if sess == nil {
		refuseSession(w, r.PathValue("session"))
		return nil
	}

	for _, i := range sess.invoices {
		if i.ref == r.PathValue("ref") || r.PathValue("number") != "" && i.number == r.PathValue("number") {
			return i
		}
	}

	w.WriteHeader(http.StatusNotFound)

	return nil
}

// invoiceStatus serves the status of an invoice of a session.
func (rt *router) invoiceStatus() {
	s := rt.s

	rt.on("GET /sessions/{session}/invoices/{ref}", accessToken, func(w http.ResponseWriter, r *http.Request) {
		s.StatusPolls.Add(1)
		if s.StatusFailures.Load() > 0 {
			s.StatusFailures.Add(-1)
			w.WriteHeader(http.StatusBadGateway)
			return
		}

		s.state.Lock()
		defer s.state.Unlock()

		i := s.invoiceOf(w, r)
		if i == nil {
			return
		}

		code := s.verdict(i)
		if i.polls++; i.polls == 1 && !i.earlier {
			code = 100
		}

		reply(w, 200, map[string]any{"ksefNumber": s.ksefNumberOf(i, code), "status": s.status(i, code)})
	})
}

// receipts serves the receipt of an invoice by its reference in the session and
// by its KSeF number. KSeF has one only for an accepted invoice.
func (rt *router) receipts() {
	s := rt.s

	rt.on("GET /sessions/{session}/invoices/{ref}/upo", accessToken, func(w http.ResponseWriter, r *http.Request) {
		s.state.Lock()
		defer s.state.Unlock()

		i := s.invoiceOf(w, r)
		switch {
		case i == nil:
		case s.UPOFails || !s.receiptFor(i):
			w.WriteHeader(http.StatusNotFound)
		case s.UPOBody != nil:
			_, _ = w.Write([]byte(*s.UPOBody))
		default:
			_, _ = w.Write([]byte(Receipt(i.number, s.hashOf(i))))
		}
	})

	rt.on("GET /sessions/{session}/invoices/ksef/{number}/upo", accessToken, func(w http.ResponseWriter, r *http.Request) {
		s.state.Lock()
		defer s.state.Unlock()

		if s.UPOFails {
			w.WriteHeader(http.StatusNotFound)
			return
		}

		if r.PathValue("session") == s.OriginalSession && r.PathValue("number") == s.OriginalKsefNumber {
			if s.OriginalUPO != nil {
				_, _ = w.Write([]byte(*s.OriginalUPO))
				return
			}

			_, _ = w.Write([]byte(Receipt(s.OriginalKsefNumber, s.OriginalHash)))

			return
		}

		i := s.invoiceOf(w, r)
		switch {
		case i == nil:
		case !s.receiptFor(i):
			w.WriteHeader(http.StatusNotFound)
		default:
			_, _ = w.Write([]byte(Receipt(i.number, s.hashOf(i))))
		}
	})
}

// sessionStatus serves what `ksef status` reads: the session's invoices, or the
// session itself.
func (rt *router) sessionStatus() {
	t, s := rt.t, rt.s

	rt.on("GET /sessions/{session}/invoices", accessToken, func(w http.ResponseWriter, r *http.Request) {
		if !query(t, w, r, "session invoices", sessionInvoicesQuery) {
			return
		}

		s.state.Lock()
		defer s.state.Unlock()

		sess := s.find(r.PathValue("session"))
		if sess == nil {
			refuseSession(w, r.PathValue("session"))
			return
		}

		invoices := []invoiceState{}
		for _, i := range sess.invoices {
			if s.SessionEmpty {
				break
			}

			code := s.verdict(i)
			state := invoiceState{ReferenceNumber: i.ref, InvoiceNumber: i.name,
				KsefNumber: s.ksefNumberOf(i, code), Status: s.status(i, code)}
			if s.Escapes {
				state.InvoiceNumber = "FV\x1b[31m/1"
			}

			invoices = append(invoices, state)
		}

		reply(w, 200, map[string]any{"invoices": invoices})
	})

	rt.on("GET /sessions/{session}", accessToken, func(w http.ResponseWriter, r *http.Request) {
		s.state.Lock()
		defer s.state.Unlock()

		if s.find(r.PathValue("session")) == nil {
			refuseSession(w, r.PathValue("session"))
			return
		}

		reply(w, 200, map[string]any{"status": statusInfo{Code: 440, Description: "Sesja anulowana"}})
	})
}
