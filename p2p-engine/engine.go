// Package p2pengine provides a stateless, event-driven Go library for peer-to-peer file transfer via WebRTC.
//
// The P2P Engine Core is designed to be integrated into client applications (CLI, Desktop, Mobile)
// and provides the following features:
//
//   - End-to-end encryption with AES-256-GCM and ECDH key exchange
//   - Resumable transfers with state export/import
//   - Chunk verification with SHA-256 hashing
//   - Adaptive flow control with sliding window
//   - Plan-based file size limits (free: 2GB, premium: unlimited)
//   - Event-driven architecture for progress tracking
//
// The engine is stateless and does not persist any data. Client applications are responsible for:
//   - Persisting session state using ExportState()
//   - Storing cryptographic keys in Keychain/Keystore
//   - Managing transfer history
//   - Tracking plan limits
//
// Basic usage:
//
//	// Initialize engine
//	cfg := config.DefaultConfig()
//	cfg.JWTSecret = "your-secret-key"
//	engine, err := p2pengine.NewEngine(cfg)
//	if err != nil {
//	    log.Fatal(err)
//	}
//	defer engine.Close()
//
//	// Create send session
//	sendSession, err := engine.NewSendSession(
//	    context.Background(),
//	    "/path/to/file.pdf",
//	    "recipient@example.com",
//	    session.PlanFree,
//	)
//
//	// Set up event handlers
//	sendSession.SetOnProgress(func(stats *transfer.TransferStats) {
//	    fmt.Printf("Progress: %.2f%%\n", stats.Percentage())
//	})
//
//	// Start transfer
//	sendSession.Start(context.Background())
package p2pengine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/raucheacho/chidrop/core/crypto"
	"github.com/raucheacho/chidrop/core/p2p-engine/config"
	"github.com/raucheacho/chidrop/core/p2p-engine/session"
	"github.com/raucheacho/chidrop/core/p2p-engine/transfer"
	"github.com/raucheacho/chidrop/core/p2p-engine/webrtc"
	"github.com/raucheacho/chidrop/core/protos"
)

// Engine is the main entry point for the P2P engine.
//
// The engine is stateless and does not persist any data. It provides methods to:
//   - Create new send and receive sessions
//   - Resume paused sessions from saved state
//   - Generate and validate transfer tokens
//   - Configure transfer parameters
//
// All session state management is delegated to client applications through
// the ExportState() and ImportState() methods on sessions.
type Engine struct {
	config *config.Config
}

// NewEngine creates a new engine instance with the given configuration.
//
// If cfg is nil, a default configuration is used. The configuration is validated
// before the engine is created.
//
// Parameters:
//   - cfg: Configuration object. Use config.DefaultConfig() for defaults.
//
// Returns:
//   - *Engine: Initialized engine instance
//   - error: Error if configuration is invalid
//
// Example:
//
//	cfg := config.DefaultConfig()
//	cfg.JWTSecret = "your-secret-key"
//	cfg.ChunkSize = 32 * 1024 * 1024 // 32 MB chunks
//
//	engine, err := p2pengine.NewEngine(cfg)
//	if err != nil {
//	    log.Fatal("Failed to create engine:", err)
//	}
//	defer engine.Close()
func NewEngine(cfg *config.Config) (*Engine, error) {
	if cfg == nil {
		cfg = config.DefaultConfig()
	}

	// Validate configuration
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}

	engine := &Engine{
		config: cfg,
	}

	return engine, nil
}

// GetConfig returns the engine configuration.
//
// Returns:
//   - *config.Config: The current engine configuration
func (e *Engine) GetConfig() *config.Config {
	return e.config
}

