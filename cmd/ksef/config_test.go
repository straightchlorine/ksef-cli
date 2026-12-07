package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// writeConf writes content as the config file, points $KSEF_CONFIG at it and
// clears $KSEF_TOKEN.
func writeConf(t *testing.T, content string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ksef.conf")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("KSEF_CONFIG", path)
	t.Setenv("KSEF_TOKEN", "")
}

func TestLoadConfigReadsEveryKey(t *testing.T) {
	writeConf(t, `
# comment
env=demo
nip = 1234567890
ksef_token="secret"
cache_dir='/tmp/ksef-test-cache'
convert_options=--sale-date prev-month-end --paid
`)

	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Env != "demo" || cfg.NIP != "1234567890" || cfg.Token != "secret" ||
		cfg.ConvertOptions != "--sale-date prev-month-end --paid" ||
		cfg.CacheDir != "/tmp/ksef-test-cache" {
		t.Errorf("got %+v", cfg)
	}
}

// The parser has its own tests; here the file name must reach the error, and
// the secret must not.
func TestLoadConfigErrorNamesFileAndLine(t *testing.T) {
	writeConf(t, "env=test\nksef_tokn=SECRETSECRET\n")

	_, err := loadConfig()
	if err == nil {
		t.Fatal("should be an error")
	}

	for _, want := range []string{os.Getenv("KSEF_CONFIG") + ": line 2", `unknown key "ksef_tokn"`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}

	if strings.Contains(err.Error(), "SECRET") {
		t.Errorf("the error repeats the secret: %q", err)
	}
}

func TestLoadConfigExpandsHomeInCacheDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	cases := map[string]string{
		"~/.cache/ksef": filepath.Join(home, ".cache/ksef"),
		"~":             home,
		"/var/ksef":     "/var/ksef",
	}

	for in, want := range cases {
		writeConf(t, "cache_dir="+in+"\n")

		cfg, err := loadConfig()
		if err != nil || cfg.CacheDir != want {
			t.Errorf("cache_dir=%s: got %q, %v, want %q", in, cfg.CacheDir, err, want)
		}
	}
}

func TestExpandHome(t *testing.T) {
	t.Setenv("HOME", "/home/me")

	cases := []struct {
		in, want string
	}{
		{"~", "/home/me"},
		{"~/x", "/home/me/x"},
		{"~bob/x", "~bob/x"},
		{"/abs", "/abs"},
		{"rel", "rel"},
	}

	for _, tc := range cases {
		if got, ok := expandHome(tc.in); got != tc.want || !ok {
			t.Errorf("expandHome(%q) = %q, %v, want %q", tc.in, got, ok, tc.want)
		}
	}
}

func TestConfigTokenPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no permission bits")
	}

	cases := map[string]struct {
		conf string
		mode os.FileMode
		warn bool
	}{
		"readable by the group":  {"ksef_token=abc\n", 0o640, true},
		"readable by everyone":   {"ksef_token=abc\n", 0o644, true},
		"writable by the group":  {"ksef_token=abc\n", 0o620, true},
		"mode 600":               {"ksef_token=abc\n", 0o600, false},
		"mode 400":               {"ksef_token=abc\n", 0o400, false},
		"no token, mode 644":     {"nip=1234567890\n", 0o644, false},
		"empty token, mode 644":  {"ksef_token=   # in $KSEF_TOKEN\n", 0o644, false},
		"quoted empty token 644": {"ksef_token=\"\"\n", 0o644, false},
	}

	for name, tc := range cases {
		writeConf(t, tc.conf)

		path := os.Getenv("KSEF_CONFIG")
		if err := os.Chmod(path, tc.mode); err != nil {
			t.Fatal(err)
		}

		var err error
		stderr := capturing(t, &os.Stderr, func() { _, err = loadConfig() })
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		if tc.warn {
			for _, want := range []string{"[ WARN ] " + path, "is accessible to other users",
				"chmod 600 " + path} {
				if !strings.Contains(stderr, want) {
					t.Errorf("%s: stderr %q lacks %q", name, stderr, want)
				}
			}
			if n := strings.Count(stderr, "WARN"); n != 1 {
				t.Errorf("%s: %d warnings, want 1", name, n)
			}
		} else if stderr != "" {
			t.Errorf("%s: unexpected stderr %q", name, stderr)
		}
	}
}

