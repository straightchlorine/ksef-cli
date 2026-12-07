package main

import (
	"errors"
	"fmt"
	"os"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api"
	"codeberg.org/piotrkrzysztof/ksef-cli/internal/text"
)

// reportInvoices prints one line for each invoice of a session. It is an error
// when one was rejected or is still processing.
func reportInvoices(invoices []api.InvoiceState) error {
	waiting, rejected := 0, 0
	for _, inv := range invoices {
		switch {
		case inv.Status.Pending():
			waiting++
			fmt.Printf("%s %s still processing (%s)\n", tag(os.Stdout, cyan, "WAIT"),
				text.Printable(inv.InvoiceNumber), inv.Status.Text())
		case inv.Status.Code == 200:
			fmt.Printf("%s %s accepted, KSeF number %s\n", tag(os.Stdout, green, "OK"),
				text.Printable(inv.InvoiceNumber), paint(os.Stdout, bold, text.Printable(inv.KsefNumber)))
		default:
			rejected++
			fmt.Printf("%s %s rejected: %s\n", tag(os.Stdout, red, "FAIL"),
				text.Printable(inv.InvoiceNumber), inv.Status.Text())
			reportDuplicate(inv)
		}
	}

	switch {
	case rejected > 0:
		return fmt.Errorf("%d of %d rejected", rejected, len(invoices))
	case waiting > 0:
		return fmt.Errorf("%d of %d still processing - check again in a while",
			waiting, len(invoices))
	}

	return nil
}

// reportDuplicate prints the next step for an invoice KSeF finished as a
// duplicate that names the session of the original: the original's receipt is
// the one to save.
func reportDuplicate(inv api.InvoiceState) {
	session := text.Printable(inv.Status.Extensions["originalSessionReferenceNumber"])
	if inv.Status.Code != 440 || !api.ReferencePattern.MatchString(session) {
		return
	}

	field(os.Stdout, "next", "ksef status "+session+" FILE.upo.xml")
}

// cmdStatus shows what became of the invoices sent in a session, for a send
// that ended before KSeF gave its verdict. With UPO_FILE it saves the receipt.
func cmdStatus(args []string) error {
	flags := commandFlags("status")
	if err := parseFlags(flags, args); err != nil {
		return err
	}
	if flags.NArg() < 1 || flags.NArg() > 2 {
		return usageErr("status", "status needs SESSION and an optional UPO_FILE")
	}

	args = flags.Args()
	if err := sessionArg.check(args[0]); err != nil {
		return err
	}

	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	c := newClient(cfg.Connection)
	state, err := c.SessionStatus(args[0], len(args) == 2)
	if err != nil {
		return advised(c, err)
	}
	if len(state.Invoices) == 0 {
		return fmt.Errorf("no invoice reached this session (%s)", state.Status.Text())
	}

	if err := reportInvoices(state.Invoices); err != nil {
		return err
	}

	if len(args) == 1 {
		if len(state.Invoices) == 1 {
			hint("Save its receipt with: ksef status " + args[0] + " FILE.upo.xml")
		}

		return nil
	}

	return saveStatusReceipt(args[1], state)
}

// saveStatusReceipt saves the receipt of the session's one invoice to upoFile.
func saveStatusReceipt(upoFile string, state *api.SessionState) error {
	if len(state.Invoices) != 1 {
		return fmt.Errorf("the session holds %d invoices, one UPO_FILE does not fit them",
			len(state.Invoices))
	}
	if state.UPOErr != nil {
		return state.UPOErr
	}

	return saveReceipt(upoFile, state.UPO, state.Invoices[0].KsefNumber)
}

// receiptFitsFile refuses a body that is no receipt naming the invoice's KSeF
// number. It also refuses a receipt for other content than the invoice file
// beside upoFile, found by the name: FILE.upo.xml belongs to FILE.xml. Without
// such a file the number is all there is to check.
func receiptFitsFile(upoFile string, upo []byte, number string) error {
	if err := api.ReceiptNames(upo, number); err != nil {
		return fmt.Errorf("the answer is not a receipt for %s: %w - nothing was saved",
			text.Printable(number), err)
	}

	invoicePath, ok := invoicePathOf(upoFile)
	if !ok {
		return nil
	}

	invoice, err := os.ReadFile(invoicePath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}

	covers, err := api.ReceiptCovers(upo, number, api.SHA256B64(invoice))
	if err != nil {
		return fmt.Errorf("the answer is not a receipt: %w - nothing was saved", err)
	}
	if !covers {
		return fmt.Errorf("the receipt is for other content than %s - nothing was saved",
			invoicePath)
	}

	return nil
}

// saveReceipt writes a receipt to a file that does not exist yet, once
// receiptFitsFile accepts it for the invoice with this KSeF number.
func saveReceipt(path string, upo []byte, number string) error {
	if err := receiptFitsFile(path, upo, number); err != nil {
		return err
	}

	if err := writeNew(path, upo); err != nil {
		return err
	}

	field(os.Stdout, "UPO", path)

	return nil
}
