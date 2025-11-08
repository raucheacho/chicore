package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	p2p "github.com/raucheacho/chidrop/core/p2p-engine"
	"github.com/raucheacho/chidrop/core/p2p-engine/config"
	"github.com/raucheacho/chidrop/core/p2p-engine/session"
	"github.com/raucheacho/chidrop/core/p2p-engine/transfer"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: pause_resume <send|resume> [file_path|state_file]")
		fmt.Println("Examples:")
		fmt.Println("  pause_resume send ./large_file.zip")
		fmt.Println("  pause_resume resume ./session_state.json")
		os.Exit(1)
	}

	command := os.Args[1]

	// Initialize engine
	cfg := config.DefaultConfig()
	cfg.JWTSecret = "demo-secret-key-change-in-production"

	engine, err := p2p.NewEngine(cfg)
	if err != nil {
		log.Fatal("Failed to create engine:", err)
	}
	defer engine.Close()

	switch command {
	case "send":
		if len(os.Args) < 3 {
			log.Fatal("File path required for send command")
		}
		runSendWithPause(engine, os.Args[2])

	case "resume":
		if len(os.Args) < 3 {
			log.Fatal("State file required for resume command")
		}
		runResume(engine, os.Args[2])

	default:
		log.Fatal("Unknown command. Use 'send' or 'resume'")
	}
}

func runSendWithPause(engine *p2p.Engine, filePath string) {
	fmt.Printf("Starting transfer of: %s\n", filePath)
	fmt.Println("Transfer will automatically pause after 30 seconds to demonstrate pause/resume")

	// Create send session
	sendSession, err := engine.NewSendSession(
		context.Background(),
		filePath,
		"demo@example.com",
		session.PlanFree,
	)
	if err != nil {
		log.Fatal("Failed to create send session:", err)
	}

	// Set up event handlers
	sendSession.SetOnProgress(func(stats *transfer.TransferStats) {
		fmt.Printf("\rProgress: %.2f%% | Speed: %.2f MB/s",
			stats.Percentage(),
			stats.Speed,
		)
	})

	sendSession.SetOnChunkCompleted(func(chunkIndex int) {
		fmt.Printf("\nChunk %d completed\n", chunkIndex)
	})

	sendSession.SetOnError(func(err error) {
		log.Printf("Error: %v\n", err)
	})

	sendSession.SetOnCompleted(func() {
		fmt.Println("\nTransfer completed!")
	})

	// Generate token
	metadata, err := engine.GenerateTokenMetadata(sendSession)
	if err != nil {
		log.Fatal("Failed to generate token metadata:", err)
	}

	token, err := engine.GenerateTransferToken(metadata)
	if err != nil {
		log.Fatal("Failed to generate transfer token:", err)
	}

	fmt.Println("\nTransfer Token:", token)

	// Start transfer
	ctx := context.Background()
	if err := sendSession.Start(ctx); err != nil {
		log.Fatal("Transfer failed:", err)
	}

	// Pause after 30 seconds
	time.Sleep(30 * time.Second)

	fmt.Println("\n\nPausing transfer...")
	if err := sendSession.Pause(); err != nil {
		log.Fatal("Failed to pause:", err)
	}

	// Export state
	state, err := sendSession.ExportState()
	if err != nil {
		log.Fatal("Failed to export state:", err)
	}

	// Save state to file
	stateJSON, err := state.ToJSON()
	if err != nil {
		log.Fatal("Failed to serialize state:", err)
	}

	stateFile := "session_state.json"
	if err := os.WriteFile(stateFile, stateJSON, 0644); err != nil {
		log.Fatal("Failed to save state:", err)
	}

	fmt.Printf("\nSession state saved to: %s\n", stateFile)
	fmt.Printf("Resume with: pause_resume resume %s\n", stateFile)
	fmt.Printf("\nSession ID: %s\n", sendSession.ID())
	fmt.Printf("Progress: %.2f%%\n", sendSession.Stats().Percentage())
}

func runResume(engine *p2p.Engine, stateFile string) {
	fmt.Printf("Resuming transfer from: %s\n", stateFile)

	// Load state from file
	stateJSON, err := os.ReadFile(stateFile)
	if err != nil {
		log.Fatal("Failed to read state file:", err)
	}

	// Deserialize state
	state, err := session.SessionStateFromJSON(stateJSON)
	if err != nil {
		log.Fatal("Failed to deserialize state:", err)
	}

	// Validate state
	if err := state.Validate(); err != nil {
		log.Fatal("Invalid state:", err)
	}

	fmt.Printf("Session ID: %s\n", state.ID)
	fmt.Printf("File: %s\n", state.FilePath)
	fmt.Printf("Previous progress: %.2f%%\n", 
		float64(len(state.ReceivedChunks))/float64(state.Manifest.ChunksCount)*100)

	// Resume session
	var resumedSession p2p.Session
	if state.Role == session.RoleSender {
		sendSession, err := engine.ResumeSendSession(context.Background(), state)
		if err != nil {
			log.Fatal("Failed to resume send session:", err)
		}
		resumedSession = sendSession

		// Set up event handlers
		sendSession.SetOnProgress(func(stats *transfer.TransferStats) {
			fmt.Printf("\rProgress: %.2f%% | Speed: %.2f MB/s",
				stats.Percentage(),
				stats.Speed,
			)
		})

		sendSession.SetOnChunkCompleted(func(chunkIndex int) {
			fmt.Printf("\nChunk %d completed\n", chunkIndex)
		})

		sendSession.SetOnCompleted(func() {
			fmt.Println("\nTransfer completed!")
		})

	} else {
		receiveSession, err := engine.ResumeReceiveSession(context.Background(), state)
		if err != nil {
			log.Fatal("Failed to resume receive session:", err)
		}
		resumedSession = receiveSession

		// Set up event handlers
		receiveSession.SetOnProgress(func(stats *transfer.TransferStats) {
			fmt.Printf("\rProgress: %.2f%% | Speed: %.2f MB/s",
				stats.Percentage(),
				stats.Speed,
			)
		})

		receiveSession.SetOnChunkVerified(func(chunkIndex int, valid bool) {
			if !valid {
				fmt.Printf("\nChunk %d failed verification\n", chunkIndex)
			}
		})

		receiveSession.SetOnCompleted(func() {
			fmt.Println("\nTransfer completed!")
			fmt.Printf("File saved to: %s\n", receiveSession.OutputPath())
		})
	}

	// Set common error handler
	resumedSession.SetOnError(func(err error) {
		log.Printf("Error: %v\n", err)
	})

	// Start resumed transfer
	fmt.Println("\nResuming transfer...")
	ctx := context.Background()
	if err := resumedSession.Start(ctx); err != nil {
		log.Fatal("Transfer failed:", err)
	}

	// Wait for completion
	if err := resumedSession.Wait(); err != nil {
		log.Fatal("Transfer failed:", err)
	}

	// Clean up state file
	os.Remove(stateFile)
	fmt.Println("\nSession state file removed")
}
