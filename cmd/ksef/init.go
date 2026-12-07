package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api"
)

const confTemplate = `# ksef configuration, key=value

# KSeF environment: test | demo | prod
env=%s

# Your NIP (tax id) - the context you log in as
nip=%s

# KSeF token from the taxpayer app ("Tokeny" tab). Better left blank:
# export KSEF_TOKEN instead and the secret never touches this file.
ksef_token=

# Public-key cache
# cache_dir=~/.cache/ksef

# Options that ksef convert always starts with, e.g.
# convert_options=--sale-date prev-month-end --paid
`

// cmdInit writes a starter config and never overwrites an existing one.
// nip is filled in from $KSEF_TOKEN when the token carries it.
func cmdInit(args []string) error {
	flags := commandFlags("init")
	if err := parseFlags(flags, args); err != nil {
		return err
	}
	if flags.NArg() > 1 {
		return usageErr("init", "init takes at most one argument, the environment")
	}

	args = flags.Args()

	env := defaultEnv
	if len(args) == 1 {
		env = args[0]
	}
	if _, known := api.Lookup(env); !known {
		return fmt.Errorf("env must be %s, got %q", api.EnvironmentChoices(), env)
	}

	path, _ := configPath()
	if path == "" {
		return errors.New("home directory unknown, set $KSEF_CONFIG")
	}

	token := os.Getenv("KSEF_TOKEN")
	nip, hasNIP := api.TokenNIP(token)

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}

	// the template holds no token, but the file is for one: owner only
	err := writeNewMode(path, fmt.Appendf(nil, confTemplate, env, nip), 0o600)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("%s already exists, leaving it alone", path)
	}
	if err != nil {
		return err
	}

	fmt.Printf("%s wrote %s (%s)\n", tag(os.Stdout, green, "OK"), path,
		envTag(os.Stdout, env))

	if !hasNIP {
		fmt.Println("  - set nip= in it")
	}
	if token == "" {
		fmt.Println("  - export KSEF_TOKEN=<your KSeF token>")
	}

	fmt.Println("Then check the setup with: ksef selfcheck")
	return nil
}
