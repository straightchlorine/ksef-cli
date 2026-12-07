package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api"
	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api/apitest"
	"codeberg.org/piotrkrzysztof/ksef-cli/internal/fa3"
)

// The receipt lies beside the invoice and the verify link has the seller, the
// date and the hash in the form KSeF documents.
func TestSendSavesTheReceiptAndBuildsTheVerifyURL(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	path := writeInvoice(t, sampleInvoice)

	res, err := sendPath(c, path)
	if err != nil {
		t.Fatal(err)
	}
	if res.KsefNumber != srv.KsefNumber {
		t.Errorf("KSeF number %q", res.KsefNumber)
	}
	if upo, _ := os.ReadFile(res.UPOPath); string(upo) != apitest.Receipt(srv.KsefNumber, api.SHA256B64([]byte(sampleInvoice))) ||
		res.UPOPath != strings.TrimSuffix(path, ".xml")+".upo.xml" {
		t.Errorf("UPO %q at %q", upo, res.UPOPath)
	}

	// seller NIP, P_1 as DD-MM-YYYY, then the unpadded base64url SHA-256
	hash := strings.NewReplacer("+", "-", "/", "_", "=", "").Replace(api.SHA256B64([]byte(sampleInvoice)))
	if want := "https://qr-test.ksef.mf.gov.pl/invoice/1234567890/01-02-2026/" + hash; res.VerifyURL != want {
		t.Errorf("verify URL %q, want %q", res.VerifyURL, want)
	}
}

// A duplicate that names no original session cannot be turned into a receipt:
// it is an error that says the invoice must not be sent again and how to look.
func TestSendUnnamedDuplicateIsNotSentAgain(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 440)
	srv.DupNoSession = true
	path := writeInvoice(t, sampleInvoice)

	_, err := sendPath(c, path)
	if err == nil || !strings.Contains(err.Error(), srv.OriginalKsefNumber) ||
		!strings.Contains(err.Error(), "must not be sent again") ||
		!strings.Contains(err.Error(), "ksef status "+srv.Session) {
		t.Errorf("want a duplicate error naming the original invoice, got %v", err)
	}

	if _, statErr := os.Stat(strings.TrimSuffix(path, ".xml") + ".upo.xml"); statErr == nil {
		t.Error("a rejected invoice must not leave a UPO file behind")
	}
}

// Once the invoice is with KSeF, trouble reading its status must never look
// like a failed send.
func TestSendStatusTrouble(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	srv.StatusFailures.Store(3)

	res, err := sendPath(c, writeInvoice(t, sampleInvoice))
	if err != nil || res.KsefNumber != srv.KsefNumber {
		t.Errorf("a few failed status calls should be ridden out, got %v", err)
	}

	srv.StatusFailures.Store(100)
	path := writeInvoice(t, sampleInvoice)

	_, err = sendPath(c, path)

	var noVerdict *api.NoVerdictError
	if !errors.As(err, &noVerdict) || !strings.Contains(err.Error(), "wait a while, then check with: ksef status "+noVerdict.Session) ||
		!strings.Contains(err.Error(), "do not resend until it has a verdict") {
		t.Errorf("want advice to wait and check the session, and not to resend, got %v", err)
	}
}

// An invoice KSeF accepted whose receipt cannot be fetched is reported, and the
// error says how to get the receipt later, or that sending the file again does.
func TestSendUPOUnavailable(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	srv.UPOFails = true
	path := writeInvoice(t, sampleInvoice)
	upo := strings.TrimSuffix(path, ".xml") + ".upo.xml"

	var err error
	out := capturing(t, &os.Stdout, func() { err = reportPath(c, path, summarise) })
	want := "ksef status " + srv.Session + " " + upo
	if err == nil || !strings.Contains(err.Error(), "receipt is missing") ||
		!strings.Contains(err.Error(), "fetch the receipt later with: "+want) ||
		!strings.Contains(err.Error(), "send the same file again: KSeF answers it as a duplicate") {
		t.Errorf("want a missing-receipt error with %q, got %v", want, err)
	}

	if !strings.Contains(out, "accepted, KSeF number "+srv.KsefNumber) ||
		!strings.Contains(out, "session: "+srv.Session) ||
		!strings.Contains(out, "verify:") {
		t.Errorf("the accepted invoice is not reported:\n%s", out)
	}

	if _, statErr := os.Stat(upo); statErr == nil {
		t.Error("no UPO file should be written")
	}

	// a second invoice, since KSeF takes the same seller, type and number only once
	srv.Invoice = ""
	other := strings.Replace(sampleInvoice, "<Fa>", "<Fa><P_2>FV/2</P_2>", 1)

	res, err := sendPath(c, writeInvoice(t, other))
	if res == nil || res.KsefNumber == "" || res.KsefNumber == srv.KsefNumber || res.UPOPath != "" ||
		err == nil {
		t.Errorf("got %+v, %v", res, err)
	}
}

