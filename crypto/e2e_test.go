package crypto

import (
	"bytes"
	"testing"
)

func TestNewE2EEncryption(t *testing.T) {
	e2e, err := NewE2EEncryption()
	if err != nil {
		t.Fatalf("NewE2EEncryption failed: %v", err)
	}

	if e2e.privateKey == nil {
		t.Error("private key is nil")
	}

	if e2e.publicKey == nil {
		t.Error("public key is nil")
	}

	pubKeyBytes := e2e.GetPublicKey()
	if len(pubKeyBytes) == 0 {
		t.Error("public key bytes are empty")
	}
}

func TestECDHKeyExchange(t *testing.T) {
	// Create two E2E encryption instances (Alice and Bob)
	alice, err := NewE2EEncryption()
	if err != nil {
		t.Fatalf("Failed to create Alice: %v", err)
	}

	bob, err := NewE2EEncryption()
	if err != nil {
		t.Fatalf("Failed to create Bob: %v", err)
	}

	// Exchange public keys
	alicePubKey := alice.GetPublicKey()
	bobPubKey := bob.GetPublicKey()

	if err := alice.SetPeerPublicKey(bobPubKey); err != nil {
		t.Fatalf("Alice failed to set Bob's public key: %v", err)
	}

	if err := bob.SetPeerPublicKey(alicePubKey); err != nil {
		t.Fatalf("Bob failed to set Alice's public key: %v", err)
	}

	// Derive shared keys
	if err := alice.DeriveSharedKey(); err != nil {
		t.Fatalf("Alice failed to derive shared key: %v", err)
	}

	if err := bob.DeriveSharedKey(); err != nil {
		t.Fatalf("Bob failed to derive shared key: %v", err)
	}

	// Verify both derived the same shared key
	if !bytes.Equal(alice.sharedKey, bob.sharedKey) {
		t.Error("Alice and Bob derived different shared keys")
	}

	// Verify shared key is 32 bytes (256 bits for AES-256)
	if len(alice.sharedKey) != 32 {
		t.Errorf("Expected shared key length 32, got %d", len(alice.sharedKey))
	}
}

func TestSetPeerPublicKeyInvalid(t *testing.T) {
	e2e, err := NewE2EEncryption()
	if err != nil {
		t.Fatalf("NewE2EEncryption failed: %v", err)
	}

	// Try to set invalid public key
	invalidKey := []byte("invalid key")
	err = e2e.SetPeerPublicKey(invalidKey)
	if err == nil {
		t.Error("Expected error for invalid public key, got nil")
	}
}

func TestDeriveSharedKeyWithoutPeerKey(t *testing.T) {
	e2e, err := NewE2EEncryption()
	if err != nil {
		t.Fatalf("NewE2EEncryption failed: %v", err)
	}

	// Try to derive shared key without setting peer public key
	err = e2e.DeriveSharedKey()
	if err == nil {
		t.Error("Expected error when deriving shared key without peer public key")
	}
}
