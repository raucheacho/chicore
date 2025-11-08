package transfer

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/raucheacho/chidrop/core/crypto"
	"github.com/raucheacho/chidrop/core/p2p-engine/session"
	"github.com/raucheacho/chidrop/core/p2p-engine/webrtc"
	"github.com/raucheacho/chidrop/core/protos"
)

func TestNewReceiver(t *testing.T) {
	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "received.txt")

	// Create a test manifest
	manifest, err := createTestManifest(1024) // 1KB file
	if err != nil {
		t.Fatalf("Failed to create test manifest: %v", err)
	}

	peer := &webrtc.Peer{}
	crypto, err := crypto.NewE2EEncryption()
	if err != nil {
		t.Fatalf("Failed to create crypto: %v", err)
	}

	receiver, err := NewReceiver(outputFile, manifest, peer, crypto, "test-session")
	if err != nil {
		t.Fatalf("NewReceiver failed: %v", err)
	}
	defer receiver.Close()

	// Verify receiver properties
	if receiver.FilePath != outputFile {
		t.Errorf("Expected file path %s, got %s", outputFile, receiver.FilePath)
	}

	if receiver.SessionID != "test-session" {
		t.Errorf("Expected session ID test-session, got %s", receiver.SessionID)
	}

	if receiver.Manifest == nil {
		t.Error("Manifest should not be nil")
	}

	if receiver.ReceivedChunks == nil {
		t.Error("ReceivedChunks should not be nil")
	}

	if receiver.Stats == nil {
		t.Error("Stats should not be nil")
	}

	// Verify file was created and pre-allocated
	fileInfo, err := os.Stat(outputFile)
	if err != nil {
		t.Fatalf("Output file not created: %v", err)
	}

	if fileInfo.Size() != manifest.FileSize {
		t.Errorf("Expected file size %d, got %d", manifest.FileSize, fileInfo.Size())
	}

	// Verify stats initialization
	if receiver.Stats.BytesTotal != manifest.FileSize {
		t.Errorf("Expected bytes total %d, got %d", manifest.FileSize, receiver.Stats.BytesTotal)
	}

	if receiver.Stats.ChunksTotal != int(manifest.ChunksCount) {
		t.Errorf("Expected chunks total %d, got %d", manifest.ChunksCount, receiver.Stats.ChunksTotal)
	}
}

func TestNewReceiverNilManifest(t *testing.T) {
	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "received.txt")

	peer := &webrtc.Peer{}
	crypto, _ := crypto.NewE2EEncryption()

	_, err := NewReceiver(outputFile, nil, peer, crypto, "session")
	if err == nil {
		t.Error("Expected error for nil manifest")
	}
}

func TestNewReceiverInvalidManifest(t *testing.T) {
	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "received.txt")

	// Create invalid manifest (empty file name)
	manifest := createInvalidManifest()

	peer := &webrtc.Peer{}
	crypto, _ := crypto.NewE2EEncryption()

	_, err := NewReceiver(outputFile, manifest, peer, crypto, "session")
	if err == nil {
		t.Error("Expected error for invalid manifest")
	}
}

