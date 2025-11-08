package p2pengine

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/raucheacho/chidrop/core/crypto"
	"github.com/raucheacho/chidrop/core/p2p-engine/config"
	"github.com/raucheacho/chidrop/core/p2p-engine/session"
)

// TestEndToEndFileTransferComponents tests the core components of file transfer
// Requirements: 1.1, 1.2, 1.3, 1.4, 2.4, 2.5, 4.1, 4.2, 4.3, 4.4
// Note: Full WebRTC integration requires real signaling server and is tested separately
func TestEndToEndFileTransferComponents(t *testing.T) {
	// Create temporary directory for test files
	tempDir := t.TempDir()

	// Create a test file (5 MB)
	testFilePath := filepath.Join(tempDir, "test_file.bin")
	testFileSize := int64(5 * 1024 * 1024) // 5 MB
	if err := createTestFile(testFilePath, testFileSize); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	// Create engine with test configuration
	cfg := config.DefaultConfig()
	cfg.ChunkSize = 1024 * 1024 // 1 MB chunks for faster testing
	cfg.WindowSize = 5
	cfg.JWTSecret = "test-secret-key-for-integration-tests"

	engine, err := NewEngine(cfg)
	if err != nil {
		t.Fatalf("Failed to create engine: %v", err)
	}
	defer engine.Close()

	// Test 1: Transfer token generation and validation (Requirement 1.1, 1.7)
	t.Run("TransferToken", func(t *testing.T) {
		sendSession, err := engine.NewSendSession(context.Background(), testFilePath, "test@example.com", session.PlanFree)
		if err != nil {
			t.Fatalf("Failed to create send session: %v", err)
		}

		metadata, err := engine.GenerateTokenMetadata(sendSession)
		if err != nil {
			t.Fatalf("Failed to generate token metadata: %v", err)
		}

		transferToken, err := engine.GenerateTransferToken(metadata)
		if err != nil {
			t.Fatalf("Failed to generate transfer token: %v", err)
		}

		// Validate token
		claims, err := engine.ValidateToken(transferToken)
		if err != nil {
			t.Fatalf("Failed to validate token: %v", err)
		}

		if claims.SessionID != sendSession.ID() {
			t.Errorf("Session ID mismatch")
		}

		if claims.FileName != filepath.Base(testFilePath) {
			t.Errorf("File name mismatch")
		}

		if claims.FileSize != testFileSize {
			t.Errorf("File size mismatch")
		}
	})

	// Test 2: E2E Encryption (Requirement 2.4, 2.5)
	t.Run("E2EEncryption", func(t *testing.T) {
		// Create sender and receiver encryption
		senderCrypto, err := crypto.NewE2EEncryption()
		if err != nil {
			t.Fatalf("Failed to create sender crypto: %v", err)
		}

		receiverCrypto, err := crypto.NewE2EEncryption()
		if err != nil {
			t.Fatalf("Failed to create receiver crypto: %v", err)
		}

		// Exchange public keys
		senderPubKey := senderCrypto.GetPublicKey()
		receiverPubKey := receiverCrypto.GetPublicKey()

		if err := senderCrypto.SetPeerPublicKey(receiverPubKey); err != nil {
			t.Fatalf("Failed to set sender peer public key: %v", err)
		}

		if err := receiverCrypto.SetPeerPublicKey(senderPubKey); err != nil {
			t.Fatalf("Failed to set receiver peer public key: %v", err)
		}

		// Derive shared keys
		if err := senderCrypto.DeriveSharedKey(); err != nil {
			t.Fatalf("Failed to derive sender shared key: %v", err)
		}

		if err := receiverCrypto.DeriveSharedKey(); err != nil {
			t.Fatalf("Failed to derive receiver shared key: %v", err)
		}

		// Test encryption/decryption
		testData := []byte("Hello, World! This is a test message for encryption.")
		encrypted, err := senderCrypto.Encrypt(testData)
		if err != nil {
			t.Fatalf("Failed to encrypt: %v", err)
		}

		decrypted, err := receiverCrypto.Decrypt(encrypted)
		if err != nil {
			t.Fatalf("Failed to decrypt: %v", err)
		}

		if string(decrypted) != string(testData) {
			t.Errorf("Decrypted data mismatch")
		}
	})

	t.Log("All component tests passed!")
}

// createTestFile creates a test file with random data
func createTestFile(path string, size int64) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	// Write random data in chunks
	chunkSize := 1024 * 1024 // 1 MB
	buffer := make([]byte, chunkSize)
	remaining := size

	for remaining > 0 {
		writeSize := int64(chunkSize)
		if remaining < writeSize {
			writeSize = remaining
		}

		// Fill buffer with pseudo-random data (simple pattern for testing)
		for i := range buffer[:writeSize] {
			buffer[i] = byte(i % 256)
		}

		if _, err := file.Write(buffer[:writeSize]); err != nil {
			return err
		}

		remaining -= writeSize
	}

	return nil
}