func TestSendDuplicate(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 440)
	path := writeInvoice(t, sampleInvoice)
	upo := strings.TrimSuffix(path, ".xml") + ".upo.xml"

	var err error
	out := capturing(t, &os.Stdout, func() { err = reportPath(c, path, nil) })
	if err != nil {
		t.Fatal(err)
	}

	got, _ := os.ReadFile(upo)
	if !strings.Contains(string(got), srv.OriginalHash) {
		t.Errorf("the original's receipt was not saved: %q", got)
	}
	if !strings.Contains(out, "already in KSeF as "+srv.OriginalKsefNumber+" "+
		"(sent in session "+srv.OriginalSession+")") ||
		!strings.Contains(out, "UPO:") || !strings.Contains(out, "verify:") ||
		strings.Contains(out, "accepted") {
		t.Errorf("unexpected report:\n%s", out)
	}
}

func TestSendDuplicateOtherContent(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 440)
	srv.OriginalHash = api.SHA256B64([]byte("something else"))
	path := writeInvoice(t, sampleInvoice)

	_, err := sendPath(c, path)
	if err == nil || !strings.Contains(err.Error(), srv.OriginalKsefNumber) ||
		!strings.Contains(err.Error(), "other content") ||
		!strings.Contains(err.Error(), "nothing was sent") ||
		!strings.Contains(err.Error(), "ksef pull "+srv.OriginalKsefNumber) {
		t.Errorf("want an other-content error, got %v", err)
	}

	if _, statErr := os.Stat(strings.TrimSuffix(path, ".xml") + ".upo.xml"); statErr == nil {
		t.Error("a receipt for other content must not be saved")
	}
}

func TestSendDuplicateNoReceipt(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 440)
	srv.UPOFails = true
	path := writeInvoice(t, sampleInvoice)
	upo := strings.TrimSuffix(path, ".xml") + ".upo.xml"

	_, err := sendPath(c, path)
	want := "ksef status " + srv.OriginalSession + " " + upo
	if err == nil || !strings.Contains(err.Error(), "KSeF holds an invoice with this number as "+
		srv.OriginalKsefNumber+" (session "+srv.OriginalSession+")") ||
		!strings.Contains(err.Error(), "not confirmed that it is this file") ||
		!strings.Contains(err.Error(), want) {
		t.Errorf("want an error with %q, got %v", want, err)
	}

	if _, statErr := os.Stat(upo); statErr == nil {
		t.Error("no UPO file should be written")
	}
}

// KSeF holds the duplicate's original, but the receipt cannot be written: the
// outcome is still printed, then the error.
func TestSendDuplicateReceiptNotSaved(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes to a directory that has no write permission")
	}

	c, srv := fakeKSeF(t, 200, 440)
	path := writeInvoice(t, sampleInvoice)
	dir := filepath.Dir(path)

	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) }) // so the directory can be removed

	var err error
	out := capturing(t, &os.Stdout, func() { err = reportPath(c, path, nil) })

	want := "ksef status " + srv.OriginalSession + " " + upoPathOf(path)
	if err == nil || !strings.Contains(err.Error(), "receipt is missing") ||
		!strings.Contains(err.Error(), want) {
		t.Errorf("want a missing-receipt error with %q, got %v", want, err)
	}

	if !strings.Contains(out, "already in KSeF as "+srv.OriginalKsefNumber+
		" (sent in session "+srv.OriginalSession+")") || !strings.Contains(out, "verify:") {
		t.Errorf("the outcome is not reported:\n%s", out)
	}
}

