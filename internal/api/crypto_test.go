package api

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/hex"
	"strings"
	"testing"
)

// The ciphertext was made with the openssl CLI:
//
//	printf 'ksef-cli AES parity vector' |
//	  openssl enc -aes-256-cbc -K 000102...1f -iv 000102...0f
func TestAESDecrypt(t *testing.T) {
	key, _ := hex.DecodeString("000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f")
	iv, _ := hex.DecodeString("000102030405060708090a0b0c0d0e0f")
	ct, _ := hex.DecodeString("d1df71af199a8f6aa745afc1117d46c6c753e8a04d38dfb9ecf6132d9cbbf5f3")

	pt, err := aesDecrypt(key, iv, ct)
	if err != nil {
		t.Fatal(err)
	}

	if want := "ksef-cli AES parity vector"; string(pt) != want {
		t.Errorf("got %q, want %q", pt, want)
	}
}

func TestAESEncrypt(t *testing.T) {
	cases := []int{0, 1, 15, 16, 17, 1000}

	for _, n := range cases {
		msg := bytes.Repeat([]byte{0xA5}, n)
		key, iv, ct, err := aesEncrypt(msg)
		if err != nil {
			t.Fatal(err)
		}

		if len(key) != 32 || len(iv) != 16 {
			t.Fatalf("key/iv sizes %d/%d", len(key), len(iv))
		}
		if len(ct) != (n/16+1)*16 {
			t.Errorf("n=%d: ciphertext length %d", n, len(ct))
		}

		pt, err := aesDecrypt(key, iv, ct)
		if err != nil {
			t.Fatalf("n=%d: %v", n, err)
		}

		if !bytes.Equal(msg, pt) {
			t.Errorf("n=%d: round-trip mismatch", n)
		}
	}
}

func TestPKCS7Unpad(t *testing.T) {
	cases := [][]byte{
		{},                                      // empty
		bytes.Repeat([]byte{1}, 15),             // not block-aligned
		append(bytes.Repeat([]byte{0}, 15), 0),  // pad byte 0
		append(bytes.Repeat([]byte{0}, 15), 17), // pad byte > block size
		append(bytes.Repeat([]byte{9}, 15), 2),  // inconsistent pad bytes
	}

	for _, bad := range cases {
		if _, err := pkcs7Unpad(bad, 16); err == nil {
			t.Errorf("pkcs7Unpad(%x) should fail", bad)
		}
	}
}

// The expected digest comes from: printf 'abc' | openssl dgst -sha256 -binary | base64
func TestSHA256B64(t *testing.T) {
	if got, want := SHA256B64([]byte("abc")), "ungWv48Bz+pBQUDeXa4iI7ADYaOWF3qctBD/YfIAFa0="; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A key or an iv of the wrong length is an error, not a panic.
func TestAESDecryptWrongLengths(t *testing.T) {
	key, iv, ct, err := aesEncrypt([]byte("ksef"))
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name   string
		key    []byte
		iv     []byte
		ct     []byte
		errHas string
	}{
		{"short key", key[:31], iv, ct, "key"},
		{"long key", append(key[:32:32], 0), iv, ct, "key"},
		{"no key", nil, iv, ct, "key"},
		{"short iv", key, iv[:15], ct, "iv"},
		{"long iv", key, append(iv[:16:16], 0), ct, "iv"},
		{"no iv", key, nil, ct, "iv"},
		{"partial block", key, iv, ct[:15], "block"},
		{"no ciphertext", key, iv, nil, "block"},
	}

	for _, tc := range cases {
		_, err := aesDecrypt(tc.key, tc.iv, tc.ct)
		if err == nil || !strings.Contains(err.Error(), tc.errHas) {
			t.Errorf("%s: got %v, want an error with %q", tc.name, err, tc.errHas)
		}
	}
}

// A plaintext too long for the key is an error.
func TestRSAOAEPEncryptTooLong(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := RSAOAEPEncrypt(&key.PublicKey, make([]byte, 400)); err == nil {
		t.Error("want an error for a plaintext longer than the key allows")
	}
}

// A nil key is a programmer's mistake, and it panics.
func TestRSAOAEPEncryptNilKey(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("want a panic for a nil key")
		}
	}()

	_, _ = RSAOAEPEncrypt(nil, []byte("x"))
}

func TestAESRoundTrip(t *testing.T) {
	if err := AESRoundTrip([]byte("ksef crypto self-check")); err != nil {
		t.Error(err)
	}
}

func TestRSARoundTrip(t *testing.T) {
	if err := RSARoundTrip([]byte("ksef crypto self-check")); err != nil {
		t.Error(err)
	}
}