func TestReceiverReceiveChunk(t *testing.T) {
	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "received.txt")

	// Create test data
	testData := []byte("This is test chunk data")
	
	// Create a real test file to get proper manifest
	testFile := filepath.Join(tmpDir, "test.txt")
	if err := os.WriteFile(testFile, testData, 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	manifest, err := CreateManifest(testFile, DefaultChunkSize)
	if err != nil {
		t.Fatalf("Failed to create manifest: %v", err)
	}

	peer := &webrtc.Peer{}
	e2e, err := crypto.NewE2EEncryption()
	if err != nil {
		t.Fatalf("Failed to create crypto: %v", err)
	}

	// Setup encryption (simulate key exchange)
	peerE2E, _ := crypto.NewE2EEncryption()
	e2e.SetPeerPublicKey(peerE2E.GetPublicKey())
	peerE2E.SetPeerPublicKey(e2e.GetPublicKey())
	e2e.DeriveSharedKey()
	peerE2E.DeriveSharedKey()

	receiver, err := NewReceiver(outputFile, manifest, peer, e2e, "session")
	if err != nil {
		t.Fatalf("NewReceiver failed: %v", err)
	}
	defer receiver.Close()

	// Encrypt chunk
	encryptedChunk, err := peerE2E.EncryptChunk(testData, 0)
	if err != nil {
		t.Fatalf("Failed to encrypt chunk: %v", err)
	}

	// Receive chunk
	if err := receiver.ReceiveChunk(0, encryptedChunk); err != nil {
		t.Fatalf("ReceiveChunk failed: %v", err)
	}

	// Verify chunk was marked as received
	if !receiver.ReceivedChunks[0] {
		t.Error("Chunk 0 should be marked as received")
	}

	// Verify stats updated
	if receiver.Stats.ChunksReceived != 1 {
		t.Errorf("Expected chunks received 1, got %d", receiver.Stats.ChunksReceived)
	}

	if receiver.Stats.BytesReceived != int64(len(testData)) {
		t.Errorf("Expected bytes received %d, got %d", len(testData), receiver.Stats.BytesReceived)
	}

	// Verify data was written to file
	receiver.Close()
	receivedData, err := os.ReadFile(outputFile)
	if err != nil {
		t.Fatalf("Failed to read output file: %v", err)
	}

	if string(receivedData[:len(testData)]) != string(testData) {
		t.Errorf("Data mismatch. Expected %s, got %s", testData, receivedData[:len(testData)])
	}
}

func TestReceiverReceiveChunkDuplicate(t *testing.T) {
	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "received.txt")

	testData := []byte("Test data")
	
	// Create manifest with correct hash
	chunkHash := crypto.SHA256(testData)
	manifest := &protos.Manifest{
		Version:     ManifestVersion,
		FileName:    "test.txt",
		FileSize:    int64(len(testData)),
		ChunkSize:   DefaultChunkSize,
		ChunksCount: 1,
		FileHash:    chunkHash,
		ChunkHashes: []string{chunkHash},
	}

	peer := &webrtc.Peer{}
	e2e, _ := crypto.NewE2EEncryption()
	peerE2E, _ := crypto.NewE2EEncryption()
	e2e.SetPeerPublicKey(peerE2E.GetPublicKey())
	peerE2E.SetPeerPublicKey(e2e.GetPublicKey())
	e2e.DeriveSharedKey()
	peerE2E.DeriveSharedKey()

	receiver, _ := NewReceiver(outputFile, manifest, peer, e2e, "session")
	defer receiver.Close()

	encryptedChunk, _ := peerE2E.EncryptChunk(testData, 0)

	// Receive chunk first time
	receiver.ReceiveChunk(0, encryptedChunk)

	// Receive same chunk again (duplicate)
	err := receiver.ReceiveChunk(0, encryptedChunk)
	if err != nil {
		t.Errorf("Duplicate chunk should not cause error: %v", err)
	}

	// Stats should not double count
	if receiver.Stats.ChunksReceived != 1 {
		t.Errorf("Expected chunks received 1, got %d", receiver.Stats.ChunksReceived)
	}
}

func TestReceiverReceiveChunkInvalidIndex(t *testing.T) {
	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "received.txt")

	manifest, _ := createTestManifest(1024)

	peer := &webrtc.Peer{}
	e2e, _ := crypto.NewE2EEncryption()

	receiver, _ := NewReceiver(outputFile, manifest, peer, e2e, "session")
	defer receiver.Close()

	// Try to receive chunk with invalid index
	err := receiver.ReceiveChunk(999, []byte("data"))
	if err == nil {
		t.Error("Expected error for invalid chunk index")
	}
}

