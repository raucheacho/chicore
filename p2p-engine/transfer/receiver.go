package transfer

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/raucheacho/chidrop/core/crypto"
	"github.com/raucheacho/chidrop/core/p2p-engine/session"
	"github.com/raucheacho/chidrop/core/p2p-engine/webrtc"
	"github.com/raucheacho/chidrop/core/protos"
	"google.golang.org/protobuf/proto"
)

// Receiver handles file receiving logic
type Receiver struct {
	FilePath        string
	Manifest        *protos.Manifest
	Peer            *webrtc.Peer
	Crypto          *crypto.E2EEncryption
	SessionID       string
	ReceivedChunks  map[int]bool
	Stats           *TransferStats
	TransferToken   string

	mu              sync.RWMutex
	ctx             context.Context
	cancel          context.CancelFunc
	file            *os.File

	// Event handlers
	OnChunkReceived  func(chunkIndex int)
	OnChunkVerified  func(chunkIndex int, valid bool)
	OnProgress       func(stats *TransferStats)
	OnError          func(err error)
	OnCompleted      func()
}

// NewReceiver creates a new receiver instance
func NewReceiver(filePath string, manifest *protos.Manifest, peer *webrtc.Peer, crypto *crypto.E2EEncryption, sessionID string) (*Receiver, error) {
	if manifest == nil {
		return nil, fmt.Errorf("manifest is required")
	}

	// Validate manifest (allow empty chunk hashes for receivers - they'll be populated during TRANSFER_INIT)
	if err := ValidateManifestForReceiver(manifest); err != nil {
		return nil, fmt.Errorf("invalid manifest: %w", err)
	}

	// Create file for writing
	file, err := os.Create(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to create file: %w", err)
	}

	// Pre-allocate file size
	if err := file.Truncate(manifest.FileSize); err != nil {
		file.Close()
		return nil, fmt.Errorf("failed to allocate file: %w", err)
	}

	// Initialize transfer stats
	stats := &TransferStats{
		BytesTotal:  manifest.FileSize,
		ChunksTotal: int(manifest.ChunksCount),
		StartTime:   time.Now(),
	}

	ctx, cancel := context.WithCancel(context.Background())

	receiver := &Receiver{
		FilePath:       filePath,
		Manifest:       manifest,
		Peer:           peer,
		Crypto:         crypto,
		SessionID:      sessionID,
		ReceivedChunks: make(map[int]bool),
		Stats:          stats,
		ctx:            ctx,
		cancel:         cancel,
		file:           file,
	}

	return receiver, nil
}

// Start starts the file receiving process
func (r *Receiver) Start(ctx context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Update context
	r.ctx = ctx

	// Start receiving chunks
	go r.receiveLoop()

	return nil
}

// Pause pauses the transfer
func (r *Receiver) Pause() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.cancel != nil {
		r.cancel()
	}

	return nil
}

// Resume resumes a paused transfer
func (r *Receiver) Resume() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Verify file still exists
	if _, err := os.Stat(r.FilePath); err != nil {
		return fmt.Errorf("output file no longer accessible: %w", err)
	}

	// Open file if not already open
	if r.file == nil {
		file, err := os.OpenFile(r.FilePath, os.O_RDWR, 0644)
		if err != nil {
			return fmt.Errorf("failed to open file: %w", err)
		}
		r.file = file
	}

	// Verify existing chunks on disk
	invalidChunks, err := r.verifyExistingChunks()
	if err != nil {
		return fmt.Errorf("failed to verify existing chunks: %w", err)
	}

	// Re-request invalid chunks (if data channel is available)
	if r.Peer != nil && r.Peer.DataChannel != nil {
		for _, chunkIndex := range invalidChunks {
			if err := r.requestRetry(chunkIndex); err != nil {
				// Log error but don't fail resume
				if r.OnError != nil {
					r.OnError(fmt.Errorf("failed to request retry for chunk %d: %w", chunkIndex, err))
				}
			}
		}
	}

	// Create new context
	r.ctx, r.cancel = context.WithCancel(context.Background())

	return nil
}

// Cancel cancels the transfer and cleans up
func (r *Receiver) Cancel() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.cancel != nil {
		r.cancel()
	}

	if r.file != nil {
		r.file.Close()
	}

	// Optionally delete incomplete file
	os.Remove(r.FilePath)

	return nil
}

