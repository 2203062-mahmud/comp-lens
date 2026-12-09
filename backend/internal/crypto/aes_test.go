package crypto

import (
	"bytes"
	"testing"
)

func TestEncryptDecryptAESGCM(t *testing.T) {
	key := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	secret := []byte("sk-test-1234567890abcdef")

	ct, nonce, err := EncryptAESGCM(key, secret)
	if err != nil {
		t.Fatalf("EncryptAESGCM failed: %v", err)
	}
	if len(nonce) != 12 {
		t.Fatalf("expected 12-byte nonce, got %d", len(nonce))
	}

	pt, err := DecryptAESGCM(key, ct, nonce)
	if err != nil {
		t.Fatalf("DecryptAESGCM failed: %v", err)
	}
	if !bytes.Equal(pt, secret) {
		t.Fatalf("decrypted plaintext mismatch: got %q, want %q", pt, secret)
	}
}
