package main

import (
	"errors"
	"fmt"
	"os"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/fa3"
)

// saveInvoice writes a pulled invoice to a file that does not exist yet and
// shows what it says.
func saveInvoice(path string, invoice []byte, env string) error {
	err := writeNew(path, invoice)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%s exists - pull does not overwrite files", path)
	}
	if err != nil {
		return err
	}

	fmt.Printf("%s saved %s (%s)\n", tag(os.Stdout, green, "OK"), path, envTag(os.Stdout, env))

	if head, err := fa3.ParseHead(invoice); err == nil {
		printSummary(os.Stdout, head)
	}

	return nil
}

// cmdPull fetches an invoice as KSeF stored it, to stdout or to a file.
func cmdPull(args []string) error {
	flags := commandFlags("pull")
	if err := parseFlags(flags, args); err != nil {
		return err
	}
	if flags.NArg() < 1 || flags.NArg() > 2 {
		return usageErr("pull", "pull needs KSEF_NUMBER and an optional OUT_FILE")
	}

	args = flags.Args()
	if err := ksefNumberArg.check(args[0]); err != nil {
		return err
	}

	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	c := newClient(cfg.Connection)
	invoice, err := c.PullInvoice(args[0])
	if err != nil {
		return advised(c, err)
	}

	if len(args) == 2 {
		return saveInvoice(args[1], invoice, cfg.Env)
	}

	head, _ := fa3.ParseHead(invoice) // nil when the answer is no FA invoice

	return showInvoice(invoice, head, args[0]+" ("+envTag(os.Stderr, cfg.Env)+")", nil)
}
