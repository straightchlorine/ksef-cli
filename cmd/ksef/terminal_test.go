package main

import (
	"errors"
	"io"
	"os"
	"testing"
)

func TestConfirm(t *testing.T) {
	cases := map[string]bool{
		"y\n": true, "Y\n": true, "yes\n": true, " YES \n": true, "y": true,
		"n\n": false, "\n": false, "tak\n": false, "yy\n": false,
	}

	for answer, want := range cases {
		withStdin(t, answer)

		if got, err := confirm("?"); err != nil || got != want {
			t.Errorf("answer %q: %v, %v", answer, got, err)
		}
	}

	withStdin(t, "")

	if _, err := confirm("?"); !errors.Is(err, errNoAnswer) {
		t.Errorf("no answer should be an error, got %v", err)
	}
}

// The question goes to stderr, so stdout holds only what the command writes.
func TestConfirmAsksOnStderr(t *testing.T) {
	withStdin(t, "y\n")

	var stdout string
	stderr := capturing(t, &os.Stderr, func() {
		stdout = capturing(t, &os.Stdout, func() { _, _ = confirm("Go on?") })
	})

	if stdout != "" || stderr != "Go on? [y/N] " {
		t.Errorf("stdout %q, stderr %q", stdout, stderr)
	}

	// no answer at all ends the question's line
	withStdin(t, "")

	stderr = capturing(t, &os.Stderr, func() { _, _ = confirm("Go on?") })
	if stderr != "Go on? [y/N] \n" {
		t.Errorf("stderr %q", stderr)
	}
}

// The first question takes its line and no more, so that a second question on the same
// piped input gets its own answer.
func TestConfirmReadsOneLine(t *testing.T) {
	withStdin(t, "y\nn\nyes")

	var got []bool
	capturing(t, &os.Stderr, func() {
		for range 3 {
			yes, err := confirm("?")
			if err != nil {
				t.Fatal(err)
			}

			got = append(got, yes)
		}
	})

	if want := []bool{true, false, true}; !equalBools(got, want) {
		t.Errorf("answers %v, want %v", got, want)
	}
}

func equalBools(a, b []bool) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}

// /dev/null is a character device and no terminal: nobody can answer, and the question
// is not printed.
func TestConfirmAsksNobodyOnDevNull(t *testing.T) {
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Skip(err)
	}
	defer func() { _ = null.Close() }()

	old := stdin
	stdin = null
	t.Cleanup(func() { stdin = old })

	var asked error
	stderr := capturing(t, &os.Stderr, func() { _, asked = confirm("?") })

	if !errors.Is(asked, errNobodyToAsk) || stderr != "" {
		t.Errorf("err %v, stderr %q", asked, stderr)
	}

	if canAsk() {
		t.Error("canAsk is true on /dev/null")
	}
}

func TestTag(t *testing.T) {
	cases := map[string]string{
		"OK": "[  OK  ]", "INFO": "[ INFO ]", "WARN": "[ WARN ]", "FAIL": "[ FAIL ]",
		"WAIT": "[ WAIT ]", "SKIP": "[ SKIP ]",
	}

	for word, want := range cases {
		if got := captured(t, func(w *os.File) { _, _ = io.WriteString(w, tag(w, yellow, word)) }); got != want {
			t.Errorf("%s: got %q, want %q", word, got, want)
		}
	}

	// a character device is a terminal to colours
	tty, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Skip(err)
	}
	defer func() { _ = tty.Close() }()

	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm")
	t.Setenv("WT_SESSION", "1")

	if got, want := tag(tty, yellow, "WARN"), "\x1b[33m[ WARN ]\x1b[0m"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
