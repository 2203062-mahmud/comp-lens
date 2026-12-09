package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
)

// EncryptAESGCM encrypts plaintext using AES-256-GCM and a 64-char hex master key.
// Returns ciphertext and the 12-byte random nonce.
func EncryptAESGCM(hexMasterKey string, plaintext []byte) (ciphertext []byte, nonce []byte, err error) {
	key, err := hex.DecodeString(hexMasterKey)
	if err != nil {
		return nil, nil, err
	}
	if len(key) != 32 {
		return nil, nil, errors.New("APP_ENCRYPTION_KEY must be 32 bytes (64 hex characters)")
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, nil, err
	}

	nonce = make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, nil, err
	}

	ciphertext = gcm.Seal(nil, nonce, plaintext, nil)
	return ciphertext, nonce, nil
}

// DecryptAESGCM decrypts AES-256-GCM ciphertext using the 64-char hex master key and nonce.
func DecryptAESGCM(hexMasterKey string, ciphertext, nonce []byte) ([]byte, error) {
	key, err := hex.DecodeString(hexMasterKey)
	if err != nil {
		return nil, err
	}
	if len(key) != 32 {
		return nil, errors.New("APP_ENCRYPTION_KEY must be 32 bytes (64 hex characters)")
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	return gcm.Open(nil, nonce, ciphertext, nil)
}

// MaskAPIKey returns a non-reversible display hint such as "sk-p...9a4f" (max 20 chars).
func MaskAPIKey(raw string) string {
	n := len(raw)
	if n == 0 {
		return ""
	}
	if n <= 8 {
		return "••••" + raw[max(0, n-2):]
	}
	prefix := raw[:4]
	suffix := raw[n-4:]
	return prefix + "..." + suffix
}