// ResumeReceiveSession resumes a receive session from previously saved state.
//
// The session state must have been exported using ExportState() and persisted
// by the client application. The engine validates the state and verifies that
// the output file is accessible before resuming.
//
// During resume, the receiver will verify all previously received chunks by
// checking their SHA-256 hashes. Invalid chunks will be re-requested from the sender.
//
// Parameters:
//   - ctx: Context for cancellation
//   - state: Previously exported session state (must have Role == RoleReceiver)
//
// Returns:
//   - ReceiveSession: Resumed receive session
//   - error: Error if state is invalid, file not accessible, or resume fails
//
// Example:
//
//	// Load state from storage
//	stateJSON, err := loadFromDatabase(sessionID)
//	state, err := session.SessionStateFromJSON(stateJSON)
//
//	// Resume session
//	receiveSession, err := engine.ResumeReceiveSession(ctx, state)
//	if err != nil {
//	    log.Fatal("Failed to resume:", err)
//	}
//
//	// Continue transfer
//	receiveSession.Start(ctx)
func (e *Engine) ResumeReceiveSession(ctx context.Context, state *session.SessionState) (*receiveSessionImpl, error) {
	// Validate state
	if err := state.Validate(); err != nil {
		return nil, fmt.Errorf("invalid session state: %w", err)
	}

	if state.Role != session.RoleReceiver {
		return nil, fmt.Errorf("invalid role for receive session: expected receiver, got %s", state.Role)
	}

	// Verify output file exists
	if _, err := os.Stat(state.FilePath); err != nil {
		return nil, fmt.Errorf("output file not found: %w", err)
	}

	// Initialize Peer
	peerConfig := &webrtc.PeerConfig{
		STUNServers:  e.config.STUNServers,
		TURNServers:  convertTURNServers(e.config.TURNServers),
		ForceTURN:    e.config.ForceTURN,
		ICETimeout:   30, // seconds
	}

	peer, err := webrtc.NewPeer(state.ID, peerConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create peer: %w", err)
	}

	// Initialize Crypto (E2E encryption)
	e2e, err := crypto.NewE2EEncryption()
	if err != nil {
		return nil, NewError(ErrEncryptionFailed, "failed to initialize encryption", err)
	}

	// Create Receiver
	receiver, err := transfer.NewReceiver(state.FilePath, state.Manifest, peer, e2e, state.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to create receiver: %w", err)
	}

	// Import state to restore progress
	if err := receiver.ImportState(state); err != nil {
		return nil, fmt.Errorf("failed to import state: %w", err)
	}

	// Get missing chunks (client can handle re-requesting them)
	missingChunks := receiver.GetMissingChunks()

	// Log missing chunks (client can handle re-requesting them)
	if len(missingChunks) > 0 {
		// Client applications should listen to events and handle re-requesting
		// The receiver will automatically request retries when it detects invalid chunks
	}

	// Create receive session implementation
	receiveSession := &receiveSessionImpl{
		receiver:  receiver,
		peer:      peer,
		crypto:    e2e,
		sessionID: state.ID,
		config:    e.config,
	}

	return receiveSession, nil
}

