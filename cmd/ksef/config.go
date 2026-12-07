package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/config"
)

// defaultEnv is the KSeF environment of a tool that has been told none: the
// one where nothing is legally binding.
const defaultEnv = "test"

// Config is what the config file and the environment say. Connection goes to
// the code that talks to KSeF, ConvertOptions to the code that converts.
type Config struct {
	Path string // the file that was read, empty when there is none
	Connection
	// default options for `ksef convert`
	ConvertOptions string
}

// Connection is the part of the config that says how to reach KSeF.
type Connection struct {
	Env      string // one of the api environments
	NIP      string
	Token    string // a non-empty $KSEF_TOKEN overrides the file
	CacheDir string
}

// xdgPath returns $envVar/suffix, or ~/fallback/suffix when the variable is
// unset. It returns "" when there is no home directory to fall back on.
func xdgPath(envVar, fallback, suffix string) string {
	dir := os.Getenv(envVar)
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		dir = filepath.Join(home, fallback)
	}

	return filepath.Join(dir, suffix)
}

// configPath returns $KSEF_CONFIG if set (explicit), else the default location.
func configPath() (path string, explicit bool) {
	if p := os.Getenv("KSEF_CONFIG"); p != "" {
		return p, true
	}
	return xdgPath("XDG_CONFIG_HOME", ".config", "ksef.conf"), false
}

// loadConfig reads the file named by $KSEF_CONFIG, which must exist, or else
// ksef.conf in the config directory. At the default path only a missing file is
// fine; an unreadable one is an error. $KSEF_TOKEN overrides the file's token.
func loadConfig() (*Config, error) {
	cfg := &Config{Connection: Connection{Env: defaultEnv}}

	path, explicit := configPath()
	if path != "" {
		f, err := os.Open(path)
		switch {
		case err == nil:
			cfg.Path = path
			parseErr := cfg.readFile(f)
			if parseErr == nil && cfg.Token != "" {
				warnIfReadable(f, path)
			}

			_ = f.Close() // only read
			if parseErr != nil {
				return nil, fmt.Errorf("%s: %w", path, parseErr)
			}
		case explicit || !errors.Is(err, fs.ErrNotExist):
			return nil, err
		}
	}

	if t := os.Getenv("KSEF_TOKEN"); t != "" {
		cfg.Token = t
	}

	if cfg.CacheDir == "" {
		cfg.CacheDir = xdgPath("XDG_CACHE_HOME", ".cache", "ksef")
		if cfg.CacheDir == "" {
			return nil, errors.New("cache_dir not set and home directory unknown")
		}
	}

	return cfg, nil
}

// readFile parses the open config file and lays what it sets over cfg.
func (cfg *Config) readFile(f *os.File) error {
	parsed, err := config.Parse(f)
	if err != nil {
		return err
	}

	if parsed.Env != "" {
		cfg.Env = parsed.Env
	}

	cfg.NIP = parsed.NIP
	cfg.Token = parsed.Token
	cfg.ConvertOptions = parsed.ConvertOptions

	if parsed.CacheDir != "" {
		dir, ok := expandHome(parsed.CacheDir)
		if !ok {
			return errors.New("cache_dir starts with ~ and the home directory is unknown")
		}

		cfg.CacheDir = dir
	}

	return nil
}

// cmdConfig prints the settings in force, one key=value per line, for other
// programs to read instead of parsing the file. The token is never printed.
func cmdConfig(args []string) error {
	if err := parseNoArguments("config", args); err != nil {
		return err
	}

	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	token := "unset"
	if cfg.Token != "" {
		token = "set"
	}

	fmt.Printf("config=%s\nenv=%s\nnip=%s\nksef_token=%s\ncache_dir=%s\nconvert_options=%s\n",
		cfg.Path, cfg.Env, cfg.NIP, token, cfg.CacheDir, cfg.ConvertOptions)

	return nil
}

// warnIfReadable warns about the open config file f at path; the caller calls
// it only for a file that holds a token. Any group or other permission bit
// counts as accessible to other users. It is skipped on Windows, where the mode
// bits do not describe who can read the file.
func warnIfReadable(f *os.File, path string) {
	if runtime.GOOS == "windows" {
		return
	}

	st, err := f.Stat()
	if err != nil || st.Mode().Perm()&0o077 == 0 {
		return
	}

	warn(fmt.Sprintf("%s holds ksef_token and is accessible to other users - run: chmod 600 %s",
		path, path))
}

// expandHome replaces a leading ~ or ~/ with the home directory. ~user is not
// expanded, and the path is returned unchanged, with false, when the home
// directory is unknown.
func expandHome(path string) (string, bool) {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path, true
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return path, false
	}

	return filepath.Join(home, path[1:]), true
}
