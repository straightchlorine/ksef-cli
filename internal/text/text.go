// Package text cleans and joins the pieces of text that reach a terminal. It
// knows nothing of KSeF, invoices or commands.
package text

import "strings"

// Printable makes text that came from someone else safe for a line of the
// terminal. New lines, tabs, form feeds and vertical tabs become a space. The
// other C0 characters, DEL, the C1 characters and the invisible and bidirectional
// formatting characters are dropped. Invalid UTF-8 becomes U+FFFD.
func Printable(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t' || r == '\f' || r == '\v':
			return ' '
		case r < ' ' || r >= 0x7f && r <= 0x9f || hidden(r):
			return -1
		}

		return r
	}, s)
}

// PrintableLines is Printable for text of many lines, such as an XML document that
// came from someone else, written to a terminal. New lines stay and a tab becomes two
// spaces, so the layout holds. Every other control character, DEL, the C1
// characters and the invisible and bidirectional formatting characters are dropped,
// a carriage return and an escape among them. Invalid UTF-8 becomes U+FFFD.
func PrintableLines(s string) string {
	var b strings.Builder
	b.Grow(len(s))

	for _, r := range s {
		switch {
		case r == '\n':
			b.WriteRune(r)
		case r == '\t':
			b.WriteString("  ")
		case r < ' ' || r >= 0x7f && r <= 0x9f || hidden(r):
		default:
			b.WriteRune(r)
		}
	}

	return b.String()
}

// hidden says whether r is a character that draws nothing but can reorder or
// disguise the text around it: zero-width and direction marks, embeddings,
// isolates, invisible operators and the byte order mark.
func hidden(r rune) bool {
	switch {
	case r >= 0x200b && r <= 0x200f,
		r >= 0x202a && r <= 0x202e,
		r >= 0x2060 && r <= 0x2064,
		r >= 0x2066 && r <= 0x2069,
		r == 0xfeff:
		return true
	}

	return false
}

// Joined joins the non-empty parts.
func Joined(sep string, parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}

	return strings.Join(kept, sep)
}
