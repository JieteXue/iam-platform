package store

import (
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/JieteXue/iam-platform/internal/secretbox"
)

// Secret values (platform SMTP passwords, queued email bodies) are stored as
// "enc:v1:<base64 nonce||ciphertext>" when a key is configured. Plaintext from
// before the key existed is still readable; the next write re-encrypts it.
const secretPrefix = "enc:v1:"

func encodeSecret(key *secretbox.Key, plain string) (string, error) {
	if key == nil || plain == "" {
		return plain, nil
	}
	blob, err := key.Seal([]byte(plain))
	if err != nil {
		return "", err
	}
	return secretPrefix + base64.StdEncoding.EncodeToString(blob), nil
}

func decodeSecret(key *secretbox.Key, stored string) (string, error) {
	if !strings.HasPrefix(stored, secretPrefix) {
		return stored, nil
	}
	if key == nil {
		return "", fmt.Errorf("notify secret is encrypted but no key is configured")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, secretPrefix))
	if err != nil {
		return "", fmt.Errorf("notify secret: decode: %w", err)
	}
	plain, err := key.Open(raw)
	if err != nil {
		return "", fmt.Errorf("notify secret: decrypt: %w", err)
	}
	return string(plain), nil
}
