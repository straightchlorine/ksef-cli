package main

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestInitWritesConfigOnce(t *testing.T) {
	t.Setenv("KSEF_CONFIG", filepath.Join(t.TempDir(), "sub", "ksef.conf"))
	t.Setenv("KSEF_TOKEN", "20260101-EC-AAAA|nip-1234567890|deadbeef")

	if err := cmdInit([]string{"production"}); err == nil {
		t.Error("unknown env should be rejected")
	}

	if err := cmdInit([]string{"demo"}); err != nil {
		t.Fatal(err)
	}

	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Env != "demo" || cfg.NIP != "1234567890" {
		t.Errorf("got %+v", cfg)
	}

	if err := cmdInit(nil); err == nil {
		t.Error("init must not overwrite an existing config")
	}
}

func TestInitRefusesExtraArguments(t *testing.T) {
	conf := filepath.Join(t.TempDir(), "ksef.conf")
	t.Setenv("KSEF_CONFIG", conf)

	err := cmdInit([]string{"demo", "extra"})
	if err == nil || !strings.Contains(err.Error(), "at most one argument") {
		t.Errorf("err %v", err)
	}

	if _, statErr := os.Stat(conf); statErr == nil {
		t.Error("a config was written")
	}
}

func TestInitNamesTheEnvironmentsInTheError(t *testing.T) {
	t.Setenv("KSEF_CONFIG", filepath.Join(t.TempDir(), "ksef.conf"))

	err := cmdInit([]string{"production"})
	if err == nil || !strings.Contains(err.Error(), `env must be test, demo or prod, got "production"`) {
		t.Errorf("err %v", err)
	}
}

func TestInitWritesNoTokenAndKeepsItPrivate(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "new")
	conf := filepath.Join(parent, "ksef.conf")
	t.Setenv("KSEF_CONFIG", conf)
	t.Setenv("KSEF_TOKEN", "20260101-EC-AAAA|nip-1234567890|deadbeef")

	if err := cmdInit(nil); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(conf)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(string(got), "deadbeef") || !strings.Contains(string(got), "\nksef_token=\n") {
		t.Errorf("the token reached the file:\n%s", got)
	}

	if runtime.GOOS == "windows" {
		return
	}

	for path, want := range map[string]os.FileMode{conf: 0o600, parent: 0o700} {
		if st, _ := os.Stat(path); st.Mode().Perm() != want {
			t.Errorf("%s has mode %v, want %v", path, st.Mode().Perm(), want)
		}
	}
}

// A failed init must not leave a file that makes the next one say the config
// exists.
func TestInitLeavesNoFileWhenItFails(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocker")
	writeFile(t, blocker, []byte("a file, not a directory"))

	t.Setenv("KSEF_CONFIG", filepath.Join(blocker, "ksef.conf"))

	if err := cmdInit(nil); err == nil {
		t.Fatal("a parent that is a file should fail init")
	}

	if names := listing(t, dir); !slices.Equal(names, []string{"blocker"}) {
		t.Errorf("the directory holds %v", names)
	}

	// once the way is clear the same init works
	t.Setenv("KSEF_CONFIG", filepath.Join(dir, "ok", "ksef.conf"))

	if err := cmdInit(nil); err != nil {
		t.Errorf("init after the failure: %v", err)
	}
}
