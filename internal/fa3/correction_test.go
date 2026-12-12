package fa3

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const testKsefNumber = "1234563218-20260531-ABCDEF123456-AB"

// germanExempt is the original of the corrections below: a service in euros to
// a German business with an EU VAT number, exempt (zw), as the tool renders it.
func germanExempt() *Invoice {
	return &Invoice{
		Number: "FV/2026/05", Currency: "EUR", Issued: "2026-05-31", SaleDate: "2026-05-31",
		Rate: "4.25", PlaceOfIssue: "Kraków",
		Seller: Party{Name: "Jan Kowalski", Addr1: "Prosta 1", Addr2: "00-001 Warszawa",
			NIP: "1234563218"},
		Buyer: Party{Name: "Beispiel GmbH", Addr1: "Str. 1", Addr2: "10115 Berlin",
			Country: "DE", VAT: "DE123456789"},
		Lines:  []Line{{Name: "Usługa", Unit: "m-c", Quantity: 1, UnitPrice: 1500}},
		Extras: []Extra{{Key: "Uwagi", Value: "maj 2026"}},
	}
}

// original renders inv, edits the text the way an older tool or Aplikacja
// Podatnika wrote it, and reads it back as an Original.
func original(t *testing.T, inv *Invoice, edit func(string) string) *Original {
	t.Helper()

	return mustParse(t, originalXML(t, inv, edit))
}

// mustParse reads an original.
func mustParse(t *testing.T, xml string) *Original {
	t.Helper()

	o, err := ParseOriginal([]byte(xml))
	if err != nil {
		t.Fatal(err)
	}

	return o
}

// originalXML renders inv and edits the text the way an older tool or Aplikacja
// Podatnika wrote it.
func originalXML(t *testing.T, inv *Invoice, edit func(string) string) string {
	t.Helper()

	if err := inv.Normalise(); err != nil {
		t.Fatal(err)
	}

	out, err := inv.Render(testNow)
	if err != nil {
		t.Fatal(err)
	}

	s := string(out)
	if edit != nil {
		s = edit(s)
	}

	return s
}

// grossFields writes the price and the sum of every item as P_9B and P_11A.
func grossFields(s string) string {
	return strings.NewReplacer("P_9A>", "P_9B>", "<P_11>", "<P_11A>", "</P_11>", "</P_11A>").Replace(s)
}

var exemptionBlock = regexp.MustCompile(`(?s)<P_19>1</P_19>\s*<P_19A>.*?</P_19A>`)

// withoutBasis writes the exemption the way Aplikacja Podatnika did once: P_19N
// with a zw line.
func withoutBasis(s string) string {
	return exemptionBlock.ReplaceAllString(s, "<P_19N>1</P_19N>")
}

// correct is the correcting invoice for o, ready to render.
func correct(t *testing.T, o *Original, buyerVAT string) []byte {
	t.Helper()

	inv, err := o.Correct(testKsefNumber, buyerVAT)
	if err != nil {
		t.Fatal(err)
	}

	inv.Number, inv.Issued = inv.Correction.OriginalNumber+"-KOR", "2026-12-14"

	if err := inv.Normalise(); err != nil {
		t.Fatal(err)
	}
	if err := inv.Validate(); err != nil {
		t.Fatal(err)
	}

	out, err := inv.Render(testNow)
	if err != nil {
		t.Fatal(err)
	}

	return out
}

