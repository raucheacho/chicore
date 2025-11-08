package crypto

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSHA256(t *testing.T) {
	data := []byte("Hello, ChiDrop!")
	hash := SHA256(data)

	// Verify hash is 64 characters (32 bytes in hex)
	if len(hash) != 64 {
		t.Errorf("Expected hash length 64, got %d", len(hash))
	}

	// Verify hash is deterministic
	hash2 := SHA256(data)
	if hash != hash2 {
		t.Error("Hash should be deterministic")
	}

	// Verify different data produces different hash
	differentData := []byte("Different data")
	differentHash := SHA256(differentData)
	if hash == differentHash {
		t.Error("Different data should produce different hash")
	}
}

func TestSHA256File(t *testing.T) {
	// Create a temporary file
	tmpDir := t.TempDir()
	tmpFile := filepath.Join(tmpDir, "test.txt")

	content := []byte("Test file content for hashing")
	if err := os.WriteFile(tmpFile, content, 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	// Calculate file hash
	hash, err := SHA256File(tmpFile)
	if err != nil {
		t.Fatalf("SHA256File failed: %v", err)
	}

	// Verify hash matches direct hash of content
	expectedHash := SHA256(content)
	if hash != expectedHash {
		t.Errorf("File hash doesn't match content hash.\nExpected: %s\nGot: %s", expectedHash, hash)
	}
}

func TestSHA256FileNotFound(t *testing.T) {
	_, err := SHA256File("/nonexistent/file.txt")
	if err == nil {
		t.Error("Expected error for nonexistent file")
	}
}

func TestSHA256Chunk(t *testing.T) {
	// Create a temporary file with known content
	tmpDir := t.TempDir()
	tmpFile := filepath.Join(tmpDir, "test.txt")

	content := []byte("0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ")
	if err := os.WriteFile(tmpFile, content, 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	// Calculate hash of a chunk (offset 10, size 10)
	chunkHash, err := SHA256Chunk(tmpFile, 10, 10)
	if err != nil {
		t.Fatalf("SHA256Chunk failed: %v", err)
	}

	// Verify hash matches direct hash of the chunk
	expectedChunk := content[10:20] // "ABCDEFGHIJ"
	expectedHash := SHA256(expectedChunk)
	if chunkHash != expectedHash {
		t.Errorf("Chunk hash doesn't match.\nExpected: %s\nGot: %s", expectedHash, chunkHash)
	}
}

func TestSHA256ChunkAtEnd(t *testing.T) {
	// Create a temporary file
	tmpDir := t.TempDir()
	tmpFile := filepath.Join(tmpDir, "test.txt")

	content := []byte("Short content")
	if err := os.WriteFile(tmpFile, content, 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	// Calculate hash of chunk at the end (may be smaller than requested size)
	chunkHash, err := SHA256Chunk(tmpFile, 6, 100) // Request 100 bytes but only 7 available
	if err != nil {
		t.Fatalf("SHA256Chunk failed: %v", err)
	}

	// Verify hash matches the actual available data
	expectedChunk := content[6:] // "content"
	expectedHash := SHA256(expectedChunk)
	if chunkHash != expectedHash {
		t.Errorf("Chunk hash doesn't match.\nExpected: %s\nGot: %s", expectedHash, chunkHash)
	}
}

func TestVerifyHash(t *testing.T) {
	data := []byte("Test data")
	hash := SHA256(data)

	// Verify correct hash
	if !VerifyHash(data, hash) {
		t.Error("VerifyHash should return true for correct hash")
	}

	// Verify incorrect hash
	wrongHash := "0000000000000000000000000000000000000000000000000000000000000000"
	if VerifyHash(data, wrongHash) {
		t.Error("VerifyHash should return false for incorrect hash")
	}
}
