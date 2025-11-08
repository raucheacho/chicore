package crypto

import (
	"bytes"
	"testing"
)

func TestEncryptDecrypt(t *testing.T) {
	// Create two E2E encryption instances and establish shared key
	alice, bob := setupKeyExchange(t)

	plaintext := []byte("Hello, ChiDrop! This is a secret message.")

	// Alice encrypts
	ciphertext, err := alice.Encrypt(plaintext)
	if err != nil {
		t.Fatalf("Encryption failed: %v", err)
	}

	// Verify ciphertext is different from plaintext
	if bytes.Equal(ciphertext, plaintext) {
		t.Error("Ciphertext should be different from plaintext")
	}

	// Bob decrypts
	decrypted, err := bob.Decrypt(ciphertext)
	if err != nil {
		t.Fatalf("Decryption failed: %v", err)
	}

	// Verify decrypted matches original
	if !bytes.Equal(decrypted, plaintext) {
		t.Errorf("Decrypted text doesn't match original.\nExpected: %s\nGot: %s", plaintext, decrypted)
	}
}

func TestEncryptChunk(t *testing.T) {
	alice, bob := setupKeyExchange(t)

	plaintext := []byte("Chunk data")
	chunkIndex := 42

	// Alice encrypts chunk
	ciphertext, err := alice.EncryptChunk(plaintext, chunkIndex)
	if err != nil {
		t.Fatalf("Chunk encryption failed: %v", err)
	}

	// Bob decrypts
	decrypted, err := bob.Decrypt(ciphertext)
	if err != nil {
		t.Fatalf("Chunk decryption failed: %v", err)
	}

	// Verify decrypted matches original
	if !bytes.Equal(decrypted, plaintext) {
		t.Errorf("Decrypted chunk doesn't match original")
	}
}

func TestEncryptWithoutSharedKey(t *testing.T) {
	e2e, err := NewE2EEncryption()
	if err != nil {
		t.Fatalf("NewE2EEncryption failed: %v", err)
	}

	plaintext := []byte("test")
	_, err = e2e.Encrypt(plaintext)
	if err == nil {
		t.Error("Expected error when encrypting without shared key")
	}
}

func TestDecryptWithoutSharedKey(t *testing.T) {
	e2e, err := NewE2EEncryption()
	if err != nil {
		t.Fatalf("NewE2EEncryption failed: %v", err)
	}

	ciphertext := []byte("fake ciphertext")
	_, err = e2e.Decrypt(ciphertext)
	if err == nil {
		t.Error("Expected error when decrypting without shared key")
	}
}

func TestDecryptTamperedCiphertext(t *testing.T) {
	alice, bob := setupKeyExchange(t)

	plaintext := []byte("Secret message")
	ciphertext, err := alice.Encrypt(plaintext)
	if err != nil {
		t.Fatalf("Encryption failed: %v", err)
	}

	// Tamper with ciphertext (modify last byte)
	ciphertext[len(ciphertext)-1] ^= 0xFF

	// Decryption should fail due to authentication tag mismatch
	_, err = bob.Decrypt(ciphertext)
	if err == nil {
		t.Error("Expected error when decrypting tampered ciphertext")
	}
}

func TestDecryptShortCiphertext(t *testing.T) {
	_, bob := setupKeyExchange(t)

	// Create a ciphertext that's too short (less than nonce size)
	shortCiphertext := []byte("short")

	_, err := bob.Decrypt(shortCiphertext)
	if err == nil {
		t.Error("Expected error when decrypting short ciphertext")
	}
}

func TestEncryptionUniqueness(t *testing.T) {
	alice, _ := setupKeyExchange(t)

	plaintext := []byte("Same message")

	// Encrypt the same message twice
	ciphertext1, err := alice.Encrypt(plaintext)
	if err != nil {
		t.Fatalf("First encryption failed: %v", err)
	}

	ciphertext2, err := alice.Encrypt(plaintext)
	if err != nil {
		t.Fatalf("Second encryption failed: %v", err)
	}

	// Ciphertexts should be different due to unique nonces
	if bytes.Equal(ciphertext1, ciphertext2) {
		t.Error("Encrypting the same message twice should produce different ciphertexts")
	}
}

// Helper function to set up key exchange between Alice and Bob
func setupKeyExchange(t *testing.T) (*E2EEncryption, *E2EEncryption) {
	alice, err := NewE2EEncryption()
	if err != nil {
		t.Fatalf("Failed to create Alice: %v", err)
	}

	bob, err := NewE2EEncryption()
	if err != nil {
		t.Fatalf("Failed to create Bob: %v", err)
	}

	// Exchange public keys
	if err := alice.SetPeerPublicKey(bob.GetPublicKey()); err != nil {
		t.Fatalf("Alice failed to set Bob's public key: %v", err)
	}

	if err := bob.SetPeerPublicKey(alice.GetPublicKey()); err != nil {
		t.Fatalf("Bob failed to set Alice's public key: %v", err)
	}

	// Derive shared keys
	if err := alice.DeriveSharedKey(); err != nil {
		t.Fatalf("Alice failed to derive shared key: %v", err)
	}

	if err := bob.DeriveSharedKey(); err != nil {
		t.Fatalf("Bob failed to derive shared key: %v", err)
	}

	return alice, bob
}
