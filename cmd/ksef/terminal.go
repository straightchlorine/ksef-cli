package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"runtime"
	"strings"
	"unicode/utf8"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api"
	"codeberg.org/piotrkrzysztof/ksef-cli/internal/text"
)

const (
	bold, dim                = "1", "2"
	red, green, yellow, cyan = "31", "32", "33", "36"
)

// isTerminal says whether w is a character device. /dev/null is one too, so a stream
// that goes nowhere counts as a terminal here; stdin is judged by canAsk.
func isTerminal(w *os.File) bool {
	st, err := w.Stat()
	return err == nil && st.Mode()&os.ModeCharDevice != 0
}

// colours says whether w is a terminal that takes ANSI codes.
// NO_COLOR and TERM=dumb switch them off.
func colours(w *os.File) bool {
	return isTerminal(w) && os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb" &&
		// on Windows only Windows Terminal, which sets WT_SESSION, is assumed to take the codes
		(runtime.GOOS != "windows" || os.Getenv("WT_SESSION") != "")
}

// paint wraps s in the ANSI code of colour when w takes colours, and leaves it as it is
// otherwise.
func paint(w *os.File, colour, s string) string {
	if !colours(w) {
		return s
	}
	return "\x1b[" + colour + "m" + s + "\x1b[0m"
}

// tag is a status tag of fixed width: [  OK  ], [ WARN ], [ FAIL ], [ INFO ].
func tag(w *os.File, colour, word string) string {
	pad := max(0, 6-len(word))
	return paint(w, colour, "["+strings.Repeat(" ", pad/2)+word+strings.Repeat(" ", pad-pad/2)+"]")
}

// stdin is where confirm reads its answer; tests replace it.
var stdin io.Reader = os.Stdin

// errNoAnswer is the error of confirm when the input ends before an answer.
var errNoAnswer = errors.New("no answer to the question above")

// errNobodyToAsk is the error of confirm when stdin is /dev/null, which is what cron and
// systemd give a job: the question is not even printed.
var errNobodyToAsk = errors.New("no terminal to ask on")

// isDevNull says whether f is /dev/null, which is a character device and still no
// terminal.
func isDevNull(f *os.File) bool {
	fi, err := f.Stat()
	if err != nil {
		return false
	}

	null, err := os.Stat(os.DevNull)

	return err == nil && os.SameFile(fi, null)
}

// canAsk says whether a question can get an answer: not when stdin is /dev/null. A pipe
// or a file can answer, so "echo y | ksef convert --send" works.
func canAsk() bool {
	f, ok := stdin.(*os.File)

	return !ok || !isDevNull(f)
}

// confirm asks a yes/no question on stderr, so that stdout stays what the command
// writes, and reads one line. Only y or yes, in any case, is a yes; the default is no.
// Input that ends with no answer is an error, not a no, so the command fails instead of
// finishing as if the user had declined. It reads no byte past the line, so the next
// question gets its own answer from the same input.
func confirm(question string) (bool, error) {
	if !canAsk() {
		return false, errNobodyToAsk
	}

	if _, err := fmt.Fprintf(os.Stderr, "%s [y/N] ", question); err != nil {
		return false, err
	}

	var line []byte
	buf := make([]byte, 1)

	for {
		n, err := stdin.Read(buf)
		if n > 0 && buf[0] == '\n' {
			break
		}
		if n > 0 {
			line = append(line, buf[0])
		}

		if errors.Is(err, io.EOF) {
			if len(line) == 0 {
				fmt.Fprintln(os.Stderr)

				return false, errNoAnswer
			}

			break
		}
		if err != nil {
			return false, err
		}
	}

	answer := strings.ToLower(strings.TrimSpace(string(line)))

	return answer == "y" || answer == "yes", nil
}

// warn prints a "[ WARN ]" line on stderr.
func warn(text string) {
	fmt.Fprintf(os.Stderr, "%s %s\n", tag(os.Stderr, yellow, "WARN"), text)
}

// hint prints a dimmed next-step line, on a terminal only. An empty text is no hint.
func hint(text string) {
	if text != "" && isTerminal(os.Stdout) {
		fmt.Println(paint(os.Stdout, dim, text))
	}
}