func TestTokenEnvOverride(t *testing.T) {
	writeConf(t, "ksef_token=from-file\n")
	t.Setenv("KSEF_TOKEN", "from-env")

	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Token != "from-env" {
		t.Errorf("got %q", cfg.Token)
	}
}

func TestLoadConfigDefaultsWithoutFile(t *testing.T) {
	// An empty config directory, so that no ksef.conf is found.
	t.Setenv("KSEF_CONFIG", "")
	t.Setenv("KSEF_TOKEN", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}

	if cfg.Env != "test" || cfg.CacheDir == "" {
		t.Errorf("got %+v", cfg)
	}
}

func TestMissingExplicitConfigFails(t *testing.T) {
	t.Setenv("KSEF_CONFIG", filepath.Join(t.TempDir(), "nope.conf"))
	if _, err := loadConfig(); err == nil {
		t.Error("missing $KSEF_CONFIG file should be an error")
	}
}

func TestAuthenticateWarnsThroughClient(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	var warned []string
	c.Warn = func(text string) { warned = append(warned, text) }
	srv.LoginDrops.Store(2)

	var err error
	stderr := capturing(t, &os.Stderr, func() { _, err = c.Authenticate() })
	if err != nil {
		t.Fatal(err)
	}
	if stderr != "" {
		t.Errorf("the call wrote %q", stderr)
	}

	if len(warned) != 2 || !strings.HasPrefix(warned[0], "KSeF did not answer (") ||
		!strings.HasSuffix(warned[0], ") - trying again, 2 of 3") ||
		!strings.HasSuffix(warned[1], ") - trying again, 3 of 3") {
		t.Errorf("warnings %q", warned)
	}

	// the commands hand it to warn: the same words on stderr
	c.Warn = warn
	srv.LoginDrops.Store(1)
	stderr = capturing(t, &os.Stderr, func() { _, err = c.Authenticate() })
	if err != nil || !strings.HasPrefix(stderr, "[ WARN ] KSeF did not answer (") ||
		!strings.HasSuffix(stderr, ") - trying again, 2 of 3\n") {
		t.Errorf("stderr %q, err %v", stderr, err)
	}
}

// ksef config prints the settings in a format other programs rely on.
func TestCmdConfigPrintsTheSettings(t *testing.T) {
	writeConf(t, "env=demo\nnip = 1234567890\nksef_token=SECRET\ncache_dir=/tmp/ksef-cache\n"+
		"convert_options=--sale-date prev-month-end --place \"Nowy Sącz\"\n")
	path := os.Getenv("KSEF_CONFIG")

	var err error
	got := capturing(t, &os.Stdout, func() { err = cmdConfig(nil) })
	want := "config=" + path + "\nenv=demo\nnip=1234567890\nksef_token=set\n" +
		"cache_dir=/tmp/ksef-cache\n" +
		"convert_options=--sale-date prev-month-end --place \"Nowy Sącz\"\n"
	if err != nil || got != want {
		t.Errorf("err %v, got\n%s\nwant\n%s", err, got, want)
	}

	// no file at all, the token from the environment, every default
	t.Setenv("KSEF_CONFIG", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", "/tmp/xdg-cache")
	t.Setenv("KSEF_TOKEN", "FROM-ENV")

	got = capturing(t, &os.Stdout, func() { err = cmdConfig(nil) })
	want = "config=\nenv=test\nnip=\nksef_token=set\ncache_dir=/tmp/xdg-cache/ksef\nconvert_options=\n"
	if err != nil || got != want {
		t.Errorf("err %v, got\n%s\nwant\n%s", err, got, want)
	}

	t.Setenv("KSEF_TOKEN", "")

	got = capturing(t, &os.Stdout, func() { err = cmdConfig(nil) })
	if err != nil || !strings.Contains(got, "\nksef_token=unset\n") {
		t.Errorf("err %v, got\n%s", err, got)
	}

	writeConf(t, "env=prod\nnip=1234567890\ntypo=1\n")

	got = capturing(t, &os.Stdout, func() { err = cmdConfig(nil) })
	if err == nil || got != "" {
		t.Errorf("an invalid config: err %v, stdout %q", err, got)
	}

	if err := cmdConfig([]string{"extra"}); err == nil {
		t.Error("config takes no arguments")
	}
}