// Close closes the receiver and file
func (r *Receiver) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.file != nil {
		if err := r.file.Sync(); err != nil {
			return fmt.Errorf("failed to sync file: %w", err)
		}
		if err := r.file.Close(); err != nil {
			return fmt.Errorf("failed to close file: %w", err)
		}
		r.file = nil
	}

	return nil
}

// GetStats returns the current transfer statistics
func (r *Receiver) GetStats() *TransferStats {
	r.mu.RLock()
	defer r.mu.RUnlock()

	// Update speed and ETA
	elapsed := time.Since(r.Stats.StartTime)
	if elapsed > 0 {
		r.Stats.Speed = float64(r.Stats.BytesReceived) / elapsed.Seconds() / (1024 * 1024) // MB/s
		if r.Stats.Speed > 0 {
			remainingBytes := r.Stats.BytesTotal - r.Stats.BytesReceived
			r.Stats.ETA = time.Duration(float64(remainingBytes) / (r.Stats.Speed * 1024 * 1024)) * time.Second
		}
	}

	return r.Stats
}

// ExportState exports the current session state for persistence
func (r *Receiver) ExportState() (*session.SessionState, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	// Convert received chunks map to slice
	receivedChunks := make([]int, 0, len(r.ReceivedChunks))
	for chunkIndex := range r.ReceivedChunks {
		receivedChunks = append(receivedChunks, chunkIndex)
	}

	state := &session.SessionState{
		ID:             r.SessionID,
		TransferToken:  r.TransferToken,
		Role:           session.RoleReceiver,
		FilePath:       r.FilePath,
		ReceivedChunks: receivedChunks,
		State:          session.StateInProgress,
		Speed:          r.Stats.Speed,
		CreatedAt:      r.Stats.StartTime,
		UpdatedAt:      time.Now(),
		ExpiresAt:      time.Now().Add(24 * time.Hour), // Default 24h expiration
	}

	return state, nil
}

// ImportState imports session state for resume
func (r *Receiver) ImportState(state *session.SessionState) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := state.Validate(); err != nil {
		return fmt.Errorf("invalid session state: %w", err)
	}

	if state.Role != session.RoleReceiver {
		return fmt.Errorf("invalid role for receiver: %s", state.Role)
	}

	r.SessionID = state.ID
	r.TransferToken = state.TransferToken
	r.FilePath = state.FilePath
	r.Stats.Speed = state.Speed
	r.Stats.StartTime = state.CreatedAt

	// Restore received chunks
	r.ReceivedChunks = make(map[int]bool)
	for _, chunkIndex := range state.ReceivedChunks {
		r.ReceivedChunks[chunkIndex] = true
	}

	// Update stats
	r.Stats.ChunksReceived = len(r.ReceivedChunks)
	r.Stats.BytesReceived = int64(len(r.ReceivedChunks)) * int64(r.Manifest.ChunkSize)

	return nil
}

