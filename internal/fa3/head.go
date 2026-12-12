package fa3

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
)

// HeadLine is one item line of an invoice read back by ParseHead.
type HeadLine struct {
	Name     string `xml:"P_7"`
	Unit     string `xml:"P_8A"`
	Quantity string `xml:"P_8B"`
	NetPrice string `xml:"P_9A"`
	Price    string `xml:"P_9B"`
	Sum      string `xml:"P_11"`
	GrossSum string `xml:"P_11A"`
	VATRate  string `xml:"P_12"`
	Rate     string `xml:"KursWaluty"`
	Before   string `xml:"StanPrzed"` // 1 for an item of a correction as it was
}

// Head is what the tool reads from an FA invoice.
type Head struct {
	Form struct {
		SystemCode    string `xml:"kodSystemowy,attr"`
		SchemaVersion string `xml:"wersjaSchemy,attr"`
		Value         string `xml:",chardata"`
	} `xml:"Naglowek>KodFormularza"`
	SellerNIP  string `xml:"Podmiot1>DaneIdentyfikacyjne>NIP"`
	SellerName string `xml:"Podmiot1>DaneIdentyfikacyjne>Nazwa"`
	Buyer      struct {
		NIP     string `xml:"NIP"`
		KodUE   string `xml:"KodUE"`
		NrVatUE string `xml:"NrVatUE"`
		NrID    string `xml:"NrID"`
		Name    string `xml:"Nazwa"`
	} `xml:"Podmiot2>DaneIdentyfikacyjne"`
	IssueDate string `xml:"Fa>P_1"`
	Number    string `xml:"Fa>P_2"`
	SaleDate  string `xml:"Fa>P_6"`
	SaleFrom  string `xml:"Fa>OkresFa>P_6_Od"`
	SaleTo    string `xml:"Fa>OkresFa>P_6_Do"`
	Total     string `xml:"Fa>P_15"`
	Kind      string `xml:"Fa>RodzajFaktury"`  // VAT, KOR, ...
	ExemptNet string `xml:"Fa>P_13_7"`         // net total of the exempt sales
	EUNet     string `xml:"Fa>P_13_9"`         // net total of a service under art. 100 ust. 1 pkt 4
	Reverse   string `xml:"Fa>Adnotacje>P_18"` // 1 for "odwrotne obciążenie"
	// VAT1 to VAT3: P_14_1 to P_14_3, VAT at 23%, 8% and 5%
	VAT1     string     `xml:"Fa>P_14_1"`
	VAT2     string     `xml:"Fa>P_14_2"`
	VAT3     string     `xml:"Fa>P_14_3"`
	Currency string     `xml:"Fa>KodWaluty"`
	Lines    []HeadLine `xml:"Fa>FaWiersz"`
	Place    string     `xml:"Fa>P_1M"`
	Order    string     `xml:"Fa>WarunkiTransakcji>Zamowienia>NrZamowienia"`
	Extras   []string   `xml:"Fa>DodatkowyOpis>Klucz"`
	DueDate  string     `xml:"Fa>Platnosc>TerminPlatnosci>Termin"`
	PaidDate string     `xml:"Fa>Platnosc>DataZaplaty"`
	PayForm  string     `xml:"Fa>Platnosc>FormaPlatnosci"`
}

// maxHeadBytes is the largest invoice ParseHead reads. KSeF takes far less; the
// cap keeps a file or an answer of unknown size from filling the memory.
const maxHeadBytes = 10 << 20

// ParseHead reads the head of an FA invoice of any version, in any namespace.
// It fails when the invoice is larger than 10 MB, is not well-formed XML, its
// root element is not Faktura, or kodSystemowy, wersjaSchemy or the seller NIP
// is missing.
func ParseHead(invoice []byte) (*Head, error) {
	if len(invoice) > maxHeadBytes {
		return nil, fmt.Errorf("the invoice is %d bytes, more than the %d that are read",
			len(invoice), maxHeadBytes)
	}

	dec := xml.NewDecoder(bytes.NewReader(invoice))
	root, err := rootElement(dec)
	if err != nil {
		return nil, err
	}
	if root.Name.Local != "Faktura" {
		return nil, fmt.Errorf("not an FA invoice: the root element is %q, not \"Faktura\"",
			root.Name.Local)
	}

	var h Head
	if err := dec.DecodeElement(&h, &root); err != nil {
		return nil, err
	}

	switch {
	case h.Form.SystemCode == "":
		return nil, errors.New("not an FA invoice: KodFormularza has no kodSystemowy")
	case h.Form.SchemaVersion == "":
		return nil, errors.New("not an FA invoice: KodFormularza has no wersjaSchemy")
	case h.SellerNIP == "":
		return nil, errors.New("not an FA invoice: the seller NIP is missing")
	}

	return &h, nil
}

// rootElement reads up to the first start tag.
func rootElement(dec *xml.Decoder) (xml.StartElement, error) {
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return xml.StartElement{}, errors.New("not an FA invoice: there is no XML element in it")
		}
		if err != nil {
			return xml.StartElement{}, err
		}

		if start, ok := tok.(xml.StartElement); ok {
			return start, nil
		}
	}
}