// ResumeSendSession resumes a send session from previously saved state.
//
// The session state must have been exported using ExportState() and persisted
// by the client application. The engine validates the state and verifies that:
//   - The file still exists
//   - The file size hasn't changed
//   - The file hash hasn't changed (file not modified)
//
// If any of these checks fail, the resume operation will fail and the client
// should start a new transfer.
//
// Parameters:
//   - ctx: Context for cancellation
//   - state: Previously exported session state (must have Role == RoleSender)
//
// Returns:
//   - SendSession: Resumed send session
//   - error: Error if state is invalid, file not found, file changed, or resume fails
//
// Example:
//
//	// Load state from storage
//	stateJSON, err := loadFromDatabase(sessionID)
//	state, err := session.SessionStateFromJSON(stateJSON)
//
//	// Validate state
//	if err := state.Validate(); err != nil {
//	    log.Fatal("Invalid state:", err)
//	}
//
//	// Resume session
//	sendSession, err := engine.ResumeSendSession(ctx, state)
//	if err != nil {
//	    log.Fatal("Failed to resume:", err)
//	}
//
//	// Continue transfer
//	sendSession.Start(ctx)
func (e *Engine) ResumeSendSession(ctx context.Context, state *session.SessionState) (*sendSessionImpl, error) {
	// Validate state
	if err := state.Validate(); err != nil {
		return nil, fmt.Errorf("invalid session state: %w", err)
	}

	if state.Role != session.RoleSender {
		return nil, fmt.Errorf("invalid role for send session: expected sender, got %s", state.Role)
	}

	// Verify file still exists and hasn't changed
	fileInfo, err := os.Stat(state.FilePath)
	if err != nil {
		return nil, NewError(ErrFileNotFound, fmt.Sprintf("file not found: %s", state.FilePath), err)
	}

	if fileInfo.Size() != state.Manifest.FileSize {
		return nil, fmt.Errorf("file size changed: expected %d, got %d", state.Manifest.FileSize, fileInfo.Size())
	}

	// Verify file hash hasn't changed
	fileHash, err := crypto.SHA256File(state.FilePath)
	if err != nil {
		return nil, fmt.Errorf("failed to verify file hash: %w", err)
	}

	if fileHash != state.Manifest.FileHash {
		return nil, fmt.Errorf("file hash changed: file has been modified")
	}

	// Initialize Peer
	peerConfig := &webrtc.PeerConfig{
		STUNServers:  e.config.STUNServers,
		TURNServers:  convertTURNServers(e.config.TURNServers),
		ForceTURN:    e.config.ForceTURN,
		ICETimeout:   30, // seconds
	}

	peer, err := webrtc.NewPeer(state.ID, peerConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create peer: %w", err)
	}

	// Initialize Crypto (E2E encryption)
	e2e, err := crypto.NewE2EEncryption()
	if err != nil {
		return nil, NewError(ErrEncryptionFailed, "failed to initialize encryption", err)
	}

	// Create Sender
	sender, err := transfer.NewSender(state.FilePath, state.Manifest, peer, e2e, state.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to create sender: %w", err)
	}

	// Import state to restore progress
	if err := sender.ImportState(state); err != nil {
		return nil, fmt.Errorf("failed to import state: %w", err)
	}

	// Create send session implementation
	sendSession := &sendSessionImpl{
		sender:    sender,
		peer:      peer,
		crypto:    e2e,
		sessionID: state.ID,
		recipient: state.Recipient,
		config:    e.config,
	}

	return sendSession, nil
}

