package p2pengine

import (
	"context"

	"github.com/raucheacho/chidrop/core/p2p-engine/session"
	"github.com/raucheacho/chidrop/core/p2p-engine/transfer"
)

// Session is the base interface for all transfer sessions.
//
// Sessions are event-driven and stateless. Client applications set event handlers
// to respond to progress updates, errors, and completion. Session state can be
// exported for persistence and later resumed.
//
// All sessions support:
//   - Starting and pausing transfers
//   - Exporting state for resume functionality
//   - Progress tracking with statistics
//   - Error handling
//   - Completion notifications
type Session interface {
	// ID returns the unique session identifier (UUID).
	ID() string

	// Start starts the transfer. This is non-blocking and returns immediately.
	// Use event handlers to track progress and completion.
	Start(ctx context.Context) error

	// Pause pauses the transfer. Use ExportState() to save progress for later resume.
	Pause() error

	// Cancel cancels the transfer and releases resources.
	Cancel() error

	// Stats returns the current transfer statistics including bytes transferred,
	// speed, ETA, and chunk counts.
	Stats() *transfer.TransferStats

	// ExportState exports the current session state for persistence.
	// Client applications should serialize this state (using ToJSON()) and
	// save it to a database or file for resume functionality.
	ExportState() (*session.SessionState, error)

	// Wait blocks until the transfer completes or fails.
	Wait() error

	// SetOnProgress sets the event handler called periodically during transfer
	// with updated statistics. Called approximately every 500ms.
	SetOnProgress(handler func(stats *transfer.TransferStats))

	// SetOnError sets the event handler called when an error occurs.
	// The transfer may continue after some errors (e.g., retryable network errors).
	SetOnError(handler func(err error))

	// SetOnCompleted sets the event handler called when the transfer completes successfully.
	SetOnCompleted(handler func())
}

// SendSession is the interface for sending files.
//
// In addition to the base Session interface, SendSession provides:
//   - Access to the transfer token for sharing with recipients
//   - Status of whether waiting for receiver to connect
//   - Chunk-level event handlers for detailed progress tracking
//
// Example:
//
//	sendSession, err := engine.NewSendSession(ctx, filePath, recipient, plan)
//	if err != nil {
//	    log.Fatal(err)
//	}
//
//	// Set up event handlers
//	sendSession.SetOnProgress(func(stats *transfer.TransferStats) {
//	    fmt.Printf("Progress: %.2f%%\n", stats.Percentage())
//	})
//
//	sendSession.SetOnChunkCompleted(func(chunkIndex int) {
//	    fmt.Printf("Chunk %d completed\n", chunkIndex)
//	})
//
//	// Start transfer
//	sendSession.Start(ctx)
type SendSession interface {
	Session

	// TransferToken returns the JWT transfer token for this session.
	// This token should be sent to the recipient (via email, SMS, QR code, etc.)
	// and is valid for 24 hours by default.
	TransferToken() string

	// WaitingForReceiver returns true if the sender is waiting for the receiver
	// to connect. The session will remain active until the token expires (24h).
	WaitingForReceiver() bool

	// SetOnChunkSent sets the event handler called when a chunk is sent to the
	// receiver (before acknowledgment). Useful for detailed progress tracking.
	SetOnChunkSent(handler func(chunkIndex int))

	// SetOnChunkCompleted sets the event handler called when a chunk is
	// acknowledged by the receiver. This indicates the chunk was received,
	// decrypted, and verified successfully.
	SetOnChunkCompleted(handler func(chunkIndex int))
}

// ReceiveSession is the interface for receiving files.
//
// In addition to the base Session interface, ReceiveSession provides:
//   - Access to the output file path
//   - Chunk-level event handlers for verification status
//
// Example:
//
//	receiveSession, err := engine.NewReceiveSession(ctx, token, outputPath)
//	if err != nil {
//	    log.Fatal(err)
//	}
//
//	// Set up event handlers
//	receiveSession.SetOnProgress(func(stats *transfer.TransferStats) {
//	    fmt.Printf("Progress: %.2f%%\n", stats.Percentage())
//	})
//
//	receiveSession.SetOnChunkVerified(func(chunkIndex int, valid bool) {
//	    if !valid {
//	        fmt.Printf("Chunk %d failed verification\n", chunkIndex)
//	    }
//	})
//
//	receiveSession.SetOnCompleted(func() {
//	    fmt.Printf("File saved to: %s\n", receiveSession.OutputPath())
//	})
//
//	// Start receiving
//	receiveSession.Start(ctx)
type ReceiveSession interface {
	Session

	// OutputPath returns the full path where the received file will be saved.
	OutputPath() string

	// SetOnChunkReceived sets the event handler called when a chunk is received
	// (before verification). Useful for tracking reception progress.
	SetOnChunkReceived(handler func(chunkIndex int))

	// SetOnChunkVerified sets the event handler called when a chunk is verified.
	// The valid parameter indicates whether the chunk passed SHA-256 hash verification.
	// If false, the chunk will be automatically re-requested from the sender.
	SetOnChunkVerified(handler func(chunkIndex int, valid bool))
}
