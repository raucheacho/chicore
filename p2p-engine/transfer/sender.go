package transfer

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	pionwebrtc "github.com/pion/webrtc/v3"
	"github.com/raucheacho/chidrop/core/crypto"
	"github.com/raucheacho/chidrop/core/p2p-engine/session"
	"github.com/raucheacho/chidrop/core/p2p-engine/webrtc"
	"github.com/raucheacho/chidrop/core/protos"
	"google.golang.org/protobuf/proto"
)

// Sender handles file sending logic
type Sender struct {
	FilePath          string
	Manifest          *protos.Manifest
	Peer              *webrtc.Peer
	Crypto            *crypto.E2EEncryption
	SessionID         string
	SlidingWindow     *SlidingWindow
	Stats             *TransferStats
	WaitingForReceiver bool
	TransferToken     string

	// Event handlers (set by client applications)
	OnChunkSent      func(chunkIndex int)
	OnChunkCompleted func(chunkIndex int)
	OnProgress       func(stats *TransferStats)
	OnError          func(err error)
	OnCompleted      func()

	// Internal state
	mu              sync.RWMutex
	ctx             context.Context
	cancel          context.CancelFunc
	paused          bool
	file            *os.File
	chunksSent      map[int]bool
	lastProgressUpdate time.Time
}

// SlidingWindow manages flow control for chunk transmission
type SlidingWindow struct {
	Size           int
	InFlight       map[int]*ChunkInFlight
	NextChunkIndex int
	RTT            time.Duration
	PacketLoss     float64
	mu             sync.RWMutex
}

// ChunkInFlight represents a chunk that has been sent but not yet acknowledged
type ChunkInFlight struct {
	Index      int
	SentAt     time.Time
	RetryCount int
	MaxRetries int // Default: 3 per chunk
}

const (
	// DefaultWindowSize is the default sliding window size
	DefaultWindowSize = 10
	// DefaultMaxRetries is the default max retries per chunk
	DefaultMaxRetries = 3
	// DefaultRetryTimeout is the default timeout before retrying a chunk
	DefaultRetryTimeout = 5 * time.Second
	// ProgressUpdateInterval is how often to emit progress events
	ProgressUpdateInterval = 500 * time.Millisecond
)

// NewSender creates a new sender instance
func NewSender(filePath string, manifest *protos.Manifest, peer *webrtc.Peer, crypto *crypto.E2EEncryption, sessionID string) (*Sender, error) {
	if filePath == "" {
		return nil, fmt.Errorf("file path is required")
	}

	if manifest == nil {
		return nil, fmt.Errorf("manifest is required")
	}

	if peer == nil {
		return nil, fmt.Errorf("peer is required")
	}

	if crypto == nil {
		return nil, fmt.Errorf("crypto is required")
	}

	if sessionID == "" {
		return nil, fmt.Errorf("session ID is required")
	}

	// Verify file exists and is readable
	fileInfo, err := os.Stat(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to stat file: %w", err)
	}

	if fileInfo.IsDir() {
		return nil, fmt.Errorf("file path is a directory")
	}

	// Verify file size matches manifest
	if fileInfo.Size() != manifest.FileSize {
		return nil, fmt.Errorf("file size mismatch: expected %d, got %d", manifest.FileSize, fileInfo.Size())
	}

	// Initialize sliding window
	slidingWindow := &SlidingWindow{
		Size:           DefaultWindowSize,
		InFlight:       make(map[int]*ChunkInFlight),
		NextChunkIndex: 0,
		RTT:            100 * time.Millisecond, // Initial RTT estimate
		PacketLoss:     0.0,
	}

	// Initialize transfer stats
	stats := &TransferStats{
		BytesTotal:  manifest.FileSize,
		ChunksTotal: int(manifest.ChunksCount),
		StartTime:   time.Now(),
	}

	sender := &Sender{
		FilePath:       filePath,
		Manifest:       manifest,
		Peer:           peer,
		Crypto:         crypto,
		SessionID:      sessionID,
		SlidingWindow:  slidingWindow,
		Stats:          stats,
		chunksSent:     make(map[int]bool),
		lastProgressUpdate: time.Now(),
	}

	return sender, nil
}

