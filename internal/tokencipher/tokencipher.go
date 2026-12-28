// Package tokencipher encrypts third-party OAuth tokens (Strava, Spotify)
// before they are written to the database, so a leaked dump, backup, or
// read-only SQL access does not hand out working credentials for every user.
//
// Values are sealed with AES-256-GCM using a random nonce per value and
// stored as "enc:v1:" + base64(nonce || ciphertext || tag). The version
// prefix lets plaintext rows written before encryption existed be detected
// and migrated, and leaves room for key rotation later.
package tokencipher

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

const prefix = "enc:v1:"

// KeySize is the required key length in bytes (AES-256).
const KeySize = 32

// Cipher encrypts and decrypts token strings.
type Cipher struct {
	aead cipher.AEAD
}

// New builds a Cipher from a base64-encoded 32-byte key, as produced by
// `openssl rand -base64 32`.
func New(base64Key string) (*Cipher, error) {
	if base64Key == "" {
		return nil, errors.New("token encryption key is not set")
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(base64Key))
	if err != nil {
		return nil, fmt.Errorf("token encryption key is not valid base64: %w", err)
	}
	if len(key) != KeySize {
		return nil, fmt.Errorf("token encryption key must decode to %d bytes, got %d", KeySize, len(key))
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Cipher{aead: aead}, nil
}

// IsEncrypted reports whether v is already in encrypted form.
func IsEncrypted(v string) bool {
	return strings.HasPrefix(v, prefix)
}

// Encrypt seals plaintext. field is bound in as additional authenticated
// data, so a ciphertext copied into a different column fails to decrypt.
// The empty string is returned unchanged so "no token" stays "no token".
func (c *Cipher) Encrypt(field, plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}

	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("generating nonce: %w", err)
	}

	sealed := c.aead.Seal(nonce, nonce, []byte(plaintext), []byte(field))
	return prefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt opens a value produced by Encrypt with the same field. Values
// without the encryption prefix are legacy plaintext and are returned as-is,
// so rows written before encryption keep working until they are migrated.
func (c *Cipher) Decrypt(field, stored string) (string, error) {
	if stored == "" || !IsEncrypted(stored) {
		return stored, nil
	}

	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, prefix))
	if err != nil {
		return "", fmt.Errorf("decoding %s: %w", field, err)
	}
	nonceSize := c.aead.NonceSize()
	if len(raw) < nonceSize+c.aead.Overhead() {
		return "", fmt.Errorf("decrypting %s: ciphertext too short", field)
	}

	plaintext, err := c.aead.Open(nil, raw[:nonceSize], raw[nonceSize:], []byte(field))
	if err != nil {
		return "", fmt.Errorf("decrypting %s: %w", field, err)
	}
	return string(plaintext), nil
}
