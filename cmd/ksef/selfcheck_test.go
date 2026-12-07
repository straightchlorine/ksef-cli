package main

import (
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// selfcheck exits 0 for a good run and when KSeF cannot be reached, which is
// only a warning. Any other key problem and a refused login are errors.
func TestSelfcheckExitStatus(t *testing.T) {
	t.Run("everything works", func(t *testing.T) {
		c, _ := fakeKSeF(t, 200, 200)
		useFake(t, c)

		var err error
		out := capturing(t, &os.Stdout, func() { err = cmdSelfcheck(nil) })
		if err != nil {
			t.Fatal(err)
		}

		wants := []string{"AES-256-CBC round-trip", "RSA-OAEP-SHA256 round-trip",
			"RSA-OAEP against KSeF's live published public key", "KSeF login (", "[  OK  ]"}

		for _, want := range wants {
			if !strings.Contains(out, want) {
				t.Errorf("missing %q in\n%s", want, out)
			}
		}
	})

	t.Run("token refused", func(t *testing.T) {
		c, _ := fakeKSeF(t, 450, 200)
		useFake(t, c)

		var err error
		out := capturing(t, &os.Stdout, func() { err = cmdSelfcheck(nil) })
		if err == nil || !strings.Contains(err.Error(), "KSeF login") || !strings.Contains(err.Error(), "450") {
			t.Errorf("want the refused login as an error, got %v", err)
		}
		if strings.Contains(out, "KSeF login (") {
			t.Errorf("the login is reported as good:\n%s", out)
		}
	})

	t.Run("KSeF unreachable", func(t *testing.T) {
		c, _ := fakeKSeF(t, 200, 200)
		useFake(t, c)

		dead := httptest.NewServer(nil)
		apiSeams.BaseURL = dead.URL
		dead.Close()

		var err error
		out := capturing(t, &os.Stdout, func() { err = cmdSelfcheck(nil) })
		if err != nil {
			t.Errorf("an unreachable KSeF is a warning, got %v", err)
		}
		if !strings.Contains(out, "[ WARN ] could not fetch KSeF's public key") ||
			strings.Contains(out, "KSeF login") {
			t.Errorf("want the warning and no login, got\n%s", out)
		}
	})

	t.Run("no valid key", func(t *testing.T) {
		c, srv := fakeKSeF(t, 200, 200)
		useFake(t, c)
		srv.KeysValidFrom, srv.KeysValidTo = time.Unix(0, 0), time.Unix(1, 0)

		var err error
		out := capturing(t, &os.Stdout, func() { err = cmdSelfcheck(nil) })
		if err == nil || !strings.Contains(err.Error(), "no currently-valid certificate") {
			t.Errorf("want the key problem as an error, got %v", err)
		}
		if strings.Contains(out, "live published") || strings.Contains(out, "KSeF login") {
			t.Errorf("a bad key is reported as good:\n%s", out)
		}
	})
}

// The key is asked of KSeF, not read from the cache, or the line that says it
// was published live would not be true.
func TestSelfcheckFetchesTheKeyLive(t *testing.T) {
	c, srv := fakeKSeF(t, 200, 200)
	useFake(t, c)

	if _, _, err := c.PublicKeyFor("SymmetricKeyEncryption"); err != nil {
		t.Fatal(err)
	}

	var err error
	capturing(t, &os.Stdout, func() { err = cmdSelfcheck(nil) })

	if err != nil {
		t.Fatal(err)
	}
	if n := srv.KeyFetches.Load(); n < 2 {
		t.Errorf("the list was fetched %d times, want a fetch after the cached one", n)
	}
}

// A cached list does not hide that KSeF cannot be reached now: the line that
// says the key is live must not appear.
func TestSelfcheckIgnoresACachedKeyWhenKSeFIsDown(t *testing.T) {
	c, _ := fakeKSeF(t, 200, 200)
	useFake(t, c)

	if _, _, err := c.PublicKeyFor("SymmetricKeyEncryption"); err != nil {
		t.Fatal(err)
	}

	dead := httptest.NewServer(nil)
	apiSeams.BaseURL = dead.URL
	dead.Close()

	var err error
	out := capturing(t, &os.Stdout, func() { err = cmdSelfcheck(nil) })

	if err != nil || !strings.Contains(out, "[ WARN ] could not fetch") || strings.Contains(out, "live published") {
		t.Errorf("err %v, output\n%s", err, out)
	}
}
