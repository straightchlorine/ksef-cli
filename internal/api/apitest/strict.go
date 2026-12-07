package apitest

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// kind is the JSON type of a value.
type kind int

const (
	kindString kind = iota + 1
	kindInteger
	kindNumber
	kindBool
	kindObject
	kindArray
	kindNull
)

// String names the kind with its article, for a message.
func (k kind) String() string {
	return [...]string{kindString: "a string", kindInteger: "an integer", kindNumber: "a number",
		kindBool: "a boolean", kindObject: "an object", kindArray: "an array", kindNull: "null"}[k]
}

// kindOf is the kind of a value decoded from JSON.
func kindOf(v any) kind {
	switch v := v.(type) {
	case string:
		return kindString
	case float64:
		if v == math.Trunc(v) {
			return kindInteger
		}

		return kindNumber
	case bool:
		return kindBool
	case map[string]any:
		return kindObject
	case []any:
		return kindArray
	}

	return kindNull
}

// field is what the specification says of one key: the kind of its value and,
// for an object, the shape of that.
type field struct {
	kind kind
	sub  shape
}

// accepts says whether a value of kind got fits the field. Every integer is
// also a number.
func (f field) accepts(got kind) bool {
	return got == f.kind || f.kind == kindNumber && got == kindInteger
}

// shape is the set of JSON keys a request body has, nested, with the kind of
// each value. The names and kinds are KSeF's, copied by hand from its OpenAPI
// specification (open-api.json, the request schema of each endpoint), and are
// compared exactly, case included. The fake holds the client to the spelling of
// the specification.
type shape map[string]field

var (
	str     = field{kind: kindString}
	integer = field{kind: kindInteger}
)

// object is the field of an object with these keys.
func object(sub shape) field { return field{kind: kindObject, sub: sub} }

// The keys the client sends with each request. Optional keys of the
// specification appear only where the client sends them.
var (
	// POST /auth/ksef-token: InitTokenAuthenticationRequest
	tokenShape = shape{
		"challenge":         str,
		"contextIdentifier": object(shape{"type": str, "value": str}),
		"encryptedToken":    str,
		"publicKeyId":       str,
	}

	// POST /sessions/online: OpenOnlineSessionRequest
	openSessionShape = shape{
		"formCode": object(shape{"systemCode": str, "schemaVersion": str, "value": str}),
		"encryption": object(shape{
			"encryptedSymmetricKey": str,
			"initializationVector":  str,
			"publicKeyId":           str,
		}),
	}

	// POST /sessions/online/{referenceNumber}/invoices: SendInvoiceRequest
	sendInvoiceShape = shape{
		"invoiceHash":             str,
		"invoiceSize":             integer,
		"encryptedInvoiceHash":    str,
		"encryptedInvoiceSize":    integer,
		"encryptedInvoiceContent": str,
	}

	// POST /invoices/query/metadata: InvoiceQueryFilters
	metadataShape = shape{
		"subjectType": str,
		"dateRange":   object(shape{"dateType": str, "from": str, "to": str}),
	}
)

// param is a query parameter of the specification: its name and a check of
// its value, which says what is wrong with one or returns "".
type param struct {
	name  string
	check func(value string) string
}

// integerBetween accepts an integer from lo to hi.
func integerBetween(lo, hi int) func(string) string {
	return func(value string) string {
		if n, err := strconv.Atoi(value); err != nil || n < lo || n > hi {
			return fmt.Sprintf("%q is not an integer from %d to %d", value, lo, hi)
		}

		return ""
	}
}

// oneOf accepts one of the values given.
func oneOf(allowed ...string) func(string) string {
	return func(value string) string {
		if !slices.Contains(allowed, value) {
			return fmt.Sprintf("%q is none of %s", value, strings.Join(allowed, ", "))
		}

		return ""
	}
}

// The query parameters the client sends, from the specification.
var (
	// POST /invoices/query/metadata
	metadataQuery = []param{
		{"pageOffset", integerBetween(0, math.MaxInt32)},
		{"pageSize", integerBetween(10, 250)},
		{"sortOrder", oneOf("Asc", "Desc")},
	}

	// GET /sessions/{referenceNumber}/invoices
	sessionInvoicesQuery = []param{{"pageSize", integerBetween(10, 1000)}}
)

// maxQueryRange is the longest date range KSeF takes in one metadata query.
const maxQueryRange = 100 * 24 * time.Hour

// rangeProblem is what is wrong with the date range of a metadata query, or "".
func rangeProblem(from, to time.Time) string {
	switch {
	case !to.After(from):
		return "dateRange.to is not after dateRange.from"
	case to.UTC().Sub(from.UTC()) > maxQueryRange:
		return "dateRange is longer than 100 days in UTC"
	}

	return ""
}