// A correction of an exempt invoice has the layout of the Ministry's samples 2
// and 5. Each item is shown as it was (StanPrzed) and as it is, and the sum
// moves from P_13_7 to P_13_9 as a difference. P_15 is 0 because the total does
// not change, and every case validates against the schema.
func TestCorrectionOfAnExemptInvoice(t *testing.T) {
	const reverse = "<P_12>np II</P_12>\n      <KursWaluty>4.25</KursWaluty>\n    </FaWiersz>"

	common := []string{
		"<PrefiksPodatnika>PL</PrefiksPodatnika>",
		"<KodUE>DE</KodUE>\n      <NrVatUE>123456789</NrVatUE>",
		"<P_13_7>-1500.00</P_13_7>\n    <P_13_9>1500.00</P_13_9>\n    <P_15>0.00</P_15>",
		"<P_18>1</P_18>", "<P_19N>1</P_19N>",
		"<RodzajFaktury>KOR</RodzajFaktury>",
		"<TypKorekty>1</TypKorekty>",
		"<DataWystFaKorygowanej>2026-05-31</DataWystFaKorygowanej>\n" +
			"      <NrFaKorygowanej>FV/2026/05</NrFaKorygowanej>\n      <NrKSeF>1</NrKSeF>\n" +
			"      <NrKSeFFaKorygowanej>" + testKsefNumber + "</NrKSeFFaKorygowanej>",
		"<P_2>FV/2026/05-KOR</P_2>",
		"<P_1>2026-12-14</P_1>",
		"<P_6>2026-05-31</P_6>",
		"<StanPrzed>1</StanPrzed>\n    </FaWiersz>\n    <FaWiersz>\n      <NrWierszaFa>1</NrWierszaFa>",
		reverse,
		"<Wartosc>maj 2026</Wartosc>",
	}

	cases := map[string]struct {
		inv      func() *Invoice
		edit     func(string) string
		buyerVAT string
		want     []string
		notWant  []string
	}{
		"P_9B and P_11A with P_19 and its basis": {
			inv: germanExempt, edit: grossFields,
			want: append([]string{
				"<P_9B>1500.00</P_9B>\n      <P_11A>1500.00</P_11A>\n      <P_12>zw</P_12>",
				"<P_9A>1500.00</P_9A>\n      <P_11>1500.00</P_11>\n      <P_12>np II</P_12>",
				"kwoty netto w P_9A i P_11",
			}, common...),
			notWant: []string{"<Podmiot2K>", "<IDNabywcy>", "<P_19>", "<P_19A>", "P_13_1"},
		},
		"P_19N with a zw line": {
			inv: germanExempt, edit: withoutBasis,
			want: append([]string{
				"<P_9A>1500.00</P_9A>\n      <P_11>1500.00</P_11>\n      <P_12>zw</P_12>",
			}, common...),
			notWant: []string{"<Podmiot2K>", "<P_9B>", "<P_11A>", "kwoty netto"},
		},
		"buyer named by NrID, with its EU VAT number": {
			inv: func() *Invoice {
				inv := germanExempt()
				inv.Buyer.VAT, inv.Buyer.OtherID = "", "HRB 12345"

				return inv
			},
			buyerVAT: "de 123456789",
			want: append([]string{
				"<Podmiot2K>\n      <DaneIdentyfikacyjne>\n        <KodKraju>DE</KodKraju>\n" +
					"        <NrID>HRB 12345</NrID>\n        <Nazwa>Beispiel GmbH</Nazwa>\n" +
					"      </DaneIdentyfikacyjne>\n      <Adres>\n        <KodKraju>DE</KodKraju>\n" +
					"        <AdresL1>Str. 1</AdresL1>\n        <AdresL2>10115 Berlin</AdresL2>\n" +
					"      </Adres>\n      <IDNabywcy>1</IDNabywcy>",
				"<IDNabywcy>1</IDNabywcy>\n    <JST>2</JST>",
				"dane nabywcy (numer VAT UE)",
			}, common...),
		},
		"buyer without an id, with its EU VAT number": {
			inv: func() *Invoice {
				inv := germanExempt()
				inv.Buyer.VAT = ""

				return inv
			},
			buyerVAT: "DE123456789",
			want: append([]string{
				"<Podmiot2K>\n      <DaneIdentyfikacyjne>\n        <BrakID>1</BrakID>\n" +
					"        <Nazwa>Beispiel GmbH</Nazwa>",
				"<IDNabywcy>1</IDNabywcy>\n    <JST>2</JST>",
			}, common...),
			notWant: []string{"<NrID>"},
		},
		"an invoice in zloty, without a rate": {
			inv: func() *Invoice {
				inv := germanExempt()
				inv.Currency, inv.Rate = "PLN", ""

				return inv
			},
			want: []string{"<KodWaluty>PLN</KodWaluty>", "<P_13_9>1500.00</P_13_9>",
				"<StanPrzed>1</StanPrzed>"},
			notWant: []string{"KursWaluty"},
		},
		"a phone number as the original has it": {
			inv: func() *Invoice {
				inv := germanExempt()
				inv.Seller.Phone, inv.Buyer.Phone = "+48600700800", "+49301234567"

				return inv
			},
			edit: func(s string) string {
				return strings.NewReplacer("+48600700800", "+48 600 700 800",
					"+49301234567", "+49 30 1234567").Replace(s)
			},
			want: []string{"<Telefon>+48 600 700 800</Telefon>", "<Telefon>+49 30 1234567</Telefon>"},
		},
	}

	for name, tc := range cases {
		out := string(correct(t, original(t, tc.inv(), tc.edit), tc.buyerVAT))

		for _, want := range tc.want {
			if !strings.Contains(out, want) {
				t.Errorf("%s: missing %q\n%s", name, want, out)
			}
		}
		for _, no := range tc.notWant {
			if strings.Contains(out, no) {
				t.Errorf("%s: unexpected %q\n%s", name, no, out)
			}
		}

		for _, no := range []string{"<P_13_1>", "<P_13_2>", "<P_13_3>", "<P_13_4>", "<P_13_5>",
			"<P_13_6>", "<P_13_8>", "<P_14_"} {
			if strings.Contains(out, no) {
				t.Errorf("%s: unexpected %s\n%s", name, no, out)
			}
		}

		if problems := schemaProblems(t, []byte(out)); problems != "" {
			t.Errorf("%s does not validate:\n%s\n%s", name, problems, out)
		}

		head, err := ParseHead([]byte(out))
		if err != nil || head.Kind != "KOR" || head.Number != "FV/2026/05-KOR" {
			t.Errorf("%s: the correction reads back as %+v, %v", name, head, err)
		}
	}
}

