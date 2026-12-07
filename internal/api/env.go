package api

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"
	"time"
)

// Environment is what the tool knows about one KSeF environment.
type Environment struct {
	API        string // the base URL of the API
	QR         string // the scheme and host of the public verification links
	Production bool   // invoices sent there are legally binding
}

// namedEnvironment is an Environment with the short name it is known by.
type namedEnvironment struct {
	name string
	Environment
}

// environments are the KSeF environments by their short name. A function
// returns them, so that no code can change the table.
func environments() []namedEnvironment {
	return []namedEnvironment{
		{"test", Environment{API: "https://api-test.ksef.mf.gov.pl/v2", QR: "https://qr-test.ksef.mf.gov.pl"}},
		{"demo", Environment{API: "https://api-demo.ksef.mf.gov.pl/v2", QR: "https://qr-demo.ksef.mf.gov.pl"}},
		{"prod", Environment{
			API:        "https://api.ksef.mf.gov.pl/v2",
			QR:         "https://qr.ksef.mf.gov.pl",
			Production: true,
		}},
	}
}

// Lookup returns the environment with the given short name, and whether there
// is one.
func Lookup(name string) (Environment, bool) {
	for _, env := range environments() {
		if env.name == name {
			return env.Environment, true
		}
	}

	return Environment{}, false
}

// EnvironmentNames returns the short names of the environments, from the
// least to the most binding.
func EnvironmentNames() []string {
	var names []string
	for _, env := range environments() {
		names = append(names, env.name)
	}

	return names
}

// EnvironmentChoices lists the names for a message, as "test, demo or prod".
func EnvironmentChoices() string {
	names := EnvironmentNames()
	last := len(names) - 1

	return strings.Join(names[:last], ", ") + " or " + names[last]
}

// errUnknownEnvironment says name is no environment and lists the known ones.
func errUnknownEnvironment(name string) error {
	return fmt.Errorf("unknown KSeF environment %q; known: %s", name,
		strings.Join(EnvironmentNames(), ", "))
}

// VerificationURL is the public link KSeF's own QR code carries for an invoice:
// <qr host>/invoice/<seller NIP>/<P_1 as DD-MM-YYYY>/<SHA-256 of the file,
// base64url>. env names the environment and issueDate is P_1 as YYYY-MM-DD. It
// returns an error for an unknown env or a bad date.
func VerificationURL(env, sellerNIP, issueDate string, invoice []byte) (string, error) {
	environment, ok := Lookup(env)
	if !ok {
		return "", errUnknownEnvironment(env)
	}

	issued, err := time.Parse(time.DateOnly, issueDate)
	if err != nil {
		return "", fmt.Errorf("invoice date P_1: %w", err)
	}

	sum := sha256.Sum256(invoice)
	return fmt.Sprintf("%s/invoice/%s/%s/%s", environment.QR, sellerNIP,
		issued.Format("02-01-2006"), base64.RawURLEncoding.EncodeToString(sum[:])), nil
}