// A 5xx on the invoice request can come after KSeF took the invoice; a 4xx is
// a refusal.
func TestSendGatewayError(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	srv.SendCode = 502
	_, err := sendPath(c, writeInvoice(t, sampleInvoice))
	if err == nil || !strings.Contains(err.Error(), "may have reached KSeF") ||
		!strings.Contains(err.Error(), "ksef status "+srv.Session) {
		t.Errorf("want a may-have-arrived error naming the session, got %v", err)
	}

	srv.SendCode = 400
	_, err = sendPath(c, writeInvoice(t, sampleInvoice))
	if err == nil || strings.Contains(err.Error(), "may have reached KSeF") {
		t.Errorf("a 400 is a refusal, got %v", err)
	}
}

func TestCheckIssueDate(t *testing.T) {
	head := func(date string) *fa3.Head { return &fa3.Head{IssueDate: date} }

	// 23:30 UTC on 1 December is already 2 December in Poland
	now := time.Date(2026, 12, 1, 23, 30, 0, 0, time.UTC)

	cases := []struct{ date, warning, err string }{
		{"2026-12-02", "", ""},
		{"2026-12-03", "", "dated 2026-12-03, after today, 2026-12-02"},
		{"2026-12-01", "dated 2026-12-01 and sent 2026-12-02: KSeF will record it as Offline", ""},
		{"2026-12-01", "art. 106nda ust. 2 of the VAT act", ""},
		{"2026-12", "", "P_1"},
	}

	for _, tc := range cases {
		warning, warned, err := checkIssueDate(head(tc.date), now)
		if warned != (tc.warning != "") {
			t.Errorf("%s: warned %v for warning %q", tc.date, warned, warning)
		}
		if !isASCII(warning) {
			t.Errorf("%s: warning %q is not ASCII", tc.date, warning)
		}
		if !strings.Contains(warning, tc.warning) || (tc.warning == "" && warning != "") {
			t.Errorf("%s: warning %q, want %q", tc.date, warning, tc.warning)
		}
		if tc.err == "" && err != nil || tc.err != "" && (err == nil || !strings.Contains(err.Error(), tc.err)) {
			t.Errorf("%s: error %v, want %q", tc.date, err, tc.err)
		}
	}
}

func TestCmdSendDate(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	useFake(t, c)
	srv.Invoice = ""

	future := writeInvoice(t, strings.Replace(sampleInvoice, "2026-02-01", "2999-01-01", 1))
	if err := cmdSend([]string{future}); err == nil || !strings.Contains(err.Error(), "after today") {
		t.Errorf("an invoice dated in the future should be refused, got %v", err)
	}
	if _, err := os.Stat(upoPathOf(future)); err == nil {
		t.Error("a refused invoice was sent")
	}

	past := writeInvoice(t, sampleInvoice)

	var err error
	warned := capturing(t, &os.Stderr, func() {
		capturing(t, &os.Stdout, func() { err = cmdSend([]string{past}) })
	})
	if err != nil || !strings.Contains(warned, "[ WARN ] the invoice is dated 2026-02-01") ||
		!strings.Contains(warned, "Offline") {
		t.Errorf("err %v, stderr %q", err, warned)
	}

	if _, err := os.Stat(upoPathOf(past)); err != nil {
		t.Errorf("the invoice dated in the past was not sent: %v", err)
	}
}

// An answer without a status is not a verdict on the invoice.
func TestSendStatusEmpty(t *testing.T) {
	c, _ := fakeKSeF(t, 200, 0)
	_, err := sendPath(c, writeInvoice(t, sampleInvoice))
	if err == nil || !strings.Contains(err.Error(), "do not resend") {
		t.Errorf("want a do-not-resend error, got %v", err)
	}
}

// No answer to the invoice request: it may or may not have arrived.
func TestSendDropped(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	srv.DropsSend = true
	_, err := sendPath(c, writeInvoice(t, sampleInvoice))
	if err == nil || !strings.Contains(err.Error(), "may have reached KSeF") {
		t.Errorf("want a may-have-arrived error, got %v", err)
	}
}

