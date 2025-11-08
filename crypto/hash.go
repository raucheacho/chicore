package crypto

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
)

// SHA256 calculates the SHA-256 hash of data and returns it as a hex string
func SHA256(data []byte) string {
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:])
}

// SHA256File calculates the SHA-256 hash of a file
func SHA256File(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", fmt.Errorf("failed to open file: %w", err)
	}
	defer file.Close()

	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return "", fmt.Errorf("failed to read file: %w", err)
	}

	return hex.EncodeToString(hasher.Sum(nil)), nil
}

// SHA256Chunk calculates the SHA-256 hash of a specific chunk in a file
func SHA256Chunk(filePath string, offset int64, size int) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", fmt.Errorf("failed to open file: %w", err)
	}
	defer file.Close()

	// Seek to the chunk offset
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return "", fmt.Errorf("failed to seek to offset: %w", err)
	}

	// Read only the chunk size
	hasher := sha256.New()
	if _, err := io.CopyN(hasher, file, int64(size)); err != nil && err != io.EOF {
		return "", fmt.Errorf("failed to read chunk: %w", err)
	}

	return hex.EncodeToString(hasher.Sum(nil)), nil
}

// VerifyHash verifies that data matches the expected hash
func VerifyHash(data []byte, expectedHash string) bool {
	actualHash := SHA256(data)
	return actualHash == expectedHash
}
