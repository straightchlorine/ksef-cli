package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api"
	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api/apitest"
)

// the namespace of the UPO schema, as an attribute
const upoNS = ` xmlns="http://upo.schematy.mf.gov.pl/KSeF/v4-3"`

func TestStatusReceiptFitsFile(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	useFake(t, c)
	session := srv.Session

	dir := t.TempDir()
	invoice := filepath.Join(dir, "faktura.xml")
	upo := filepath.Join(dir, "faktura.upo.xml")
	if err := os.WriteFile(invoice, []byte(sampleInvoice), 0o600); err != nil {
		t.Fatal(err)
	}

	// the session holds another document than the file
	srv.SentHash = api.SHA256B64([]byte("something else"))
	err := cmdStatus([]string{session, upo})
	if err == nil || !strings.Contains(err.Error(), "other content than "+invoice) {
		t.Errorf("want a refusal naming the file, got %v", err)
	}
	if _, statErr := os.Stat(upo); statErr == nil {
		t.Error("a receipt for other content was saved")
	}

	// not a receipt at all
	body := ""
	srv.UPOBody = &body
	if err := cmdStatus([]string{session, upo}); err == nil {
		t.Error("an empty answer should not be saved beside an invoice")
	}
	if _, statErr := os.Stat(upo); statErr == nil {
		t.Error("an empty answer was saved")
	}

	// the file's own receipt, and a receipt name with no invoice beside it
	srv.UPOBody = nil
	srv.SentHash = api.SHA256B64([]byte(sampleInvoice))
	if err := cmdStatus([]string{session, upo}); err != nil {
		t.Errorf("the file's own receipt: %v", err)
	}

	srv.SentHash = api.SHA256B64([]byte("something else"))
	if err := cmdStatus([]string{session, filepath.Join(dir, "other.upo.xml")}); err != nil {
		t.Errorf("no invoice file beside: %v", err)
	}
}

// A saved receipt beside the invoice marks it as sent, so an answer that is not
// a receipt for this file under this number must not be saved.
func TestSendReceiptChecked(t *testing.T) {
	own := api.SHA256B64([]byte(sampleInvoice))
	split := "<Potwierdzenie" + upoNS + ">" +
		"<Dokument><NumerKSeFDokumentu>{number}</NumerKSeFDokumentu><SkrotDokumentu>x</SkrotDokumentu></Dokument>" +
		"<Dokument><NumerKSeFDokumentu>OTHER</NumerKSeFDokumentu><SkrotDokumentu>" + own + "</SkrotDokumentu></Dokument>" +
		"</Potwierdzenie>"
	noHash := "<Potwierdzenie" + upoNS + "><Dokument><NumerKSeFDokumentu>{number}</NumerKSeFDokumentu></Dokument></Potwierdzenie>"

	cases := []struct{ name, body string }{
		{"empty", ""},
		{"web page", "<html><body>maintenance</body></html>"},
		{"other content", apitest.Receipt("{number}", api.SHA256B64([]byte("other")))},
		{"other number", apitest.Receipt("OTHER-NUMBER", own)},
		{"no hash", noHash},
		{"split over two documents", split},
	}

	for _, tc := range cases {
		c, srv := fakeKSeF(t, 200, 200)
		body := strings.ReplaceAll(tc.body, "{number}", srv.KsefNumber)
		srv.UPOBody = &body
		path := writeInvoice(t, sampleInvoice)

		var err error
		out := capturing(t, &os.Stdout, func() { err = reportPath(c, path, nil) })
		if err == nil || !strings.Contains(err.Error(), "receipt is missing") ||
			!strings.Contains(err.Error(), "ksef status "+srv.Session) {
			t.Errorf("%s: want a missing-receipt error, got %v", tc.name, err)
		}
		if !strings.Contains(out, "accepted, KSeF number "+srv.KsefNumber) {
			t.Errorf("%s: the accepted invoice is not reported:\n%s", tc.name, out)
		}

		if _, statErr := os.Stat(upoPathOf(path)); statErr == nil {
			t.Errorf("%s: the answer was saved as the receipt", tc.name)
		}
	}
}

// With no invoice file beside the receipt there is no hash to compare, but a
// body that is no receipt of the invoice's KSeF number is still not saved: the
// file would mark the invoice as sent.
func TestStatusReceiptWithNoInvoiceBeside(t *testing.T) {
	cases := []struct {
		name, body string
		saved      bool
	}{
		{"empty", "", false},
		{"web page", "<html>maintenance</html>", false},
		{"other number", apitest.Receipt("OTHER-NUMBER", api.SHA256B64([]byte(sampleInvoice))), false},
		{"its receipt", "", true},
	}

	for _, tc := range cases {
		c, srv := fakeKSeF(t, 200, 200)
		useFake(t, c)

		if !tc.saved {
			srv.UPOBody = &tc.body
		}

		upo := filepath.Join(t.TempDir(), "faktura.upo.xml")
		err := cmdStatus([]string{srv.Session, upo})
		_, statErr := os.Stat(upo)

		switch {
		case tc.saved && (err != nil || statErr != nil):
			t.Errorf("%s: want the receipt saved, got %v, %v", tc.name, err, statErr)
		case !tc.saved && (err == nil || !strings.Contains(err.Error(), "nothing was saved") || statErr == nil):
			t.Errorf("%s: want a refusal and no file, got %v, %v", tc.name, err, statErr)
		}
	}
}

func TestSendDuplicateReceiptChecked(t *testing.T) {
	own := api.SHA256B64([]byte(sampleInvoice))

	split := "<Potwierdzenie" + upoNS + ">" +
		"<Dokument><NumerKSeFDokumentu>{original}</NumerKSeFDokumentu><SkrotDokumentu>x</SkrotDokumentu></Dokument>" +
		"<Dokument><NumerKSeFDokumentu>OTHER</NumerKSeFDokumentu><SkrotDokumentu>" + own + "</SkrotDokumentu></Dokument>" +
		"</Potwierdzenie>"

	cases := []struct{ name, body string }{
		{"hash under another number", apitest.Receipt("OTHER-NUMBER", own)},
		{"number with another hash", apitest.Receipt("{original}", api.SHA256B64([]byte("other")))},
		{"split over two documents", split},
	}

	for _, tc := range cases {
		c, srv := fakeKSeF(t, 200, 440)
		body := strings.ReplaceAll(tc.body, "{original}", srv.OriginalKsefNumber)
		srv.OriginalUPO = &body
		path := writeInvoice(t, sampleInvoice)

		_, err := sendPath(c, path)
		if err == nil || !strings.Contains(err.Error(), "other content") {
			t.Errorf("%s: want an other-content error, got %v", tc.name, err)
		}

		if _, statErr := os.Stat(upoPathOf(path)); statErr == nil {
			t.Errorf("%s: the receipt was saved", tc.name)
		}
	}

	c, srv := fakeKSeF(t, 200, 440)
	both := "<Potwierdzenie" + upoNS + "><Dokument><NumerKSeFDokumentu>OTHER</NumerKSeFDokumentu>" +
		"<SkrotDokumentu>x</SkrotDokumentu></Dokument>" +
		apitest.Receipt(srv.OriginalKsefNumber, own)[len("<Potwierdzenie"+upoNS+">"):]
	srv.OriginalUPO = &both
	if res, err := sendPath(c, writeInvoice(t, sampleInvoice)); err != nil || res.UPOPath == "" {
		t.Errorf("a document with both should do, got %v, %v", res, err)
	}
}
