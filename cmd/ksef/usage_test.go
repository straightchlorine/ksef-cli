package main

import (
	"flag"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api"
)

// ansi matches the colour codes of colourHelp and paint.
var ansi = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// execOut runs the program with args and returns what it wrote to stdout and stderr, and
// its exit code. Both are files, so nothing is a terminal and nothing is coloured.
func execOut(t *testing.T, args ...string) (stdout, stderr string, code int) {
	t.Helper()

	outF, err := os.CreateTemp(t.TempDir(), "stdout")
	if err != nil {
		t.Fatal(err)
	}

	errF, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatal(err)
	}

	oldOut, oldErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = outF, errF
	code = execute(args)
	os.Stdout, os.Stderr = oldOut, oldErr

	_ = outF.Close()
	_ = errF.Close()

	o, _ := os.ReadFile(outF.Name())
	e, _ := os.ReadFile(errF.Name())

	return string(o), string(e), code
}

// helpable are the subcommands that have a help of their own, help included.
func helpable() []string {
	var names []string
	for _, c := range commands {
		names = append(names, c.name)
	}

	return append(names, "help")
}

// helpOf is what the command prints for -h, which must be on stdout with exit 0.
func helpOf(t *testing.T, name string) string {
	t.Helper()

	stdout, stderr, code := execOut(t, name, "-h")
	if code != 0 || stderr != "" {
		t.Fatalf("%s -h: exit %d, stderr %q", name, code, stderr)
	}

	return stdout
}

func TestHelpOfEveryCommand(t *testing.T) {
	for _, name := range helpable() {
		h, ok := helpFor(name)
		if !ok {
			t.Fatalf("%s has no entry in helps", name)
		}

		for _, flagName := range []string{"-h", "--help"} {
			stdout, stderr, code := execOut(t, name, flagName)

			if code != 0 || stderr != "" {
				t.Errorf("%s %s: exit %d, stderr %q", name, flagName, code, stderr)
			}
			if !strings.HasPrefix(stdout, "Usage: "+h.synopsis[0]+"\n") {
				t.Errorf("%s %s does not start with its synopsis:\n%s", name, flagName, stdout)
			}
			if n := strings.Count(stdout, "Usage:"); n != 1 {
				t.Errorf("%s %s prints its usage %d times, want once", name, flagName, n)
			}
			if strings.Contains(stdout, "Usage of") || strings.Contains(stdout, "usage:") {
				t.Errorf("%s %s has a generic or lower-case usage:\n%s", name, flagName, stdout)
			}
		}
	}
}

func TestHelpLinesFitEightyColumns(t *testing.T) {
	texts := map[string]string{"global": usage}
	for _, name := range helpable() {
		texts[name] = helpOf(t, name)
	}

	for name, text := range texts {
		for _, line := range strings.Split(text, "\n") {
			if n := len([]rune(line)); n > 80 {
				t.Errorf("%s help has a line of %d columns: %q", name, n, line)
			}
		}
	}
}

func TestHelpCommandMatchesDashH(t *testing.T) {
	for _, name := range helpable() {
		stdout, stderr, code := execOut(t, "help", name)

		if code != 0 || stderr != "" {
			t.Errorf("help %s: exit %d, stderr %q", name, code, stderr)
		}
		if want := helpOf(t, name); stdout != want {
			t.Errorf("help %s differs from %s -h:\n%s\nwant:\n%s", name, name, stdout, want)
		}
	}

	for _, args := range [][]string{nil, {"help"}, {"-h"}, {"--help"}} {
		stdout, stderr, code := execOut(t, args...)

		if stdout != usage || stderr != "" || code != 0 {
			t.Errorf("%v: exit %d, stderr %q, stdout is not the global help", args, code, stderr)
		}
	}
}

func TestGlobalSynopsisMatchesEachCommand(t *testing.T) {
	for _, name := range helpable() {
		h, _ := helpFor(name)
		own := helpOf(t, name)

		for _, line := range h.synopsis {
			if !strings.Contains(usage, "ksef "+strings.TrimPrefix(line, "ksef ")+"\n") {
				t.Errorf("the global help does not have %q", line)
			}
			if !strings.Contains(own, line+"\n") {
				t.Errorf("%s -h does not have %q", name, line)
			}
		}
	}

	if !strings.Contains(usage, "       ksef help [CMD]\n       ksef -h\n") {
		t.Error("the global help does not end its synopsis with help and -h")
	}
}

