package main

import (
	"fmt"
	"os"
	"time"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api"
	"codeberg.org/piotrkrzysztof/ksef-cli/internal/fa3"
	"codeberg.org/piotrkrzysztof/ksef-cli/internal/text"
)

// sent is what a send reports: the invoice as KSeF holds it and where the
// receipt was saved.
type sent struct {
	KsefNumber string
	Session    string // what ksef status takes
	Head       *fa3.Head
	UPOPath    string // empty when the receipt could not be saved
	VerifyURL  string
	Already    bool // KSeF had the invoice from an earlier send; the session is that one
}

// sendFile sends one invoice file, the bytes that were read and checked, and
// saves the UPO receipt next to it. No receipt file may exist beside f.Path yet.
//
// When KSeF holds the invoice but the receipt could not be saved, the result
// comes back together with the error.
func sendFile(c *api.Client, f invoiceFile) (*sent, error) {
	head := f.Head

	if err := checkSellerNIP(c.NIP, head); err != nil {
		return nil, fmt.Errorf("%s: %w", f.Path, err)
	}

	verifyURL, err := api.VerificationURL(c.Env, head.SellerNIP, head.IssueDate, f.XML)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", f.Path, err)
	}

	res, err := c.SendInvoice(f.XML, api.FormCode(head.Form))
	if err != nil {
		return nil, advised(c, err)
	}

	done := &sent{KsefNumber: res.KsefNumber, Session: res.Session, Head: head,
		VerifyURL: verifyURL, Already: res.Already}
	upoPath := upoPathOf(f.Path)

	if res.Already {
		held, err := saveDuplicateReceipt(f.Path, res, f.XML, head.Number)
		if !held {
			return nil, err
		}

		if err == nil {
			done.UPOPath = upoPath
		}

		return done, err
	}

	err = saveSentReceipt(upoPath, res, f.XML)
	if err == nil {
		done.UPOPath = upoPath
	}

	return done, err
}

// checkSellerNIP refuses an invoice whose seller is not the NIP the client logs
// in as. An empty nip is no NIP to compare with: sendClient takes the seller's.
func checkSellerNIP(nip string, head *fa3.Head) error {
	if nip == "" || nip == head.SellerNIP {
		return nil
	}

	return fmt.Errorf("the invoice's seller NIP %s is not the NIP of the config, %s; "+
		"KSeF would refuse it", text.Printable(head.SellerNIP), text.Printable(nip))
}

// checkIssueDate compares the invoice's date (P_1) with the day KSeF will
// receive it, in Poland. A later date is an error: KSeF rejects it. An earlier
// one is a warning: KSeF records the invoice as Offline. warned says whether
// there is a warning.
func checkIssueDate(h *fa3.Head, now time.Time) (warning string, warned bool, err error) {
	issued, err := time.Parse(time.DateOnly, h.IssueDate)
	if err != nil {
		return "", false, fmt.Errorf("invoice date P_1: %w", err)
	}

	today, err := fa3.InPoland(now)
	if err != nil {
		return "", false, err
	}

	switch d := issued.Format(time.DateOnly); {
	case d > today:
		return "", false, fmt.Errorf("the invoice is dated %s, after today, %s, and KSeF rejects "+
			"an invoice dated later than the day it arrives - nothing was sent", d, today)
	case d < today:
		return fmt.Sprintf("the invoice is dated %s and sent %s: KSeF will record it as "+
			"Offline with %s as its issue date; "+
			"an invoice dated earlier has to reach KSeF by the next working day after the day "+
			"it was issued (art. 106nda ust. 2 of the VAT act)", d, today, d), true, nil
	}

	return "", false, nil
}

// cmdSend sends FILE.xml without asking. Only convert --send asks first.
func cmdSend(args []string) error {
	flags := commandFlags("send")
	if err := parseFlags(flags, args); err != nil {
		return err
	}
	if flags.NArg() != 1 {
		return usageErr("send", "send needs exactly one FILE.xml")
	}

	args = flags.Args()
	if err := alreadySent(args[0]); err != nil {
		return err
	}

	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	f, err := readInvoice(args[0])
	if err != nil {
		return err
	}

	if err := checkSellerNIP(cfg.NIP, f.Head); err != nil {
		return fmt.Errorf("%s: %w", f.Path, err)
	}

	warning, warned, err := checkIssueDate(f.Head, timeNow())
	if err != nil {
		return fmt.Errorf("%s: %w", f.Path, err)
	}
	if warned {
		warn(warning)
	}

	return sendAndReport(sendClient(cfg.Connection, f.Head), f, summarise)
}

// sendClient is the client for sending the invoice head describes: it logs in
// as the configured NIP, or as the invoice's seller when the config has none.
func sendClient(conn Connection, head *fa3.Head) *api.Client {
	c := newClient(conn)
	if c.NIP == "" {
		c.NIP = head.SellerNIP
	}

	return c
}

// summarise prints what an invoice says, for a send whose caller has not
// shown it yet.
func summarise(head *fa3.Head) { printSummary(os.Stdout, head) }

// sendAndReport sends the file and prints the outcome. It calls afterAccepted,
// when given, right after the first outcome line. When the invoice is in KSeF
// but its receipt could not be saved, it prints the outcome and returns that
// error.
func sendAndReport(c *api.Client, f invoiceFile, afterAccepted func(*fa3.Head)) error {
	fmt.Printf("Sending %s to KSeF (%s)...\n", f.Path, envTag(os.Stdout, c.Env))
	res, err := sendFile(c, f)
	if res == nil {
		return err
	}

	if res.Already {
		fmt.Printf("%s already in KSeF as %s (sent in session %s)\n",
			tag(os.Stdout, green, "OK"), paint(os.Stdout, bold, res.KsefNumber), res.Session)
	} else {
		fmt.Printf("%s accepted, KSeF number %s\n", tag(os.Stdout, green, "OK"),
			paint(os.Stdout, bold, res.KsefNumber))
	}

	if afterAccepted != nil {
		afterAccepted(res.Head)
	}

	if !res.Already {
		field(os.Stdout, "session", res.Session)
	}
	field(os.Stdout, "UPO", res.UPOPath)
	field(os.Stdout, "verify", res.VerifyURL)

	return err
}
