package main

import (
	"errors"
	"fmt"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api"
)

// noReceipt is the error for an invoice KSeF holds whose receipt is not saved.
// Without the file nothing marks the invoice as sent, and sending it again is
// safe: KSeF answers it as a duplicate and the receipt is saved then.
func noReceipt(number, session, upoPath string, cause error) error {
	return fmt.Errorf("KSeF holds the invoice as %s, but its receipt is missing: %w - "+
		"fetch the receipt later with: ksef status %s %s, or send the same file again: "+
		"KSeF answers it as a duplicate and the receipt is saved",
		number, cause, session, upoPath)
}

// unconfirmedReceipt is noReceipt for a duplicate: the number is the original's
// and nothing yet says the original is this file.
func unconfirmedReceipt(number, session, upoPath string, cause error) error {
	return fmt.Errorf("KSeF holds an invoice with this number as %s (session %s); its receipt "+
		"could not be fetched or read: %w - it is not confirmed that it is this file; "+
		"to fetch the receipt: ksef status %s %s", number, session, cause, session, upoPath)
}

// checkReceipt is nil when upo is a receipt for this file under this KSeF number.
func checkReceipt(upo []byte, number, hash string) error {
	covers, err := api.ReceiptCovers(upo, number, hash)
	if err != nil {
		return fmt.Errorf("the answer is not a receipt: %w", err)
	}
	if !covers {
		return errors.New("the receipt is not for this file under this KSeF number")
	}

	return nil
}

// saveSentReceipt saves the receipt of an invoice KSeF accepted in this send
// beside the file. An empty or foreign body saved as the receipt would mark the
// invoice as sent, so the receipt must cover the file.
func saveSentReceipt(upoPath string, res *api.SendResult, invoice []byte) error {
	upo, err := res.UPO, res.UPOErr
	if err == nil {
		err = checkReceipt(upo, res.KsefNumber, api.SHA256B64(invoice))
	}
	if err == nil {
		err = writeNew(upoPath, upo)
	}
	if err != nil {
		return noReceipt(res.KsefNumber, res.Session, upoPath, err)
	}

	return nil
}

// saveDuplicateReceipt saves the receipt of the invoice KSeF already holds,
// once it names this file's hash under the original's KSeF number. number is
// the invoice number, for the error text only. held says the receipt confirmed
// that this file is in KSeF, even when it could not be saved.
func saveDuplicateReceipt(path string, res *api.SendResult, invoice []byte, number string) (held bool, err error) {
	upoPath := upoPathOf(path)
	if res.UPOErr != nil {
		return false, unconfirmedReceipt(res.KsefNumber, res.Session, upoPath, res.UPOErr)
	}

	covers, err := api.ReceiptCovers(res.UPO, res.KsefNumber, api.SHA256B64(invoice))
	if err != nil {
		return false, unconfirmedReceipt(res.KsefNumber, res.Session, upoPath, err)
	}
	if !covers {
		return false, fmt.Errorf("KSeF already holds invoice %s as %s with other content than %s - "+
			"nothing was sent; ksef pull %s shows what KSeF holds",
			number, res.KsefNumber, path, res.KsefNumber)
	}

	if err := writeNew(upoPath, res.UPO); err != nil {
		return true, noReceipt(res.KsefNumber, res.Session, upoPath, err)
	}

	return true, nil
}
