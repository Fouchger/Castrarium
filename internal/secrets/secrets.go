// Package secrets encrypts values (media-server tokens, API keys) before they are stored.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const prefix = "v1:"

// Box seals and opens strings with AES-256-GCM.
type Box struct{ aead cipher.AEAD }

func newBox(key []byte) (*Box, error) {
	if len(key) != 32 {
		return nil, errors.New("the secret key must be exactly 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// Load returns a Box. The key comes from envKey (base64 of 32 bytes) when set; otherwise from
// the file at path, which is created with a random key and mode 0600 on first use.
func Load(envKey, path string) (*Box, error) {
	if envKey = strings.TrimSpace(envKey); envKey != "" {
		key, err := base64.StdEncoding.DecodeString(envKey)
		if err != nil {
			return nil, fmt.Errorf("CASTRARIUM_SECRET_KEY is not valid base64: %w", err)
		}
		return newBox(key)
	}
	if b, err := os.ReadFile(path); err == nil {
		key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
		if err != nil {
			return nil, fmt.Errorf("%s is not valid: %w", path, err)
		}
		return newBox(key)
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("cannot create the secret key (set CASTRARIUM_SECRET_KEY or make %s writable): %w", filepath.Dir(path), err)
	}
	// O_EXCL: if two processes race, one wins and the other reads the winner's key.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return Load("", path)
	}
	if err != nil {
		return nil, fmt.Errorf("cannot create the secret key (set CASTRARIUM_SECRET_KEY or make %s writable): %w", filepath.Dir(path), err)
	}
	defer f.Close()
	if _, err := f.WriteString(base64.StdEncoding.EncodeToString(key) + "\n"); err != nil {
		return nil, err
	}
	return newBox(key)
}

// NewRandom returns a Box with a throw-away key. For tests.
func NewRandom() *Box {
	key := make([]byte, 32)
	_, _ = rand.Read(key)
	b, _ := newBox(key)
	return b
}

// Seal encrypts plain. Empty input gives empty output.
func (b *Box) Seal(plain string) (string, error) {
	if plain == "" {
		return "", nil
	}
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	return prefix + base64.RawStdEncoding.EncodeToString(b.aead.Seal(nonce, nonce, []byte(plain), nil)), nil
}

// Open decrypts a value made by Seal.
func (b *Box) Open(enc string) (string, error) {
	if enc == "" {
		return "", nil
	}
	if !strings.HasPrefix(enc, prefix) {
		return "", errors.New("unknown secret format")
	}
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(enc, prefix))
	if err != nil || len(raw) < b.aead.NonceSize() {
		return "", errors.New("corrupt secret")
	}
	n := b.aead.NonceSize()
	plain, err := b.aead.Open(nil, raw[:n], raw[n:], nil)
	if err != nil {
		return "", errors.New("cannot decrypt secret (wrong key?)")
	}
	return string(plain), nil
}
