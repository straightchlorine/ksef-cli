package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/fa3"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/convert"
)

// checkConvertFiles checks the files convert was given: INVOICE and an optional
// OUT.xml, which --send makes of INVOICE's name when it is not given.
func checkConvertFiles(files []string, send bool) ([]string, error) {
	if len(files) < 1 || len(files) > 2 {
		return nil, usageErr("convert", "convert needs INVOICE and an optional OUT.xml, after any options")
	}

	for _, f := range files {
		if strings.HasPrefix(f, "-") {
			return nil, usageErr("convert", "options go before the files, got %q after them", f)
		}
	}

	if send && len(files) == 1 {
		// send needs a file: the invoice goes next to its source
		files = append(files, strings.TrimSuffix(files[0], filepath.Ext(files[0]))+".xml")
	}

	return files, nil
}

// usageError is a command line that cannot work as it stands, or a command run
// where it cannot ask what it needs to ask. The program exits with 2 for it.
type usageError struct{ msg string }

func (e *usageError) Error() string { return e.msg }

// outputWords are the words of the messages about OUT.xml, which name the
// command that writes it.
type outputWords struct {
	command string // convert
	source  string // INVOICE
	noun    string // conversion
	done    string // converted
}

var (
	convertWords = outputWords{"convert", "INVOICE", "conversion", "converted"}
	correctWords = outputWords{"correct", "ORIGINAL.xml", "correction", "corrected"}
)

// checkOutputFile refuses an OUT.xml that is the invoice itself, or an OUT.xml
// whose invoice was already sent (its .upo.xml exists).
func checkOutputFile(w outputWords, invoice, out string) error {
	if sameFile(invoice, out) {
		return errors.New("OUT.xml is the same file as " + w.source + " - name another OUT.xml")
	}

	// the file KSeF holds must stay as it was sent
	if upo, sent := receiptOf(out); sent {
		return fmt.Errorf("%s was already sent (%s exists) - %s to another file", out, upo, w.command)
	}

	return nil
}

// settleOutputFile writes the converted invoice to path and returns what the
// file holds. A file that is the same invoice stays as it is: if it was sent,
// KSeF holds these very bytes, and only they match its duplicate answer. A
// file that differs is replaced only when yes is set or the user says yes; with
// no terminal to ask on it is a usage error, and on a no the file stays and the
// error ends the command, so that nothing reads it as a declined send.
func settleOutputFile(w outputWords, path string, out []byte, yes bool) ([]byte, error) {
	prepared, err := os.ReadFile(path)
	switch {
	case err == nil && fa3.SameInvoice(prepared, out):
		fmt.Printf("%s %s is kept: the invoice has not changed since it was prepared\n",
			tag(os.Stdout, cyan, "INFO"), path)

		return prepared, nil
	case err == nil:
		if err := confirmReplace(w, path, yes); err != nil {
			return nil, err
		}
	case !errors.Is(err, fs.ErrNotExist):
		return nil, err
	}

	if err := replaceFile(path, out, 0o644); err != nil {
		return nil, err
	}

	fmt.Printf("%s wrote %s\n", tag(os.Stdout, green, "OK"), path)

	return out, nil
}

// confirmReplace asks whether the file at path, which differs from the
// conversion, may be replaced. It is an error unless the answer is yes.
func confirmReplace(w outputWords, path string, yes bool) error {
	if yes {
		return nil
	}

	replace, err := confirm(path + " exists and differs from this " + w.noun + "; " +
		"if it was sent, keep it (ksef status). Replace it?")
	if err != nil {
		return &usageError{path + " exists and differs from this " + w.noun + " and there is no " +
			"terminal to ask on - run " + w.command + " on a terminal or pass --yes"}
	}
	if !replace {
		return fmt.Errorf("%s left as it was; nothing %s or sent", path, w.done)
	}

	return nil
}