// ReceiveChunk processes a received chunk
func (r *Receiver) ReceiveChunk(chunkIndex int, encryptedData []byte) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	// Check if chunk already received
	if r.ReceivedChunks[chunkIndex] {
		return nil // Duplicate, ignore
	}

	// Validate chunk index
	if chunkIndex < 0 || chunkIndex >= int(r.Manifest.ChunksCount) {
		return fmt.Errorf("invalid chunk index: %d", chunkIndex)
	}

	// Decrypt chunk
	decryptedData, err := r.Crypto.DecryptChunk(encryptedData, chunkIndex)
	if err != nil {
		return fmt.Errorf("failed to decrypt chunk %d: %w", chunkIndex, err)
	}

	// Verify chunk hash
	valid, err := r.verifyChunk(chunkIndex, decryptedData)
	if err != nil {
		return fmt.Errorf("failed to verify chunk %d: %w", chunkIndex, err)
	}

	// Emit OnChunkVerified event
	if r.OnChunkVerified != nil {
		r.OnChunkVerified(chunkIndex, valid)
	}

	// If hash mismatch, reject chunk and request retry
	if !valid {
		r.Stats.ChunksDropped++
		// Request retry if data channel is available
		if r.Peer != nil && r.Peer.DataChannel != nil {
			if err := r.requestRetry(chunkIndex); err != nil {
				// Log error but don't fail
				if r.OnError != nil {
					r.OnError(fmt.Errorf("failed to request retry for chunk %d: %w", chunkIndex, err))
				}
			}
		}
		return fmt.Errorf("chunk %d hash mismatch, retry requested", chunkIndex)
	}

	// Write chunk to file
	if err := r.writeChunk(chunkIndex, decryptedData); err != nil {
		return fmt.Errorf("failed to write chunk %d: %w", chunkIndex, err)
	}

	// Send ACK after successful write (if data channel is available)
	if r.Peer != nil && r.Peer.DataChannel != nil {
		if err := r.sendACK(chunkIndex); err != nil {
			// Log error but don't fail the transfer
			if r.OnError != nil {
				r.OnError(fmt.Errorf("failed to send ACK for chunk %d: %w", chunkIndex, err))
			}
		}
	}

	// Mark chunk as received
	r.ReceivedChunks[chunkIndex] = true

	// Update stats
	r.Stats.BytesReceived += int64(len(decryptedData))
	r.Stats.ChunksReceived++

	// Emit events
	if r.OnChunkReceived != nil {
		r.OnChunkReceived(chunkIndex)
	}

	if r.OnProgress != nil {
		r.OnProgress(r.GetStats())
	}

	// Check if transfer is complete
	if r.isTransferComplete() {
		if err := r.verifyFile(); err != nil {
			if r.OnError != nil {
				r.OnError(err)
			}
			return err
		}

		if r.OnCompleted != nil {
			r.OnCompleted()
		}
	}

	return nil
}

// verifyChunk verifies the integrity of a chunk by comparing its hash with the expected hash
func (r *Receiver) verifyChunk(chunkIndex int, data []byte) (bool, error) {
	// Validate chunk index
	if chunkIndex < 0 || chunkIndex >= len(r.Manifest.ChunkHashes) {
		return false, fmt.Errorf("chunk index %d out of range", chunkIndex)
	}

	// Get expected hash from manifest
	expectedHash := r.Manifest.ChunkHashes[chunkIndex]

	// Calculate actual hash
	actualHash := crypto.SHA256(data)

	// Compare hashes
	return actualHash == expectedHash, nil
}

// sendACK sends an acknowledgment message for a successfully received chunk
func (r *Receiver) sendACK(chunkIndex int) error {
	if r.Peer == nil || r.Peer.DataChannel == nil {
		return fmt.Errorf("data channel not available")
	}

	// Create ACK message
	ackMsg := &protos.ACKMessage{
		ChunkIndex: int32(chunkIndex),
	}

	// Serialize to protobuf
	data, err := proto.Marshal(ackMsg)
	if err != nil {
		return fmt.Errorf("failed to marshal ACK message: %w", err)
	}

	// Send via data channel
	if err := r.Peer.DataChannel.Send(data); err != nil {
		return fmt.Errorf("failed to send ACK: %w", err)
	}

	return nil
}

// requestRetry sends a retry request for a chunk that failed verification
func (r *Receiver) requestRetry(chunkIndex int) error {
	if r.Peer == nil || r.Peer.DataChannel == nil {
		return fmt.Errorf("data channel not available")
	}

	// Create Retry message
	retryMsg := &protos.RetryMessage{
		ChunkIndex: int32(chunkIndex),
	}

	// Serialize to protobuf
	data, err := proto.Marshal(retryMsg)
	if err != nil {
		return fmt.Errorf("failed to marshal Retry message: %w", err)
	}

	// Send via data channel
	if err := r.Peer.DataChannel.Send(data); err != nil {
		return fmt.Errorf("failed to send Retry: %w", err)
	}

	return nil
}

// writeChunk writes a chunk to the file at the correct offset
func (r *Receiver) writeChunk(chunkIndex int, data []byte) error {
	if r.file == nil {
		return fmt.Errorf("file not open")
	}

	// Calculate offset
	offset := int64(chunkIndex) * int64(r.Manifest.ChunkSize)

	// Seek to offset
	if _, err := r.file.Seek(offset, 0); err != nil {
		return fmt.Errorf("failed to seek: %w", err)
	}

	// Write data
	n, err := r.file.Write(data)
	if err != nil {
		return fmt.Errorf("failed to write: %w", err)
	}

	if n != len(data) {
		return fmt.Errorf("incomplete write: wrote %d bytes, expected %d", n, len(data))
	}

	return nil
}

