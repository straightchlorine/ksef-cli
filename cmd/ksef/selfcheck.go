package main

import (
	"fmt"
	"os"

	"codeberg.org/piotrkrzysztof/ksef-cli/internal/api"
)

// selfcheckMessage is what the round-trips encrypt.
var selfcheckMessage = []byte("ksef crypto self-check")

// cmdSelfcheck checks the crypto with throwaway keys and fetches KSeF's public
// key live, not from the cache. It warns and returns nil only when KSeF cannot
// be reached, and fails on any other problem with the key. With a token it also
// logs in, and a failed login is an error.
func cmdSelfcheck(args []string) error {
	if err := parseNoArguments("selfcheck", args); err != nil {
		return err
	}

	cfg, err := loadConfig()
	if err != nil {
		return err
	}

	ok := tag(os.Stdout, green, "OK")
	if err := checkLocalCrypto(ok); err != nil {
		return err
	}

	c := newClient(cfg.Connection)
	if reachable, err := checkLiveKey(c, ok); err != nil || !reachable {
		return err
	}

	if cfg.Token == "" {
		fmt.Println(tag(os.Stdout, cyan, "SKIP"), "KSeF login - no token configured")
		hint("Set it with: export KSEF_TOKEN='...'")

		return nil
	}

	if _, err := c.Authenticate(); err != nil {
		return fmt.Errorf("KSeF login: %w", advised(c, err))
	}

	fmt.Printf("%s KSeF login (%s, nip=%s)\n", ok, envTag(os.Stdout, cfg.Env), cfg.NIP)
	hint("Ready. Next: ksef send FILE.xml, or ksef convert --send INVOICE.json")

	return nil
}

// checkLocalCrypto runs the round-trips that need no network.
func checkLocalCrypto(ok string) error {
	if err := api.AESRoundTrip(selfcheckMessage); err != nil {
		return err
	}

	fmt.Println(ok, "AES-256-CBC round-trip")

	if err := api.RSARoundTrip(selfcheckMessage); err != nil {
		return err
	}

	fmt.Println(ok, "RSA-OAEP-SHA256 round-trip")

	return nil
}

// checkLiveKey encrypts with the public key KSeF publishes now. reachable is
// false after the warning that KSeF could not be reached; any other problem
// with the key is the error.
func checkLiveKey(c *api.Client, ok string) (reachable bool, err error) {
	pub, _, err := c.FetchPublicKey("SymmetricKeyEncryption")
	if api.IsUnreachable(err) {
		fmt.Printf("%s could not fetch KSeF's public key (%s): %v\n",
			tag(os.Stdout, yellow, "WARN"), envTag(os.Stdout, c.Env), err)

		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("KSeF's public key: %w", err)
	}

	if _, err := api.RSAOAEPEncrypt(pub, selfcheckMessage); err != nil {
		return false, fmt.Errorf("RSA-OAEP against KSeF's key: %w", err)
	}

	fmt.Printf("%s RSA-OAEP against KSeF's live published public key (%s)\n", ok, envTag(os.Stdout, c.Env))

	return true, nil
}
