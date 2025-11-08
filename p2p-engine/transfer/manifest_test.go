package transfer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/raucheacho/chidrop/core/crypto"
)

func TestCreateManifest(t *testing.T) {
	// Create a temporary test file
	tmpDir := t.TempDir()
	tmpFile := filepath.Join(tmpDir, "test.txt")

	// Create file with known content (32 bytes)
	content := []byte("This is a test file content!")
	if err := os.WriteFile(tmpFile, content, 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	// Create manifest with small chunk size (16 bytes) to test multiple chunks
	manifest, err := CreateManifest(tmpFile, 16)
	if err != nil {
		t.Fatalf("CreateManifest failed: %v", err)
	}

	// Verify manifest fields
	if manifest.Version != ManifestVersion {
		t.Errorf("Expected version %s, got %s", ManifestVersion, manifest.Version)
	}

	if manifest.FileName != "test.txt" {
		t.Errorf("Expected filename test.txt, got %s", manifest.FileName)
	}

	if manifest.FileSize != int64(len(content)) {
		t.Errorf("Expected file size %d, got %d", len(content), manifest.FileSize)
	}

	if manifest.ChunkSize != 16 {
		t.Errorf("Expected chunk size 16, got %d", manifest.ChunkSize)
	}

	// 28 bytes / 16 bytes per chunk = 2 chunks
	expectedChunks := 2
	if int(manifest.ChunksCount) != expectedChunks {
		t.Errorf("Expected %d chunks, got %d", expectedChunks, manifest.ChunksCount)
	}

	// Verify file hash
	expectedFileHash := crypto.SHA256(content)
	if manifest.FileHash != expectedFileHash {
		t.Errorf("File hash mismatch.\nExpected: %s\nGot: %s", expectedFileHash, manifest.FileHash)
	}

	// Verify chunk hashes count
	if len(manifest.ChunkHashes) != expectedChunks {
		t.Errorf("Expected %d chunk hashes, got %d", expectedChunks, len(manifest.ChunkHashes))
	}

	// Verify first chunk hash
	firstChunkHash := crypto.SHA256(content[0:16])
	if manifest.ChunkHashes[0] != firstChunkHash {
		t.Errorf("First chunk hash mismatch")
	}

	// Verify second chunk hash (remaining 12 bytes)
	secondChunkHash := crypto.SHA256(content[16:])
	if manifest.ChunkHashes[1] != secondChunkHash {
		t.Errorf("Second chunk hash mismatch")
	}
}

func TestCreateManifestDefaultChunkSize(t *testing.T) {
	tmpDir := t.TempDir()
	tmpFile := filepath.Join(tmpDir, "test.txt")

	content := make([]byte, 1024*1024) // 1 MB
	if err := os.WriteFile(tmpFile, content, 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	// Use default chunk size (0 or negative)
	manifest, err := CreateManifest(tmpFile, 0)
	if err != nil {
		t.Fatalf("CreateManifest failed: %v", err)
	}

	if manifest.ChunkSize != DefaultChunkSize {
		t.Errorf("Expected default chunk size %d, got %d", DefaultChunkSize, manifest.ChunkSize)
	}
}

func TestCreateManifestFileNotFound(t *testing.T) {
	_, err := CreateManifest("/nonexistent/file.txt", DefaultChunkSize)
	if err == nil {
		t.Error("Expected error for nonexistent file")
	}
}

func TestCreateManifestEmptyFile(t *testing.T) {
	tmpDir := t.TempDir()
	tmpFile := filepath.Join(tmpDir, "empty.txt")

	// Create empty file
	if err := os.WriteFile(tmpFile, []byte{}, 0644); err != nil {
		t.Fatalf("Failed to create empty file: %v", err)
	}

	_, err := CreateManifest(tmpFile, DefaultChunkSize)
	if err == nil {
		t.Error("Expected error for empty file")
	}
}

func TestValidateManifest(t *testing.T) {
	tmpDir := t.TempDir()
	tmpFile := filepath.Join(tmpDir, "test.txt")

	content := []byte("Test content")
	if err := os.WriteFile(tmpFile, content, 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	manifest, err := CreateManifest(tmpFile, 16)
	if err != nil {
		t.Fatalf("CreateManifest failed: %v", err)
	}

	// Valid manifest should pass
	if err := ValidateManifest(manifest); err != nil {
		t.Errorf("ValidateManifest failed for valid manifest: %v", err)
	}
}

func TestValidateManifestNil(t *testing.T) {
	err := ValidateManifest(nil)
	if err == nil {
		t.Error("Expected error for nil manifest")
	}
}

func TestValidateManifestInvalidFields(t *testing.T) {
	tmpDir := t.TempDir()
	tmpFile := filepath.Join(tmpDir, "test.txt")

	content := []byte("Test content")
	if err := os.WriteFile(tmpFile, content, 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	manifest, err := CreateManifest(tmpFile, 16)
	if err != nil {
		t.Fatalf("CreateManifest failed: %v", err)
	}

	// Test empty version
	originalVersion := manifest.Version
	manifest.Version = ""
	if err := ValidateManifest(manifest); err == nil {
		t.Error("Expected error for empty version")
	}
	manifest.Version = originalVersion

	// Test empty filename
	originalFileName := manifest.FileName
	manifest.FileName = ""
	if err := ValidateManifest(manifest); err == nil {
		t.Error("Expected error for empty filename")
	}
	manifest.FileName = originalFileName

	// Test invalid file size
	originalFileSize := manifest.FileSize
	manifest.FileSize = 0
	if err := ValidateManifest(manifest); err == nil {
		t.Error("Expected error for zero file size")
	}
	manifest.FileSize = originalFileSize

	// Test invalid chunk size
	originalChunkSize := manifest.ChunkSize
	manifest.ChunkSize = 0
	if err := ValidateManifest(manifest); err == nil {
		t.Error("Expected error for zero chunk size")
	}
	manifest.ChunkSize = originalChunkSize

	// Test mismatched chunk hashes count
	manifest.ChunkHashes = append(manifest.ChunkHashes, "extra_hash")
	if err := ValidateManifest(manifest); err == nil {
		t.Error("Expected error for mismatched chunk hashes count")
	}
}

func TestManifestJSONSerialization(t *testing.T) {
	tmpDir := t.TempDir()
	tmpFile := filepath.Join(tmpDir, "test.txt")

	content := []byte("Test content for JSON")
	if err := os.WriteFile(tmpFile, content, 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	// Create manifest
	manifest, err := CreateManifest(tmpFile, 16)
	if err != nil {
		t.Fatalf("CreateManifest failed: %v", err)
	}

	// Serialize to JSON
	jsonData, err := ManifestToJSON(manifest)
	if err != nil {
		t.Fatalf("ManifestToJSON failed: %v", err)
	}

	if len(jsonData) == 0 {
		t.Error("JSON data is empty")
	}

	// Deserialize from JSON
	decoded, err := ManifestFromJSON(jsonData)
	if err != nil {
		t.Fatalf("ManifestFromJSON failed: %v", err)
	}

	// Verify fields match
	if decoded.Version != manifest.Version {
		t.Error("Version mismatch after JSON round-trip")
	}

	if decoded.FileName != manifest.FileName {
		t.Error("FileName mismatch after JSON round-trip")
	}

	if decoded.FileSize != manifest.FileSize {
		t.Error("FileSize mismatch after JSON round-trip")
	}

	if decoded.ChunkSize != manifest.ChunkSize {
		t.Error("ChunkSize mismatch after JSON round-trip")
	}

	if decoded.ChunksCount != manifest.ChunksCount {
		t.Error("ChunksCount mismatch after JSON round-trip")
	}

	if decoded.FileHash != manifest.FileHash {
		t.Error("FileHash mismatch after JSON round-trip")
	}

	if len(decoded.ChunkHashes) != len(manifest.ChunkHashes) {
		t.Error("ChunkHashes count mismatch after JSON round-trip")
	}
}

func TestManifestFromJSONInvalid(t *testing.T) {
	invalidJSON := []byte("{invalid json}")
	_, err := ManifestFromJSON(invalidJSON)
	if err == nil {
		t.Error("Expected error for invalid JSON")
	}
}