// NewReceiveSession creates a new receive session from a transfer token.
//
// The transfer token is a JWT containing all metadata needed to initiate the transfer:
//   - Session ID
//   - File hash, name, and size
//   - Sender's SDP offer
//   - Sender's public key for encryption
//
// The token is validated for signature and expiration (24h default) before creating
// the session. The output path can be either a directory (file will use original name)
// or a full file path.
//
// Parameters:
//   - ctx: Context for cancellation
//   - transferToken: JWT transfer token received from sender
//   - outputPath: Directory or file path where the file will be saved
//
// Returns:
//   - ReceiveSession: New receive session
//   - error: Error if token is invalid, expired, or output path is not writable
//
// Example:
//
//	// Token received from sender (via email, SMS, etc.)
//	token := "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."
//
//	// Create receive session
//	receiveSession, err := engine.NewReceiveSession(
//	    context.Background(),
//	    token,
//	    "./downloads", // Output directory
//	)
//	if err != nil {
//	    log.Fatal("Failed to create receive session:", err)
//	}
//
//	// Set up event handlers
//	receiveSession.SetOnProgress(func(stats *transfer.TransferStats) {
//	    fmt.Printf("Progress: %.2f%%\n", stats.Percentage())
//	})
//
//	// Start receiving
//	receiveSession.Start(context.Background())
func (e *Engine) NewReceiveSession(ctx context.Context, transferToken string, outputPath string) (*receiveSessionImpl, error) {
	// Validate transfer token (signature and expiration)
	tokenClaims, err := transfer.ValidateTransferToken(transferToken, e.config.JWTSecret)
	if err != nil {
		return nil, NewError(ErrInvalidToken, "invalid transfer token", err)
	}

	// Check if token is expired
	if tokenClaims.ExpiresAt != nil && tokenClaims.ExpiresAt.Before(time.Now()) {
		return nil, NewError(ErrTokenExpired, "transfer token has expired", nil)
	}

	// Parse token metadata
	sessionID := tokenClaims.SessionID
	fileHash := tokenClaims.FileHash
	fileName := tokenClaims.FileName
	fileSize := tokenClaims.FileSize

	// Determine full output file path first
	fullOutputPath := outputPath
	if outputPath == "" {
		fullOutputPath = fileName
	}

	// Check if outputPath is a directory or file path
	if outputPath != "" {
		info, err := os.Stat(outputPath)
		if err == nil {
			if info.IsDir() {
				// outputPath is an existing directory, append filename
				fullOutputPath = filepath.Join(outputPath, fileName)
			} else {
				// outputPath is an existing file, will be overwritten
				fullOutputPath = outputPath
			}
		} else if os.IsNotExist(err) {
			// outputPath doesn't exist - could be a file path or directory path
			// Check if parent directory exists
			parentDir := filepath.Dir(outputPath)
			if parentDir != "" && parentDir != "." {
				parentInfo, err := os.Stat(parentDir)
				if err != nil {
					if os.IsNotExist(err) {
						// Parent directory doesn't exist, create it
						if err := os.MkdirAll(parentDir, 0755); err != nil {
							return nil, fmt.Errorf("failed to create output directory: %w", err)
						}
					} else {
						return nil, fmt.Errorf("failed to access parent directory: %w", err)
					}
				} else if !parentInfo.IsDir() {
					return nil, fmt.Errorf("parent path is not a directory: %s", parentDir)
				}
			}
			fullOutputPath = outputPath
		} else {
			return nil, fmt.Errorf("failed to access output path: %w", err)
		}
	}

	// Create manifest from token metadata
	// Note: We don't have chunk hashes yet, they will come in TRANSFER_INIT message
	manifest := &protos.Manifest{
		Version:     transfer.ManifestVersion,
		FileName:    fileName,
		FileSize:    fileSize,
		ChunkSize:   int32(e.config.ChunkSize),
		ChunksCount: int32((fileSize + int64(e.config.ChunkSize) - 1) / int64(e.config.ChunkSize)),
		FileHash:    fileHash,
		ChunkHashes: []string{}, // Will be populated from TRANSFER_INIT
	}

	// Initialize Peer
	peerConfig := &webrtc.PeerConfig{
		STUNServers:  e.config.STUNServers,
		TURNServers:  convertTURNServers(e.config.TURNServers),
		ForceTURN:    e.config.ForceTURN,
		ICETimeout:   30, // seconds
	}

	peer, err := webrtc.NewPeer(sessionID, peerConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create peer: %w", err)
	}

	// Initialize Crypto (E2E encryption)
	e2e, err := crypto.NewE2EEncryption()
	if err != nil {
		return nil, NewError(ErrEncryptionFailed, "failed to initialize encryption", err)
	}

	// Create Receiver
	receiver, err := transfer.NewReceiver(fullOutputPath, manifest, peer, e2e, sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to create receiver: %w", err)
	}

	// Set transfer token
	receiver.TransferToken = transferToken

	// Create receive session implementation
	receiveSession := &receiveSessionImpl{
		receiver:  receiver,
		peer:      peer,
		crypto:    e2e,
		sessionID: sessionID,
		config:    e.config,
	}

	return receiveSession, nil
}