// The tool refuses to correct what it cannot correct, or to guess what it
// needs: an invoice that already is np II, one without the buyer's EU VAT
// number and none given, a number that is not one, and a different number.
func TestCorrectionRefusals(t *testing.T) {
	byID := func() *Invoice {
		inv := germanExempt()
		inv.Buyer.VAT, inv.Buyer.OtherID = "", "HRB 12345"

		return inv
	}

	cases := map[string]struct {
		inv      func() *Invoice
		buyerVAT string
		want     error
	}{
		"no buyer VAT number for a buyer named by NrID": {byID, "", ErrBuyerVATNeeded},
		"not an EU VAT number":                          {byID, "12345", ErrBuyerVAT},
		"a Polish number":                               {byID, "PL1234563218", ErrBuyerVAT},
		"a number from outside the EU":                  {byID, "CH123456", ErrBuyerVAT},
		"another number than the original's": {germanExempt, "DE987654321",
			ErrBuyerVAT},
		"a prefix of another country than the address": {byID, "FR12345678901", ErrBuyerVAT},
		"EL for an address in Germany":                 {byID, "EL123456789", ErrBuyerVAT},
	}

	for name, tc := range cases {
		o := original(t, tc.inv(), nil)
		if _, err := o.Correct(testKsefNumber, tc.buyerVAT); !errors.Is(err, tc.want) {
			t.Errorf("%s: got %v, want %v", name, err, tc.want)
		}
	}

	// the number the original already has may be given again
	if _, err := original(t, germanExempt(), nil).Correct(testKsefNumber, "DE123456789"); err != nil {
		t.Errorf("the original's own number: %v", err)
	}

	eu := euServiceInvoice()
	if err := eu.Normalise(); err != nil {
		t.Fatal(err)
	}

	out, err := eu.Render(testNow)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := ParseOriginal(out); !errors.Is(err, ErrNothingToCorrect) {
		t.Errorf("an invoice that already is np II: got %v, want ErrNothingToCorrect", err)
	}
}

