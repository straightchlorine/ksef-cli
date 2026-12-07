package convert

import (
	"bytes"
	"reflect"
	"strings"
	"testing"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/fa3"
)

func TestConvertInvoify(t *testing.T) {
	out, err := convertXML(invoifyJSON(nil), Options{SaleDate: "2026-02-27"}, testNow, noRates)
	if err != nil {
		t.Fatal(err)
	}

	head, err := fa3.ParseHead(out)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	if head.SellerNIP != "1234563218" || head.IssueDate != "2026-03-01" ||
		head.Form.SystemCode != "FA (3)" {
		t.Errorf("head %+v", head)
	}

	wanted := []string{
		"<Nazwa>Jan &amp; Syn &lt;sp. j.&gt;</Nazwa>",
		"<NIP>9999999999</NIP>",
		"<Telefon>+48600100200</Telefon>",
		"<P_6>2026-02-27</P_6>",
		"<P_13_7>250.00</P_13_7>",
		"<P_8B>2</P_8B>",
		"<P_9A>100.50</P_9A>",
		"<P_11>201.00</P_11>",
		"<NrWierszaFa>2</NrWierszaFa>",
		"<P_19A>art. 113 ust. 1 ",
		"<DataWytworzeniaFa>2026-03-02T10:00:00Z</DataWytworzeniaFa>",
	}

	for _, want := range wanted {
		if !strings.Contains(string(out), want) {
			t.Errorf("missing %s", want)
		}
	}

	unwanted := []string{"KursWaluty", "<Platnosc>", "<Stopka>", "<Email>", "<P_8A>",
		"PrefiksPodatnika", "P_13_9", "np II", "<P_18>1<", "<P_19N>"}

	for _, text := range unwanted {
		if strings.Contains(string(out), text) {
			t.Errorf("unexpected %s", text)
		}
	}
}

