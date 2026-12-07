package api

import (
	"encoding/xml"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// upoNamespace is the XML namespace of a receipt: the schema's address followed
// by its version, v4-3 at the time of writing.
var upoNamespace = regexp.MustCompile(`^http://upo\.schematy\.mf\.gov\.pl/KSeF/v\d+-\d+$`)

// receiptDocument is one invoice a receipt (UPO) confirms: the number KSeF
// gave it and the base64 SHA-256 of the file as it was submitted.
type receiptDocument struct {
	KsefNumber string // NumerKSeFDokumentu
	Hash       string // SkrotDokumentu
}

// readReceipt reads the documents of a receipt: a Potwierdzenie element in a
// namespace of the UPO schema. A body that is not XML, is another document, or
// names no document is an error.
func readReceipt(upo []byte) ([]receiptDocument, error) {
	if len(upo) > maxBody {
		return nil, fmt.Errorf("the receipt is longer than %d MB", maxBody>>20)
	}

	var doc struct {
		XMLName   xml.Name
		Documents []struct {
			Number string `xml:"NumerKSeFDokumentu"`
			Hash   string `xml:"SkrotDokumentu"`
		} `xml:"Dokument"`
	}
	if err := xml.Unmarshal(upo, &doc); err != nil {
		return nil, err
	}

	if doc.XMLName.Local != "Potwierdzenie" {
		return nil, fmt.Errorf("the root element is %q, not Potwierdzenie", doc.XMLName.Local)
	}
	if !upoNamespace.MatchString(doc.XMLName.Space) {
		return nil, fmt.Errorf("the root element is in the namespace %q, not in one of the UPO schema",
			doc.XMLName.Space)
	}

	if len(doc.Documents) == 0 {
		return nil, errors.New("the receipt names no document")
	}

	documents := make([]receiptDocument, len(doc.Documents))
	for i, d := range doc.Documents {
		documents[i] = receiptDocument{
			KsefNumber: strings.TrimSpace(d.Number),
			Hash:       strings.TrimSpace(d.Hash),
		}
	}

	return documents, nil
}

// ReceiptCovers says whether one document of the receipt has this KSeF number
// and this hash. The two must be in the same document. hash must not be empty,
// and neither must number.
func ReceiptCovers(upo []byte, number, hash string) (bool, error) {
	if number == "" {
		return false, errors.New("the KSeF number to look for in the receipt is empty")
	}

	return receiptHolds(upo, hash, func(d receiptDocument) bool { return d.KsefNumber == number })
}

// ReceiptNames is nil when the body is a receipt with a document of this KSeF
// number, whatever its hash. It is the check for a receipt that has no invoice
// file to compare with. number must not be empty.
func ReceiptNames(upo []byte, number string) error {
	if number == "" {
		return errors.New("the KSeF number to look for in the receipt is empty")
	}

	documents, err := readReceipt(upo)
	if err != nil {
		return err
	}

	for _, d := range documents {
		if d.KsefNumber == number {
			return nil
		}
	}

	return fmt.Errorf("the receipt names no document with the KSeF number %s", number)
}

// ReceiptCoversHash says whether one document of the receipt has this hash,
// whatever its KSeF number. hash must not be empty.
func ReceiptCoversHash(upo []byte, hash string) (bool, error) {
	return receiptHolds(upo, hash, func(receiptDocument) bool { return true })
}

// receiptHolds says whether a document of the receipt has the hash and passes
// the check of the rest.
func receiptHolds(upo []byte, hash string, also func(receiptDocument) bool) (bool, error) {
	if hash == "" {
		return false, errors.New("the hash to look for in the receipt is empty")
	}

	documents, err := readReceipt(upo)
	if err != nil {
		return false, err
	}

	for _, d := range documents {
		if d.Hash == hash && also(d) {
			return true, nil
		}
	}

	return false, nil
}
