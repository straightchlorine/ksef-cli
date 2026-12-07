package config

import (
	"os"
	"strings"
	"testing"
)

func TestParseReadsEveryKey(t *testing.T) {
	cfg, err := Parse(strings.NewReader(`
# comment
env=demo
nip = 1234567890
ksef_token="secret"
cache_dir='/tmp/ksef-test-cache'
convert_options=--sale-date prev-month-end --paid
`))
	if err != nil {
		t.Fatal(err)
	}

	want := Config{Env: "demo", NIP: "1234567890", Token: "secret", CacheDir: "/tmp/ksef-test-cache",
		ConvertOptions: "--sale-date prev-month-end --paid"}
	if cfg != want {
		t.Errorf("got %+v, want %+v", cfg, want)
	}
}

func TestParseLeavesUnsetKeysEmpty(t *testing.T) {
	cfg, err := Parse(strings.NewReader("nip=\nksef_token=\n"))
	if err != nil || cfg != (Config{}) {
		t.Errorf("got %+v, %v", cfg, err)
	}
}

func TestParseValue(t *testing.T) {
	cases := map[string]string{
		"test":                     "test",
		"test   # c":               "test",
		"  # only a comment":       "",
		"#literal":                 "#literal",
		`--place "Nowy #1" # c`:    `--place "Nowy #1"`,
		`--place 'Nowy #1' --paid`: `--place 'Nowy #1' --paid`,
		`--place "a" #1`:           `--place "a"`,
		"it's # c":                 "it's",
		"te#st":                    "te#st",
		`"te # st" # c`:            "te # st",
		`"x"   `:                   "x",
		"'x'":                      "x",
		"a=b":                      "a=b",
		"":                         "",
	}

	for in, want := range cases {
		if got, err := parseValue(in); got != want || err != nil {
			t.Errorf("parseValue(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
}

func TestParseValueErrors(t *testing.T) {
	cases := map[string]error{
		`"`:         errUnclosed,
		`'`:         errUnclosed,
		`"abc`:      errUnclosed,
		` 'a b # c`: errUnclosed,
		`"a' `:      errUnclosed,
		`"a" b`:     errAfterQuote,
		`"a"b`:      errAfterQuote,
		`"a"#c`:     errAfterQuote,
		`'a' "b"`:   errAfterQuote,
	}

	for in, want := range cases {
		if _, err := parseValue(in); err != want {
			t.Errorf("parseValue(%q): err %v, want %v", in, err, want)
		}
	}
}

func TestParseErrors(t *testing.T) {
	const secret = "SECRETSECRETSECRETSECRETSECRETSECRETSECRET"

	cases := map[string]struct {
		conf string
		want []string
	}{
		"mistyped key": {
			"env=test\nenv_=prod\n",
			[]string{"line 2", `unknown key "env_"`, "env, nip, ksef_token, cache_dir, convert_options",
				" - remove or fix the line; ksef.conf does not accept unknown keys"},
		},
		"upper case key": {"ENV=prod\n", []string{"line 1", `unknown key "ENV"`}},
		"key with a secret value": {
			"\n# c\nksef_tokn=" + secret + "\n", []string{"line 3", `unknown key "ksef_tokn"`}},
		"token alone on a line": {"env=test\n" + secret + "\n", []string{"line 2", "not a key=value"}},
		"token with padding":    {secret + "==\n", []string{"line 1", "not a key=value"}},
		"empty key":             {"=" + secret + "\n", []string{"line 1", "not a key=value"}},
		"token in quotes unclosed": {
			"nip=1234567890\nksef_token=\"" + secret + "\n", []string{"line 2", "ksef_token", "never closes"}},
		"single quote unclosed": {"convert_options='--place x\n", []string{"line 1", "convert_options"}},
		"lone quote":            {"nip=\"\n", []string{"line 1", "nip", "never closes"}},
		"text after the quote": {
			"ksef_token=\"" + secret + "\"" + secret + "\n",
			[]string{"line 1", "ksef_token", "text after the closing quote"}},
		"token as env":     {"env=" + secret + "\n", []string{"line 1", "env must be test, demo or prod"}},
		"unknown env":      {"env=production\n", []string{"line 1", "env must be test, demo or prod"}},
		"empty env":        {"env=\n", []string{"line 1", "env is empty", "test, demo or prod"}},
		"quoted empty env": {"env=\"\"\n", []string{"line 1", "env is empty"}},
		"key set twice": {
			"env=test\nnip=1234567890\nenv=prod\n", []string{"line 3", "env is set twice", "first on line 1"}},
		"empty key set twice": {"ksef_token=\nksef_token=" + secret + "\n", []string{"line 2", "set twice"}},
		"short nip":           {"nip=123456789\n", []string{"line 1", "nip must be 10 digits"}},
		"long nip":            {"nip=12345678901\n", []string{"line 1", "nip must be 10 digits"}},
		"nip with letters":    {"nip=PL1234567890\n", []string{"line 1", "nip must be 10 digits"}},
		"relative cache_dir":  {"cache_dir=cache/ksef\n", []string{"line 1", "cache_dir must be an absolute path or start with ~/"}},
		"cache_dir of a user": {"cache_dir=~bob/ksef\n", []string{"line 1", "cache_dir must be"}},
	}

	for name, tc := range cases {
		_, err := Parse(strings.NewReader(tc.conf))
		if err == nil {
			t.Errorf("%s: should be an error", name)
			continue
		}

		for _, want := range tc.want {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: error %q lacks %q", name, err, want)
			}
		}

		if strings.Contains(err.Error(), "SECRET") {
			t.Errorf("%s: the error repeats the secret: %q", name, err)
		}
	}
}

func TestParseCacheDirForms(t *testing.T) {
	for _, dir := range []string{"/var/cache/ksef", "~", "~/.cache/ksef", ""} {
		cfg, err := Parse(strings.NewReader("cache_dir=" + dir + "\n"))
		if err != nil || cfg.CacheDir != dir {
			t.Errorf("cache_dir=%q: got %q, %v", dir, cfg.CacheDir, err)
		}
	}
}

func TestParseByteOrderMark(t *testing.T) {
	cfg, err := Parse(strings.NewReader("\ufeffenv=demo\nnip=1234567890\n"))
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Env != "demo" || cfg.NIP != "1234567890" {
		t.Errorf("got %+v", cfg)
	}
}

// The config example in both docs/configuration.md and
// docs-en/configuration.md must parse, inline comments included.
func TestDocsExampleParses(t *testing.T) {
	docs := []string{"../../docs/configuration.md", "../../docs-en/configuration.md"}

	for _, doc := range docs {
		raw, err := os.ReadFile(doc)
		if err != nil {
			t.Fatal(err)
		}

		// the first fenced block of the page is the example
		_, rest, ok := strings.Cut(string(raw), "```\n")
		example, _, closed := strings.Cut(rest, "```")
		if !ok || !closed {
			t.Fatalf("%s: no fenced example", doc)
		}

		cfg, err := Parse(strings.NewReader(example))
		if err != nil {
			t.Errorf("%s: %v", doc, err)
			continue
		}

		if cfg.Env != "test" || cfg.NIP != "1234563218" || cfg.Token != "" {
			t.Errorf("%s: got %+v", doc, cfg)
		}
	}
}