// NewSendSession creates a new send session for transferring a file.
//
// The file is validated for existence and size against the specified plan limits:
//   - PlanFree: Maximum 2 GB per file
//   - PlanPremium: Unlimited file size
//   - PlanPro: Unlimited file size
//
// A manifest is automatically created containing the file metadata and SHA-256
// hashes for all chunks. The session is initialized but not started - call
// Start() to begin the transfer.
//
// Parameters:
//   - ctx: Context for cancellation
//   - filePath: Path to the file to send (must exist and be readable)
//   - recipient: Recipient identifier (email or phone number)
//   - plan: Plan type (PlanFree, PlanPremium, or PlanPro)
//
// Returns:
//   - SendSession: New send session
//   - error: Error if file not found, file too large for plan, or initialization fails
//
// Example:
//
//	// Create send session
//	sendSession, err := engine.NewSendSession(
//	    context.Background(),
//	    "/path/to/document.pdf",
//	    "colleague@example.com",
//	    session.PlanFree,
//	)
//	if err != nil {
//	    log.Fatal("Failed to create send session:", err)
//	}
//
//	// Set up event handlers
//	sendSession.SetOnProgress(func(stats *transfer.TransferStats) {
//	    fmt.Printf("Progress: %.2f%% | Speed: %.2f MB/s\n",
//	        stats.Percentage(), stats.Speed)
//	})
//
//	sendSession.SetOnCompleted(func() {
//	    fmt.Println("Transfer completed!")
//	})
//
//	// Generate transfer token for recipient
//	metadata, _ := engine.GenerateTokenMetadata(sendSession)
//	token, _ := engine.GenerateTransferToken(metadata)
//	fmt.Println("Send this token to recipient:", token)
//
//	// Start transfer
//	sendSession.Start(context.Background())
func (e *Engine) NewSendSession(ctx context.Context, filePath string, recipient string, plan session.PlanType) (*sendSessionImpl, error) {
	// Validate file exists and is readable
	fileInfo, err := os.Stat(filePath)
	if err != nil {
		return nil, NewError(ErrFileNotFound, fmt.Sprintf("file not found: %s", filePath), err)
	}

	if fileInfo.IsDir() {
		return nil, NewError(ErrFileNotFound, "path is a directory, not a file", nil)
	}

	fileSize := fileInfo.Size()

	// Validate file size against plan limits
	if err := ValidateFileSizeForPlan(fileSize, plan); err != nil {
		return nil, err
	}

	// Create manifest
	manifest, err := transfer.CreateManifest(filePath, e.config.ChunkSize)
	if err != nil {
		return nil, fmt.Errorf("failed to create manifest: %w", err)
	}

	// Generate session ID
	sessionID := uuid.New().String()

	// Initialize Peer
	peerConfig := &webrtc.PeerConfig{
		STUNServers:  e.config.STUNServers,
		TURNServers:  convertTURNServers(e.config.TURNServers),
		ForceTURN:    e.config.ForceTURN,
		ICETimeout:   30, // seconds
	}

	peer, err := webrtc.NewPeer(sessionID, peerConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create peer: %w", err)
	}

	// Initialize Crypto (E2E encryption)
	e2e, err := crypto.NewE2EEncryption()
	if err != nil {
		return nil, NewError(ErrEncryptionFailed, "failed to initialize encryption", err)
	}

	// Create Sender
	sender, err := transfer.NewSender(filePath, manifest, peer, e2e, sessionID)
	if err != nil {
		return nil, fmt.Errorf("failed to create sender: %w", err)
	}

	// Create send session implementation
	sendSession := &sendSessionImpl{
		sender:    sender,
		peer:      peer,
		crypto:    e2e,
		sessionID: sessionID,
		recipient: recipient,
		config:    e.config,
	}

	return sendSession, nil
}

// ValidateToken validates a transfer token and returns its claims.
//
// The token is validated for:
//   - Valid JWT signature (using engine's JWTSecret)
//   - Not expired (24h default validity)
//
// This method can be used to inspect token contents before creating a receive session.
//
// Parameters:
//   - token: JWT transfer token to validate
//
// Returns:
//   - *transfer.TransferTokenClaims: Token claims if valid
//   - error: Error if token is invalid or expired
//
// Example:
//
//	// Validate token before receiving
//	claims, err := engine.ValidateToken(token)
//	if err != nil {
//	    log.Fatal("Invalid token:", err)
//	}
//
//	fmt.Printf("File: %s\n", claims.FileName)
//	fmt.Printf("Size: %.2f MB\n", float64(claims.FileSize)/(1024*1024))
//	fmt.Printf("Expires: %s\n", claims.ExpiresAt)
//
//	// Create receive session
//	receiveSession, _ := engine.NewReceiveSession(ctx, token, "./downloads")
func (e *Engine) ValidateToken(token string) (*transfer.TransferTokenClaims, error) {
	// Validate JWT signature and expiration
	claims, err := transfer.ValidateTransferToken(token, e.config.JWTSecret)
	if err != nil {
		return nil, NewError(ErrInvalidToken, "invalid transfer token", err)
	}

	// Check if token is expired
	if claims.ExpiresAt != nil && claims.ExpiresAt.Before(time.Now()) {
		return nil, NewError(ErrTokenExpired, "transfer token has expired", nil)
	}

	return claims, nil
}

