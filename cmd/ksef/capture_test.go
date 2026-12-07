package main

import (
	"io"
	"os"
	"testing"
)

// captured returns what print wrote, as a pipe sees it: no colour codes.
func captured(t *testing.T, print func(w *os.File)) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	print(w)
	_ = w.Close() // so ReadAll reaches EOF
	out, _ := io.ReadAll(r)
	return string(out)
}

func isASCII(s string) bool {
	for _, r := range s {
		if r > 0x7f {
			return false
		}
	}

	return true
}

// capturing returns what fn wrote to *std (os.Stdout or os.Stderr).
func capturing(t *testing.T, std **os.File, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	saved := *std
	*std = w
	fn()
	*std = saved

	_ = w.Close() // so ReadAll reaches EOF
	out, _ := io.ReadAll(r)
	return string(out)
}
