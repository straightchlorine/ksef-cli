// Package config reads the ksef.conf file: key=value lines, shell-style
// quotes, # comments. It knows nothing of the environment or the disk.
package config

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api"
)

// Config holds what the file sets. A field the file does not set is empty.
type Config struct {
	Env            string // one of the api environments
	NIP            string // ten digits
	Token          string
	CacheDir       string // absolute, or ~ or ~/... for the caller to expand
	ConvertOptions string
}

// configKeys are the keys ksef.conf accepts; any other key is an error.
var configKeys = []string{"env", "nip", "ksef_token", "cache_dir", "convert_options"}

// isConfigKey is what a key looks like. Anything else on the left of an "="
// is not named in an error: it may be a secret pasted in by mistake.
var isConfigKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]{0,31}$`)

var isNIP = regexp.MustCompile(`^\d{10}$`)

var (
	errUnclosed   = errors.New("the value opens a quote and never closes it")
	errAfterQuote = errors.New("there is text after the closing quote")
)

// Parse reads key=value lines and returns what they set. It refuses a line
// that is not key=value, an unknown key, a key set twice, a quote that never
// closes or is followed by text, an unknown env, a nip that is not ten digits
// and a cache_dir that is neither absolute nor under ~/. An error names the
// line, never what it says beyond a key: values can be secrets.
func Parse(r io.Reader) (Config, error) {
	var cfg Config
	seen := make(map[string]int)

	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		text := sc.Text()
		if n == 1 {
			text = strings.TrimPrefix(text, "\ufeff") // a byte-order mark from an editor
		}

		line := strings.TrimSpace(text)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		rawKey, rawVal, ok := strings.Cut(line, "=")
		key := strings.TrimSpace(rawKey)
		if !ok || !isConfigKey.MatchString(key) {
			return Config{}, fmt.Errorf("line %d: not a key=value line", n)
		}
		if !slices.Contains(configKeys, key) {
			return Config{}, fmt.Errorf("line %d: unknown key %q - the keys are %s - "+
				"remove or fix the line; ksef.conf does not accept unknown keys",
				n, key, strings.Join(configKeys, ", "))
		}

		if first, dup := seen[key]; dup {
			return Config{}, fmt.Errorf("line %d: %s is set twice (first on line %d)", n, key, first)
		}
		seen[key] = n

		val, err := parseValue(rawVal)
		if err != nil {
			return Config{}, fmt.Errorf("line %d: %s: %w", n, key, err)
		}

		if err := cfg.set(key, val); err != nil {
			return Config{}, fmt.Errorf("line %d: %w", n, err)
		}
	}

	if err := sc.Err(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

// set checks the value of a key and stores it.
func (c *Config) set(key, val string) error {
	switch key {
	case "env":
		if val == "" {
			return fmt.Errorf("env is empty - set %s, or remove the line", api.EnvironmentChoices())
		}
		if _, known := api.Lookup(val); !known {
			return fmt.Errorf("env must be %s", api.EnvironmentChoices())
		}
		c.Env = val
	case "nip":
		if val != "" && !isNIP.MatchString(val) {
			return errors.New("nip must be 10 digits")
		}
		c.NIP = val
	case "ksef_token":
		c.Token = val
	case "cache_dir":
		if val != "" && val != "~" && !strings.HasPrefix(val, "~/") && !filepath.IsAbs(val) {
			return errors.New("cache_dir must be an absolute path or start with ~/")
		}
		c.CacheDir = val
	case "convert_options":
		c.ConvertOptions = val
	}

	return nil
}

// parseValue returns the value of a key=value line. A value that starts with a
// quote is the text up to the closing quote, followed at most by a comment; an
// unquoted one ends at a "#" that follows a space or tab. It is an error when
// the first quote never closes or text follows the closing one.
func parseValue(s string) (string, error) {
	if q := strings.TrimLeft(s, " \t"); len(q) != len(s) && strings.HasPrefix(q, "#") {
		return "", nil
	}

	s = strings.TrimSpace(s)
	if s != "" && (s[0] == '"' || s[0] == '\'') {
		end := strings.IndexByte(s[1:], s[0])
		if end < 0 {
			return "", errUnclosed
		}

		rest := s[2+end:]
		tail := strings.TrimLeft(rest, " \t")
		if tail != "" && (len(tail) == len(rest) || tail[0] != '#') {
			return "", errAfterQuote
		}

		return s[1 : 1+end], nil
	}

	// a " #" cuts the value, unless it sits in a quoted part: --place "Nowy #1"
	var quote byte
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case (c == '"' || c == '\'') && strings.IndexByte(s[i+1:], c) >= 0:
			quote = c
		case c == '#' && i > 0 && (s[i-1] == ' ' || s[i-1] == '\t'):
			return strings.TrimSpace(s[:i]), nil
		}
	}

	return strings.TrimSpace(s), nil
}