// TransferTokenMetadata contains metadata needed by the signaling server to generate a token.
//
// This metadata is sent to the signaling server, which generates the JWT token
// using its own secret. This ensures the server can validate tokens without
// sharing the secret with clients.
type TransferTokenMetadata struct {
	SessionID       string // Unique session identifier
	SenderSDP       string // WebRTC SDP offer from sender
	FileHash        string // SHA-256 hash of the file
	FileName        string // Original file name
	FileSize        int64  // File size in bytes
	SenderPublicKey []byte // Sender's public key for E2E encryption
}

// GenerateTokenMetadata creates metadata for the signaling server to generate a transfer token.
//
// In production, this metadata should be sent to the signaling server, which will
// generate the JWT token using its own secret. For testing or standalone use,
// you can use GenerateTransferToken() to create the token directly.
//
// Parameters:
//   - sendSession: Active send session
//
// Returns:
//   - *TransferTokenMetadata: Metadata containing session ID, SDP, file info, etc.
//   - error: Error if metadata generation fails
//
// Example:
//
//	// Generate metadata
//	metadata, err := engine.GenerateTokenMetadata(sendSession)
//	if err != nil {
//	    log.Fatal("Failed to generate metadata:", err)
//	}
//
//	// Send to signaling server
//	token, err := signalingClient.RequestToken(metadata)
//
//	// Or generate locally for testing
//	token, err := engine.GenerateTransferToken(metadata)
func (e *Engine) GenerateTokenMetadata(sendSession SendSession) (*TransferTokenMetadata, error) {
	// Cast to implementation to access internal fields
	impl, ok := sendSession.(*sendSessionImpl)
	if !ok {
		return nil, fmt.Errorf("invalid send session type")
	}

	// Note: With signaling server, SDP exchange happens through WebSocket,
	// not through the token. We include a placeholder SDP in the token for
	// backward compatibility, but it won't be used.
	sdp := "v=0\r\no=- 0 0 IN IP4 0.0.0.0\r\ns=-\r\nt=0 0\r\n"

	// Get sender's public key for E2E encryption
	senderPublicKey := impl.crypto.GetPublicKey()

	// Create metadata
	metadata := &TransferTokenMetadata{
		SessionID:       impl.sessionID,
		SenderSDP:       sdp,
		FileHash:        impl.sender.Manifest.FileHash,
		FileName:        impl.sender.Manifest.FileName,
		FileSize:        impl.sender.Manifest.FileSize,
		SenderPublicKey: senderPublicKey,
	}

	return metadata, nil
}

// GenerateTransferToken generates a JWT transfer token (for testing or standalone use).
//
// In production, the signaling server should generate tokens using its own secret
// to prevent clients from creating arbitrary tokens. This method is provided for:
//   - Testing and development
//   - Standalone applications without a signaling server
//   - Custom token generation workflows
//
// The generated token contains all metadata needed for the receiver to initiate
// the transfer and is valid for the configured TokenValidity period (24h default).
//
// Parameters:
//   - metadata: Transfer token metadata from GenerateTokenMetadata()
//
// Returns:
//   - string: JWT transfer token
//   - error: Error if token generation fails
//
// Example:
//
//	// Generate metadata
//	metadata, err := engine.GenerateTokenMetadata(sendSession)
//	if err != nil {
//	    log.Fatal(err)
//	}
//
//	// Generate token
//	token, err := engine.GenerateTransferToken(metadata)
//	if err != nil {
//	    log.Fatal(err)
//	}
//
//	// Send token to recipient (email, SMS, QR code, etc.)
//	sendTokenToRecipient(recipient, token)
func (e *Engine) GenerateTransferToken(metadata *TransferTokenMetadata) (string, error) {
	if metadata == nil {
		return "", fmt.Errorf("metadata is required")
	}

	token, err := transfer.GenerateTransferToken(
		metadata.SessionID,
		metadata.SenderSDP,
		metadata.FileHash,
		metadata.FileName,
		metadata.FileSize,
		metadata.SenderPublicKey,
		e.config.JWTSecret,
		e.config.TokenValidity,
	)

	if err != nil {
		return "", fmt.Errorf("failed to generate transfer token: %w", err)
	}

	return token, nil
}

