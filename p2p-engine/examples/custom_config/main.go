package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	p2p "github.com/raucheacho/chidrop/core/p2p-engine"
	"github.com/raucheacho/chidrop/core/p2p-engine/config"
	"github.com/raucheacho/chidrop/core/p2p-engine/session"
	"github.com/raucheacho/chidrop/core/p2p-engine/transfer"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Println("Usage: custom_config <file_path> <recipient_email>")
		fmt.Println("Example: custom_config ./video.mp4 user@example.com")
		os.Exit(1)
	}

	filePath := os.Args[1]
	recipient := os.Args[2]

	// Create custom configuration
	cfg := createCustomConfig()

	// Validate configuration
	if err := cfg.Validate(); err != nil {
		log.Fatal("Invalid configuration:", err)
	}

	// Display configuration
	displayConfig(cfg)

	// Initialize engine with custom config
	engine, err := p2p.NewEngine(cfg)
	if err != nil {
		log.Fatal("Failed to create engine:", err)
	}
	defer engine.Close()

	fmt.Printf("\nSending file: %s\n", filePath)
	fmt.Printf("Recipient: %s\n", recipient)

	// Create send session
	sendSession, err := engine.NewSendSession(
		context.Background(),
		filePath,
		recipient,
		session.PlanPremium, // Using premium plan for larger files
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
	fmt.Println("Transfer Token:")
	fmt.Println(token)
	fmt.Println(strings.Repeat("=", 60) + "\n")

	// Start transfer
	fmt.Println("Starting transfer with custom configuration...")
	ctx := context.Background()
	if err := sendSession.Start(ctx); err != nil {
		log.Fatal("Transfer failed:", err)
	}

	// Wait for completion
	if err := sendSession.Wait(); err != nil {
		log.Fatal("Transfer failed:", err)
	}
}

func createCustomConfig() *config.Config {
	return &config.Config{
		// Larger chunks for better performance with large files
		ChunkSize: 32 * 1024 * 1024, // 32 MB (default is 16 MB)

		// Larger window for high-bandwidth connections
		WindowSize: 20, // 20 chunks in flight (default is 10)

		// More retries for unreliable connections
		MaxRetries: 5, // 5 retries per chunk (default is 3)

		// Longer retry timeout
		RetryTimeout: 10 * time.Second, // 10s (default is 5s)

		// Bandwidth limit (optional)
		MaxRate: 10 * 1024 * 1024, // 10 MB/s limit (0 = unlimited)

		// STUN servers for NAT traversal
		STUNServers: []string{
			"stun:stun.l.google.com:19302",
			"stun:stun1.l.google.com:19302",
			"stun:stun2.l.google.com:19302",
		},

		// TURN servers for relay (when direct connection fails)
		TURNServers: []config.TURNServer{
			{
				URLs:       []string{"turn:turn.example.com:3478"},
				Username:   "your-turn-username",
				Credential: "your-turn-password",
			},
		},

		// Force TURN relay (useful for testing or restrictive networks)
		ForceTURN: false,

		// Signaling server URL
		SignalingURL: "wss://signal.example.com",

		// JWT secret for token generation/validation
		JWTSecret: "your-production-secret-key",

		// Token validity period
		TokenValidity: 48 * time.Hour, // 48 hours (default is 24h)

		// Premium plan limits (unlimited)
		MaxFileSize:  0, // 0 = unlimited
		MaxTransfers: 0, // 0 = unlimited
	}
}

func displayConfig(cfg *config.Config) {
	fmt.Println("\n" + strings.Repeat("=", 60))
	fmt.Println("Custom Configuration:")
	fmt.Println(strings.Repeat("=", 60))
	fmt.Printf("Chunk Size:      %d MB\n", cfg.ChunkSize/(1024*1024))
	fmt.Printf("Window Size:     %d chunks\n", cfg.WindowSize)
	fmt.Printf("Max Retries:     %d\n", cfg.MaxRetries)
	fmt.Printf("Retry Timeout:   %s\n", cfg.RetryTimeout)
	if cfg.MaxRate > 0 {
		fmt.Printf("Bandwidth Limit: %.2f MB/s\n", float64(cfg.MaxRate)/(1024*1024))
	} else {
		fmt.Println("Bandwidth Limit: Unlimited")
	}
	fmt.Printf("STUN Servers:    %d configured\n", len(cfg.STUNServers))
	fmt.Printf("TURN Servers:    %d configured\n", len(cfg.TURNServers))
	fmt.Printf("Force TURN:      %v\n", cfg.ForceTURN)
	fmt.Printf("Token Validity:  %s\n", cfg.TokenValidity)
	if cfg.MaxFileSize > 0 {
		fmt.Printf("Max File Size:   %.2f GB\n", float64(cfg.MaxFileSize)/(1024*1024*1024))
	} else {
		fmt.Println("Max File Size:   Unlimited")
	}
	fmt.Println(strings.Repeat("=", 60))
}

func setupEventHandlers(session p2p.SendSession) {
	var lastUpdate time.Time

	// Progress updates (throttled to every 2 seconds)
	session.SetOnProgress(func(stats *transfer.TransferStats) {
		if time.Since(lastUpdate) < 2*time.Second {
			return
		}
		lastUpdate = time.Now()

		fmt.Printf("\rProgress: %.2f%% | Speed: %.2f MB/s | ETA: %s | Chunks: %d/%d",
			stats.Percentage(),
			stats.Speed,
			stats.ETA,
			stats.ChunksSent,
			stats.ChunksTotal,
		)
	})

	// Chunk completed
	session.SetOnChunkCompleted(func(chunkIndex int) {
		// Log every 10th chunk
		if chunkIndex%10 == 0 {
			fmt.Printf("\nChunk %d completed\n", chunkIndex)
		}
	})

	// Error handling with detailed logging
	session.SetOnError(func(err error) {
		fmt.Printf("\n[ERROR] %v\n", err)

		if p2pErr, ok := err.(*p2p.P2PError); ok {
			switch p2pErr.Code {
			case p2p.ErrConnectionFailed:
				fmt.Println("→ Check network connection and firewall settings")
			case p2p.ErrICETimeout:
				fmt.Println("→ ICE gathering timeout. Consider using TURN relay")
			case p2p.ErrNetworkTimeout:
				fmt.Println("→ Network timeout. Transfer will retry automatically")
			case p2p.ErrPeerDisconnected:
				fmt.Println("→ Peer disconnected. Waiting for reconnection...")
			default:
				fmt.Printf("→ Error code: %d\n", p2pErr.Code)
			}
		}
	})

	// Transfer completed
	session.SetOnCompleted(func() {
		stats := session.Stats()
		duration := time.Since(stats.StartTime)

		fmt.Println("\n\n" + strings.Repeat("=", 60))
		fmt.Println("Transfer Completed Successfully!")
		fmt.Println(strings.Repeat("=", 60))
		fmt.Printf("Session ID:      %s\n", session.ID())
		fmt.Printf("Total Size:      %.2f MB\n", float64(stats.BytesTotal)/(1024*1024))
		fmt.Printf("Duration:        %s\n", duration.Round(time.Second))
		fmt.Printf("Average Speed:   %.2f MB/s\n", stats.Speed)
		fmt.Printf("Chunks Sent:     %d\n", stats.ChunksSent)
		fmt.Printf("Chunks Dropped:  %d\n", stats.ChunksDropped)
		fmt.Println(strings.Repeat("=", 60))
	})
}