// The original is read as it is and refused when a correction would change an
// amount or cannot say what was sent: another form, kind, rate or sum.
func TestParseOriginalRefusals(t *testing.T) {
	render := func(edit func(string) string) string {
		inv := germanExempt()
		if err := inv.Normalise(); err != nil {
			t.Fatal(err)
		}

		out, err := inv.Render(testNow)
		if err != nil {
			t.Fatal(err)
		}

		return edit(string(out))
	}

	swap := func(from, to string) func(string) string {
		return func(s string) string { return strings.Replace(s, from, to, 1) }
	}

	cases := map[string]struct {
		edit func(string) string
		want string
	}{
		"FA(2)":            {swap(`kodSystemowy="FA (3)"`, `kodSystemowy="FA (2)"`), "only an FA (3) invoice"},
		"already a KOR":    {swap("<RodzajFaktury>VAT<", "<RodzajFaktury>KOR<"), `kind "KOR"`},
		"a VAT rate":       {swap("<P_12>zw<", "<P_12>23<"), `VAT rate "23"`},
		"a sum that moved": {swap("<P_11>1500.00<", "<P_11>1400.00<"), "would change an amount"},
		"a total that moved": {
			swap("<P_13_7>1500.00<", "<P_13_7>1400.00<"), "P_13_7",
		},
		"not an invoice": {func(string) string { return "<Faktura/>" }, "not an FA invoice"},

		"a Podmiot3":               {swap("</Podmiot2>", "</Podmiot2><Podmiot3/>"), "Podmiot3"},
		"an AdresKoresp of seller": {swap("</Podmiot1>", "<AdresKoresp/></Podmiot1>"), "Podmiot1 AdresKoresp"},
		"an AdresKoresp of buyer":  {swap("<JST>", "<AdresKoresp/><JST>"), "Podmiot2 AdresKoresp"},
		"an NrKlienta":             {swap("<JST>", "<NrKlienta>7</NrKlienta><JST>"), "NrKlienta"},
		"a TP":                     {swap("<P_2>", "<TP>1</TP><P_2>"), "TP"},
		"a P_6A":                   {swap("<P_12>zw<", "<P_6A>2026-05-31</P_6A><P_12>zw<"), "P_6A"},
		"a UU_ID":                  {swap("<P_12>zw<", "<UU_ID>1</UU_ID><P_12>zw<"), "UU_ID"},
		"a GTU":                    {swap("<P_12>zw<", "<GTU>GTU_01</GTU><P_12>zw<"), "GTU"},
		"a Procedura":              {swap("<P_12>zw<", "<Procedura>WSTO_EE</Procedura><P_12>zw<"), "Procedura"},
		"a KRS": {
			swap("</Faktura>", "<Stopka><Rejestry><KRS>0000000001</KRS></Rejestry></Stopka></Faktura>"),
			"KRS, BDO or PelnaNazwa",
		},
		"a BDO": {
			swap("</Faktura>", "<Stopka><Rejestry><BDO>000000001</BDO></Rejestry></Stopka></Faktura>"),
			"KRS, BDO or PelnaNazwa",
		},
		"two Informacje": {
			swap("</Faktura>", "<Stopka><Informacje><StopkaFaktury>a</StopkaFaktury></Informacje>"+
				"<Informacje><StopkaFaktury>b</StopkaFaktury></Informacje></Stopka></Faktura>"),
			"2 Stopka Informacje",
		},
		"two Rejestry": {
			swap("</Faktura>", "<Stopka><Rejestry><REGON>1</REGON></Rejestry>"+
				"<Rejestry><REGON>2</REGON></Rejestry></Stopka></Faktura>"),
			"2 Stopka Rejestry",
		},
		"two contacts of the seller": {
			swap("</Podmiot1>", "<DaneKontaktowe><Email>a@b.pl</Email></DaneKontaktowe>"+
				"<DaneKontaktowe><Email>c@d.pl</Email></DaneKontaktowe></Podmiot1>"),
			"2 DaneKontaktowe of Podmiot1",
		},
		"two contacts of the buyer": {
			swap("<JST>", "<DaneKontaktowe><Email>a@b.pl</Email></DaneKontaktowe>"+
				"<DaneKontaktowe><Email>c@d.pl</Email></DaneKontaktowe><JST>"),
			"2 DaneKontaktowe of Podmiot2",
		},
		"a P_16 of 1":  {swap("<P_16>2<", "<P_16>1<"), "P_16"},
		"a P_17 of 1":  {swap("<P_17>2<", "<P_17>1<"), "P_17"},
		"a P_18A of 1": {swap("<P_18A>2<", "<P_18A>1<"), "P_18A"},
		"a P_23 of 1":  {swap("<P_23>2<", "<P_23>1<"), "P_23"},
		"a P_18 of 1":  {swap("<P_18>2<", "<P_18>1<"), "P_18 is 1"},
		"a JST of 1":   {swap("<JST>2<", "<JST>1<"), "JST"},
		"a GV of 1":    {swap("<GV>2<", "<GV>1<"), "GV"},
		"item numbers that do not start at 1": {
			swap("<NrWierszaFa>1<", "<NrWierszaFa>2<"), "NrWierszaFa",
		},
		"a quantity as a hex float": {swap("<P_8B>1<", "<P_8B>0x1p0<"), "no quantity or price"},
		"a price as Inf":            {swap("<P_9A>1500.00<", "<P_9A>Inf<"), "no quantity or price"},
		"no P_11":                   {swap("<P_11>1500.00</P_11>", ""), "line 1 has no P_11"},
	}

	for name, tc := range cases {
		_, err := ParseOriginal([]byte(render(tc.edit)))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want an error with %q", name, err, tc.want)
		}
	}
}

