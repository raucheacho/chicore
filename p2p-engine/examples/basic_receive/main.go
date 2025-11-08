package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	p2p "github.com/raucheacho/chidrop/core/p2p-engine"
	"github.com/raucheacho/chidrop/core/p2p-engine/config"
	"github.com/raucheacho/chidrop/core/p2p-engine/transfer"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: basic_receive <transfer_token> [output_directory]")
		fmt.Println("Example: basic_receive eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9... ./downloads")
		os.Exit(1)
	}

	transferToken := os.Args[1]
	outputPath := "./downloads"
	if len(os.Args) >= 3 {
		outputPath = os.Args[2]
	}

	// Initialize engine with default config
	cfg := config.DefaultConfig()
	cfg.JWTSecret = "demo-secret-key-change-in-production"

	engine, err := p2p.NewEngine(cfg)
	if err != nil {
		log.Fatal("Failed to create engine:", err)
	}
	defer engine.Close()

	// Validate token first
	claims, err := engine.ValidateToken(transferToken)
	if err != nil {
		log.Fatal("Invalid transfer token:", err)
	}

	fmt.Printf("Receiving file: %s\n", claims.FileName)
	fmt.Printf("File size: %.2f MB\n", float64(claims.FileSize)/(1024*1024))
	fmt.Printf("Output directory: %s\n", outputPath)

	// Create receive session
	receiveSession, err := engine.NewReceiveSession(
		context.Background(),
		transferToken,
		outputPath,
	)
	if err != nil {
		log.Fatal("Failed to create receive session:", err)
	}

	// Set up event handlers
	setupEventHandlers(receiveSession)

	// Handle graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-sigChan
		fmt.Println("\nReceived interrupt signal, pausing transfer...")
		if err := receiveSession.Pause(); err != nil {
			log.Printf("Failed to pause: %v\n", err)
		}

		// Export state for resume
		state, err := receiveSession.ExportState()
		if err != nil {
			log.Printf("Failed to export state: %v\n", err)
		} else {
			stateJSON, _ := state.ToJSON()
			fmt.Printf("Session state (save this to resume later):\n%s\n", string(stateJSON))
		}

		cancel()
	}()

	// Start receiving
	fmt.Println("\nStarting transfer...")
	if err := receiveSession.Start(ctx); err != nil {
		log.Fatal("Transfer failed:", err)
	}

	// Wait for completion or cancellation
	<-ctx.Done()
	fmt.Println("Transfer session ended")
}

func setupEventHandlers(session p2p.ReceiveSession) {
	// Progress updates
	session.SetOnProgress(func(stats *transfer.TransferStats) {
		fmt.Printf("\rProgress: %.2f%% | Speed: %.2f MB/s | ETA: %s",
			stats.Percentage(),
			stats.Speed,
			stats.ETA,
		)
	})

	// Chunk received
	session.SetOnChunkReceived(func(chunkIndex int) {
		// Uncomment for detailed logging
		// log.Printf("Chunk %d received, verifying...\n", chunkIndex)
	})

	// Chunk verified
	session.SetOnChunkVerified(func(chunkIndex int, valid bool) {
		if valid {
			// Uncomment for detailed logging
			// fmt.Printf("\nChunk %d verified successfully\n", chunkIndex)
		} else {
			fmt.Printf("\nChunk %d failed verification, requesting retry\n", chunkIndex)
		}
	})

	// Error handling
	session.SetOnError(func(err error) {
		fmt.Printf("\nError: %v\n", err)

		// Check error type
		if p2pErr, ok := err.(*p2p.P2PError); ok {
			switch p2pErr.Code {
			case p2p.ErrConnectionFailed:
				fmt.Println("Connection failed. Check your network connection.")
			case p2p.ErrDiskFull:
				fmt.Println("Disk full. Free up space and resume transfer.")
			case p2p.ErrChunkVerificationFailed:
				fmt.Println("Chunk verification failed. Requesting retry...")
			case p2p.ErrPeerDisconnected:
				fmt.Println("Sender disconnected. Waiting for reconnection...")
			default:
				fmt.Printf("P2P error: %v\n", p2pErr)
			}
		}
	})

	// Transfer completed
	session.SetOnCompleted(func() {
		fmt.Println("\n\nTransfer completed successfully!")
		fmt.Printf("File saved to: %s\n", session.OutputPath())
		fmt.Printf("Session ID: %s\n", session.ID())
	})
}
