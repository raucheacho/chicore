package transfer

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/raucheacho/chidrop/core/crypto"
	"github.com/raucheacho/chidrop/core/protos"
)

const (
	// DefaultChunkSize is 16 Mo (optimized for large files)
	DefaultChunkSize = 16 * 1024 * 1024
	// ManifestVersion is the current manifest format version
	ManifestVersion = "1.0"
)

// CreateManifest creates a manifest from a file
func CreateManifest(filePath string, chunkSize int) (*protos.Manifest, error) {
	if chunkSize <= 0 {
		chunkSize = DefaultChunkSize
	}

	// Open file to get size
	fileInfo, err := os.Stat(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to stat file: %w", err)
	}

	fileSize := fileInfo.Size()
	if fileSize == 0 {
		return nil, fmt.Errorf("file is empty")
	}

	// Calculate number of chunks
	chunksCount := int(fileSize / int64(chunkSize))
	if fileSize%int64(chunkSize) != 0 {
		chunksCount++
	}

	// Calculate file hash
	fileHash, err := crypto.SHA256File(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to calculate file hash: %w", err)
	}

	// Calculate hash for each chunk
	chunkHashes := make([]string, chunksCount)
	for i := 0; i < chunksCount; i++ {
		offset := int64(i) * int64(chunkSize)
		size := chunkSize
		
		// Last chunk might be smaller
		remaining := fileSize - offset
		if remaining < int64(chunkSize) {
			size = int(remaining)
		}

		chunkHash, err := crypto.SHA256Chunk(filePath, offset, size)
		if err != nil {
			return nil, fmt.Errorf("failed to calculate chunk %d hash: %w", i, err)
		}
		chunkHashes[i] = chunkHash
	}

	manifest := &protos.Manifest{
		Version:      ManifestVersion,
		FileName:     fileInfo.Name(),
		FileSize:     fileSize,
		ChunkSize:    int32(chunkSize),
		ChunksCount:  int32(chunksCount),
		FileHash:     fileHash,
		ChunkHashes:  chunkHashes,
	}

	return manifest, nil
}

// ValidateManifest validates a manifest (strict validation for senders)
func ValidateManifest(manifest *protos.Manifest) error {
	return validateManifestInternal(manifest, true)
}

// ValidateManifestForReceiver validates a manifest for receivers (allows empty chunk hashes initially)
func ValidateManifestForReceiver(manifest *protos.Manifest) error {
	return validateManifestInternal(manifest, false)
}

// validateManifestInternal performs manifest validation
func validateManifestInternal(manifest *protos.Manifest, requireChunkHashes bool) error {
	if manifest == nil {
		return fmt.Errorf("manifest is nil")
	}

	if manifest.Version == "" {
		return fmt.Errorf("manifest version is empty")
	}

	if manifest.FileName == "" {
		return fmt.Errorf("file name is empty")
	}

	if manifest.FileSize <= 0 {
		return fmt.Errorf("file size must be positive")
	}

	if manifest.ChunkSize <= 0 {
		return fmt.Errorf("chunk size must be positive")
	}

	if manifest.ChunksCount <= 0 {
		return fmt.Errorf("chunks count must be positive")
	}

	if manifest.FileHash == "" {
		return fmt.Errorf("file hash is empty")
	}

	// For receivers, chunk hashes may be empty initially (populated during TRANSFER_INIT)
	if requireChunkHashes && len(manifest.ChunkHashes) != int(manifest.ChunksCount) {
		return fmt.Errorf("chunk hashes count (%d) doesn't match chunks count (%d)", 
			len(manifest.ChunkHashes), manifest.ChunksCount)
	}

	// If chunk hashes are provided, validate the count
	if len(manifest.ChunkHashes) > 0 && len(manifest.ChunkHashes) != int(manifest.ChunksCount) {
		return fmt.Errorf("chunk hashes count (%d) doesn't match chunks count (%d)", 
			len(manifest.ChunkHashes), manifest.ChunksCount)
	}

	// Verify expected chunks count matches file size
	expectedChunks := int(manifest.FileSize / int64(manifest.ChunkSize))
	if manifest.FileSize%int64(manifest.ChunkSize) != 0 {
		expectedChunks++
	}

	if int(manifest.ChunksCount) != expectedChunks {
		return fmt.Errorf("chunks count (%d) doesn't match expected (%d) for file size %d and chunk size %d",
			manifest.ChunksCount, expectedChunks, manifest.FileSize, manifest.ChunkSize)
	}

	return nil
}

// ManifestToJSON serializes a manifest to JSON
func ManifestToJSON(manifest *protos.Manifest) ([]byte, error) {
	return json.Marshal(manifest)
}

// ManifestFromJSON deserializes a manifest from JSON
func ManifestFromJSON(data []byte) (*protos.Manifest, error) {
	var manifest protos.Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("failed to unmarshal manifest: %w", err)
	}
	return &manifest, nil
}
