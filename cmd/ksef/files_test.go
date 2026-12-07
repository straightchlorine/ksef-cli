package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestWriteNewKeepsExisting(t *testing.T) {
	path := writeInvoice(t, "old")
	dir := filepath.Dir(path)

	if err := writeNew(path, []byte("new")); !errors.Is(err, os.ErrExist) {
		t.Errorf("want ErrExist, got %v", err)
	}
	if got, _ := os.ReadFile(path); string(got) != "old" {
		t.Errorf("the file now holds %q", got)
	}

	if names := listing(t, dir); !slices.Equal(names, []string{filepath.Base(path)}) {
		t.Errorf("the directory holds %v", names)
	}
}

func TestWriteNewWritesTheDataAndLeavesNoTemporaryFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.upo.xml")

	if err := writeNew(path, []byte("data")); err != nil {
		t.Fatal(err)
	}

	if got, _ := os.ReadFile(path); string(got) != "data" {
		t.Errorf("the file holds %q", got)
	}

	if names := listing(t, dir); !slices.Equal(names, []string{"a.upo.xml"}) {
		t.Errorf("the directory holds %v", names)
	}
}

func TestWriteNewModeSetsTheMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no permission bits")
	}

	path := filepath.Join(t.TempDir(), "secret")
	if err := writeNewMode(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	if st, _ := os.Stat(path); st.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", st.Mode().Perm())
	}
}

func TestWriteNewInAMissingDirectoryLeavesNothing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "missing", "a.xml")

	err := writeNew(path, []byte("x"))
	if !errors.Is(err, os.ErrNotExist) || !strings.Contains(err.Error(), path) {
		t.Errorf("err %v", err)
	}

	if names := listing(t, dir); len(names) != 0 {
		t.Errorf("the directory holds %v", names)
	}
}

func TestWriteNewInAReadOnlyDirectoryLeavesNothing(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("the directory stays writable here")
	}

	dir := t.TempDir()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	if err := writeNew(filepath.Join(dir, "a.xml"), []byte("x")); err == nil {
		t.Error("a read-only directory should fail the write")
	}

	if names := listing(t, dir); len(names) != 0 {
		t.Errorf("the directory holds %v", names)
	}
}

func TestReplaceFileKeepsTheModeOfTheOldFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no permission bits")
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "a.xml")
	writeFile(t, path, []byte("old"))

	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatal(err)
	}

	if err := replaceFile(path, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, _ := os.ReadFile(path)
	st, _ := os.Stat(path)
	if string(got) != "new" || st.Mode().Perm() != 0o640 {
		t.Errorf("holds %q with mode %v", got, st.Mode().Perm())
	}

	if names := listing(t, dir); !slices.Equal(names, []string{"a.xml"}) {
		t.Errorf("the directory holds %v", names)
	}
}

func TestReplaceFileCreatesAMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.xml")

	if err := replaceFile(path, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}

	if got, _ := os.ReadFile(path); string(got) != "new" {
		t.Errorf("holds %q", got)
	}
}

func TestSameFile(t *testing.T) {
	dir := t.TempDir()
	a, b := filepath.Join(dir, "a"), filepath.Join(dir, "b")
	writeFile(t, a, []byte("x"))
	writeFile(t, b, []byte("x"))

	hard := filepath.Join(dir, "hard")
	if err := os.Link(a, hard); err != nil {
		t.Skip("no hard links here:", err)
	}

	cases := map[string]struct {
		x, y string
		want bool
	}{
		"one path twice":    {a, a, true},
		"a dot in the path": {a, dir + "/./a", true},
		"a hard link":       {a, hard, true},
		"two files":         {a, b, false},
		"a missing file":    {a, filepath.Join(dir, "nope"), false},
		"two missing files": {filepath.Join(dir, "p"), filepath.Join(dir, "p"), false},
	}

	for name, tc := range cases {
		if got := sameFile(tc.x, tc.y); got != tc.want {
			t.Errorf("%s: sameFile = %v, want %v", name, got, tc.want)
		}
	}
}

func TestUpoPathOfAndInvoicePathOf(t *testing.T) {
	cases := []struct {
		invoice, upo string
		back         bool // whether invoicePathOf undoes it
	}{
		{"a.xml", "a.upo.xml", true},
		{"dir/FV 1.xml", "dir/FV 1.upo.xml", true},
		{"a", "a.upo.xml", false},
		{"a.XML", "a.XML.upo.xml", false},
	}

	for _, tc := range cases {
		if got := upoPathOf(tc.invoice); got != tc.upo {
			t.Errorf("upoPathOf(%q) = %q, want %q", tc.invoice, got, tc.upo)
		}

		back, ok := invoicePathOf(tc.upo)
		if tc.back && (!ok || back != tc.invoice) {
			t.Errorf("invoicePathOf(%q) = %q, %v", tc.upo, back, ok)
		}
	}

	for _, name := range []string{"a.xml", "a.upo", "upo.xml", ""} {
		if got, ok := invoicePathOf(name); ok {
			t.Errorf("invoicePathOf(%q) = %q, but it is no receipt name", name, got)
		}
	}
}

func TestReceiptOfAndAlreadySent(t *testing.T) {
	dir := t.TempDir()
	sent, fresh := filepath.Join(dir, "sent.xml"), filepath.Join(dir, "fresh.xml")
	writeFile(t, upoPathOf(sent), []byte("<UPO/>"))

	if upo, ok := receiptOf(sent); !ok || upo != upoPathOf(sent) {
		t.Errorf("receiptOf(sent) = %q, %v", upo, ok)
	}
	if _, ok := receiptOf(fresh); ok {
		t.Error("receiptOf(fresh) found a receipt")
	}

	if err := alreadySent(sent); err == nil || !strings.Contains(err.Error(), upoPathOf(sent)) {
		t.Errorf("alreadySent(sent) = %v", err)
	}
	if err := alreadySent(fresh); err != nil {
		t.Errorf("alreadySent(fresh) = %v", err)
	}
}
