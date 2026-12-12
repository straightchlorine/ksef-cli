package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/fa3"
)

const correctedKsefNumber = "1234563218-20260531-ABCDEF123456-AB"

// writeOriginal writes an exempt invoice in euros to a German business, as
// edit leaves it, and returns its path.
func writeOriginal(t *testing.T, path string, edit func(*fa3.Invoice)) string {
	t.Helper()

	inv := &fa3.Invoice{
		Number: "FV/2026/05", Currency: "EUR", Issued: "2026-05-31", SaleDate: "2026-05-31",
		Rate: "4.25", PlaceOfIssue: "Kraków",
		Seller: fa3.Party{Name: "Jan Kowalski", Addr1: "Prosta 1", Addr2: "00-001 Warszawa",
			NIP: sampleSellerNIP},
		Buyer: fa3.Party{Name: "Beispiel GmbH", Addr1: "Str. 1", Addr2: "10115 Berlin",
			Country: "DE", VAT: "DE123456789"},
		Lines: []fa3.Line{{Name: "Usługa", Unit: "m-c", Quantity: 1, UnitPrice: 1500}},
	}

	if edit != nil {
		edit(inv)
	}
	if err := inv.Normalise(); err != nil {
		t.Fatal(err)
	}

	out, err := inv.Render(testNow)
	if err != nil {
		t.Fatal(err)
	}

	writeFile(t, path, out)

	return path
}

// schemaProblems is what xmllint says of the invoice against the official FA(3)
// schema, empty when it validates. The test is skipped without xmllint.
func schemaProblems(t *testing.T, invoice []byte) string {
	t.Helper()

	if _, err := exec.LookPath("xmllint"); err != nil {
		t.Skip("xmllint not installed; schema not checked")
	}

	schema := filepath.Join("..", "..", "internal", "fa3", "testdata", "fa3", "schemat_FA(3)_v1-0E.xsd")
	file := filepath.Join(t.TempDir(), "invoice.xml")
	writeFile(t, file, invoice)

	b, err := exec.Command("xmllint", "--noout", "--nonet", "--schema", schema, file).CombinedOutput()
	if err != nil {
		return string(b)
	}

	return ""
}

// exemptOriginal is the original in dir, the buyer named by its EU VAT number.
func exemptOriginal(t *testing.T, dir string) string {
	t.Helper()

	return writeOriginal(t, filepath.Join(dir, "original.xml"), nil)
}

// byRegisterNumber names the buyer by its commercial-register number instead of an EU VAT number.
func byRegisterNumber(inv *fa3.Invoice) {
	inv.Buyer.VAT, inv.Buyer.OtherID = "", "HRB 12345"
}

// correct runs ksef correct, with the clock at 14 December 2026 in Poland, and
// returns what it wrote on both streams and its exit code.
func correct(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	clockAt(t, time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC))

	return execOut(t, append([]string{"correct"}, args...)...)
}

// ksef correct writes the correcting invoice, says on stderr what it corrects
// and what changes, and points at ksef send. It reads no config and makes no
// request: there is no config here, and no server.
func TestCorrectWritesTheCorrection(t *testing.T) {
	dir := t.TempDir()
	original, out := exemptOriginal(t, dir), filepath.Join(dir, "kor.xml")

	stdout, stderr, code := correct(t, original, correctedKsefNumber, out)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}

	got, _ := os.ReadFile(out)
	for _, want := range []string{
		"<RodzajFaktury>KOR</RodzajFaktury>", "<P_2>FV/2026/05-KOR</P_2>", "<P_1>2026-12-14</P_1>",
		"<NrFaKorygowanej>FV/2026/05</NrFaKorygowanej>",
		"<NrKSeFFaKorygowanej>" + correctedKsefNumber + "</NrKSeFFaKorygowanej>",
		"<P_13_7>-1500.00</P_13_7>", "<P_13_9>1500.00</P_13_9>", "<P_15>0.00</P_15>",
		"<PrzyczynaKorekty>Korekta oznaczenia: usługa świadczona poza terytorium kraju " +
			"(art. 28b), odwrotne obciążenie</PrzyczynaKorekty>",
	} {
		if !strings.Contains(string(got), want) {
			t.Errorf("the correction lacks %s:\n%s", want, got)
		}
	}

	if problems := schemaProblems(t, got); problems != "" {
		t.Errorf("the correction does not validate:\n%s", problems)
	}

	for _, want := range []string{"FV/2026/05", correctedKsefNumber, "FV/2026/05-KOR",
		"P_19N: no exempt supply", "dated in the period of the original invoice, 2026-05-31 (TypKorekty 1)",
		"Review it, then: ksef send " + out} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, stderr)
		}
	}
	if !strings.Contains(stdout, "wrote "+out) {
		t.Errorf("stdout: %q", stdout)
	}
}