func TestHelpTableFollowsDispatch(t *testing.T) {
	var tabled []string
	for _, h := range helps {
		tabled = append(tabled, h.name)
	}

	if !slices.Equal(tabled, helpable()) {
		t.Errorf("helps are %v, want the commands and help: %v", tabled, helpable())
	}
}

func TestUsageErrorsGoToStderrWithExit2(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"init", []string{"init", "a", "b"}},
		{"init flag", []string{"init", "-x"}},
		{"selfcheck", []string{"selfcheck", "x"}},
		{"selfcheck flag", []string{"selfcheck", "--nope"}},
		{"config", []string{"config", "x"}},
		{"convert none", []string{"convert"}},
		{"convert flag", []string{"convert", "--nope", "a.json"}},
		{"convert late option", []string{"convert", "a.json", "--paid"}},
		{"send", []string{"send"}},
		{"send flag", []string{"send", "-x", "a.xml"}},
		{"status", []string{"status"}},
		{"status flag", []string{"status", "-x"}},
		{"list", []string{"list", "2025", "2026"}},
		{"list flag", []string{"list", "--all"}},
		{"pull", []string{"pull"}},
		{"pull flag", []string{"pull", "-x"}},
		{"version", []string{"version", "x"}},
		{"help", []string{"help", "a", "b"}},
	}

	for _, c := range cases {
		stdout, stderr, code := execOut(t, c.args...)
		cmd := c.args[0]

		if code != 2 || stdout != "" {
			t.Errorf("%s: exit %d, stdout %q, want exit 2 and nothing on stdout", c.name, code, stdout)
		}
		if !strings.HasPrefix(stderr, "Error: ") || !strings.Contains(stderr, "(usage: "+synopsisOf(t, cmd)) {
			t.Errorf("%s: stderr %q has no synopsis in parentheses", c.name, stderr)
		}
		if strings.Count(stderr, "\n") != 1 {
			t.Errorf("%s: stderr %q is not one line", c.name, stderr)
		}
	}
}

// synopsisOf is the first synopsis line of a command, from its own -h.
func synopsisOf(t *testing.T, name string) string {
	t.Helper()

	first, _, _ := strings.Cut(helpOf(t, name), "\n")

	return strings.TrimPrefix(first, "Usage: ")
}

func TestUsageErrorSaysWhatWasWrongFirst(t *testing.T) {
	_, stderr, _ := execOut(t, "send")
	if want := "Error: send needs exactly one FILE.xml (usage: ksef send FILE.xml)\n"; stderr != want {
		t.Errorf("send: %q, want %q", stderr, want)
	}

	_, stderr, code := execOut(t, "frobnicate")
	if want := "Error: unknown subcommand \"frobnicate\" - run ksef -h for the list\n"; stderr != want || code != 2 {
		t.Errorf("unknown: exit %d, %q, want %q", code, stderr, want)
	}

	_, stderr, code = execOut(t, "help", "frobnicate")
	if code != 2 || !strings.Contains(stderr, `unknown subcommand "frobnicate"`) {
		t.Errorf("help frobnicate: exit %d, %q", code, stderr)
	}
}

