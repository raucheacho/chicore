package crypto

import (
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"fmt"

	"golang.org/x/crypto/hkdf"
)

// E2EEncryption handles end-to-end encryption using ECDH + AES-GCM
type E2EEncryption struct {
	privateKey    *ecdh.PrivateKey
	publicKey     *ecdh.PublicKey
	peerPublicKey *ecdh.PublicKey
	sharedKey     []byte
}

// NewE2EEncryption creates a new E2E encryption instance with a fresh ECDH key pair
func NewE2EEncryption() (*E2EEncryption, error) {
	// Use P-256 curve (provides 128-bit security level)
	curve := ecdh.P256()

	// Generate private key using crypto/rand for secure randomness
	privateKey, err := curve.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("failed to generate ECDH key pair: %w", err)
	}

	return &E2EEncryption{
		privateKey: privateKey,
		publicKey:  privateKey.PublicKey(),
	}, nil
}

// GetPublicKey returns the public key as bytes
func (e *E2EEncryption) GetPublicKey() []byte {
	return e.publicKey.Bytes()
}

// SetPeerPublicKey sets the peer's public key from bytes
func (e *E2EEncryption) SetPeerPublicKey(peerPublicKeyBytes []byte) error {
	curve := ecdh.P256()
	peerPublicKey, err := curve.NewPublicKey(peerPublicKeyBytes)
	if err != nil {
		return fmt.Errorf("invalid peer public key: %w", err)
	}

	e.peerPublicKey = peerPublicKey
	return nil
}

// DeriveSharedKey derives the shared secret using ECDH and HKDF
func (e *E2EEncryption) DeriveSharedKey() error {
	if e.peerPublicKey == nil {
		return fmt.Errorf("peer public key not set")
	}

	// Perform ECDH to get shared secret
	sharedSecret, err := e.privateKey.ECDH(e.peerPublicKey)
	if err != nil {
		return fmt.Errorf("ECDH failed: %w", err)
	}

	// Use HKDF-SHA256 to derive a proper key from the shared secret
	// This ensures proper key derivation even if ECDH output has low entropy in some bits
	hkdfReader := hkdf.New(sha256.New, sharedSecret, nil, []byte("chidrop-v1-session-key"))

	// Derive 32 bytes (256 bits) for AES-256
	e.sharedKey = make([]byte, 32)
	if _, err := hkdfReader.Read(e.sharedKey); err != nil {
		return fmt.Errorf("HKDF failed: %w", err)
	}

	return nil
}

// HasSharedKey returns true if the shared key has been derived
func (e *E2EEncryption) HasSharedKey() bool {
	return e.sharedKey != nil
}

// DecryptChunk decrypts a chunk of data using AES-GCM
func (e *E2EEncryption) DecryptChunk(ciphertext []byte, chunkIndex int) ([]byte, error) {
	// Delegate to Decrypt method which already handles chunk decryption
	return e.Decrypt(ciphertext)
}