// The options set the number, the date and the reason; --buyer-vat names the
// buyer; a date before today is a warning that KSeF will take it as Offline.
func TestCorrectOptions(t *testing.T) {
	dir := t.TempDir()
	original := writeOriginal(t, filepath.Join(dir, "original.xml"), byRegisterNumber)
	out := filepath.Join(dir, "kor.xml")

	_, stderr, code := correct(t, "--number", "KOR/1", "--date", "2026-12-10", "--reason", "powód",
		"--buyer-vat", "de 123456789", original, correctedKsefNumber, out)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}

	got, _ := os.ReadFile(out)
	for _, want := range []string{"<P_2>KOR/1</P_2>", "<P_1>2026-12-10</P_1>",
		"<PrzyczynaKorekty>powód</PrzyczynaKorekty>", "<NrVatUE>123456789</NrVatUE>",
		"<NrID>HRB 12345</NrID>"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("the correction lacks %s:\n%s", want, got)
		}
	}
	if problems := schemaProblems(t, got); problems != "" {
		t.Errorf("the correction does not validate:\n%s", problems)
	}
	if !strings.Contains(stderr, "id HRB 12345 to EU VAT DE123456789") {
		t.Errorf("the change of the buyer id is not said:\n%s", stderr)
	}
	if !strings.Contains(stderr, "Offline") {
		t.Errorf("a date before today needs the Offline warning:\n%s", stderr)
	}

	other := filepath.Join(dir, "no-reason.xml")
	if _, stderr, code := correct(t, "--reason", "", "--buyer-vat", "DE123456789", original,
		correctedKsefNumber, other); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}

	if got, _ := os.ReadFile(other); strings.Contains(string(got), "PrzyczynaKorekty") {
		t.Errorf("--reason \"\" should leave PrzyczynaKorekty out:\n%s", got)
	}
}

func TestCorrectNamesABuyerWithoutAnId(t *testing.T) {
	dir := t.TempDir()
	original := writeOriginal(t, filepath.Join(dir, "original.xml"), func(inv *fa3.Invoice) {
		inv.Buyer.VAT = ""
	})
	out := filepath.Join(dir, "kor.xml")

	_, stderr, code := correct(t, "--buyer-vat", "DE123456789", original, correctedKsefNumber, out)
	if code != 0 || !strings.Contains(stderr, "no id to EU VAT DE123456789") {
		t.Fatalf("exit %d:\n%s", code, stderr)
	}

	got := mustRead(t, out)
	if !strings.Contains(string(got), "<BrakID>1</BrakID>") {
		t.Errorf("Podmiot2K does not say that the buyer had no id:\n%s", got)
	}
	if problems := schemaProblems(t, got); problems != "" {
		t.Errorf("the correction does not validate:\n%s", problems)
	}
}