// readChunk reads a chunk from the file at the specified index
func (s *Sender) readChunk(chunkIndex int) ([]byte, error) {
	if chunkIndex < 0 || chunkIndex >= int(s.Manifest.ChunksCount) {
		return nil, fmt.Errorf("chunk index %d out of range [0, %d)", chunkIndex, s.Manifest.ChunksCount)
	}

	// Calculate offset and size
	offset := int64(chunkIndex) * int64(s.Manifest.ChunkSize)
	size := int(s.Manifest.ChunkSize)

	// Last chunk might be smaller
	remaining := s.Manifest.FileSize - offset
	if remaining < int64(size) {
		size = int(remaining)
	}

	// Open file if not already open
	s.mu.Lock()
	if s.file == nil {
		file, err := os.Open(s.FilePath)
		if err != nil {
			s.mu.Unlock()
			return nil, fmt.Errorf("failed to open file: %w", err)
		}
		s.file = file
	}
	s.mu.Unlock()

	// Read chunk
	buffer := make([]byte, size)
	n, err := s.file.ReadAt(buffer, offset)
	if err != nil {
		return nil, fmt.Errorf("failed to read chunk %d: %w", chunkIndex, err)
	}

	if n != size {
		return nil, fmt.Errorf("incomplete read: expected %d bytes, got %d", size, n)
	}

	return buffer, nil
}

// encryptChunk encrypts a chunk using AES-256-GCM
func (s *Sender) encryptChunk(plaintext []byte, chunkIndex int) ([]byte, error) {
	if !s.Crypto.HasSharedKey() {
		return nil, fmt.Errorf("shared key not derived")
	}

	ciphertext, err := s.Crypto.Encrypt(plaintext)
	if err != nil {
		return nil, fmt.Errorf("failed to encrypt chunk %d: %w", chunkIndex, err)
	}

	return ciphertext, nil
}

// sendChunk reads, encrypts, and sends a chunk via DataChannel
func (s *Sender) sendChunk(chunkIndex int) error {
	s.mu.RLock()
	if s.paused {
		s.mu.RUnlock()
		return fmt.Errorf("transfer is paused")
	}
	dataChannel := s.Peer.DataChannel
	s.mu.RUnlock()

	if dataChannel == nil {
		return fmt.Errorf("data channel not available")
	}

	// Check if data channel is open
	if dataChannel.ReadyState() != pionwebrtc.DataChannelStateOpen {
		return fmt.Errorf("data channel not open: state=%s", dataChannel.ReadyState())
	}

	// Read chunk from file
	plaintext, err := s.readChunk(chunkIndex)
	if err != nil {
		return fmt.Errorf("failed to read chunk: %w", err)
	}

	// Encrypt chunk
	ciphertext, err := s.encryptChunk(plaintext, chunkIndex)
	if err != nil {
		return fmt.Errorf("failed to encrypt chunk: %w", err)
	}

	// Create chunk message
	chunkMsg := &protos.ChunkMessage{
		Index: int32(chunkIndex),
		Data:  ciphertext,
	}

	// Serialize to protobuf
	data, err := proto.Marshal(chunkMsg)
	if err != nil {
		return fmt.Errorf("failed to marshal chunk message: %w", err)
	}

	// Send via data channel
	if err := dataChannel.Send(data); err != nil {
		return fmt.Errorf("failed to send chunk %d: %w", chunkIndex, err)
	}

	// Mark chunk as in flight
	s.SlidingWindow.mu.Lock()
	s.SlidingWindow.InFlight[chunkIndex] = &ChunkInFlight{
		Index:      chunkIndex,
		SentAt:     time.Now(),
		RetryCount: 0,
		MaxRetries: DefaultMaxRetries,
	}
	s.SlidingWindow.mu.Unlock()

	// Update stats
	s.mu.Lock()
	s.Stats.ChunksSent++
	s.Stats.BytesSent += int64(len(plaintext))
	s.chunksSent[chunkIndex] = true
	s.mu.Unlock()

	// Emit OnChunkSent event
	if s.OnChunkSent != nil {
		s.OnChunkSent(chunkIndex)
	}

	// Update progress if enough time has passed
	s.maybeEmitProgress()

	return nil
}

