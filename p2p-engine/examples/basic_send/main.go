package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	p2p "github.com/raucheacho/chidrop/core/p2p-engine"
	"github.com/raucheacho/chidrop/core/p2p-engine/config"
	"github.com/raucheacho/chidrop/core/p2p-engine/session"
	"github.com/raucheacho/chidrop/core/p2p-engine/transfer"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Println("Usage: basic_send <file_path> <recipient_email>")
		fmt.Println("Example: basic_send ./document.pdf user@example.com")
		os.Exit(1)
	}

	filePath := os.Args[1]
	recipient := os.Args[2]

	// Initialize engine with default config
	cfg := config.DefaultConfig()
	cfg.JWTSecret = "demo-secret-key-change-in-production"

	engine, err := p2p.NewEngine(cfg)
	if err != nil {
		log.Fatal("Failed to create engine:", err)
	}
	defer engine.Close()

	fmt.Printf("Sending file: %s\n", filePath)
	fmt.Printf("Recipient: %s\n", recipient)

	// Create send session
	sendSession, err := engine.NewSendSession(
		context.Background(),
		filePath,
		recipient,
		session.PlanFree,
	)
	if err != nil {
		log.Fatal("Failed to create send session:", err)
	}

	// Set up event handlers
	setupEventHandlers(sendSession)

	// Generate transfer token
	metadata, err := engine.GenerateTokenMetadata(sendSession)
	if err != nil {
		log.Fatal("Failed to generate token metadata:", err)
	}

	token, err := engine.GenerateTransferToken(metadata)
	if err != nil {
		log.Fatal("Failed to generate transfer token:", err)
	}

	fmt.Println("\n" + strings.Repeat("=", 60))
	fmt.Println("Transfer Token (send this to recipient):")
	fmt.Println(token)
	fmt.Println(strings.Repeat("=", 60) + "\n")

	// Handle graceful shutdown
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)

	go func() {
		<-sigChan
		fmt.Println("\nReceived interrupt signal, pausing transfer...")
		if err := sendSession.Pause(); err != nil {
			log.Printf("Failed to pause: %v\n", err)
		}

		// Export state for resume
		state, err := sendSession.ExportState()
		if err != nil {
			log.Printf("Failed to export state: %v\n", err)
		} else {
			stateJSON, _ := state.ToJSON()
			fmt.Printf("Session state (save this to resume later):\n%s\n", string(stateJSON))
		}

		cancel()
	}()

	// Start transfer
	fmt.Println("Starting transfer...")
	if err := sendSession.Start(ctx); err != nil {
		log.Fatal("Transfer failed:", err)
	}

	// Wait for completion or cancellation
	<-ctx.Done()
	fmt.Println("Transfer session ended")
}

func setupEventHandlers(session p2p.SendSession) {
	// Progress updates
	session.SetOnProgress(func(stats *transfer.TransferStats) {
		fmt.Printf("\rProgress: %.2f%% | Speed: %.2f MB/s | ETA: %s",
			stats.Percentage(),
			stats.Speed,
			stats.ETA,
		)
	})

	// Chunk sent
	session.SetOnChunkSent(func(chunkIndex int) {
		// Uncomment for detailed logging
		// log.Printf("Chunk %d sent\n", chunkIndex)
	})

	// Chunk completed (acknowledged)
	session.SetOnChunkCompleted(func(chunkIndex int) {
		fmt.Printf("\nChunk %d completed and acknowledged\n", chunkIndex)
	})

	// Error handling
	session.SetOnError(func(err error) {
		fmt.Printf("\nError: %v\n", err)

		// Check error type
		if p2pErr, ok := err.(*p2p.P2PError); ok {
			switch p2pErr.Code {
			case p2p.ErrConnectionFailed:
				fmt.Println("Connection failed. Check your network connection.")
			case p2p.ErrPeerDisconnected:
				fmt.Println("Receiver disconnected. Transfer will resume when they reconnect.")
			case p2p.ErrNetworkTimeout:
				fmt.Println("Network timeout. Retrying...")
			default:
				fmt.Printf("P2P error: %v\n", p2pErr)
			}
		}
	})

	// Transfer completed
	session.SetOnCompleted(func() {
		fmt.Println("\n\nTransfer completed successfully!")
		fmt.Printf("Session ID: %s\n", session.ID())
	})
}