// Validate refuses a correction that is numbered like the invoice it corrects,
// is dated before it, has too long a reason, lacks the KSeF number or an item as
// it was, or is not an EU service.
func TestValidateCorrection(t *testing.T) {
	cases := map[string]struct {
		edit func(*Invoice)
		want string
	}{
		"the original's own number": {func(inv *Invoice) { inv.Number = "FV/2026/05" }, "number of its own"},
		"dated before the original": {func(inv *Invoice) { inv.Issued = "2026-05-30" }, "before the invoice"},
		"a reason over the limit": {func(inv *Invoice) {
			inv.Correction.Reason = Text(strings.Repeat("ż", 257))
		}, "reason of the correction is 257 characters"},
		"no KSeF number":    {func(inv *Invoice) { inv.Correction.KsefNumber = "" }, "KSeF number"},
		"an item missing":   {func(inv *Invoice) { inv.Correction.Before = nil }, "0 items as they were"},
		"not an EU service": {func(inv *Invoice) { inv.EUService = false }, "EU-service layout"},
	}

	for name, tc := range cases {
		inv, err := original(t, germanExempt(), nil).Correct(testKsefNumber, "")
		if err != nil {
			t.Fatal(err)
		}

		inv.Number, inv.Issued = "FV/2026/05-KOR", "2026-12-14"
		tc.edit(inv)

		if err := inv.Validate(); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want an error with %q", name, err, tc.want)
		}
	}
}

// A buyer named by a Polish NIP is refused: a correction cannot change a buyer
// NIP, the invoice is corrected to zero and issued again.
func TestCorrectionRefusesABuyerWithANIP(t *testing.T) {
	inv := germanExempt()
	inv.Buyer = Party{Name: "Nabywca", Addr1: "Długa 2", Addr2: "00-002 Warszawa", NIP: "5260250995"}

	_, err := original(t, inv, nil).Correct(testKsefNumber, "DE123456789")
	if err == nil || !strings.Contains(err.Error(), "the original names the buyer by NIP 5260250995; "+
		"a buyer NIP cannot be changed by a correction - correct the invoice to zero and "+
		"issue a new one") {
		t.Errorf("got %v", err)
	}
}

// A Greek VAT number is EL, the country is GR, and the two match.
func TestCorrectionMatchesElToGreece(t *testing.T) {
	inv := germanExempt()
	inv.Buyer.VAT, inv.Buyer.OtherID, inv.Buyer.Country = "", "AM 123", "GR"

	out := string(correct(t, original(t, inv, nil), "gr123456789"))
	if !strings.Contains(out, "<KodUE>EL</KodUE>") {
		t.Errorf("a Greek buyer is not EL:\n%s", out)
	}
}

// The number and the date of the corrected invoice are written without the
// blanks around them, and a correction dated before that date is refused.
func TestCorrectionTrimsTheOriginalNumberAndDate(t *testing.T) {
	o := original(t, germanExempt(), func(s string) string {
		return strings.NewReplacer("<P_2>FV/2026/05<", "<P_2> FV/2026/05 <",
			"<P_1>2026-05-31<", "<P_1> 2026-05-31 <").Replace(s)
	})

	out := string(correct(t, o, ""))
	for _, want := range []string{"<NrFaKorygowanej>FV/2026/05</NrFaKorygowanej>",
		"<P_2>FV/2026/05-KOR</P_2>",
		"<DataWystFaKorygowanej>2026-05-31</DataWystFaKorygowanej>"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q\n%s", want, out)
		}
	}

	early, err := o.Correct(testKsefNumber, "")
	if err != nil {
		t.Fatal(err)
	}

	early.Number, early.Issued = "K/1", "2026-05-30"
	if err := early.Normalise(); err != nil {
		t.Fatal(err)
	}

	if err := early.Validate(); err == nil || !strings.Contains(err.Error(), "before the invoice it corrects") {
		t.Errorf("a correction dated before the original: got %v", err)
	}
}