func TestSendNotAnInvoice(t *testing.T) {
	cases := []string{"not xml", "<Faktura/>", `<a><b>1</b></a>`}

	for _, content := range cases {
		if _, err := readInvoice(writeInvoice(t, content)); err == nil {
			t.Errorf("%q should be refused", content)
		}
	}
}

// KSeF can replace the key that wraps the invoice's symmetric key while the
// client holds a cached copy of the key list.
func TestSendRotatedKey(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	path := writeInvoice(t, sampleInvoice)
	if _, _, err := c.PublicKeyFor("SymmetricKeyEncryption"); err != nil {
		t.Fatal(err)
	}

	srv.SessionKeyID = apitest.KeyID()
	if res, err := sendPath(c, path); err != nil || res.KsefNumber != srv.KsefNumber {
		t.Fatalf("a rotated key should be ridden out, got %v, %v", res, err)
	}
	if n := srv.KeyFetches.Load(); n != 2 {
		t.Errorf("the list was fetched %d times, want 2: once cached, once after the refusal", n)
	}
}

func TestSendNumbersAreCleaned(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	srv.Escapes = true
	path := writeInvoice(t, sampleInvoice)

	var err error
	out := capturing(t, &os.Stdout, func() { err = reportPath(c, path, summarise) })
	if err != nil || !strings.Contains(out, "accepted, KSeF number "+srv.KsefNumber) ||
		strings.Contains(out, "\x1b") {
		t.Errorf("err %v, stdout %q", err, out)
	}

	// the same invoice again is a duplicate of the first, which the status names with escapes
	res, err := sendPath(c, writeInvoice(t, sampleInvoice))
	if err != nil || !res.Already || res.KsefNumber != srv.KsefNumber || res.Session != srv.Session {
		t.Errorf("want the original named without its escapes, got %+v, %v", res, err)
	}
}

// A file that has its receipt is refused before anything is printed or asked
// of KSeF, whatever its date: stdout stays empty and the server sees no key
// fetch, login poll or invoice.
func TestCmdSendRefusesAFileThatHasItsReceipt(t *testing.T) {
	cases := []struct{ name, date string }{
		{"future", "2999-01-01"},
		{"past", "2026-02-01"},
	}

	for _, tc := range cases {
		c, srv := fakeKSeF(t, 200, 200)
		useFake(t, c)

		path := writeInvoice(t, strings.Replace(sampleInvoice, "2026-02-01", tc.date, 1))
		if err := os.WriteFile(upoPathOf(path), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}

		var err error
		var out string
		warned := capturing(t, &os.Stderr, func() {
			out = capturing(t, &os.Stdout, func() { err = cmdSend([]string{path}) })
		})

		if err == nil || !strings.Contains(err.Error(), "looks already sent") {
			t.Errorf("%s: want the already-sent error, got %v", tc.name, err)
		}
		if out != "" || warned != "" {
			t.Errorf("%s: stdout %q, stderr %q, want nothing", tc.name, out, warned)
		}
		if srv.SentHash != "" || srv.KeyFetches.Load() != 0 || srv.Rev2Polls.Load() != 0 {
			t.Errorf("%s: KSeF was asked: sent %q, key fetches %d", tc.name, srv.SentHash, srv.KeyFetches.Load())
		}
	}
}

func TestSendClientNIP(t *testing.T) {
	head := &fa3.Head{SellerNIP: "1234567890"}

	cases := []struct {
		name string
		conn Connection
		want string
	}{
		{"configured", Connection{NIP: "5555555555"}, "5555555555"},
		{"the seller", Connection{}, "1234567890"},
	}

	for _, tc := range cases {
		if got := sendClient(tc.conn, head).NIP; got != tc.want {
			t.Errorf("%s: NIP %q, want %q", tc.name, got, tc.want)
		}
	}
}