// Invoify's XML export gives the same invoice as its JSON export.
func TestConvertInvoifyXML(t *testing.T) {
	in := []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<root>
  <sender><name>Jan &amp; Syn &lt;sp. j.&gt;</name><address>Prosta 1</address>
    <zipCode>00-001</zipCode><city>Warszawa</city><country>Poland</country><email/>
    <phone>+48 600 100 200</phone>
    <customInputs><key>NIP</key><value>123-456-32-18</value></customInputs></sender>
  <receiver><name>Kupiec</name><address>Krzywa 2</address><zipCode>00-002</zipCode>
    <city>Kraków</city><country>Polska</country><email/><phone/>
    <customInputs><key>nip</key><value>9999999999</value></customInputs></receiver>
  <details><invoiceNumber>FV/1</invoiceNumber><invoiceDate>March 1, 2026</invoiceDate>
    <currency>PLN</currency>
    <items><name>Usługa</name><quantity>2</quantity><unitPrice>100.50</unitPrice></items>
    <items><name>Dojazd</name><quantity>1</quantity><unitPrice>49</unitPrice></items>
    <taxDetails><amount>0</amount><taxID/></taxDetails>
    <totalAmount>250</totalAmount></details>
</root>`)

	fromXML, err := convertXML(in, Options{}, testNow, noRates)
	if err != nil {
		t.Fatal(err)
	}

	fromJSON, err := convertXML(invoifyJSON(nil), Options{}, testNow, noRates)
	if err != nil {
		t.Fatal(err)
	}

	if string(fromXML) != string(fromJSON) {
		t.Errorf("XML input gives\n%s\nJSON input gives\n%s", fromXML, fromJSON)
	}
}

// What Invoify carries beyond the basics lands on the invoice: item
// description, payment terms, order number and unknown custom fields. A SWIFT
// code without a bank account is left out.
func TestConvertInvoifyExtras(t *testing.T) {
	out, err := convertXML(extrasJSON(), Options{Paid: true, Place: "Wrocław"}, testNow, noRates)
	if err != nil {
		t.Fatal(err)
	}

	wanted := []string{
		"<P_1M>Wrocław</P_1M>",
		"<NrWiersza>1</NrWiersza>\n      <Klucz>Opis</Klucz>\n      <Wartosc>Opis &lt;1&gt;</Wartosc>",
		"<Klucz>Warunki płatności</Klucz>\n      <Wartosc>7 dni</Wartosc>",
		"<Klucz>Nabywca: Steuernummer</Klucz>\n      <Wartosc>12/3</Wartosc>",
		"<NrZamowienia>PO-1</NrZamowienia>",
	}

	for _, want := range wanted {
		if !strings.Contains(string(out), want) {
			t.Errorf("missing %s\n%s", want, out)
		}
	}

	if strings.Contains(string(out), "SWIFT") {
		t.Error("SWIFT without a bank account has nowhere to go")
	}

	want := []Note{{"not set", "sale date (--sale-date)"}}
	if got := convertNotes(headOf(t, out)); !reflect.DeepEqual(got, want) {
		t.Errorf("notes %q, want %q", got, want)
	}
}

// Invoify's percentage tax becomes the VAT rate: its prices are net and its
// total is gross.
func TestConvertInvoifyVAT(t *testing.T) {
	withTax := func(tax, total string) []byte {
		return invoifyJSON(func(s string) string {
			s = strings.Replace(s, `"taxDetails": {"amount": 0}`, `"taxDetails": `+tax, 1)
			return strings.Replace(s, `"totalAmount": 250`, `"totalAmount": `+total, 1)
		})
	}

	out, err := convertXML(withTax(`{"amount": "23", "amountType": "percentage"}`, "307.5"),
		Options{}, testNow, noRates)
	if err != nil {
		t.Fatal(err)
	}

	wanted := []string{
		"<P_13_1>250.00</P_13_1>\n    <P_14_1>57.50</P_14_1>\n    <P_15>307.50</P_15>",
		"<P_9A>100.50</P_9A>\n      <P_11>201.00</P_11>\n      <P_12>23</P_12>",
		"<P_19N>1</P_19N>",
	}

	for _, want := range wanted {
		if !strings.Contains(string(out), want) {
			t.Errorf("missing %s\n%s", want, out)
		}
	}

	cases := map[string][]byte{
		"net total":    withTax(`{"amount": 23, "amountType": "percentage"}`, "250"),
		"fixed amount": withTax(`{"amount": 57.5, "amountType": "amount"}`, "307.5"),
		"unknown rate": withTax(`{"amount": 7, "amountType": "percentage"}`, "267.5"),
		"fraction":     withTax(`{"amount": 8.5, "amountType": "percentage"}`, "271.25"),
		"foreign money": bytes.Replace(
			withTax(`{"amount": 23, "amountType": "percentage"}`, "307.5"),
			[]byte(`"PLN"`), []byte(`"EUR"`), 1),
	}

	for name, in := range cases {
		if _, err := convertXML(in, Options{Rate: ""}, testNow, noRates); err == nil {
			t.Errorf("%s: should be refused", name)
		}
	}

	// an exemption basis from the options does not fit an invoice with VAT
	in := withTax(`{"amount": 8, "amountType": "percentage"}`, "270")
	if _, err := convertXML(in, Options{Exemption: "art. 43"}, testNow, noRates); err == nil {
		t.Error("VAT with --exemption should be refused")
	}
	if out, err := convertXML(in, Options{}, testNow, noRates); err != nil ||
		!strings.Contains(string(out), "<P_13_2>250.00</P_13_2>\n    <P_14_2>20.00</P_14_2>") {
		t.Errorf("8%%: %v\n%s", err, out)
	}
}

func TestConvertInvoifyRefusals(t *testing.T) {
	cases := map[string]struct {
		edit func(string) string
		opts Options
	}{
		"tax": {
			replace(`"taxDetails": {"amount": 0}`, `"taxDetails": {"amount": 9}`), Options{}},
		"total mismatch":  {replace(`"totalAmount": 250`, `"totalAmount": 300`), Options{}},
		"no seller NIP":   {replace(`"123-456-32-18"`, `""`), Options{}},
		"rate for PLN":    {nil, Options{Rate: "4.2"}},
		"bad sale date":   {nil, Options{SaleDate: "27.02.2026"}},
		"rate and lookup": {replace(`"PLN"`, `"EUR"`), Options{Rate: "4.2", RateDate: "2026-02-27"}},
		"bad rate":        {replace(`"PLN"`, `"EUR"`), Options{Rate: "abc"}},
		"bad payment":     {nil, Options{Payment: "barter"}},
		"NaN quantity":    {replace(`"quantity": "2"`, `"quantity": "NaN"`), Options{}},
		"infinite price":  {replace(`"unitPrice": 49`, `"unitPrice": "Inf"`), Options{}},
		"NaN total":       {replace(`"totalAmount": 250`, `"totalAmount": "NaN"`), Options{}},
		"hex quantity":    {replace(`"quantity": "2"`, `"quantity": "0x1p1"`), Options{}},
		"foreign id as NIP": {
			replace(`"value": "9999999999"`, `"value": "SK2020123456"`), Options{}},
		"NIP typo":     {replace(`"value": "9999999999"`, `"value": "9999999998"`), Options{}},
		"odd currency": {replace(`"PLN"`, `"eur/../x"`), Options{}},
		"blank number": {replace(`"FV/1"`, `"   "`), Options{}},
	}

	for name, tc := range cases {
		if _, err := convertXML(invoifyJSON(tc.edit), tc.opts, testNow, noRates); err == nil {
			t.Errorf("%s: should be refused", name)
		}
	}
}

// A draft that is not a JSON object of Invoify's shape is refused in plain
// words, with no Go type in them.
func TestDecodeInvoify(t *testing.T) {
	cases := map[string]struct{ in, want string }{
		"an array": {`[{"details": {}}]`,
			"not an Invoify draft: a JSON object is expected, but the file holds an array"},
		"a string": {`"invoice"`,
			"not an Invoify draft: a JSON object is expected, but the file holds a string"},
		"a number": {`12`,
			"not an Invoify draft: a JSON object is expected, but the file holds a number"},
		"true": {`true`,
			"not an Invoify draft: a JSON object is expected, but the file holds true or false"},
		"a field": {`{"details": {"invoiceNumber": 12}}`,
			"not an Invoify draft: the field details.invoiceNumber is of the wrong kind (a number given)"},
		"an object where a list is": {`{"details": {"items": {"name": "x"}}}`,
			"not an Invoify draft: the field details.items is of the wrong kind (an object given)"},
	}

	for name, tc := range cases {
		_, err := decodeInvoify([]byte(tc.in))
		if err == nil || err.Error() != tc.want {
			t.Errorf("%s: got %v, want %q", name, err, tc.want)
		}
	}

	// a file that is no JSON at all keeps the json package's own words
	if _, err := decodeInvoify([]byte(`{"details": `)); err == nil ||
		!strings.Contains(err.Error(), "unexpected end of JSON input") {
		t.Errorf("truncated JSON: %v", err)
	}
}

// A byte order mark in front of the draft, JSON or XML, is not part of it.
func TestDecodeInvoifyByteOrderMark(t *testing.T) {
	const bom = "\xef\xbb\xbf"

	xml := `<?xml version="1.0"?><root><details><invoiceNumber>FV/9</invoiceNumber></details></root>`
	cases := map[string]string{
		"JSON":             bom + string(invoifyJSON(nil)),
		"JSON, then blank": bom + "\n " + string(invoifyJSON(nil)),
		"XML":              bom + xml,
	}

	for name, in := range cases {
		got, err := decodeInvoify([]byte(in))
		if err != nil || got.Details.InvoiceNumber == "" {
			t.Errorf("%s: %+v, %v", name, got.Details.InvoiceNumber, err)
		}
	}
}

// A number that is none is refused with the field it stands in.
func TestFromInvoifyNumberErrors(t *testing.T) {
	cases := map[string]struct {
		edit func(string) string
		want string
	}{
		"price with a comma": {replace(`"unitPrice": 49`, `"unitPrice": "100,50"`),
			`items[2].unitPrice: "100,50" is not a number`},
		"quantity": {replace(`"quantity": "2"`, `"quantity": "two"`),
			`items[1].quantity: "two" is not a number`},
		"NaN quantity":   {replace(`"quantity": "2"`, `"quantity": "NaN"`), `items[1].quantity: "NaN" is not a number`},
		"hex quantity":   {replace(`"quantity": "2"`, `"quantity": "0x1p1"`), `items[1].quantity: "0x1p1" is not a number`},
		"infinite price": {replace(`"unitPrice": 49`, `"unitPrice": "Inf"`), `items[2].unitPrice: "Inf" is not a number`},
		"total":          {replace(`"totalAmount": 250`, `"totalAmount": "1 000"`), `totalAmount: "1 000" is not a number`},
		"tax":            {replace(`"taxDetails": {"amount": 0}`, `"taxDetails": {"amount": "x"}`), `taxDetails.amount: "x" is not a number`},
		"discount":       {replace(`"discountDetails": {"amount": 0}`, `"discountDetails": {"amount": "x"}`), `discountDetails.amount: "x" is not a number`},
		"shipping":       {replace(`"shippingDetails": {"cost": 0}`, `"shippingDetails": {"cost": "x"}`), `shippingDetails.cost: "x" is not a number`},
	}

	for name, tc := range cases {
		_, err := fromInvoify(invoifyJSON(tc.edit))
		if err == nil || err.Error() != tc.want {
			t.Errorf("%s: got %v, want %q", name, err, tc.want)
		}
	}
}

func TestNum(t *testing.T) {
	cases := map[string]struct {
		in   string
		want float64
		ok   bool
	}{
		"integer":       {"250", 250, true},
		"decimal":       {"100.50", 100.5, true},
		"signed":        {"-3.5", -3.5, true},
		"exponent":      {"1e3", 1000, true},
		"leading point": {".5", 0.5, true},
		"blanks around": {" 12 ", 12, true},
		"empty":         {"", 0, true},
		"null":          {"null", 0, true},
		"comma":         {"100,50", 0, false},
		"NaN":           {"NaN", 0, false},
		"Inf":           {"Inf", 0, false},
		"hex float":     {"0x1p1", 0, false},
		"underscore":    {"1_000", 0, false},
		"words":         {"abc", 0, false},
	}

	for name, tc := range cases {
		got, err := num(tc.in).float("price")
		if got != tc.want || (err == nil) != tc.ok {
			t.Errorf("%s: %v, %v; want %v, ok %v", name, got, err, tc.want, tc.ok)
		}
		if err != nil && err.Error() != `price: "`+strings.TrimSpace(tc.in)+`" is not a number` {
			t.Errorf("%s: error %q", name, err)
		}
	}
}

// Invoify writes a number as a JSON number, a JSON string or null.
func TestNumFromJSON(t *testing.T) {
	cases := map[string]string{`49`: "49", `"49.5"`: "49.5", ` " 7 " `: "7", `null`: "null", `""`: "", `true`: "true"}

	for in, want := range cases {
		var n num
		if err := n.UnmarshalJSON([]byte(in)); err != nil || string(n) != want {
			t.Errorf("%s: %q, %v; want %q", in, n, err, want)
		}
	}
}

func TestInvoifyVATRate(t *testing.T) {
	cases := map[string]struct {
		amount     float64
		amountType string
		want       int
		ok         bool
	}{
		"no tax":                {0, "", 0, true},
		"no tax, as an amount":  {0, "amount", 0, true},
		"23 percent":            {23, "percentage", 23, true},
		"100 percent":           {100, "percentage", 100, true},
		"fixed amount":          {57.5, "amount", 0, false},
		"fraction":              {8.5, "percentage", 0, false},
		"above 100":             {101, "percentage", 0, false},
		"negative":              {-5, "percentage", 0, false},
		"percentage of nothing": {5, "", 0, false},
	}

	for name, tc := range cases {
		got, err := invoifyVATRate(tc.amount, tc.amountType)
		if got != tc.want || (err == nil) != tc.ok {
			t.Errorf("%s: %d, %v; want %d, ok %v", name, got, err, tc.want, tc.ok)
		}
	}
}

// custom finds the first key that is there, in the order of the keys asked
// for. A field that is found but empty ends the search, as in ryczalt-cli.
func TestInvoifyPartyCustom(t *testing.T) {
	party := func(fields ...string) invoifyParty {
		var p invoifyParty
		for i := 0; i < len(fields); i += 2 {
			p.CustomInputs = append(p.CustomInputs, struct {
				Key   string `xml:"key"`
				Value string `xml:"value"`
			}{fields[i], fields[i+1]})
		}

		return p
	}

	cases := map[string]struct {
		p     invoifyParty
		keys  []string
		want  string
		found bool
	}{
		"first key":           {party("NIP", "123"), []string{"NIP"}, "123", true},
		"case and blanks":     {party(" nip ", " 123 "), []string{"NIP"}, "123", true},
		"second key":          {party("VAT", "DE1"), []string{"NrVatUE", "VAT"}, "DE1", true},
		"order of the keys":   {party("VAT", "DE1", "NrVatUE", "DE2"), []string{"NrVatUE", "VAT"}, "DE2", true},
		"empty hides later":   {party("NrVatUE", " ", "VAT", "DE1"), []string{"NrVatUE", "VAT"}, "", true},
		"empty, no later key": {party("NIP", ""), []string{"NIP"}, "", true},
		"not there":           {party("NIP", "123"), []string{"VAT"}, "", false},
		"no fields":           {party(), []string{"NIP"}, "", false},
	}

	for name, tc := range cases {
		got, found := tc.p.custom(tc.keys...)
		if got != tc.want || found != tc.found {
			t.Errorf("%s: %q, %v; want %q, %v", name, got, found, tc.want, tc.found)
		}
	}
}

// Custom fields the reader does not use become extras under the party's name.
func TestUnreadFields(t *testing.T) {
	p := invoifyParty{CustomInputs: []struct {
		Key   string `xml:"key"`
		Value string `xml:"value"`
	}{{"NIP", "123"}, {"swift", "ALBPPLPW"}, {" Steuernummer ", "12/3"}, {"", "no key"}, {"  ", "blank key"}}}

	got := unreadFields(p, []string{"NIP", "SWIFT"}, "Nabywca")
	want := []fa3.Extra{{Key: "Nabywca: Steuernummer", Value: "12/3"}}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}

	if got := unreadFields(p, []string{"NIP", "swift", "Steuernummer", ""}, "X"); got != nil {
		t.Errorf("all known: got %+v", got)
	}
}