// maybeEmitProgress emits a progress event if enough time has passed
func (s *Sender) maybeEmitProgress() {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	if now.Sub(s.lastProgressUpdate) < ProgressUpdateInterval {
		return
	}

	s.lastProgressUpdate = now

	// Calculate speed (MB/s)
	elapsed := now.Sub(s.Stats.StartTime).Seconds()
	if elapsed > 0 {
		s.Stats.Speed = float64(s.Stats.BytesSent) / elapsed / (1024 * 1024)
	}

	// Calculate ETA
	if s.Stats.Speed > 0 {
		remaining := float64(s.Stats.BytesTotal - s.Stats.BytesSent)
		s.Stats.ETA = time.Duration(remaining / (s.Stats.Speed * 1024 * 1024) * float64(time.Second))
	}

	// Emit OnProgress event
	if s.OnProgress != nil {
		statsCopy := *s.Stats
		s.OnProgress(&statsCopy)
	}
}

// canSendChunk checks if the sliding window has space for another chunk
func (s *Sender) canSendChunk() bool {
	s.SlidingWindow.mu.RLock()
	defer s.SlidingWindow.mu.RUnlock()

	return len(s.SlidingWindow.InFlight) < s.SlidingWindow.Size
}

// hasMoreChunks checks if there are more chunks to send
func (s *Sender) hasMoreChunks() bool {
	s.SlidingWindow.mu.RLock()
	defer s.SlidingWindow.mu.RUnlock()

	return s.SlidingWindow.NextChunkIndex < int(s.Manifest.ChunksCount)
}

// getNextChunkIndex returns the next chunk index to send
func (s *Sender) getNextChunkIndex() int {
	s.SlidingWindow.mu.Lock()
	defer s.SlidingWindow.mu.Unlock()

	index := s.SlidingWindow.NextChunkIndex
	s.SlidingWindow.NextChunkIndex++
	return index
}

// handleACK handles an acknowledgment for a chunk
func (s *Sender) handleACK(chunkIndex int) {
	s.SlidingWindow.mu.Lock()
	
	// Get chunk info before removing
	chunkInFlight, exists := s.SlidingWindow.InFlight[chunkIndex]
	if !exists {
		s.SlidingWindow.mu.Unlock()
		return
	}

	// Calculate RTT
	rtt := time.Since(chunkInFlight.SentAt)
	
	// Update average RTT using exponential moving average
	alpha := 0.125 // Standard TCP alpha value
	s.SlidingWindow.RTT = time.Duration(float64(s.SlidingWindow.RTT)*(1-alpha) + float64(rtt)*alpha)

	// Remove from in-flight
	delete(s.SlidingWindow.InFlight, chunkIndex)
	
	s.SlidingWindow.mu.Unlock()

	// Emit OnChunkCompleted event
	if s.OnChunkCompleted != nil {
		s.OnChunkCompleted(chunkIndex)
	}

	// Check if transfer is complete
	s.mu.RLock()
	allSent := s.Stats.ChunksSent >= s.Stats.ChunksTotal
	s.mu.RUnlock()

	s.SlidingWindow.mu.RLock()
	noneInFlight := len(s.SlidingWindow.InFlight) == 0
	s.SlidingWindow.mu.RUnlock()

	if allSent && noneInFlight {
		s.completeTransfer()
	}
}

// handleRetry handles a retry request for a chunk
func (s *Sender) handleRetry(chunkIndex int) {
	s.SlidingWindow.mu.Lock()
	
	chunkInFlight, exists := s.SlidingWindow.InFlight[chunkIndex]
	if !exists {
		s.SlidingWindow.mu.Unlock()
		return
	}

	// Check if max retries exceeded
	if chunkInFlight.RetryCount >= chunkInFlight.MaxRetries {
		s.SlidingWindow.mu.Unlock()
		
		// Max retries exceeded, fail the transfer
		err := fmt.Errorf("max retries exceeded for chunk %d", chunkIndex)
		if s.OnError != nil {
			s.OnError(err)
		}
		s.cancel()
		return
	}

	// Increment retry count
	chunkInFlight.RetryCount++
	chunkInFlight.SentAt = time.Now()
	
	s.SlidingWindow.mu.Unlock()

	// Update packet loss metric
	s.SlidingWindow.mu.Lock()
	totalChunks := float64(s.Stats.ChunksSent)
	if totalChunks > 0 {
		s.SlidingWindow.PacketLoss = float64(s.Stats.ChunksDropped) / totalChunks
	}
	s.SlidingWindow.mu.Unlock()

	// Resend the chunk
	if err := s.sendChunk(chunkIndex); err != nil {
		if s.OnError != nil {
			s.OnError(fmt.Errorf("failed to retry chunk %d: %w", chunkIndex, err))
		}
	}
}

