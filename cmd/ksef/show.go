package main

import (
	"bytes"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/convert"
	"codeberg.org/piotrkrzysztof/ksef-cli/internal/fa3"
	"codeberg.org/piotrkrzysztof/ksef-cli/internal/text"
)

var (
	xmlTag  = regexp.MustCompile(`<[^>]+>`)
	xmlName = regexp.MustCompile(`^(</?)([^\s/>]+)`)
	xmlAttr = regexp.MustCompile(`([^\s=]+)=("[^"]*")`)
)

// colourXML colours tag names, attributes and attribute values, and dims the
// brackets. Text between tags is left as it is, so the values stand out.
func colourXML(b []byte) []byte {
	esc := func(colour, s string) string { return "\x1b[" + colour + "m" + s + "\x1b[0m" }
	return xmlTag.ReplaceAllFunc(b, func(tag []byte) []byte {
		s := string(tag)
		if strings.HasPrefix(s, "<?") || strings.HasPrefix(s, "<!") {
			return []byte(esc(dim, s))
		}

		end := ">"
		if strings.HasSuffix(s, "/>") {
			end = "/>"
		}

		s = strings.TrimSuffix(s, end)
		s = xmlAttr.ReplaceAllString(s, esc(yellow, "$1")+esc(dim, "=")+esc(green, "$2"))
		s = xmlName.ReplaceAllString(s, esc(dim, "$1")+esc(cyan, "$2"))

		return []byte(s + esc(dim, end))
	})
}

// forTerminal is an invoice XML that came from KSeF, made safe to show on a terminal:
// text.PrintableLines drops every control character and formatting character, so that
// nothing in the invoice can steer the terminal, and tabs become two spaces. With colour
// set it also colours the tags.
func forTerminal(invoice []byte, colour bool) []byte {
	out := []byte(text.PrintableLines(string(invoice)))
	if colour {
		out = colourXML(out)
	}

	return out
}

// showInvoice writes an invoice XML to stdout. On a terminal, coloured or not, it is
// cleaned first by forTerminal, and coloured when the terminal takes colours; to a file
// or a pipe the bytes are written untouched, which is the contract of ksef pull. A
// terminal on stderr gets the status line and the summary after it, also when stdout
// goes to a file. head is the invoice read back, nil when it cannot be read.
func showInvoice(invoice []byte, head *fa3.Head, status string, notes []convert.Note) error {
	out := invoice
	if isTerminal(os.Stdout) {
		out = forTerminal(invoice, colours(os.Stdout))
	}

	if _, err := os.Stdout.Write(out); err != nil {
		return err
	}

	if !isTerminal(os.Stderr) {
		return nil
	}
	if isTerminal(os.Stdout) && !bytes.HasSuffix(out, []byte("\n")) {
		fmt.Fprintln(os.Stderr)
	}

	fmt.Fprintln(os.Stderr, tag(os.Stderr, green, "OK"), status)
	if head != nil {
		printSummary(os.Stderr, head)
	}

	for _, n := range notes {
		field(os.Stderr, n.Label, n.Text)
	}

	return nil
}

// prefixed is prefix+s, or nothing when s is empty.
func prefixed(prefix, s string) string {
	if s == "" {
		return ""
	}
	return prefix + s
}

// printSummary shows what an invoice says, as labelled lines. Only the first
// three items are listed.
func printSummary(w *os.File, h *fa3.Head) {
	b := h.Buyer
	buyerID := text.Joined(" ", prefixed("NIP ", b.NIP), prefixed("VAT ", b.KodUE+b.NrVatUE),
		prefixed("id ", b.NrID))
	issued := prefixed("issued ", text.Joined(" in ", h.IssueDate, h.Place))

	field(w, "invoice", text.Joined(", ", h.Number, issued,
		prefixed("sale ", h.SaleDate), prefixed("sale ", text.Joined(" to ", h.SaleFrom, h.SaleTo))))
	field(w, "seller", text.Joined(", ", h.SellerName, prefixed("NIP ", h.SellerNIP)))
	field(w, "buyer", text.Joined(", ", b.Name, buyerID))

	printItems(w, h.Lines)
	printTotals(w, h)

	form, _ := fa3.PaymentName(h.PayForm)

	field(w, "payment", text.Joined(", ", form, prefixed("due ", h.DueDate),
		prefixed("paid ", h.PaidDate)))
	field(w, "order", h.Order)
	field(w, "extra", strings.Join(slices.Compact(slices.Clone(h.Extras)), ", "))
}

// printItems lists the first three lines of an invoice, then how many more there are.
// The items of a correction are labelled "before" and "after".
func printItems(w *os.File, lines []fa3.HeadLine) {
	corrects := slices.ContainsFunc(lines, func(l fa3.HeadLine) bool { return l.Before == "1" })

	for i, l := range lines {
		if i == 3 {
			field(w, "item", fmt.Sprintf("... and %d more", len(lines)-i))
			break
		}

		price := text.Joined(" x ", text.Joined(" ", l.Quantity, l.Unit), l.Price+l.NetPrice)
		vat := ""
		if _, err := strconv.Atoi(l.VATRate); err == nil {
			vat = "net + " + l.VATRate + "% VAT"
		}

		label := "item"
		switch {
		case l.Before == "1":
			label = "before"
		case corrects:
			label = "after"
		}

		field(w, label, text.Joined(", ", l.Name, price, vat))
	}
}

// printTotals shows the total with its currency, rate and VAT, and the note of an
// EU service outside Polish VAT.
func printTotals(w *os.File, h *fa3.Head) {
	rate := ""
	if len(h.Lines) > 0 {
		rate = h.Lines[0].Rate
	}

	total := text.Joined(" ", h.Total, h.Currency, prefixed("at ", rate))
	vat := text.Joined(" + ", h.VAT1, h.VAT2, h.VAT3)
	field(w, "total", text.Joined(", ", total, prefixed("of which VAT ", vat)))

	if h.EUNet == "" {
		return
	}

	reverse := ""
	if h.Reverse == "1" {
		reverse = "reverse charge"
	}

	field(w, "VAT", text.Joined(", ", "np II, outside Polish VAT (art. 100 ust. 1 pkt 4)", reverse))
}