// An original with payment details is accepted, and the correction says that it
// does not repeat them.
func TestCorrectionDoesNotRepeatPayment(t *testing.T) {
	inv := germanExempt()
	inv.PaidDate = "2026-05-31"

	o := original(t, inv, nil)
	if !o.HadPayment {
		t.Error("the payment of the original is not noticed")
	}

	if out := string(correct(t, o, "")); strings.Contains(out, "<Platnosc>") {
		t.Errorf("the correction repeats the payment:\n%s", out)
	}

	c, err := o.Correct(testKsefNumber, "")
	if err != nil || !c.Correction.PaymentNotRepeated {
		t.Errorf("PaymentNotRepeated: %v, %v", c, err)
	}
}

var (
	partBlock = regexp.MustCompile(`(?s)<Podmiot[12]>.*?</Podmiot[12]>`)
	lineBlock = regexp.MustCompile(`(?s)<FaWiersz>.*?</FaWiersz>`)
	infoBlock = regexp.MustCompile(`(?s)<(DodatkowyOpis|Stopka)>.*?</(DodatkowyOpis|Stopka)>`)
	buyerID   = regexp.MustCompile(`(?s)<DaneIdentyfikacyjne>.*?</DaneIdentyfikacyjne>\n`)
)

// An original without P_6 was sold on the day it was issued. The correction is
// issued on another day, so it names that day as the date of sale.
func TestCorrectionDatesTheSaleOfAnOriginalWithoutOne(t *testing.T) {
	inv := germanExempt()
	inv.SaleDate = ""

	orig := originalXML(t, inv, nil)
	if strings.Contains(orig, "<P_6>") {
		t.Fatalf("the original has a date of sale:\n%s", orig)
	}

	kor := string(correct(t, mustParse(t, orig), ""))
	if !strings.Contains(kor, "<P_6>2026-05-31</P_6>") {
		t.Errorf("the date of sale is not the day the original was issued:\n%s", kor)
	}
}

// An element the correction does not carry over is refused wherever it is, and
// payment details may hold anything.
func TestParseOriginalRefusesWhatItDoesNotCarry(t *testing.T) {
	cases := map[string]struct{ at, element, want string }{
		"an index of an item":   {"<P_12>zw<", "<Indeks>A1</Indeks>", "FaWiersz has Indeks"},
		"a discount of an item": {"<P_12>zw<", "<P_10>1.00</P_10>", "FaWiersz has P_10"},
		"an EORI of the seller": {"</Podmiot1>", "<NrEORI>PL1</NrEORI>", "Podmiot1 has NrEORI"},
		"a GLN in an address":   {"<AdresL1>", "<GLN>1</GLN>", "Adres has GLN"},
		"a WZ":                  {"<P_13_7>", "<WZ>1</WZ>", "Fa has WZ"},
		"a margin scheme":       {"<P_PMarzyN>", "<P_PMarzy>1</P_PMarzy>", "PMarzy has P_PMarzy"},
		"an attachment":         {"</Faktura>", "<Zalacznik/>", "Faktura has Zalacznik"},
	}

	for name, tc := range cases {
		xml := strings.Replace(originalXML(t, germanExempt(), nil), tc.at, tc.element+tc.at, 1)

		_, err := ParseOriginal([]byte(xml))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want %q", name, err, tc.want)
		}
	}

	paid := germanExempt()
	paid.DueDate, paid.Account, paid.OrderNumber = "2026-06-14", "PL61109010140000071219812874", "Z/1"

	if _, err := ParseOriginal([]byte(originalXML(t, paid, nil))); err != nil {
		t.Errorf("payment details and an order number: %v", err)
	}

	both := strings.Replace(originalXML(t, germanExempt(), nil), "<P_11>", "<P_9B>1500.00</P_9B><P_11>", 1)
	if _, err := ParseOriginal([]byte(both)); err == nil || !strings.Contains(err.Error(), "net and gross fields") {
		t.Errorf("an item with P_9A and P_9B: got %v", err)
	}
}

