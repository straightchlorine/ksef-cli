package fa3

import (
	"bytes"
	_ "embed"
	"regexp"
	"strings"
	"text/template"
	"time"
)

var createdTag = regexp.MustCompile(`<DataWytworzeniaFa>[^<]*</DataWytworzeniaFa>`)

// SameInvoice says whether two renderings are one invoice: they differ at most
// in the time DataWytworzeniaFa carries.
func SameInvoice(a, b []byte) bool {
	return bytes.Equal(createdTag.ReplaceAll(a, nil), createdTag.ReplaceAll(b, nil))
}

//go:embed fa3.xml.tmpl
var xmlTemplate string

// faTemplate is parsed once. esc escapes the plain string fields, so that
// Render writes well-formed XML even for an invoice nobody validated.
var faTemplate = template.Must(template.New("fa3").Funcs(template.FuncMap{
	"inc": func(i int) int { return i + 1 },
	"esc": func(s string) string { return Text(s).String() },
}).Parse(xmlTemplate))

const defaultExemption = "art. 113 ust. 1 ustawy z dnia 11 marca 2004 r. " +
	"o podatku od towarów i usług"

// Descriptions are the line descriptions followed by the extras. Blanks in a
// value collapse to single spaces. FA(3) caps a key and a value at 256
// characters, so a longer key is cut and a longer value is split into entries.
func (inv *Invoice) Descriptions() []Extra {
	all := []Extra{}
	for i, l := range inv.Lines {
		if l.Description != "" {
			all = append(all, Extra{Line: i + 1, Key: "Opis", Value: l.Description})
		}
	}
	all = append(all, inv.Extras...)

	var out []Extra
	for _, e := range all {
		key := cutKey(e.Key)
		for v := []rune(strings.Join(strings.Fields(string(e.Value)), " ")); len(v) > 0; {
			n := min(len(v), 256)
			out = append(out, Extra{Line: e.Line, Key: key, Value: Text(v[:n])})
			v = v[n:]
		}
	}

	return out
}

// cutKey is the key as far as FA(3) takes it, 256 characters.
func cutKey(k Text) Text {
	key := []rune(string(k))

	return Text(key[:min(len(key), 256)])
}

// Render writes the invoice as FA(3) XML. Call Normalise and Validate first.
// The invoice itself is left as it is: the creation time and the default
// exemption basis go into a copy.
func (inv *Invoice) Render(now time.Time) ([]byte, error) {
	page := *inv
	page.Created = now.UTC().Format("2006-01-02T15:04:05Z")
	if page.Exemption == "" && page.VATRate == 0 {
		page.Exemption = defaultExemption
	}

	var out bytes.Buffer
	if err := faTemplate.Execute(&out, &page); err != nil {
		return nil, err
	}

	return out.Bytes(), nil
}
