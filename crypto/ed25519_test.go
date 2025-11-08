package crypto

import (
	"crypto/ed25519"
	"testing"
)

func TestGenerateDeviceKeyPair(t *testing.T) {
	keyPair, err := GenerateDeviceKeyPair()
	if err != nil {
		t.Fatalf("GenerateDeviceKeyPair failed: %v", err)
	}

	if keyPair.PrivateKey == nil {
		t.Error("Private key is nil")
	}

	if keyPair.PublicKey == nil {
		t.Error("Public key is nil")
	}

	if keyPair.DeviceID == "" {
		t.Error("Device ID is empty")
	}

	// Verify key sizes
	if len(keyPair.PrivateKey) != ed25519.PrivateKeySize {
		t.Errorf("Expected private key size %d, got %d", ed25519.PrivateKeySize, len(keyPair.PrivateKey))
	}

	if len(keyPair.PublicKey) != ed25519.PublicKeySize {
		t.Errorf("Expected public key size %d, got %d", ed25519.PublicKeySize, len(keyPair.PublicKey))
	}
}

func TestExportImportPublicKey(t *testing.T) {
	keyPair, err := GenerateDeviceKeyPair()
	if err != nil {
		t.Fatalf("GenerateDeviceKeyPair failed: %v", err)
	}

	// Export public key
	exported := keyPair.ExportPublicKey()
	if len(exported) == 0 {
		t.Error("Exported public key is empty")
	}

	// Import public key
	imported, err := ImportPublicKey(exported)
	if err != nil {
		t.Fatalf("ImportPublicKey failed: %v", err)
	}

	// Verify imported key matches original
	if string(imported) != string(keyPair.PublicKey) {
		t.Error("Imported public key doesn't match original")
	}
}

func TestImportPublicKeyInvalidSize(t *testing.T) {
	invalidKey := []byte("too short")
	_, err := ImportPublicKey(invalidKey)
	if err == nil {
		t.Error("Expected error for invalid public key size")
	}
}

func TestSignAndVerify(t *testing.T) {
	keyPair, err := GenerateDeviceKeyPair()
	if err != nil {
		t.Fatalf("GenerateDeviceKeyPair failed: %v", err)
	}

	data := []byte("Message to sign")

	// Sign data
	signature, err := keyPair.Sign(data)
	if err != nil {
		t.Fatalf("Sign failed: %v", err)
	}

	if len(signature) == 0 {
		t.Error("Signature is empty")
	}

	// Verify signature
	valid := VerifySignature(keyPair.PublicKey, data, signature)
	if !valid {
		t.Error("Signature verification failed")
	}
}

func TestVerifySignatureWithWrongKey(t *testing.T) {
	keyPair1, err := GenerateDeviceKeyPair()
	if err != nil {
		t.Fatalf("GenerateDeviceKeyPair failed: %v", err)
	}

	keyPair2, err := GenerateDeviceKeyPair()
	if err != nil {
		t.Fatalf("GenerateDeviceKeyPair failed: %v", err)
	}

	data := []byte("Message to sign")

	// Sign with keyPair1
	signature, err := keyPair1.Sign(data)
	if err != nil {
		t.Fatalf("Sign failed: %v", err)
	}

	// Try to verify with keyPair2's public key (should fail)
	valid := VerifySignature(keyPair2.PublicKey, data, signature)
	if valid {
		t.Error("Signature should not be valid with wrong public key")
	}
}

func TestVerifySignatureWithTamperedData(t *testing.T) {
	keyPair, err := GenerateDeviceKeyPair()
	if err != nil {
		t.Fatalf("GenerateDeviceKeyPair failed: %v", err)
	}

	data := []byte("Original message")
	signature, err := keyPair.Sign(data)
	if err != nil {
		t.Fatalf("Sign failed: %v", err)
	}

	// Tamper with data
	tamperedData := []byte("Tampered message")

	// Verification should fail
	valid := VerifySignature(keyPair.PublicKey, tamperedData, signature)
	if valid {
		t.Error("Signature should not be valid for tampered data")
	}
}

func TestVerifySignatureWithTamperedSignature(t *testing.T) {
	keyPair, err := GenerateDeviceKeyPair()
	if err != nil {
		t.Fatalf("GenerateDeviceKeyPair failed: %v", err)
	}

	data := []byte("Message")
	signature, err := keyPair.Sign(data)
	if err != nil {
		t.Fatalf("Sign failed: %v", err)
	}

	// Tamper with signature
	signature[0] ^= 0xFF

	// Verification should fail
	valid := VerifySignature(keyPair.PublicKey, data, signature)
	if valid {
		t.Error("Signature should not be valid when tampered")
	}
}

func TestSignWithNilPrivateKey(t *testing.T) {
	keyPair := &DeviceKeyPair{
		PrivateKey: nil,
		PublicKey:  nil,
		DeviceID:   "test",
	}

	data := []byte("test")
	_, err := keyPair.Sign(data)
	if err == nil {
		t.Error("Expected error when signing with nil private key")
	}
}