// A period of sale (OkresFa), as Aplikacja Podatnika writes it, is carried over
// in place of a date of sale.
func TestCorrectionKeepsThePeriodOfSale(t *testing.T) {
	inv := germanExempt()
	inv.SaleDate, inv.SaleFrom, inv.SaleTo = "", "2026-04-01", "2026-04-30"

	orig := originalXML(t, inv, withoutBasis)
	kor := string(correct(t, mustParse(t, orig), ""))

	period := regexp.MustCompile(`(?s)<OkresFa>.*?</OkresFa>`)
	if got, want := period.FindString(kor), period.FindString(orig); want == "" || got != want {
		t.Errorf("the period of sale is %q, the original has %q", got, want)
	}
	if strings.Contains(kor, "<P_6>") {
		t.Errorf("a date of sale next to the period:\n%s", kor)
	}

	if problems := schemaProblems(t, []byte(kor)); problems != "" {
		t.Errorf("does not validate:\n%s", problems)
	}
}

// A correction changes the marking, the buyer id and the KOR header, and
// nothing else: the seller, the buyer's name, address and contacts, the footer,
// the descriptions and every item, before and after, are the original's.
func TestCorrectionChangesNothingElse(t *testing.T) {
	cases := map[string]func() *Invoice{
		"three items, contacts and a footer": func() *Invoice {
			inv := germanExempt()
			inv.Lines = append(inv.Lines, Line{Name: "Druga", Quantity: 2.5, UnitPrice: 10.4},
				Line{Name: "Trzecia", Unit: "szt", Quantity: 3, UnitPrice: 7})
			inv.Seller.Email, inv.Seller.Phone = "jan@example.pl", "+48600700800"
			inv.Buyer.Email = "info@example.de"
			inv.Footer, inv.REGON = "Stopka faktury", "123456785"

			return inv
		},
		"an invoice in zloty": func() *Invoice {
			inv := germanExempt()
			inv.Currency, inv.Rate = "PLN", ""

			return inv
		},
	}

	for name, mk := range cases {
		orig := originalXML(t, mk(), nil)
		kor := string(correct(t, mustParse(t, orig), ""))

		origParts, korParts := partBlock.FindAllString(orig, -1), partBlock.FindAllString(kor, -1)
		if len(origParts) != 2 || len(korParts) != 2 {
			t.Fatalf("%s: %d and %d parties", name, len(origParts), len(korParts))
		}

		seller := strings.Replace(korParts[0], "    <PrefiksPodatnika>PL</PrefiksPodatnika>\n", "", 1)
		if seller != origParts[0] {
			t.Errorf("%s: the seller changed:\n%s\n%s", name, origParts[0], seller)
		}

		// the first check leaves out the identification block, which holds the id and the name; the second compares that block
		if buyerID.ReplaceAllString(korParts[1], "") != buyerID.ReplaceAllString(origParts[1], "") {
			t.Errorf("%s: the buyer changed:\n%s\n%s", name, origParts[1], korParts[1])
		}
		if buyerID.FindString(korParts[1]) != buyerID.FindString(origParts[1]) {
			t.Errorf("%s: the buyer id changed with a buyer that has one", name)
		}

		if got, want := infoBlock.FindAllString(kor, -1), infoBlock.FindAllString(orig, -1); !slices.Equal(got, want) {
			t.Errorf("%s: the descriptions or the footer changed:\n%q\n%q", name, want, got)
		}

		origLines, korLines := lineBlock.FindAllString(orig, -1), lineBlock.FindAllString(kor, -1)
		if len(korLines) != 2*len(origLines) {
			t.Fatalf("%s: %d items for %d", name, len(korLines), len(origLines))
		}

		for i, l := range origLines {
			was := strings.Replace(l, "    </FaWiersz>", "      <StanPrzed>1</StanPrzed>\n    </FaWiersz>", 1)
			is := strings.Replace(l, "<P_12>zw<", "<P_12>np II<", 1)

			if korLines[2*i] != was || korLines[2*i+1] != is {
				t.Errorf("%s: item %d:\n%s\n%s\nfrom\n%s", name, i+1, korLines[2*i], korLines[2*i+1], l)
			}
		}

		numbers := regexp.MustCompile(`<NrWierszaFa>(\d+)<`).FindAllStringSubmatch(kor, -1)
		for i, n := range numbers {
			if want := strconv.Itoa(i/2 + 1); n[1] != want {
				t.Errorf("%s: NrWierszaFa %d is %s, want %s", name, i, n[1], want)
			}
		}

		if problems := schemaProblems(t, []byte(kor)); problems != "" {
			t.Errorf("%s does not validate:\n%s", name, problems)
		}
	}
}