// KSeF refuses an invoice whose seller is not the NIP the client logs in as, so
// the refusal comes before any request.
func TestCmdSendRefusesAnotherSellersInvoice(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	useFake(t, c)
	srv.Invoice = ""
	path := writeInvoice(t, strings.Replace(sampleInvoice, "<NIP>1234567890</NIP>", "<NIP>5555555555</NIP>", 1))

	var err error
	out := capturing(t, &os.Stdout, func() { err = cmdSend([]string{path}) })

	want := "the invoice's seller NIP 5555555555 is not the NIP of the config, 1234567890; KSeF would refuse it"
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("want %q, got %v", want, err)
	}
	if out != "" || srv.KeyFetches.Load() != 0 || srv.Rev2Polls.Load() != 0 {
		t.Errorf("stdout %q, key fetches %d: KSeF was asked", out, srv.KeyFetches.Load())
	}
}

// convert --send asks its question first and sends through promptAndSend; the
// send itself still refuses another seller's invoice before any request.
func TestPromptAndSendRefusesAnotherSellersInvoice(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	useFake(t, c)
	srv.Invoice = ""
	path := writeInvoice(t, strings.Replace(sampleInvoice, "<NIP>1234567890</NIP>", "<NIP>5555555555</NIP>", 1))

	f, err := readInvoice(path)
	if err != nil {
		t.Fatal(err)
	}

	withStdin(t, "y\n")
	cfg := &Config{Connection: Connection{Env: "test", NIP: c.NIP, Token: c.Token, CacheDir: c.CacheDir}}

	var sendErr error
	capturing(t, &os.Stdout, func() { sendErr = promptAndSend(cfg, f) })

	if sendErr == nil || !strings.Contains(sendErr.Error(), "seller NIP 5555555555") ||
		srv.KeyFetches.Load() != 0 || srv.SentHash != "" {
		t.Errorf("err %v, key fetches %d, sent %q", sendErr, srv.KeyFetches.Load(), srv.SentHash)
	}
}

func TestCmdSendNIPFromInvoice(t *testing.T) {
	c, _ := fakeKSeF(t, 200, 200)
	c.NIP = ""
	useFake(t, c)
	path := writeInvoice(t, sampleInvoice)

	var err error
	capturing(t, &os.Stderr, func() {
		capturing(t, &os.Stdout, func() { err = cmdSend([]string{path}) })
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(upoPathOf(path)); err != nil {
		t.Errorf("the invoice was not sent: %v", err)
	}
}

func TestSendSendsWhatWasRead(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	path := writeInvoice(t, sampleInvoice)

	f, err := readInvoice(path)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte("<Faktura>another</Faktura>"), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := sendFile(c, f)
	if err != nil {
		t.Fatal(err)
	}
	if srv.SentHash != api.SHA256B64([]byte(sampleInvoice)) || res.KsefNumber != srv.KsefNumber {
		t.Errorf("the server took hash %q, result %+v", srv.SentHash, res)
	}
}

func TestCmdSendThenAgain(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	useFake(t, c)
	path := writeInvoice(t, sampleInvoice)

	out := capturing(t, &os.Stdout, func() {
		if err := cmdSend([]string{path}); err != nil {
			t.Error(err)
		}
	})

	if strings.Count(out, "Sending") != 1 || srv.SentHash != api.SHA256B64([]byte(sampleInvoice)) {
		t.Errorf("sent hash %q, output:\n%s", srv.SentHash, out)
	}

	if err := cmdSend([]string{path}); err == nil || !strings.Contains(err.Error(), "already sent") {
		t.Errorf("a second send: %v", err)
	}
}

func TestPromptAndSendRefusesNewReceipt(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	useFake(t, c)
	path := writeInvoice(t, sampleInvoice)
	f, err := readInvoice(path)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(upoPathOf(path), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	withStdin(t, "y\n")
	cfg := &Config{Connection: Connection{Env: "test", NIP: c.NIP, Token: c.Token, CacheDir: c.CacheDir}}

	var sendErr error
	out := capturing(t, &os.Stdout, func() { sendErr = promptAndSend(cfg, f) })
	if sendErr == nil || !strings.Contains(sendErr.Error(), "already sent") || srv.SentHash != "" ||
		strings.Contains(out, "Sending") {
		t.Errorf("err %v, sent %q, output %q", sendErr, srv.SentHash, out)
	}
}
