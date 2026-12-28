package tokencipher

import (
	"crypto/rand"
	"encoding/base64"
	"strings"
	"testing"
)

func newTestCipher(t *testing.T) *Cipher {
	t.Helper()
	key := make([]byte, KeySize)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	c, err := New(base64.StdEncoding.EncodeToString(key))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestRoundTrip(t *testing.T) {
	c := newTestCipher(t)
	const token = "a1b2c3d4e5f6-refresh-token"

	enc, err := c.Encrypt("strava_refresh_token", token)
	if err != nil {
		t.Fatal(err)
	}
	if !IsEncrypted(enc) || strings.Contains(enc, token) {
		t.Fatalf("expected encrypted value, got %q", enc)
	}

	dec, err := c.Decrypt("strava_refresh_token", enc)
	if err != nil {
		t.Fatal(err)
	}
	if dec != token {
		t.Fatalf("got %q, want %q", dec, token)
	}
}

func TestNonceIsRandom(t *testing.T) {
	c := newTestCipher(t)
	a, _ := c.Encrypt("f", "same")
	b, _ := c.Encrypt("f", "same")
	if a == b {
		t.Fatal("two encryptions of the same value should differ")
	}
}

func TestWrongFieldFails(t *testing.T) {
	c := newTestCipher(t)
	enc, _ := c.Encrypt("spotify_access_token", "tok")
	if _, err := c.Decrypt("spotify_refresh_token", enc); err == nil {
		t.Fatal("expected failure decrypting with a different field")
	}
}

func TestWrongKeyFails(t *testing.T) {
	enc, _ := newTestCipher(t).Encrypt("f", "tok")
	if _, err := newTestCipher(t).Decrypt("f", enc); err == nil {
		t.Fatal("expected failure decrypting with a different key")
	}
}

func TestLegacyPlaintextAndEmptyPassThrough(t *testing.T) {
	c := newTestCipher(t)
	for _, v := range []string{"", "legacy-plaintext-token"} {
		got, err := c.Decrypt("f", v)
		if err != nil || got != v {
			t.Fatalf("Decrypt(%q) = %q, %v", v, got, err)
		}
	}
	if got, _ := c.Encrypt("f", ""); got != "" {
		t.Fatalf("Encrypt(\"\") = %q, want empty", got)
	}
}

func TestNewRejectsBadKeys(t *testing.T) {
	for _, k := range []string{"", "not-base64!!", base64.StdEncoding.EncodeToString([]byte("too short"))} {
		if _, err := New(k); err == nil {
			t.Fatalf("New(%q) should fail", k)
		}
	}
}