func TestReceiverGetMissingChunks(t *testing.T) {
	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "received.txt")

	// Create manifest with 5 chunks
	manifest, _ := createTestManifest(5 * DefaultChunkSize)

	peer := &webrtc.Peer{}
	e2e, _ := crypto.NewE2EEncryption()

	receiver, _ := NewReceiver(outputFile, manifest, peer, e2e, "session")
	defer receiver.Close()

	// Initially all chunks are missing
	missing := receiver.GetMissingChunks()
	if len(missing) != 5 {
		t.Errorf("Expected 5 missing chunks, got %d", len(missing))
	}

	// Mark some chunks as received
	receiver.ReceivedChunks[0] = true
	receiver.ReceivedChunks[2] = true
	receiver.ReceivedChunks[4] = true

	// Check missing chunks
	missing = receiver.GetMissingChunks()
	if len(missing) != 2 {
		t.Errorf("Expected 2 missing chunks, got %d", len(missing))
	}

	// Verify correct chunks are missing
	expectedMissing := map[int]bool{1: true, 3: true}
	for _, chunkIndex := range missing {
		if !expectedMissing[chunkIndex] {
			t.Errorf("Unexpected missing chunk: %d", chunkIndex)
		}
	}
}

func TestReceiverExportImportState(t *testing.T) {
	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "received.txt")

	manifest, _ := createTestManifest(1024)

	peer := &webrtc.Peer{}
	e2e, _ := crypto.NewE2EEncryption()

	receiver, _ := NewReceiver(outputFile, manifest, peer, e2e, "test-session")
	defer receiver.Close()

	receiver.TransferToken = "test.jwt.token"

	// Mark some chunks as received
	receiver.ReceivedChunks[0] = true
	receiver.ReceivedChunks[2] = true
	receiver.Stats.ChunksReceived = 2

	// Export state
	state, err := receiver.ExportState()
	if err != nil {
		t.Fatalf("ExportState failed: %v", err)
	}

	// Verify exported state
	if state.ID != "test-session" {
		t.Errorf("Expected session ID test-session, got %s", state.ID)
	}

	if state.Role != session.RoleReceiver {
		t.Errorf("Expected role receiver, got %s", state.Role)
	}

	if len(state.ReceivedChunks) != 2 {
		t.Errorf("Expected 2 received chunks, got %d", len(state.ReceivedChunks))
	}

	// Create new receiver and import state
	outputFile2 := filepath.Join(tmpDir, "received2.txt")
	newReceiver, _ := NewReceiver(outputFile2, manifest, peer, e2e, "new-session")
	defer newReceiver.Close()

	if err := newReceiver.ImportState(state); err != nil {
		t.Fatalf("ImportState failed: %v", err)
	}

	// Verify imported state
	if newReceiver.SessionID != "test-session" {
		t.Errorf("Expected session ID test-session, got %s", newReceiver.SessionID)
	}

	if newReceiver.TransferToken != "test.jwt.token" {
		t.Errorf("Expected token test.jwt.token, got %s", newReceiver.TransferToken)
	}

	if len(newReceiver.ReceivedChunks) != 2 {
		t.Errorf("Expected 2 received chunks, got %d", len(newReceiver.ReceivedChunks))
	}

	if !newReceiver.ReceivedChunks[0] || !newReceiver.ReceivedChunks[2] {
		t.Error("Received chunks not properly restored")
	}
}

func TestReceiverImportStateInvalidRole(t *testing.T) {
	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "received.txt")

	manifest, _ := createTestManifest(1024)

	peer := &webrtc.Peer{}
	e2e, _ := crypto.NewE2EEncryption()

	receiver, _ := NewReceiver(outputFile, manifest, peer, e2e, "session")
	defer receiver.Close()

	// Create state with sender role (invalid for receiver)
	state := &session.SessionState{
		ID:       "session",
		Role:     session.RoleSender, // Wrong role
		FilePath: outputFile,
	}

	err := receiver.ImportState(state)
	if err == nil {
		t.Error("Expected error when importing sender state to receiver")
	}
}