// A failure that is not a usage error exits 1.
func TestOtherErrorsExit1(t *testing.T) {
	t.Setenv("KSEF_CONFIG", t.TempDir()+"/missing.conf")

	stdout, stderr, code := execOut(t, "config")
	if code != 1 || stdout != "" || !strings.HasPrefix(stderr, "Error: ") {
		t.Errorf("config without its file: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestVersionRefusesArguments(t *testing.T) {
	stdout, stderr, code := execOut(t, "version")
	if code != 0 || stderr != "" || stdout != version+"\n" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// Coloured help is the plain help with codes added: stripping them gives the text back.
func TestColourHelpChangesNoCharacter(t *testing.T) {
	texts := map[string]string{"global": usage}
	for _, name := range helpable() {
		texts[name] = helpOf(t, name)
	}

	for name, plain := range texts {
		coloured := colourHelp(plain, true)

		if coloured == plain {
			t.Errorf("%s: nothing is coloured", name)
		}
		if got := ansi.ReplaceAllString(coloured, ""); got != plain {
			t.Errorf("%s: stripping the colours gives\n%s\nwant\n%s", name, got, plain)
		}
		if colourHelp(plain, false) != plain {
			t.Errorf("%s: colourHelp(off) changed the text", name)
		}
	}
}

func TestPlainHelpHasNoCodes(t *testing.T) {
	if strings.Contains(usage, "\x1b") {
		t.Error("the global help holds an escape")
	}

	for _, name := range helpable() {
		if strings.Contains(helpOf(t, name), "\x1b") {
			t.Errorf("%s -h holds an escape when piped", name)
		}
	}
}

func TestFlagListWritesFlagsLikeTheSynopsis(t *testing.T) {
	flags := flag.NewFlagSet("x", flag.ContinueOnError)
	flags.String("c", "", "the `CONFIG` file")
	flags.Bool("yes", false, "answer yes")
	flags.Bool("y", false, "short for --yes")
	flags.String("date", "", "issue `DATE` (default the 1st of the next month, or today if later, as a long line)")

	got := strings.Join(flagLines(flags, 0), "\n")
	want := `  -c CONFIG    the CONFIG file
  --date DATE  issue DATE (default the 1st of the next month, or today if later,
               as a long line)
  --yes, -y    answer yes`

	if got != want {
		t.Errorf("flagLines:\n%s\nwant:\n%s", got, want)
	}

	if indented := flagLines(flags, 4)[0]; indented != "      -c CONFIG    the CONFIG file" {
		t.Errorf("indented: %q", indented)
	}
}

// No registered flag shows Go's own "string" placeholder, every flag in a synopsis is in
// the flag list, and convert lists its --yes with the -y alias.
func TestHelpListsEveryFlag(t *testing.T) {
	synopsisFlag := regexp.MustCompile(`--?[a-z][-a-z]*`)

	for _, name := range helpable() {
		h, _ := helpFor(name)
		text := helpOf(t, name)

		if strings.Contains(text, " string ") {
			t.Errorf("%s: a flag has no placeholder of its own:\n%s", name, text)
		}

		for _, f := range synopsisFlag.FindAllString(strings.Join(h.synopsis, " "), -1) {
			if f != "-h" && !strings.Contains(text, "\n  "+f) && !strings.Contains(text, ", "+f) {
				t.Errorf("%s: %s is in the synopsis but not in the flag list:\n%s", name, f, text)
			}
		}
	}

	if text := helpOf(t, "convert"); !strings.Contains(text, "\n  --yes, -y  ") {
		t.Errorf("convert -h does not list --yes, -y:\n%s", text)
	}

	for _, line := range strings.Split(helpOf(t, "convert"), "\n") {
		if strings.Contains(line, " -y ") && !strings.Contains(line, "--yes, -y") {
			t.Errorf("-y is listed apart from --yes: %q", line)
		}
	}
}

// A command that is asked for help, or given a flag it does not know, does nothing else:
// no config is read and no request is made.
func TestHelpAndBadFlagsMakeNoRequest(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	useFake(t, c)

	const number = "1234563218-20260301-0123456789AB-CD"

	cases := [][]string{
		{"selfcheck", "-h"}, {"selfcheck", "--help"}, {"selfcheck", "--bad"},
		{"status", "-h"}, {"status", api.ReferenceForm, "-h"}, {"status", "--bad"},
		{"send", "-h"}, {"send", "x.xml", "--help"}, {"send", "--bad", "x.xml"},
		{"pull", "-h"}, {"pull", number, "-h"}, {"pull", "-x"},
		{"list", "-h"}, {"list", "--bad"},
		{"convert", "-h"}, {"convert", "--bad", "x.json"},
		{"correct", "-h"}, {"correct", "x.xml", "-h"}, {"correct", "--bad"}, {"help", "correct"},
		{"help", "selfcheck"}, {"help", "send"}, {"help", "status"}, {"help", "pull"},
	}

	for _, args := range cases {
		_, stderr, code := execOut(t, args...)

		isHelp := slices.Contains(args, "-h") || slices.Contains(args, "--help") || args[0] == "help"
		if isHelp && (code != 0 || stderr != "") || !isHelp && code != 2 {
			t.Errorf("%v: exit %d, stderr %q", args, code, stderr)
		}
	}

	requests := srv.KeyFetches.Load() + srv.Queries.Load() + srv.StatusPolls.Load() + srv.Rev2Polls.Load()
	for _, name := range []string{"challenge", "token", "redeem", "open session", "send invoice",
		"metadata query", "close"} {
		requests += int32(len(srv.Bodies(name)))
	}

	if requests != 0 {
		t.Errorf("%d requests reached the server", requests)
	}
}