// Close closes the engine and releases resources.
//
// Since the engine is stateless, this is currently a no-op but is provided
// for consistency and future extensibility. It's good practice to defer
// Close() after creating an engine.
//
// Returns:
//   - error: Always returns nil
//
// Example:
//
//	engine, err := p2pengine.NewEngine(cfg)
//	if err != nil {
//	    log.Fatal(err)
//	}
//	defer engine.Close()
func (e *Engine) Close() error {
	// Engine is stateless, nothing to close
	return nil
}

// convertTURNServers converts config TURN servers to webrtc TURN servers
func convertTURNServers(configServers []config.TURNServer) []webrtc.TURNServer {
	servers := make([]webrtc.TURNServer, len(configServers))
	for i, srv := range configServers {
		servers[i] = webrtc.TURNServer{
			URLs:       srv.URLs,
			Username:   srv.Username,
			Credential: srv.Credential,
		}
	}
	return servers
}

// sendSessionImpl implements the SendSession interface
type sendSessionImpl struct {
	sender    *transfer.Sender
	peer      *webrtc.Peer
	crypto    *crypto.E2EEncryption
	sessionID string
	recipient string
	config    *config.Config
}

// ID returns the session ID
func (s *sendSessionImpl) ID() string {
	return s.sessionID
}

// Start starts the transfer
func (s *sendSessionImpl) Start(ctx context.Context) error {
	// Connect to signaling server (skip AUTH for now - TODO: implement proper token generation)
	if err := s.peer.ConnectSignaling(s.config.SignalingURL, s.sessionID, ""); err != nil {
		return fmt.Errorf("failed to connect to signaling: %w", err)
	}
	
	// Start listening for signaling messages
	go s.peer.SignalingClient.Listen(ctx)
	
	// Open data channel (sender creates the channel)
	if err := s.peer.OpenDataChannel("filetransfer"); err != nil {
		return fmt.Errorf("failed to open data channel: %w", err)
	}
	
	// Create and send SDP offer
	if err := s.peer.CreateOfferAndSignal(); err != nil {
		return fmt.Errorf("failed to create offer: %w", err)
	}
	
	// Wait for data channel to be ready
	if err := s.peer.WaitForDataChannel(30 * time.Second); err != nil {
		return fmt.Errorf("failed to wait for data channel: %w", err)
	}
	
	// Start the transfer
	return s.sender.Start(ctx)
}

// Pause pauses the transfer
func (s *sendSessionImpl) Pause() error {
	return s.sender.Pause()
}

// Cancel cancels the transfer
func (s *sendSessionImpl) Cancel() error {
	if s.sender != nil {
		return s.sender.Close()
	}
	return nil
}

// Stats returns the current transfer statistics
func (s *sendSessionImpl) Stats() *transfer.TransferStats {
	return s.sender.GetStats()
}

// ExportState exports the session state for persistence
func (s *sendSessionImpl) ExportState() (*session.SessionState, error) {
	return s.sender.ExportState()
}

// Wait waits for the transfer to complete
func (s *sendSessionImpl) Wait() error {
	// This would block until transfer completes
	// For now, return nil as the actual waiting is handled by the context
	return nil
}

// SetOnProgress sets the progress event handler
func (s *sendSessionImpl) SetOnProgress(handler func(stats *transfer.TransferStats)) {
	s.sender.OnProgress = handler
}