// Nothing is written for an original that cannot be corrected, a buyer the tool
// cannot name, a KSeF number that is none, or a date KSeF would reject.
func TestCorrectRefusals(t *testing.T) {
	dir := t.TempDir()
	original := exemptOriginal(t, dir)
	byID := writeOriginal(t, filepath.Join(dir, "by-id.xml"), byRegisterNumber)
	byNIP := writeOriginal(t, filepath.Join(dir, "by-nip.xml"), func(inv *fa3.Invoice) {
		inv.Buyer = fa3.Party{Name: "Nabywca", Addr1: "Długa 2", Addr2: "00-002 Warszawa",
			NIP: "5260250995"}
	})
	withPodmiot3 := writeInvoice(t, strings.Replace(string(mustRead(t, original)),
		"</Podmiot2>", "</Podmiot2><Podmiot3/>", 1))

	cases := map[string]struct {
		args []string
		code int
		want string
	}{
		"buyer named by NrID, no --buyer-vat": {
			[]string{byID, correctedKsefNumber, "out.xml"}, 2, "--buyer-vat",
		},
		"not an EU VAT number": {
			[]string{"--buyer-vat", "12345", byID, correctedKsefNumber, "out.xml"}, 2, "EU VAT number",
		},
		"--buyer-vat of another country than the address": {
			[]string{"--buyer-vat", "FR12345678901", byID, correctedKsefNumber, "out.xml"}, 2,
			"the buyer's address is in DE",
		},
		"buyer named by a NIP": {
			[]string{"--buyer-vat", "DE123456789", byNIP, correctedKsefNumber, "out.xml"}, 1,
			"a buyer NIP cannot be changed by a correction",
		},
		"an original with a Podmiot3": {
			[]string{withPodmiot3, correctedKsefNumber, "out.xml"}, 1, "Podmiot3",
		},
		"KSeF number of another seller": {
			[]string{original, "9999999999-20260531-ABCDEF123456-AB", "out.xml"}, 2,
			"is of the seller 9999999999",
		},
		"KSeF number that is none": {
			[]string{original, "1234", "out.xml"}, 1, "KSeF number",
		},
		"date after today": {
			[]string{"--date", "2026-12-15", original, correctedKsefNumber, "out.xml"}, 1,
			"after today",
		},
		"date before the original": {
			[]string{"--date", "2026-05-01", original, correctedKsefNumber, "out.xml"}, 1,
			"before the invoice it corrects",
		},
		"the original's own number": {
			[]string{"--number", "FV/2026/05", original, correctedKsefNumber, "out.xml"}, 1,
			"number of its own",
		},
		"too few arguments": {[]string{original, correctedKsefNumber}, 2, "needs ORIGINAL.xml"},
		"out is the original": {
			[]string{original, correctedKsefNumber, original}, 1, "same file as ORIGINAL.xml",
		},
		"not an invoice": {
			[]string{writeInvoice(t, "<x/>"), correctedKsefNumber, "out.xml"}, 1, "not an FA invoice",
		},
	}

	for name, tc := range cases {
		args := append([]string(nil), tc.args...)
		for i, a := range args {
			if a == "out.xml" {
				args[i] = filepath.Join(dir, "out.xml")
			}
		}

		_, stderr, code := correct(t, args...)
		if code != tc.code || !strings.Contains(stderr, tc.want) {
			t.Errorf("%s: exit %d, want %d and %q:\n%s", name, code, tc.code, tc.want, stderr)
		}
		if _, err := os.Stat(filepath.Join(dir, "out.xml")); err == nil {
			t.Fatalf("%s wrote out.xml", name)
		}
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()

	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	return b
}

func TestCorrectRefusesAnInvoiceThatIsAlreadyAnEUService(t *testing.T) {
	dir := t.TempDir()
	eu := writeOriginal(t, filepath.Join(dir, "eu.xml"), func(inv *fa3.Invoice) { inv.EUService = true })

	_, stderr, code := correct(t, eu, correctedKsefNumber, filepath.Join(dir, "second.xml"))
	if code != 1 || !strings.Contains(stderr, "nothing to correct") {
		t.Errorf("exit %d:\n%s", code, stderr)
	}
}

// An OUT.xml that differs is replaced only on --yes (or a yes on a terminal);
// one that is the same correction stays; one that was sent is never touched.
func TestCorrectNeverOverwritesSilently(t *testing.T) {
	dir := t.TempDir()
	original, out := exemptOriginal(t, dir), filepath.Join(dir, "kor.xml")
	args := []string{original, correctedKsefNumber, out}

	if _, stderr, code := correct(t, args...); code != 0 {
		t.Fatalf("first run: exit %d: %s", code, stderr)
	}

	written := mustRead(t, out)
	if stdout, _, code := correct(t, args...); code != 0 || !strings.Contains(stdout, "is kept") {
		t.Errorf("second run: exit %d, stdout %q", code, stdout)
	}

	other := append([]string{"--number", "FV/2026/05-KOR2"}, args...)
	withStdin(t, "")

	if _, stderr, code := correct(t, other...); code != 2 || !strings.Contains(stderr, "--yes") ||
		!strings.Contains(stderr, "differs from this correction") || strings.Contains(stderr, "convert") {
		t.Errorf("no terminal: exit %d:\n%s", code, stderr)
	}
	if string(mustRead(t, out)) != string(written) {
		t.Error("the file changed without an answer")
	}

	if _, stderr, code := correct(t, append([]string{"--yes"}, other...)...); code != 0 {
		t.Fatalf("--yes: exit %d: %s", code, stderr)
	}
	if !strings.Contains(string(mustRead(t, out)), "<P_2>FV/2026/05-KOR2</P_2>") {
		t.Error("--yes did not replace the file")
	}

	writeFile(t, upoPathOf(out), []byte("receipt"))

	if _, stderr, code := correct(t, append([]string{"--yes"}, args...)...); code != 1 ||
		!strings.Contains(stderr, "already sent") {
		t.Errorf("sent file: exit %d:\n%s", code, stderr)
	}
}

// ksef send takes a correction as it takes any invoice: its seller NIP and date
// are checked and the receipt is saved.
func TestSendAcceptsACorrection(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	c.NIP, srv.NIP = sampleSellerNIP, sampleSellerNIP
	srv.Invoice = ""

	dir := t.TempDir()
	original, out := exemptOriginal(t, dir), filepath.Join(dir, "kor.xml")

	if _, stderr, code := correct(t, "--date", "2026-12-14", original, correctedKsefNumber, out); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}

	first, err := sendPath(c, original)
	if err != nil || first.Already {
		t.Fatalf("the original: %+v, %v", first, err)
	}

	res, err := sendPath(c, out)
	if err != nil || res.Already || res.UPOPath != upoPathOf(out) {
		t.Fatalf("the correction: %+v, %v", res, err)
	}

	if _, err := os.Stat(res.UPOPath); err != nil {
		t.Errorf("no receipt: %v", err)
	}

	c.NIP = "9999999999"
	if _, err := sendPath(c, out); err == nil || !strings.Contains(err.Error(), "seller NIP") {
		t.Errorf("a correction of another seller: %v", err)
	}

	clockAt(t, time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC))

	f, err := readInvoice(out)
	if err != nil {
		t.Fatal(err)
	}

	if _, _, err := checkIssueDate(f.Head, timeNow()); err == nil {
		t.Error("a correction dated after today must not be sent")
	}
}
