package transfer

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/raucheacho/chidrop/core/crypto"
	"github.com/raucheacho/chidrop/core/p2p-engine/webrtc"
)

func TestNewSender(t *testing.T) {
	// Create a temporary test file
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.txt")
	testData := []byte("Hello, World!")
	
	if err := os.WriteFile(testFile, testData, 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	// Create manifest
	manifest, err := CreateManifest(testFile, DefaultChunkSize)
	if err != nil {
		t.Fatalf("Failed to create manifest: %v", err)
	}

	// Create crypto
	e2e, err := crypto.NewE2EEncryption()
	if err != nil {
		t.Fatalf("Failed to create E2E encryption: %v", err)
	}

	// Create peer
	peer, err := webrtc.NewPeer("test-peer", nil)
	if err != nil {
		t.Fatalf("Failed to create peer: %v", err)
	}
	defer peer.Close()

	// Create sender
	sender, err := NewSender(testFile, manifest, peer, e2e, "test-session")
	if err != nil {
		t.Fatalf("Failed to create sender: %v", err)
	}
	defer sender.Close()

	// Verify sender properties
	if sender.FilePath != testFile {
		t.Errorf("Expected FilePath %s, got %s", testFile, sender.FilePath)
	}

	if sender.SessionID != "test-session" {
		t.Errorf("Expected SessionID test-session, got %s", sender.SessionID)
	}

	if sender.SlidingWindow.Size != DefaultWindowSize {
		t.Errorf("Expected window size %d, got %d", DefaultWindowSize, sender.SlidingWindow.Size)
	}

	if sender.Stats.BytesTotal != manifest.FileSize {
		t.Errorf("Expected BytesTotal %d, got %d", manifest.FileSize, sender.Stats.BytesTotal)
	}

	if sender.Stats.ChunksTotal != int(manifest.ChunksCount) {
		t.Errorf("Expected ChunksTotal %d, got %d", manifest.ChunksCount, sender.Stats.ChunksTotal)
	}
}

func TestSenderReadChunk(t *testing.T) {
	// Create a temporary test file with known content
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.txt")
	testData := []byte("0123456789ABCDEF") // 16 bytes
	
	if err := os.WriteFile(testFile, testData, 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	// Create manifest with small chunk size
	manifest, err := CreateManifest(testFile, 8) // 8 byte chunks
	if err != nil {
		t.Fatalf("Failed to create manifest: %v", err)
	}

	// Create crypto
	e2e, err := crypto.NewE2EEncryption()
	if err != nil {
		t.Fatalf("Failed to create E2E encryption: %v", err)
	}

	// Create peer
	peer, err := webrtc.NewPeer("test-peer", nil)
	if err != nil {
		t.Fatalf("Failed to create peer: %v", err)
	}
	defer peer.Close()

	// Create sender
	sender, err := NewSender(testFile, manifest, peer, e2e, "test-session")
	if err != nil {
		t.Fatalf("Failed to create sender: %v", err)
	}
	defer sender.Close()

	// Read first chunk
	chunk0, err := sender.readChunk(0)
	if err != nil {
		t.Fatalf("Failed to read chunk 0: %v", err)
	}

	expected0 := []byte("01234567")
	if string(chunk0) != string(expected0) {
		t.Errorf("Expected chunk 0 to be %s, got %s", expected0, chunk0)
	}

	// Read second chunk
	chunk1, err := sender.readChunk(1)
	if err != nil {
		t.Fatalf("Failed to read chunk 1: %v", err)
	}

	expected1 := []byte("89ABCDEF")
	if string(chunk1) != string(expected1) {
		t.Errorf("Expected chunk 1 to be %s, got %s", expected1, chunk1)
	}
}

func TestSenderPauseResume(t *testing.T) {
	// Create a temporary test file
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.txt")
	testData := []byte("Hello, World!")
	
	if err := os.WriteFile(testFile, testData, 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	// Create manifest
	manifest, err := CreateManifest(testFile, DefaultChunkSize)
	if err != nil {
		t.Fatalf("Failed to create manifest: %v", err)
	}

	// Create crypto
	e2e, err := crypto.NewE2EEncryption()
	if err != nil {
		t.Fatalf("Failed to create E2E encryption: %v", err)
	}

	// Create peer
	peer, err := webrtc.NewPeer("test-peer", nil)
	if err != nil {
		t.Fatalf("Failed to create peer: %v", err)
	}
	defer peer.Close()

	// Create sender
	sender, err := NewSender(testFile, manifest, peer, e2e, "test-session")
	if err != nil {
		t.Fatalf("Failed to create sender: %v", err)
	}
	defer sender.Close()

	// Test pause
	if err := sender.Pause(); err != nil {
		t.Fatalf("Failed to pause: %v", err)
	}

	if !sender.paused {
		t.Error("Expected sender to be paused")
	}

	// Test pause when already paused
	if err := sender.Pause(); err == nil {
		t.Error("Expected error when pausing already paused sender")
	}

	// Test resume
	if err := sender.Resume(); err != nil {
		t.Fatalf("Failed to resume: %v", err)
	}

	if sender.paused {
		t.Error("Expected sender to not be paused")
	}

	// Test resume when not paused
	if err := sender.Resume(); err == nil {
		t.Error("Expected error when resuming non-paused sender")
	}
}

func TestSenderExportImportState(t *testing.T) {
	// Create a temporary test file
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.txt")
	testData := []byte("Hello, World!")
	
	if err := os.WriteFile(testFile, testData, 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	// Create manifest
	manifest, err := CreateManifest(testFile, DefaultChunkSize)
	if err != nil {
		t.Fatalf("Failed to create manifest: %v", err)
	}

	// Create crypto
	e2e, err := crypto.NewE2EEncryption()
	if err != nil {
		t.Fatalf("Failed to create E2E encryption: %v", err)
	}

	// Create peer
	peer, err := webrtc.NewPeer("test-peer", nil)
	if err != nil {
		t.Fatalf("Failed to create peer: %v", err)
	}
	defer peer.Close()

	// Create sender
	sender, err := NewSender(testFile, manifest, peer, e2e, "test-session")
	if err != nil {
		t.Fatalf("Failed to create sender: %v", err)
	}
	sender.TransferToken = "test-token"

	// Mark some chunks as sent
	sender.chunksSent[0] = true
	sender.Stats.ChunksSent = 1
	sender.Stats.BytesSent = int64(len(testData))

	// Export state
	state, err := sender.ExportState()
	if err != nil {
		t.Fatalf("Failed to export state: %v", err)
	}

	// Verify exported state
	if state.ID != "test-session" {
		t.Errorf("Expected session ID test-session, got %s", state.ID)
	}

	if state.TransferToken != "test-token" {
		t.Errorf("Expected transfer token test-token, got %s", state.TransferToken)
	}

	if len(state.ReceivedChunks) != 1 {
		t.Errorf("Expected 1 sent chunk, got %d", len(state.ReceivedChunks))
	}

	// Create new sender and import state
	peer2, err := webrtc.NewPeer("test-peer-2", nil)
	if err != nil {
		t.Fatalf("Failed to create peer: %v", err)
	}
	defer peer2.Close()

	e2e2, err := crypto.NewE2EEncryption()
	if err != nil {
		t.Fatalf("Failed to create E2E encryption: %v", err)
	}

	sender2, err := NewSender(testFile, manifest, peer2, e2e2, "new-session")
	if err != nil {
		t.Fatalf("Failed to create sender: %v", err)
	}
	defer sender2.Close()

	// Import state
	if err := sender2.ImportState(state); err != nil {
		t.Fatalf("Failed to import state: %v", err)
	}

	// Verify imported state
	if sender2.SessionID != "test-session" {
		t.Errorf("Expected session ID test-session, got %s", sender2.SessionID)
	}

	if sender2.TransferToken != "test-token" {
		t.Errorf("Expected transfer token test-token, got %s", sender2.TransferToken)
	}

	if len(sender2.chunksSent) != 1 {
		t.Errorf("Expected 1 sent chunk, got %d", len(sender2.chunksSent))
	}

	if sender2.Stats.ChunksSent != 1 {
		t.Errorf("Expected ChunksSent 1, got %d", sender2.Stats.ChunksSent)
	}
}

func TestSenderGetStats(t *testing.T) {
	// Create a temporary test file
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.txt")
	testData := []byte("Hello, World!")
	
	if err := os.WriteFile(testFile, testData, 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	// Create manifest
	manifest, err := CreateManifest(testFile, DefaultChunkSize)
	if err != nil {
		t.Fatalf("Failed to create manifest: %v", err)
	}

	// Create crypto
	e2e, err := crypto.NewE2EEncryption()
	if err != nil {
		t.Fatalf("Failed to create E2E encryption: %v", err)
	}

	// Create peer
	peer, err := webrtc.NewPeer("test-peer", nil)
	if err != nil {
		t.Fatalf("Failed to create peer: %v", err)
	}
	defer peer.Close()

	// Create sender
	sender, err := NewSender(testFile, manifest, peer, e2e, "test-session")
	if err != nil {
		t.Fatalf("Failed to create sender: %v", err)
	}
	defer sender.Close()

	// Update stats
	sender.Stats.BytesSent = 1000
	sender.Stats.ChunksSent = 1
	sender.Stats.StartTime = time.Now().Add(-10 * time.Second)

	// Get stats
	stats := sender.GetStats()

	if stats.BytesSent != 1000 {
		t.Errorf("Expected BytesSent 1000, got %d", stats.BytesSent)
	}

	if stats.ChunksSent != 1 {
		t.Errorf("Expected ChunksSent 1, got %d", stats.ChunksSent)
	}

	if stats.Speed <= 0 {
		t.Error("Expected positive speed")
	}
}

func TestSenderWindowControl(t *testing.T) {
	// Create a temporary test file
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.txt")
	testData := make([]byte, 1024*1024) // 1 MB
	
	if err := os.WriteFile(testFile, testData, 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	// Create manifest with small chunks
	manifest, err := CreateManifest(testFile, 1024) // 1 KB chunks
	if err != nil {
		t.Fatalf("Failed to create manifest: %v", err)
	}

	// Create crypto
	e2e, err := crypto.NewE2EEncryption()
	if err != nil {
		t.Fatalf("Failed to create E2E encryption: %v", err)
	}

	// Create peer
	peer, err := webrtc.NewPeer("test-peer", nil)
	if err != nil {
		t.Fatalf("Failed to create peer: %v", err)
	}
	defer peer.Close()

	// Create sender
	sender, err := NewSender(testFile, manifest, peer, e2e, "test-session")
	if err != nil {
		t.Fatalf("Failed to create sender: %v", err)
	}
	defer sender.Close()

	// Test canSendChunk
	if !sender.canSendChunk() {
		t.Error("Expected to be able to send chunk with empty window")
	}

	// Fill window
	for i := 0; i < DefaultWindowSize; i++ {
		sender.SlidingWindow.InFlight[i] = &ChunkInFlight{
			Index:      i,
			SentAt:     time.Now(),
			RetryCount: 0,
			MaxRetries: DefaultMaxRetries,
		}
	}

	if sender.canSendChunk() {
		t.Error("Expected not to be able to send chunk with full window")
	}

	// Test hasMoreChunks
	if !sender.hasMoreChunks() {
		t.Error("Expected to have more chunks")
	}

	sender.SlidingWindow.NextChunkIndex = int(manifest.ChunksCount)
	if sender.hasMoreChunks() {
		t.Error("Expected not to have more chunks")
	}
}

func TestSenderHandleACK(t *testing.T) {
	// Create a temporary test file
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.txt")
	testData := []byte("Hello, World!")
	
	if err := os.WriteFile(testFile, testData, 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	// Create manifest
	manifest, err := CreateManifest(testFile, DefaultChunkSize)
	if err != nil {
		t.Fatalf("Failed to create manifest: %v", err)
	}

	// Create crypto
	e2e, err := crypto.NewE2EEncryption()
	if err != nil {
		t.Fatalf("Failed to create E2E encryption: %v", err)
	}

	// Create peer
	peer, err := webrtc.NewPeer("test-peer", nil)
	if err != nil {
		t.Fatalf("Failed to create peer: %v", err)
	}
	defer peer.Close()

	// Create sender
	sender, err := NewSender(testFile, manifest, peer, e2e, "test-session")
	if err != nil {
		t.Fatalf("Failed to create sender: %v", err)
	}
	defer sender.Close()

	// Add chunk to in-flight
	sender.SlidingWindow.InFlight[0] = &ChunkInFlight{
		Index:      0,
		SentAt:     time.Now().Add(-100 * time.Millisecond),
		RetryCount: 0,
		MaxRetries: DefaultMaxRetries,
	}

	// Track if OnChunkCompleted was called
	chunkCompleted := false
	sender.OnChunkCompleted = func(chunkIndex int) {
		if chunkIndex == 0 {
			chunkCompleted = true
		}
	}

	// Handle ACK
	sender.handleACK(0)

	// Verify chunk was removed from in-flight
	if _, exists := sender.SlidingWindow.InFlight[0]; exists {
		t.Error("Expected chunk 0 to be removed from in-flight")
	}

	// Verify OnChunkCompleted was called
	if !chunkCompleted {
		t.Error("Expected OnChunkCompleted to be called")
	}

	// Verify RTT was updated
	if sender.SlidingWindow.RTT == 0 {
		t.Error("Expected RTT to be updated")
	}
}

func TestSenderAdjustWindowSize(t *testing.T) {
	// Create a temporary test file
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.txt")
	testData := []byte("Hello, World!")
	
	if err := os.WriteFile(testFile, testData, 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	// Create manifest
	manifest, err := CreateManifest(testFile, DefaultChunkSize)
	if err != nil {
		t.Fatalf("Failed to create manifest: %v", err)
	}

	// Create crypto
	e2e, err := crypto.NewE2EEncryption()
	if err != nil {
		t.Fatalf("Failed to create E2E encryption: %v", err)
	}

	// Create peer
	peer, err := webrtc.NewPeer("test-peer", nil)
	if err != nil {
		t.Fatalf("Failed to create peer: %v", err)
	}
	defer peer.Close()

	// Create sender
	sender, err := NewSender(testFile, manifest, peer, e2e, "test-session")
	if err != nil {
		t.Fatalf("Failed to create sender: %v", err)
	}
	defer sender.Close()

	initialSize := sender.SlidingWindow.Size

	// Test additive increase (low packet loss)
	sender.SlidingWindow.PacketLoss = 0.01 // 1% packet loss
	sender.adjustWindowSize()

	if sender.SlidingWindow.Size != initialSize+1 {
		t.Errorf("Expected window size to increase by 1, got %d", sender.SlidingWindow.Size)
	}

	// Test multiplicative decrease (high packet loss)
	sender.SlidingWindow.PacketLoss = 0.10 // 10% packet loss
	currentSize := sender.SlidingWindow.Size
	sender.adjustWindowSize()

	expectedSize := currentSize / 2
	if sender.SlidingWindow.Size != expectedSize {
		t.Errorf("Expected window size to be %d, got %d", expectedSize, sender.SlidingWindow.Size)
	}
}

func TestSenderWaitForReceiver(t *testing.T) {
	// Create a temporary test file
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.txt")
	testData := []byte("Hello, World!")
	
	if err := os.WriteFile(testFile, testData, 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	// Create manifest
	manifest, err := CreateManifest(testFile, DefaultChunkSize)
	if err != nil {
		t.Fatalf("Failed to create manifest: %v", err)
	}

	// Create crypto
	e2e, err := crypto.NewE2EEncryption()
	if err != nil {
		t.Fatalf("Failed to create E2E encryption: %v", err)
	}

	// Create peer
	peer, err := webrtc.NewPeer("test-peer", nil)
	if err != nil {
		t.Fatalf("Failed to create peer: %v", err)
	}
	defer peer.Close()

	// Create sender
	sender, err := NewSender(testFile, manifest, peer, e2e, "test-session")
	if err != nil {
		t.Fatalf("Failed to create sender: %v", err)
	}
	defer sender.Close()

	// Test timeout
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	tokenExpiration := time.Now().Add(-1 * time.Second) // Already expired
	err = sender.WaitForReceiver(ctx, tokenExpiration)
	if err == nil {
		t.Error("Expected error when token is expired")
	}
}
