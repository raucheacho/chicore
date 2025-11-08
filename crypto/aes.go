package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"fmt"
)

// Encrypt encrypts plaintext using AES-256-GCM with the shared key
// Nonce structure: 4 bytes chunk index (big-endian) + 8 bytes random
// Ciphertext format: [nonce 12 bytes][encrypted data][tag 16 bytes]
func (e *E2EEncryption) Encrypt(plaintext []byte) ([]byte, error) {
	if e.sharedKey == nil {
		return nil, fmt.Errorf("shared key not derived")
	}

	// Create AES cipher
	block, err := aes.NewCipher(e.sharedKey)
	if err != nil {
		return nil, fmt.Errorf("failed to create AES cipher: %w", err)
	}

	// Create GCM mode
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("failed to create GCM: %w", err)
	}

	// Generate unique nonce (12 bytes)
	// Using crypto/rand for unpredictability
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("failed to generate nonce: %w", err)
	}

	// Encrypt and authenticate
	ciphertext := gcm.Seal(nonce, nonce, plaintext, nil)

	return ciphertext, nil
}

// EncryptChunk encrypts a chunk with a specific chunk index
// This ensures nonce uniqueness by incorporating the chunk index
func (e *E2EEncryption) EncryptChunk(plaintext []byte, chunkIndex int) ([]byte, error) {
	if e.sharedKey == nil {
		return nil, fmt.Errorf("shared key not derived")
	}

	// Create AES cipher
	block, err := aes.NewCipher(e.sharedKey)
	if err != nil {
		return nil, fmt.Errorf("failed to create AES cipher: %w", err)
	}

	// Create GCM mode
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("failed to create GCM: %w", err)
	}

	// Generate nonce: 4 bytes chunk index + 8 bytes random
	nonce := make([]byte, gcm.NonceSize())
	binary.BigEndian.PutUint32(nonce[0:4], uint32(chunkIndex))
	if _, err := rand.Read(nonce[4:]); err != nil {
		return nil, fmt.Errorf("failed to generate nonce: %w", err)
	}

	// Encrypt and authenticate
	ciphertext := gcm.Seal(nonce, nonce, plaintext, nil)

	return ciphertext, nil
}

// Decrypt decrypts ciphertext using AES-256-GCM with the shared key
// Ciphertext format: [nonce 12 bytes][encrypted data][tag 16 bytes]
func (e *E2EEncryption) Decrypt(ciphertext []byte) ([]byte, error) {
	if e.sharedKey == nil {
		return nil, fmt.Errorf("shared key not derived")
	}

	// Create AES cipher
	block, err := aes.NewCipher(e.sharedKey)
	if err != nil {
		return nil, fmt.Errorf("failed to create AES cipher: %w", err)
	}

	// Create GCM mode
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("failed to create GCM: %w", err)
	}

	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return nil, fmt.Errorf("ciphertext too short")
	}

	// Extract nonce and ciphertext
	nonce := ciphertext[:nonceSize]
	ciphertextData := ciphertext[nonceSize:]

	// Decrypt and verify authentication tag
	plaintext, err := gcm.Open(nil, nonce, ciphertextData, nil)
	if err != nil {
		return nil, fmt.Errorf("decryption failed (authentication failed): %w", err)
	}

	return plaintext, nil
}