// checkTimeouts checks for chunks that have timed out and need retry
func (s *Sender) checkTimeouts() {
	s.SlidingWindow.mu.RLock()
	now := time.Now()
	timeout := DefaultRetryTimeout
	
	// Adjust timeout based on RTT
	if s.SlidingWindow.RTT > 0 {
		timeout = s.SlidingWindow.RTT * 3 // 3x RTT as timeout
		if timeout < DefaultRetryTimeout {
			timeout = DefaultRetryTimeout
		}
	}

	timedOutChunks := make([]int, 0)
	for chunkIndex, chunkInFlight := range s.SlidingWindow.InFlight {
		if now.Sub(chunkInFlight.SentAt) > timeout {
			timedOutChunks = append(timedOutChunks, chunkIndex)
		}
	}
	s.SlidingWindow.mu.RUnlock()

	// Handle timed out chunks
	for _, chunkIndex := range timedOutChunks {
		s.mu.Lock()
		s.Stats.ChunksDropped++
		s.mu.Unlock()
		
		s.handleRetry(chunkIndex)
	}
}

// setupDataChannelHandlers sets up handlers for incoming messages on the data channel
func (s *Sender) setupDataChannelHandlers() {
	if s.Peer.DataChannel == nil {
		return
	}

	s.Peer.DataChannel.OnMessage(func(msg pionwebrtc.DataChannelMessage) {
		// Try to parse as ACK message
		var ackMsg protos.ACKMessage
		if err := proto.Unmarshal(msg.Data, &ackMsg); err == nil {
			s.handleACK(int(ackMsg.ChunkIndex))
			return
		}

		// Try to parse as Retry message
		var retryMsg protos.RetryMessage
		if err := proto.Unmarshal(msg.Data, &retryMsg); err == nil {
			s.handleRetry(int(retryMsg.ChunkIndex))
			return
		}
	})
}

// completeTransfer marks the transfer as complete
func (s *Sender) completeTransfer() {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Close file if open
	if s.file != nil {
		s.file.Close()
		s.file = nil
	}

	// Emit final progress
	if s.OnProgress != nil {
		statsCopy := *s.Stats
		s.OnProgress(&statsCopy)
	}

	// Emit OnCompleted event
	if s.OnCompleted != nil {
		s.OnCompleted()
	}

	// Cancel context
	if s.cancel != nil {
		s.cancel()
	}
}

// adjustWindowSize adjusts the sliding window size using AIMD algorithm
// (Additive Increase Multiplicative Decrease)
func (s *Sender) adjustWindowSize() {
	s.SlidingWindow.mu.Lock()
	defer s.SlidingWindow.mu.Unlock()

	// Detect packet loss
	packetLossThreshold := 0.05 // 5% packet loss threshold

	if s.SlidingWindow.PacketLoss > packetLossThreshold {
		// Multiplicative Decrease: reduce window size by half
		newSize := s.SlidingWindow.Size / 2
		if newSize < 1 {
			newSize = 1
		}
		s.SlidingWindow.Size = newSize
	} else {
		// Additive Increase: increase window size by 1
		maxWindowSize := 50 // Maximum window size to prevent excessive memory usage
		if s.SlidingWindow.Size < maxWindowSize {
			s.SlidingWindow.Size++
		}
	}
}

// monitorNetworkConditions periodically adjusts window size based on network conditions
func (s *Sender) monitorNetworkConditions(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.adjustWindowSize()
		}
	}
}