// isTransferComplete checks if all chunks have been received
func (r *Receiver) isTransferComplete() bool {
	return len(r.ReceivedChunks) >= int(r.Manifest.ChunksCount)
}

// verifyFile verifies the received file against the manifest
func (r *Receiver) verifyFile() error {
	// Sync file to disk
	if err := r.file.Sync(); err != nil {
		return fmt.Errorf("failed to sync file: %w", err)
	}

	// Verify file size
	fileInfo, err := r.file.Stat()
	if err != nil {
		return fmt.Errorf("failed to stat file: %w", err)
	}

	if fileInfo.Size() != r.Manifest.FileSize {
		return fmt.Errorf("file size mismatch: expected %d, got %d", r.Manifest.FileSize, fileInfo.Size())
	}

	// Verify file hash
	r.file.Seek(0, 0)
	fileHash, err := crypto.SHA256File(r.FilePath)
	if err != nil {
		return fmt.Errorf("failed to compute file hash: %w", err)
	}

	if fileHash != r.Manifest.FileHash {
		return fmt.Errorf("file hash mismatch: expected %s, got %s", r.Manifest.FileHash, fileHash)
	}

	return nil
}

// verifyExistingChunks verifies all chunks that are marked as received on disk
// Returns a list of invalid chunk indices that need to be re-requested
func (r *Receiver) verifyExistingChunks() ([]int, error) {
	invalidChunks := make([]int, 0)

	// Verify each received chunk
	for chunkIndex := range r.ReceivedChunks {
		// Calculate chunk offset and size
		offset := int64(chunkIndex) * int64(r.Manifest.ChunkSize)
		size := int(r.Manifest.ChunkSize)

		// Last chunk might be smaller
		remaining := r.Manifest.FileSize - offset
		if remaining < int64(size) {
			size = int(remaining)
		}

		// Read chunk from file
		buffer := make([]byte, size)
		n, err := r.file.ReadAt(buffer, offset)
		if err != nil {
			return nil, fmt.Errorf("failed to read chunk %d: %w", chunkIndex, err)
		}

		if n != size {
			return nil, fmt.Errorf("incomplete read for chunk %d: expected %d bytes, got %d", chunkIndex, size, n)
		}

		// Verify chunk hash
		valid, err := r.verifyChunk(chunkIndex, buffer)
		if err != nil {
			return nil, fmt.Errorf("failed to verify chunk %d: %w", chunkIndex, err)
		}

		if !valid {
			invalidChunks = append(invalidChunks, chunkIndex)
			// Remove from received chunks map
			delete(r.ReceivedChunks, chunkIndex)
			// Update stats
			r.Stats.ChunksReceived--
			r.Stats.BytesReceived -= int64(size)
		}
	}

	return invalidChunks, nil
}

// GetMissingChunks returns a list of chunk indices that haven't been received yet
func (r *Receiver) GetMissingChunks() []int {
	r.mu.RLock()
	defer r.mu.RUnlock()

	missing := make([]int, 0)
	for i := 0; i < int(r.Manifest.ChunksCount); i++ {
		if !r.ReceivedChunks[i] {
			missing = append(missing, i)
		}
	}

	return missing
}

// receiveLoop is the main receiving loop (runs in goroutine)
func (r *Receiver) receiveLoop() {
	// This would listen for incoming chunks from the DataChannel
	// For now, it's a placeholder that waits for context cancellation
	<-r.ctx.Done()
}

// SetOnChunkReceived sets the chunk received event handler
func (r *Receiver) SetOnChunkReceived(handler func(chunkIndex int)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.OnChunkReceived = handler
}

// SetOnChunkVerified sets the chunk verified event handler
func (r *Receiver) SetOnChunkVerified(handler func(chunkIndex int, valid bool)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.OnChunkVerified = handler
}

// SetOnProgress sets the progress event handler
func (r *Receiver) SetOnProgress(handler func(stats *TransferStats)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.OnProgress = handler
}

// SetOnError sets the error event handler
func (r *Receiver) SetOnError(handler func(err error)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.OnError = handler
}

// SetOnCompleted sets the completed event handler
func (r *Receiver) SetOnCompleted(handler func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.OnCompleted = handler
}