// promptAndSend asks whether to send f, the file just written, and sends it on
// a yes. A no is not an error.
func promptAndSend(cfg *Config, f invoiceFile) error {
	// no use asking about a send that would be refused
	if err := checkSellerNIP(cfg.NIP, f.Head); err != nil {
		return fmt.Errorf("%s: %w", f.Path, err)
	}

	yes, err := confirm("Send it to KSeF (" + envTag(os.Stdout, cfg.Env) + ")?")
	if err != nil {
		return fmt.Errorf("%w - not sent; send it with: ksef send %s", err, f.Path)
	}
	if !yes {
		fmt.Println("Not sent. Send it later with: ksef send " + f.Path)
		return nil
	}

	// another send of this file may have finished while the question waited
	if err := alreadySent(f.Path); err != nil {
		return err
	}

	return sendAndReport(sendClient(cfg.Connection, f.Head), f, nil)
}

// writeConverted writes the invoice to path, shows what it says, and returns
// what the file holds.
func writeConverted(path string, conv *convert.Result, warnings []string, yes bool) ([]byte, error) {
	out, err := settleOutputFile(convertWords, path, conv.XML, yes)
	if err != nil {
		return nil, err
	}

	printSummary(os.Stdout, conv.Head)

	for _, n := range conv.Notes {
		field(os.Stdout, n.Label, n.Text)
	}

	for _, w := range warnings {
		warn(w)
	}

	return out, nil
}

// draftInvoice converts the draft in the file and collects the warnings to
// show with the result; it prints nothing. The rate NBP gave is in the result
// for the caller to show. When the invoice is to be sent, a date that KSeF would
// reject is an error here, before anything is written: a file KSeF would reject
// is not worth writing.
func draftInvoice(path string, o convertFlags) (*convert.Result, []string, error) {
	in, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}

	now := timeNow()
	conv, err := convert.Draft(in, o.Options, now, nbpLookup)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}

	warnings := conv.Warnings
	if o.Send {
		dated, warned, err := checkIssueDate(conv.Head, now)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", path, err)
		}
		if warned {
			warnings = append(warnings, dated)
		}
	}

	return conv, warnings, nil
}

// printRate says which NBP table the rate of a converted invoice comes from.
// It says nothing for a rate that was typed.
func printRate(conv *convert.Result) {
	if r := conv.Rate; r != nil {
		fmt.Fprintf(os.Stderr, "%s NBP %s rate %s (table %s, %s)\n",
			tag(os.Stderr, cyan, "INFO"), conv.Head.Currency, r.Mid, r.Table, r.Date)
	}
}

// convertToStdout shows the converted invoice and its warnings.
func convertToStdout(name string, conv *convert.Result, warnings []string) error {
	err := showInvoice(conv.XML, conv.Head, "converted "+name, conv.Notes)
	for _, w := range warnings {
		warn(w)
	}

	return err
}

// convertToFile writes the converted invoice to out, and with --send offers to
// send it.
func convertToFile(cfg *Config, o convertFlags, out string, conv *convert.Result,
	warnings []string) error {
	written, err := writeConverted(out, conv, warnings, o.Yes)
	if err != nil {
		return err
	}

	if !o.Send {
		fmt.Println(paint(os.Stdout, dim, "Review it, then: ksef send "+out+
			"  (convert --send does both)"))
		return nil
	}

	return promptAndSend(cfg, invoiceFile{Path: out, XML: written, Head: conv.Head})
}

// cmdConvert converts an Invoify draft to FA(3) XML: to stdout, or to a file
// that --send then offers to send.
func cmdConvert(args []string) error {
	// the options are read first: -h and a bad option do no work and need no config
	var probe convertFlags
	if err := parseOptions(convertFlagSet(&probe), args); err != nil {
		return err
	}

	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	o, files, err := mergeConvertOptions(cfg.ConvertOptions, args)
	if err != nil {
		return err
	}

	files, err = checkConvertFiles(files, o.Send)
	if err != nil {
		return err
	}
	if len(files) == 2 {
		if err := checkOutputFile(convertWords, files[0], files[1]); err != nil {
			return err
		}
	}

	conv, warnings, err := draftInvoice(files[0], o)
	if err != nil {
		return err
	}

	printRate(conv)

	if len(files) == 1 {
		return convertToStdout(files[0], conv, warnings)
	}

	return convertToFile(cfg, o, files[1], conv, warnings)
}