// GetStats returns the current transfer statistics
func (s *Sender) GetStats() *TransferStats {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// Create a copy to avoid race conditions
	statsCopy := *s.Stats

	// Update speed and ETA
	elapsed := time.Since(s.Stats.StartTime).Seconds()
	if elapsed > 0 {
		statsCopy.Speed = float64(s.Stats.BytesSent) / elapsed / (1024 * 1024)
	}

	if statsCopy.Speed > 0 {
		remaining := float64(s.Stats.BytesTotal - s.Stats.BytesSent)
		statsCopy.ETA = time.Duration(remaining / (statsCopy.Speed * 1024 * 1024) * float64(time.Second))
	}

	return &statsCopy
}

// Pause pauses the transfer
func (s *Sender) Pause() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.paused {
		return fmt.Errorf("transfer already paused")
	}

	s.paused = true
	return nil
}

// Resume resumes the transfer
func (s *Sender) Resume() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.paused {
		return fmt.Errorf("transfer not paused")
	}

	// Verify file still exists and hasn't changed
	fileInfo, err := os.Stat(s.FilePath)
	if err != nil {
		return fmt.Errorf("file no longer accessible: %w", err)
	}

	if fileInfo.Size() != s.Manifest.FileSize {
		return fmt.Errorf("file size changed: expected %d, got %d", s.Manifest.FileSize, fileInfo.Size())
	}

	// Verify file hash hasn't changed
	fileHash, err := crypto.SHA256File(s.FilePath)
	if err != nil {
		return fmt.Errorf("failed to verify file hash: %w", err)
	}

	if fileHash != s.Manifest.FileHash {
		return fmt.Errorf("file hash changed: file has been modified")
	}

	s.paused = false
	return nil
}

// ExportState exports the session state for persistence
func (s *Sender) ExportState() (*session.SessionState, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// Determine current state
	var state session.State
	if s.paused {
		state = session.StatePaused
	} else if s.Stats.ChunksSent >= s.Stats.ChunksTotal {
		state = session.StateCompleted
	} else {
		state = session.StateInProgress
	}

	// Get list of sent chunks
	sentChunks := make([]int, 0, len(s.chunksSent))
	for chunkIndex := range s.chunksSent {
		sentChunks = append(sentChunks, chunkIndex)
	}

	sessionState := &session.SessionState{
		ID:             s.SessionID,
		TransferToken:  s.TransferToken,
		Role:           session.RoleSender,
		FilePath:       s.FilePath,
		Manifest:       s.Manifest,
		ReceivedChunks: sentChunks, // For sender, this tracks sent chunks
		State:          state,
		Speed:          s.Stats.Speed,
		CreatedAt:      s.Stats.StartTime,
		UpdatedAt:      time.Now(),
		ExpiresAt:      time.Now().Add(24 * time.Hour), // Default 24h expiration
	}

	return sessionState, nil
}

