package metadata

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"fmt"

	"github.com/raucheacho/chidrop/core/p2p-engine/session"
)

// EncryptMetadata serializes SessionState to JSON and encrypts it with AES-256-GCM
// Returns encrypted metadata that can be transmitted to peer devices
func EncryptMetadata(state *session.SessionState, key []byte) ([]byte, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("key must be 32 bytes for AES-256")
	}

	// Serialize SessionState to JSON
	jsonData, err := state.ToJSON()
	if err != nil {
		return nil, fmt.Errorf("failed to serialize session state: %w", err)
	}

	// Create AES cipher
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("failed to create AES cipher: %w", err)
	}

	// Create GCM mode
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("failed to create GCM: %w", err)
	}

	// Generate unique nonce using crypto/rand
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("failed to generate nonce: %w", err)
	}

	// Encrypt and authenticate
	// Format: [nonce][encrypted data][tag]
	ciphertext := gcm.Seal(nonce, nonce, jsonData, nil)

	return ciphertext, nil
}

// DecryptMetadata decrypts encrypted metadata and deserializes it to SessionState
// Returns the deserialized SessionState
func DecryptMetadata(ciphertext []byte, key []byte) (*session.SessionState, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("key must be 32 bytes for AES-256")
	}

	// Create AES cipher
	block, err := aes.NewCipher(key)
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
	jsonData, err := gcm.Open(nil, nonce, ciphertextData, nil)
	if err != nil {
		return nil, fmt.Errorf("decryption failed (authentication failed): %w", err)
	}

	// Deserialize JSON to SessionState
	state, err := session.SessionStateFromJSON(jsonData)
	if err != nil {
		return nil, fmt.Errorf("failed to deserialize session state: %w", err)
	}

	return state, nil
}

// ResolveConflict compares timestamps of local and remote SessionState
// and applies last-write-wins strategy to return the merged SessionState
func ResolveConflict(local, remote *session.SessionState) *session.SessionState {
	// If either is nil, return the non-nil one
	if local == nil {
		return remote
	}
	if remote == nil {
		return local
	}

	// Compare UpdatedAt timestamps - last write wins
	if remote.UpdatedAt.After(local.UpdatedAt) {
		return remote
	}

	// If timestamps are equal, use the one with the later CreatedAt
	// This handles the edge case where UpdatedAt is the same
	if remote.UpdatedAt.Equal(local.UpdatedAt) {
		if remote.CreatedAt.After(local.CreatedAt) {
			return remote
		}
	}

	// Default to local if remote is not newer
	return local
}
