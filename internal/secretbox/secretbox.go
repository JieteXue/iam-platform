// Package secretbox encrypts small secrets (GitHub tokens) at rest with
// AES-256-GCM. Each value is stored as nonce||ciphertext.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
)

const KeySize = 32

type Key struct {
	aead cipher.AEAD
}

// New builds a Key from 32 raw bytes.
func New(raw []byte) (*Key, error) {
	if len(raw) != KeySize {
		return nil, fmt.Errorf("secretbox: key must be %d bytes, got %d", KeySize, len(raw))
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Key{aead: aead}, nil
}

// LoadKeyFile reads a base64-encoded 32-byte key.
func LoadKeyFile(path string) (*Key, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(raw)))
	if err != nil {
		return nil, fmt.Errorf("secretbox: decode key: %w", err)
	}
	return New(decoded)
}

// GenerateKeyFile writes a new random key to path (0600) unless it already exists.
func GenerateKeyFile(path string) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	}
	buf := make([]byte, KeySize)
	if _, err := rand.Read(buf); err != nil {
		return err
	}
	enc := base64.StdEncoding.EncodeToString(buf)
	return os.WriteFile(path, []byte(enc+"\n"), 0o600)
}

// Seal returns nonce||ciphertext.
func (k *Key) Seal(plain []byte) ([]byte, error) {
	nonce := make([]byte, k.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return k.aead.Seal(nonce, nonce, plain, nil), nil
}

// Open decrypts a nonce||ciphertext value.
func (k *Key) Open(blob []byte) ([]byte, error) {
	ns := k.aead.NonceSize()
	if len(blob) < ns {
		return nil, errors.New("secretbox: ciphertext too short")
	}
	return k.aead.Open(nil, blob[:ns], blob[ns:], nil)
}