// ImportState imports session state for resume
func (s *Sender) ImportState(state *session.SessionState) error {
	if state == nil {
		return fmt.Errorf("session state is nil")
	}

	if err := state.Validate(); err != nil {
		return fmt.Errorf("invalid session state: %w", err)
	}

	if state.Role != session.RoleSender {
		return fmt.Errorf("invalid role: expected sender, got %s", state.Role)
	}

	// Verify file still exists and hasn't changed
	fileInfo, err := os.Stat(state.FilePath)
	if err != nil {
		return fmt.Errorf("file no longer accessible: %w", err)
	}

	if fileInfo.Size() != state.Manifest.FileSize {
		return fmt.Errorf("file size changed: expected %d, got %d", state.Manifest.FileSize, fileInfo.Size())
	}

	// Verify file hash hasn't changed
	fileHash, err := crypto.SHA256File(state.FilePath)
	if err != nil {
		return fmt.Errorf("failed to verify file hash: %w", err)
	}

	if fileHash != state.Manifest.FileHash {
		return fmt.Errorf("file hash changed: file has been modified")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	// Restore state
	s.SessionID = state.ID
	s.TransferToken = state.TransferToken
	s.FilePath = state.FilePath
	s.Manifest = state.Manifest

	// Restore sent chunks
	s.chunksSent = make(map[int]bool)
	for _, chunkIndex := range state.ReceivedChunks {
		s.chunksSent[chunkIndex] = true
	}

	// Update stats
	s.Stats.ChunksSent = len(s.chunksSent)
	s.Stats.ChunksTotal = int(state.Manifest.ChunksCount)
	s.Stats.BytesTotal = state.Manifest.FileSize
	
	// Calculate bytes sent
	bytesSent := int64(0)
	for chunkIndex := range s.chunksSent {
		chunkSize := int64(state.Manifest.ChunkSize)
		// Last chunk might be smaller
		if chunkIndex == int(state.Manifest.ChunksCount)-1 {
			remaining := state.Manifest.FileSize - (int64(chunkIndex) * int64(state.Manifest.ChunkSize))
			if remaining < chunkSize {
				chunkSize = remaining
			}
		}
		bytesSent += chunkSize
	}
	s.Stats.BytesSent = bytesSent
	s.Stats.Speed = state.Speed
	s.Stats.StartTime = state.CreatedAt

	// Update sliding window to start from next unsent chunk
	s.SlidingWindow.NextChunkIndex = 0
	for s.SlidingWindow.NextChunkIndex < int(state.Manifest.ChunksCount) {
		if !s.chunksSent[s.SlidingWindow.NextChunkIndex] {
			break
		}
		s.SlidingWindow.NextChunkIndex++
	}

	// Set paused state
	s.paused = (state.State == session.StatePaused)

	return nil
}

// Start starts the file transfer
func (s *Sender) Start(ctx context.Context) error {
	// Create cancellable context
	s.ctx, s.cancel = context.WithCancel(ctx)

	// Setup data channel handlers
	s.setupDataChannelHandlers()

	// Wait for data channel to be ready
	if err := s.waitForDataChannel(s.ctx); err != nil {
		return fmt.Errorf("failed to wait for data channel: %w", err)
	}

	// Start network monitoring goroutine
	go s.monitorNetworkConditions(s.ctx)

	// Start timeout checker goroutine
	go s.timeoutChecker(s.ctx)

	// Start sending chunks
	go s.sendLoop(s.ctx)

	return nil
}

// waitForDataChannel waits for the data channel to be ready
func (s *Sender) waitForDataChannel(ctx context.Context) error {
	// If data channel is already open, return immediately
	if s.Peer.DataChannel != nil && s.Peer.DataChannel.ReadyState() == pionwebrtc.DataChannelStateOpen {
		return nil
	}

	// Wait for data channel to open
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()

	timeout := time.After(30 * time.Second)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timeout:
			return fmt.Errorf("timeout waiting for data channel")
		case <-ticker.C:
			if s.Peer.DataChannel != nil && s.Peer.DataChannel.ReadyState() == pionwebrtc.DataChannelStateOpen {
				return nil
			}
		}
	}
}

// WaitForReceiver waits for the receiver to connect
func (s *Sender) WaitForReceiver(ctx context.Context, tokenExpiration time.Time) error {
	s.mu.Lock()
	s.WaitingForReceiver = true
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		s.WaitingForReceiver = false
		s.mu.Unlock()
	}()

	// Wait for peer to connect or token to expire
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			// Check if token has expired
			if time.Now().After(tokenExpiration) {
				err := fmt.Errorf("transfer token expired while waiting for receiver")
				if s.OnError != nil {
					s.OnError(err)
				}
				return err
			}

			// Check if peer is connected
			if s.Peer.GetState() == webrtc.StateConnected {
				return nil
			}
		}
	}
}

// sendLoop is the main loop that sends chunks
func (s *Sender) sendLoop(ctx context.Context) {
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.mu.RLock()
			paused := s.paused
			s.mu.RUnlock()

			if paused {
				continue
			}

			// Check if we can send more chunks
			if s.canSendChunk() && s.hasMoreChunks() {
				chunkIndex := s.getNextChunkIndex()
				if err := s.sendChunk(chunkIndex); err != nil {
					if s.OnError != nil {
						s.OnError(fmt.Errorf("failed to send chunk %d: %w", chunkIndex, err))
					}
				}
			}
		}
	}
}

// timeoutChecker periodically checks for timed out chunks
func (s *Sender) timeoutChecker(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.checkTimeouts()
		}
	}
}

// Close closes the sender and releases resources
func (s *Sender) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Cancel context
	if s.cancel != nil {
		s.cancel()
	}

	// Close file if open
	if s.file != nil {
		if err := s.file.Close(); err != nil {
			return fmt.Errorf("failed to close file: %w", err)
		}
		s.file = nil
	}

	return nil
}
