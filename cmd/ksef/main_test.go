package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api"
)

// TestMain keeps every test away from the real configuration, token and
// cache, whatever the shell that runs them has set.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "ksef-test-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	_ = os.Unsetenv("KSEF_TOKEN")
	_ = os.Unsetenv("KSEF_CONFIG")
	_ = os.Setenv("XDG_CONFIG_HOME", dir)
	_ = os.Setenv("XDG_CACHE_HOME", dir)

	code := m.Run()

	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func TestEnvironmentIsolated(t *testing.T) {
	for _, name := range []string{"KSEF_TOKEN", "KSEF_CONFIG"} {
		if v := os.Getenv(name); v != "" {
			t.Errorf("$%s leaks into the tests", name)
		}
	}

	for _, name := range []string{"XDG_CONFIG_HOME", "XDG_CACHE_HOME"} {
		if dir := os.Getenv(name); !strings.HasPrefix(filepath.Base(dir), "ksef-test-") {
			t.Errorf("$%s is %q, not the test's own directory", name, dir)
		}
	}
}

// Ids are checked before any request: a placeholder typed as it stands fails and says
// where the real one comes from, and a real one passes.
func TestIDArguments(t *testing.T) {
	const number = "5265877635-20260301-0100A0B1C2D3-E4"

	if err := cmdPull([]string{"KSEF_NUMBER"}); err == nil ||
		!strings.Contains(err.Error(), "ksef list") {
		t.Errorf("pull with a placeholder: %v", err)
	}
	if err := cmdStatus([]string{"SESSION"}); err == nil ||
		!strings.Contains(err.Error(), "ksef send") {
		t.Errorf("status with a placeholder: %v", err)
	}

	if err := sessionArg.check(api.ReferenceForm); err != nil {
		t.Errorf("a session number: %v", err)
	}
	if err := ksefNumberArg.check(number); err != nil {
		t.Errorf("a KSeF number: %v", err)
	}

	want := `"SESSION" is not a session number, which has the form ` +
		api.ReferenceForm + " - ksef send prints it"
	if err := sessionArg.check("SESSION"); err == nil || err.Error() != want {
		t.Errorf("got %v, want %q", err, want)
	}
}