// SetOnError sets the error event handler
func (s *sendSessionImpl) SetOnError(handler func(err error)) {
	s.sender.OnError = handler
}

// SetOnCompleted sets the completed event handler
func (s *sendSessionImpl) SetOnCompleted(handler func()) {
	s.sender.OnCompleted = handler
}

// TransferToken returns the transfer token
func (s *sendSessionImpl) TransferToken() string {
	return s.sender.TransferToken
}

// WaitingForReceiver returns true if waiting for receiver to connect
func (s *sendSessionImpl) WaitingForReceiver() bool {
	return s.sender.WaitingForReceiver
}

// SetOnChunkSent sets the chunk sent event handler
func (s *sendSessionImpl) SetOnChunkSent(handler func(chunkIndex int)) {
	s.sender.OnChunkSent = handler
}

// SetOnChunkCompleted sets the chunk completed event handler
func (s *sendSessionImpl) SetOnChunkCompleted(handler func(chunkIndex int)) {
	s.sender.OnChunkCompleted = handler
}

// receiveSessionImpl implements the ReceiveSession interface
type receiveSessionImpl struct {
	receiver  *transfer.Receiver
	peer      *webrtc.Peer
	crypto    *crypto.E2EEncryption
	sessionID string
	config    *config.Config
}

// ID returns the session ID
func (r *receiveSessionImpl) ID() string {
	return r.sessionID
}

// Start starts the transfer
func (r *receiveSessionImpl) Start(ctx context.Context) error {
	// Connect to signaling server (skip AUTH for now - TODO: implement proper token generation)
	if err := r.peer.ConnectSignaling(r.config.SignalingURL, r.sessionID, ""); err != nil {
		return fmt.Errorf("failed to connect to signaling: %w", err)
	}
	
	// Start listening for signaling messages
	go r.peer.SignalingClient.Listen(ctx)
	
	// Wait for data channel to be ready (receiver waits for sender to create it)
	if err := r.peer.WaitForDataChannel(30 * time.Second); err != nil {
		return fmt.Errorf("failed to wait for data channel: %w", err)
	}
	
	// Start the transfer
	return r.receiver.Start(ctx)
}

// Pause pauses the transfer
func (r *receiveSessionImpl) Pause() error {
	return r.receiver.Pause()
}

// Cancel cancels the transfer
func (r *receiveSessionImpl) Cancel() error {
	if r.receiver != nil {
		return r.receiver.Cancel()
	}
	return nil
}

// Stats returns the current transfer statistics
func (r *receiveSessionImpl) Stats() *transfer.TransferStats {
	return r.receiver.GetStats()
}

// ExportState exports the session state for persistence
func (r *receiveSessionImpl) ExportState() (*session.SessionState, error) {
	return r.receiver.ExportState()
}

// Wait waits for the transfer to complete
func (r *receiveSessionImpl) Wait() error {
	// This would block until transfer completes
	// For now, return nil as the actual waiting is handled by the context
	return nil
}

// SetOnProgress sets the progress event handler
func (r *receiveSessionImpl) SetOnProgress(handler func(stats *transfer.TransferStats)) {
	r.receiver.SetOnProgress(handler)
}

// SetOnError sets the error event handler
func (r *receiveSessionImpl) SetOnError(handler func(err error)) {
	r.receiver.SetOnError(handler)
}

// SetOnCompleted sets the completed event handler
func (r *receiveSessionImpl) SetOnCompleted(handler func()) {
	r.receiver.SetOnCompleted(handler)
}

// OutputPath returns the output file path
func (r *receiveSessionImpl) OutputPath() string {
	return r.receiver.FilePath
}

// SetOnChunkReceived sets the chunk received event handler
func (r *receiveSessionImpl) SetOnChunkReceived(handler func(chunkIndex int)) {
	r.receiver.SetOnChunkReceived(handler)
}

// SetOnChunkVerified sets the chunk verified event handler
func (r *receiveSessionImpl) SetOnChunkVerified(handler func(chunkIndex int, valid bool)) {
	r.receiver.SetOnChunkVerified(handler)
}
