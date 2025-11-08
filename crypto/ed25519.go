package crypto

import (
	"crypto/ed25519"
	"crypto/rand"
	"fmt"

	"github.com/google/uuid"
)

// DeviceKeyPair represents an Ed25519 key pair for device authentication
type DeviceKeyPair struct {
	PrivateKey ed25519.PrivateKey
	PublicKey  ed25519.PublicKey
	DeviceID   string
}

// GenerateDeviceKeyPair generates a new Ed25519 key pair for device authentication
func GenerateDeviceKeyPair() (*DeviceKeyPair, error) {
	// Generate Ed25519 key pair using crypto/rand
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("failed to generate Ed25519 key pair: %w", err)
	}

	// Generate a unique device ID
	deviceID := uuid.New().String()

	return &DeviceKeyPair{
		PrivateKey: privateKey,
		PublicKey:  publicKey,
		DeviceID:   deviceID,
	}, nil
}

// ExportPublicKey exports the public key as bytes
func (k *DeviceKeyPair) ExportPublicKey() []byte {
	return k.PublicKey
}

// ImportPublicKey imports a public key from bytes
func ImportPublicKey(data []byte) (ed25519.PublicKey, error) {
	if len(data) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("invalid public key size: expected %d, got %d", ed25519.PublicKeySize, len(data))
	}
	return ed25519.PublicKey(data), nil
}

// Sign signs data with the private key
func (k *DeviceKeyPair) Sign(data []byte) ([]byte, error) {
	if k.PrivateKey == nil {
		return nil, fmt.Errorf("private key is nil")
	}
	signature := ed25519.Sign(k.PrivateKey, data)
	return signature, nil
}

// VerifySignature verifies a signature with a public key
func VerifySignature(publicKey ed25519.PublicKey, data, signature []byte) bool {
	return ed25519.Verify(publicKey, data, signature)
}