func TestReceiverEventHandlers(t *testing.T) {
	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "received.txt")

	manifest, _ := createTestManifest(1024)

	peer := &webrtc.Peer{}
	e2e, _ := crypto.NewE2EEncryption()

	receiver, _ := NewReceiver(outputFile, manifest, peer, e2e, "session")
	defer receiver.Close()

	// Test setting event handlers
	receiver.SetOnChunkReceived(func(chunkIndex int) {})
	receiver.SetOnProgress(func(stats *TransferStats) {})
	receiver.SetOnError(func(err error) {})
	receiver.SetOnCompleted(func() {})

	// Verify handlers are set
	if receiver.OnChunkReceived == nil {
		t.Error("OnChunkReceived handler not set")
	}

	if receiver.OnProgress == nil {
		t.Error("OnProgress handler not set")
	}

	if receiver.OnError == nil {
		t.Error("OnError handler not set")
	}

	if receiver.OnCompleted == nil {
		t.Error("OnCompleted handler not set")
	}
}

func TestReceiverGetStats(t *testing.T) {
	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "received.txt")

	manifest, _ := createTestManifest(1024)

	peer := &webrtc.Peer{}
	e2e, _ := crypto.NewE2EEncryption()

	receiver, _ := NewReceiver(outputFile, manifest, peer, e2e, "session")
	defer receiver.Close()

	// Simulate some progress
	receiver.Stats.BytesReceived = 512
	receiver.Stats.ChunksReceived = 1

	// Get stats
	stats := receiver.GetStats()

	if stats.BytesReceived != 512 {
		t.Errorf("Expected bytes received 512, got %d", stats.BytesReceived)
	}

	if stats.BytesTotal != 1024 {
		t.Errorf("Expected bytes total 1024, got %d", stats.BytesTotal)
	}

	if stats.ChunksReceived != 1 {
		t.Errorf("Expected chunks received 1, got %d", stats.ChunksReceived)
	}

	// Speed should be calculated
	if stats.Speed < 0 {
		t.Error("Speed should be non-negative")
	}
}

func TestReceiverPauseCancel(t *testing.T) {
	tmpDir := t.TempDir()
	outputFile := filepath.Join(tmpDir, "received.txt")

	manifest, _ := createTestManifest(1024)

	peer := &webrtc.Peer{}
	e2e, _ := crypto.NewE2EEncryption()

	receiver, _ := NewReceiver(outputFile, manifest, peer, e2e, "session")

	// Start receiver
	ctx := context.Background()
	receiver.Start(ctx)

	// Pause should not error
	if err := receiver.Pause(); err != nil {
		t.Errorf("Pause failed: %v", err)
	}

	// Cancel should not error and should clean up
	if err := receiver.Cancel(); err != nil {
		t.Errorf("Cancel failed: %v", err)
	}

	// File should be deleted after cancel
	if _, err := os.Stat(outputFile); !os.IsNotExist(err) {
		t.Error("File should be deleted after cancel")
	}
}

// Helper functions

func createTestManifest(fileSize int64) (*protos.Manifest, error) {
	chunksCount := int(fileSize / DefaultChunkSize)
	if fileSize%DefaultChunkSize != 0 {
		chunksCount++
	}

	chunkHashes := make([]string, chunksCount)
	for i := 0; i < chunksCount; i++ {
		chunkHashes[i] = "hash" + string(rune(i))
	}

	manifest := &protos.Manifest{
		Version:     ManifestVersion,
		FileName:    "test.txt",
		FileSize:    fileSize,
		ChunkSize:   DefaultChunkSize,
		ChunksCount: int32(chunksCount),
		FileHash:    "test-file-hash",
		ChunkHashes: chunkHashes,
	}

	return manifest, nil
}

func createInvalidManifest() *protos.Manifest {
	return &protos.Manifest{
		Version:     ManifestVersion,
		FileName:    "", // Invalid: empty file name
		FileSize:    1024,
		ChunkSize:   DefaultChunkSize,
		ChunksCount: 1,
	}
}