// paths lists every key of the shape as a dotted path, sorted.
func (sh shape) paths(prefix string) []string {
	var out []string
	for k, f := range sh {
		out = append(out, prefix+k)
		out = append(out, f.sub.paths(prefix+k+".")...)
	}
	sort.Strings(out)

	return out
}

// jsonPaths lists every key of a decoded JSON object as a dotted path, sorted.
// An array or a scalar has no keys.
func jsonPaths(v any, prefix string) []string {
	obj, ok := v.(map[string]any)
	if !ok {
		return nil
	}

	var out []string
	for k, sub := range obj {
		out = append(out, prefix+k)
		out = append(out, jsonPaths(sub, prefix+k+".")...)
	}
	sort.Strings(out)

	return out
}

// kindProblems lists the values of a decoded JSON object whose kind is not the
// one the shape gives. A key the shape does not name is for differences.
func kindProblems(v any, want shape, prefix string) []string {
	obj, ok := v.(map[string]any)
	if !ok {
		return nil
	}

	var out []string
	for _, k := range slices.Sorted(maps.Keys(want)) {
		value, present := obj[k]
		if !present {
			continue
		}

		if got := kindOf(value); !want[k].accepts(got) {
			out = append(out, fmt.Sprintf("%s%s is %s, the specification has %s",
				prefix, k, got, want[k].kind))
		}

		out = append(out, kindProblems(value, want[k].sub, prefix+k+".")...)
	}

	return out
}

// differences says how two lists of key paths differ, or "" for none.
func differences(got, want []string) string {
	var extra, missing []string
	for _, k := range got {
		if !slices.Contains(want, k) {
			extra = append(extra, k)
		}
	}
	for _, k := range want {
		if !slices.Contains(got, k) {
			missing = append(missing, k)
		}
	}

	var parts []string
	if len(extra) > 0 {
		parts = append(parts, "keys the specification does not name: "+strings.Join(extra, ", "))
	}
	if len(missing) > 0 {
		parts = append(parts, "keys missing: "+strings.Join(missing, ", "))
	}

	return strings.Join(parts, "; ")
}

// body reads the request body of the named request, records it for Bodies and
// compares its keys with want, exactly. A body that differs fails the test and
// is answered with 400, and ok is then false. A nil want means the request has
// no body.
func (s *Server) body(
	t *testing.T, w http.ResponseWriter, r *http.Request, name string, want shape,
) (body []byte, ok bool) {
	t.Helper()

	body, err := io.ReadAll(r.Body)
	if err != nil {
		t.Errorf("%s: reading the body: %v", name, err)
		w.WriteHeader(http.StatusBadRequest)

		return nil, false
	}

	s.record(name, body)

	if problem := bodyProblem(body, want); problem != "" {
		t.Errorf("%s: %s", name, problem)
		refuse(w, 21405, "Błąd walidacji danych wejściowych.", problem)

		return body, false
	}

	return body, true
}

// query checks the query parameters of r against want: the names exactly, and
// each value. A request that differs fails the test and is answered with 400,
// and the result is then false.
func query(t *testing.T, w http.ResponseWriter, r *http.Request, name string, want []param) bool {
	t.Helper()

	if problem := queryProblem(r.URL.Query(), want); problem != "" {
		t.Errorf("%s: query parameters: %s", name, problem)
		refuse(w, 21405, "Błąd walidacji danych wejściowych.", problem)

		return false
	}

	return true
}

// queryProblem is what is wrong with the query parameters in values against
// want, or "".
func queryProblem(values url.Values, want []param) string {
	var got, names []string
	for k := range values {
		got = append(got, k)
	}
	sort.Strings(got)

	for _, p := range want {
		names = append(names, p.name)
	}
	sort.Strings(names)

	if problem := differences(got, names); problem != "" {
		return problem
	}

	var problems []string
	for _, p := range want {
		if len(values[p.name]) != 1 {
			problems = append(problems, p.name+" is given more than once")
		} else if problem := p.check(values.Get(p.name)); problem != "" {
			problems = append(problems, p.name+": "+problem)
		}
	}

	return strings.Join(problems, "; ")
}

// bodyProblem is what is wrong with the keys of body against want, or "".
func bodyProblem(body []byte, want shape) string {
	if want == nil {
		if len(body) != 0 {
			return fmt.Sprintf("the specification has no request body, got %q", body)
		}

		return ""
	}

	var decoded any
	if err := json.Unmarshal(body, &decoded); err != nil {
		return fmt.Sprintf("the body is not JSON: %v", err)
	}

	problems := kindProblems(decoded, want, "")
	if problem := differences(jsonPaths(decoded, ""), want.paths("")); problem != "" {
		problems = append(problems, problem)
	}

	return strings.Join(problems, "; ")
}
