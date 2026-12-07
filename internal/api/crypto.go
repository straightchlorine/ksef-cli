package api

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
)

// aesKeySize is the length of the session key, for AES-256.
const aesKeySize = 32

// aesEncrypt encrypts plaintext with AES-256-CBC and PKCS7 padding, under a
// fresh random key and IV.
func aesEncrypt(plaintext []byte) (key, iv, ciphertext []byte, err error) {
	key = make([]byte, aesKeySize)
	iv = make([]byte, 16)
	if _, err = rand.Read(key); err != nil {
		return nil, nil, nil, err
	}
	if _, err = rand.Read(iv); err != nil {
		return nil, nil, nil, err
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, nil, nil, err
	}

	padded := pkcs7Pad(plaintext, aes.BlockSize)
	ciphertext = make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ciphertext, padded)

	return key, iv, ciphertext, nil
}

// aesDecrypt reverses aesEncrypt. It returns an error when the key or iv has the
// wrong length, when ciphertext is not whole blocks, or when its padding is wrong.
func aesDecrypt(key, iv, ciphertext []byte) ([]byte, error) {
	if len(key) != aesKeySize {
		return nil, fmt.Errorf("AES key is %d bytes, want %d", len(key), aesKeySize)
	}

	if len(iv) != aes.BlockSize {
		return nil, fmt.Errorf("AES iv is %d bytes, want %d", len(iv), aes.BlockSize)
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	if len(ciphertext) == 0 || len(ciphertext)%aes.BlockSize != 0 {
		return nil, fmt.Errorf(
			"ciphertext length %d is not a multiple of the AES block size",
			len(ciphertext),
		)
	}

	plaintext := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(plaintext, ciphertext)

	return pkcs7Unpad(plaintext, aes.BlockSize)
}

func pkcs7Pad(b []byte, blockSize int) []byte {
	n := blockSize - len(b)%blockSize
	return append(append([]byte{}, b...), bytes.Repeat([]byte{byte(n)}, n)...)
}

func pkcs7Unpad(b []byte, blockSize int) ([]byte, error) {
	if len(b) == 0 || len(b)%blockSize != 0 {
		return nil, errors.New("invalid PKCS7 padding: bad length")
	}

	n := int(b[len(b)-1])
	if n == 0 || n > blockSize {
		return nil, errors.New("invalid PKCS7 padding: bad pad byte")
	}

	for _, c := range b[len(b)-n:] {
		if int(c) != n {
			return nil, errors.New("invalid PKCS7 padding: inconsistent pad bytes")
		}
	}

	return b[:len(b)-n], nil
}

// RSAOAEPEncrypt encrypts plaintext with RSA-OAEP and SHA-256. EncryptOAEP
// uses the same hash for MGF1, which is the padding KSeF's docs ask for. It returns an error when plaintext is
// too long for the key, and panics when pub is nil.
func RSAOAEPEncrypt(pub *rsa.PublicKey, plaintext []byte) ([]byte, error) {
	return rsa.EncryptOAEP(sha256.New(), rand.Reader, pub, plaintext, nil)
}

// SHA256B64 is the base64 SHA-256 digest KSeF request bodies carry
// alongside file sizes, for both plaintext and ciphertext.
func SHA256B64(b []byte) string {
	sum := sha256.Sum256(b)
	return base64.StdEncoding.EncodeToString(sum[:])
}

// AESRoundTrip encrypts msg and decrypts it again. It is an error when a step
// fails or the text that comes back is not msg.
func AESRoundTrip(msg []byte) error {
	key, iv, ct, err := aesEncrypt(msg)
	if err != nil {
		return fmt.Errorf("AES encrypt: %w", err)
	}

	pt, err := aesDecrypt(key, iv, ct)
	if err != nil {
		return fmt.Errorf("AES decrypt: %w", err)
	}

	if !bytes.Equal(msg, pt) {
		return errors.New("AES round-trip mismatch")
	}

	return nil
}

// RSARoundTrip encrypts msg under a throwaway RSA key and decrypts it again.
// It is an error when a step fails or the text that comes back is not msg.
func RSARoundTrip(msg []byte) error {
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return fmt.Errorf("RSA keygen: %w", err)
	}

	enc, err := RSAOAEPEncrypt(&rsaKey.PublicKey, msg)
	if err != nil {
		return fmt.Errorf("RSA-OAEP encrypt: %w", err)
	}

	dec, err := rsa.DecryptOAEP(sha256.New(), nil, rsaKey, enc, nil)
	if err != nil {
		return fmt.Errorf("RSA-OAEP decrypt: %w", err)
	}

	if !bytes.Equal(msg, dec) {
		return errors.New("RSA-OAEP round-trip mismatch")
	}

	return nil
}