// envTag is "env=prod", loud for production where invoices are legally binding.
func envTag(w *os.File, env string) string {
	if environment, _ := api.Lookup(env); environment.Production {
		return paint(w, bold+";"+yellow, "env=prod")
	}
	return paint(w, cyan, "env="+env)
}

// field prints one "  label:  value" line, skipped when there is no value.
func field(w *os.File, label, value string) {
	if value != "" {
		_, _ = fmt.Fprintf(w, "  %s %s\n", paint(w, dim, fmt.Sprintf("%-8s", label+":")),
			text.Printable(value))
	}
}

// printTable prints rows in aligned columns. rightAlign is the index of the
// column to right-align, and colour returns the colour of a cell, or "" for
// none. Cells are padded before they are painted, so the codes do not skew the widths.
func printTable(w *os.File, rows [][]string, rightAlign int, colour func(row, col int) string) {
	widths := make([]int, len(rows[0]))
	for _, row := range rows {
		for i, cell := range row {
			widths[i] = max(widths[i], utf8.RuneCountInString(cell))
		}
	}

	for r, row := range rows {
		cells := make([]string, len(row))
		for i, cell := range row {
			pad := strings.Repeat(" ", widths[i]-utf8.RuneCountInString(cell))
			if i == rightAlign {
				cell = pad + cell
			} else if i < len(row)-1 {
				cell += pad
			}

			if c := colour(r, i); c != "" {
				cell = paint(w, c, cell)
			}
			cells[i] = cell
		}

		_, _ = fmt.Fprintln(w, strings.Join(cells, "  "))
	}
}

var (
	helpHeading  = regexp.MustCompile(`^(?:Usage:|Subcommands:|Flags:|Config)`)
	helpSynopsis = regexp.MustCompile(`^(\s*(?:Usage: )?)(ksef(?: [a-z]+)?)( |$)`)
	helpFlag     = regexp.MustCompile(`(^|[\s\[|])(--?[a-zA-Z][-a-zA-Z]*)`)
	helpEntry    = regexp.MustCompile(`^  ([a-z_]+)( |$)`)
	helpFlagLine = regexp.MustCompile(`^( {2}| {16})(-\S.*?)(  |$)`)
)

// colourHelp adds ANSI codes to a usage text when on is set: headings and command names
// in bold, flags in the synopsis and in the flag lists in cyan, subcommand and config key
// names bold cyan. It changes no other character.
func colourHelp(text string, on bool) string {
	if !on {
		return text
	}

	lines := strings.Split(text, "\n")
	inList := false

	for i, line := range lines {
		switch {
		case helpSynopsis.MatchString(line):
			line = helpSynopsis.ReplaceAllString(line, "$1\x1b["+bold+"m$2\x1b[0m$3")
			line = helpFlag.ReplaceAllString(line, "$1\x1b["+cyan+"m$2\x1b[0m")
		case helpFlagLine.MatchString(line):
			line = helpFlagLine.ReplaceAllStringFunc(line, func(l string) string {
				m := helpFlagLine.FindStringSubmatch(l)
				names := helpFlag.ReplaceAllString(m[2], "$1\x1b["+cyan+"m$2\x1b[0m")

				return m[1] + names + m[3]
			})
		case inList && helpEntry.MatchString(line):
			line = helpEntry.ReplaceAllString(line, "  \x1b["+bold+";"+cyan+"m$1\x1b[0m$2")
		}

		line = helpHeading.ReplaceAllStringFunc(line, func(h string) string {
			return "\x1b[" + bold + "m" + h + "\x1b[0m"
		})

		if strings.HasPrefix(line, "\x1b["+bold+"mSubcommands:") ||
			strings.HasPrefix(line, "\x1b["+bold+"mConfig") {
			inList = true
		}

		lines[i] = line
	}

	return strings.Join(lines, "\n")
}

// printUsage writes a usage text to f: the headings, command names and flags are coloured
// when f is a terminal that takes colours, and nothing else changes.
func printUsage(f *os.File, text string) {
	_, _ = fmt.Fprint(f, colourHelp(text, colours(f)))
}
