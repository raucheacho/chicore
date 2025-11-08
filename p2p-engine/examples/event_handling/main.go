package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	p2p "github.com/raucheacho/chidrop/core/p2p-engine"
	"github.com/raucheacho/chidrop/core/p2p-engine/config"
	"github.com/raucheacho/chidrop/core/p2p-engine/session"
	"github.com/raucheacho/chidrop/core/p2p-engine/transfer"
)

// TransferMetrics collects detailed metrics about the transfer
type TransferMetrics struct {
	SessionID        string        `json:"session_id"`
	StartTime        time.Time     `json:"start_time"`
	EndTime          time.Time     `json:"end_time"`
	Duration         time.Duration `json:"duration"`
	BytesTotal       int64         `json:"bytes_total"`
	ChunksTotal      int           `json:"chunks_total"`
	ChunksSent       int           `json:"chunks_sent"`
	ChunksDropped    int           `json:"chunks_dropped"`
	AverageSpeed     float64       `json:"average_speed"`
	PeakSpeed        float64       `json:"peak_speed"`
	RetryCount       int           `json:"retry_count"`
	ErrorCount       int           `json:"error_count"`
	ProgressUpdates  int           `json:"progress_updates"`
	mu               sync.Mutex
}

// ProgressMilestone tracks when milestones are reached
type ProgressMilestone struct {
	Percentage int
	Timestamp  time.Time
	Speed      float64
}

func main() {
	if len(os.Args) < 3 {
		fmt.Println("Usage: event_handling <file_path> <recipient_email>")
		fmt.Println("Example: event_handling ./document.pdf user@example.com")
		os.Exit(1)
	}

	filePath := os.Args[1]
	recipient := os.Args[2]

	// Initialize engine
	cfg := config.DefaultConfig()
	cfg.JWTSecret = "demo-secret-key-change-in-production"

	engine, err := p2p.NewEngine(cfg)
	if err != nil {
		log.Fatal("Failed to create engine:", err)
	}
	defer engine.Close()

	fmt.Printf("Sending file: %s\n", filePath)
	fmt.Printf("Recipient: %s\n", recipient)
	fmt.Println("\nThis example demonstrates comprehensive event handling and metrics collection")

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

	// Initialize metrics
	metrics := &TransferMetrics{
		SessionID: sendSession.ID(),
		StartTime: time.Now(),
	}

	// Track milestones
	milestones := make([]ProgressMilestone, 0)
	var milestonesMu sync.Mutex

	// Set up comprehensive event handlers
	setupComprehensiveEventHandlers(sendSession, metrics, &milestones, &milestonesMu)

	// Generate transfer token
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
	fmt.Println("\nStarting transfer...")
	ctx := context.Background()
	if err := sendSession.Start(ctx); err != nil {
		log.Fatal("Transfer failed:", err)
	}

	// Wait for completion
	if err := sendSession.Wait(); err != nil {
		log.Fatal("Transfer failed:", err)
	}

	// Display final metrics
	displayMetrics(metrics, milestones)

	// Save metrics to file
	saveMetrics(metrics, milestones)
}

func setupComprehensiveEventHandlers(
	session p2p.SendSession,
	metrics *TransferMetrics,
	milestones *[]ProgressMilestone,
	milestonesMu *sync.Mutex,
) {
	var lastMilestone int

	// OnProgress: Track detailed progress metrics
	session.SetOnProgress(func(stats *transfer.TransferStats) {
		metrics.mu.Lock()
		metrics.ProgressUpdates++
		metrics.BytesTotal = stats.BytesTotal
		metrics.ChunksTotal = stats.ChunksTotal
		metrics.ChunksSent = stats.ChunksSent
		metrics.ChunksDropped = stats.ChunksDropped

		// Update average speed
		if metrics.AverageSpeed == 0 {
			metrics.AverageSpeed = stats.Speed
		} else {
			metrics.AverageSpeed = (metrics.AverageSpeed + stats.Speed) / 2
		}

		// Track peak speed
		if stats.Speed > metrics.PeakSpeed {
			metrics.PeakSpeed = stats.Speed
		}
		metrics.mu.Unlock()

		// Display progress
		fmt.Printf("\rProgress: %.2f%% | Speed: %.2f MB/s | ETA: %s | Chunks: %d/%d",
			stats.Percentage(),
			stats.Speed,
			stats.ETA,
			stats.ChunksSent,
			stats.ChunksTotal,
		)

		// Track milestones (every 25%)
		percentage := int(stats.Percentage())
		milestone := (percentage / 25) * 25

		if milestone > lastMilestone && milestone > 0 {
			milestonesMu.Lock()
			*milestones = append(*milestones, ProgressMilestone{
				Percentage: milestone,
				Timestamp:  time.Now(),
				Speed:      stats.Speed,
			})
			milestonesMu.Unlock()

			fmt.Printf("\n[MILESTONE] %d%% complete at %.2f MB/s\n", milestone, stats.Speed)
			lastMilestone = milestone

			// Auto-save state at milestones
			saveSessionState(session, milestone)
		}
	})

	// OnChunkSent: Log chunk transmission
	session.SetOnChunkSent(func(chunkIndex int) {
		// Detailed logging (can be disabled for production)
		if chunkIndex%50 == 0 {
			log.Printf("[CHUNK SENT] Chunk %d transmitted\n", chunkIndex)
		}
	})

	// OnChunkCompleted: Track successful chunks
	session.SetOnChunkCompleted(func(chunkIndex int) {
		// Log every 50th chunk
		if chunkIndex%50 == 0 {
			fmt.Printf("\n[CHUNK ACK] Chunk %d acknowledged by receiver\n", chunkIndex)
		}
	})

	// OnError: Comprehensive error handling
	session.SetOnError(func(err error) {
		metrics.mu.Lock()
		metrics.ErrorCount++
		metrics.mu.Unlock()

		fmt.Printf("\n[ERROR] %v\n", err)

		// Log error details
		log.Printf("[ERROR] Session %s: %v\n", session.ID(), err)

		// Handle specific error types
		if p2pErr, ok := err.(*p2p.P2PError); ok {
			switch p2pErr.Code {
			case p2p.ErrConnectionFailed:
				fmt.Println("→ Connection failed. Attempting to reconnect...")
				metrics.mu.Lock()
				metrics.RetryCount++
				metrics.mu.Unlock()

			case p2p.ErrNetworkTimeout:
				fmt.Println("→ Network timeout. Retrying...")
				metrics.mu.Lock()
				metrics.RetryCount++
				metrics.mu.Unlock()

			case p2p.ErrChunkVerificationFailed:
				fmt.Println("→ Chunk verification failed. Requesting retry...")
				metrics.mu.Lock()
				metrics.RetryCount++
				metrics.mu.Unlock()

			case p2p.ErrPeerDisconnected:
				fmt.Println("→ Peer disconnected. Waiting for reconnection...")

			default:
				fmt.Printf("→ Error code: %d\n", p2pErr.Code)
			}
		}

		// Save error state
		saveErrorState(session, err)
	})

	// OnCompleted: Finalize metrics and cleanup
	session.SetOnCompleted(func() {
		metrics.mu.Lock()
		metrics.EndTime = time.Now()
		metrics.Duration = metrics.EndTime.Sub(metrics.StartTime)
		metrics.mu.Unlock()

		fmt.Println("\n\n[COMPLETED] Transfer finished successfully!")
		log.Printf("[COMPLETED] Session %s completed in %s\n",
			session.ID(),
			metrics.Duration.Round(time.Second),
		)
	})
}

func saveSessionState(session p2p.SendSession, milestone int) {
	state, err := session.ExportState()
	if err != nil {
		log.Printf("Failed to export state at %d%%: %v\n", milestone, err)
		return
	}

	stateJSON, err := state.ToJSON()
	if err != nil {
		log.Printf("Failed to serialize state: %v\n", err)
		return
	}

	filename := fmt.Sprintf("session_state_%d_percent.json", milestone)
	if err := os.WriteFile(filename, stateJSON, 0644); err != nil {
		log.Printf("Failed to save state: %v\n", err)
		return
	}

	log.Printf("[STATE SAVED] Session state saved to %s\n", filename)
}

func saveErrorState(session p2p.SendSession, err error) {
	state, exportErr := session.ExportState()
	if exportErr != nil {
		log.Printf("Failed to export error state: %v\n", exportErr)
		return
	}

	stateJSON, serErr := state.ToJSON()
	if serErr != nil {
		log.Printf("Failed to serialize error state: %v\n", serErr)
		return
	}

	filename := fmt.Sprintf("session_error_%d.json", time.Now().Unix())
	if writeErr := os.WriteFile(filename, stateJSON, 0644); writeErr != nil {
		log.Printf("Failed to save error state: %v\n", writeErr)
		return
	}

	log.Printf("[ERROR STATE] Saved to %s\n", filename)
}

func displayMetrics(metrics *TransferMetrics, milestones []ProgressMilestone) {
	fmt.Println("\n\n" + strings.Repeat("=", 70))
	fmt.Println("Transfer Metrics Summary")
	fmt.Println(strings.Repeat("=", 70))

	fmt.Printf("Session ID:         %s\n", metrics.SessionID)
	fmt.Printf("Duration:           %s\n", metrics.Duration.Round(time.Second))
	fmt.Printf("Total Size:         %.2f MB\n", float64(metrics.BytesTotal)/(1024*1024))
	fmt.Printf("Chunks Total:       %d\n", metrics.ChunksTotal)
	fmt.Printf("Chunks Sent:        %d\n", metrics.ChunksSent)
	fmt.Printf("Chunks Dropped:     %d\n", metrics.ChunksDropped)
	fmt.Printf("Average Speed:      %.2f MB/s\n", metrics.AverageSpeed)
	fmt.Printf("Peak Speed:         %.2f MB/s\n", metrics.PeakSpeed)
	fmt.Printf("Retry Count:        %d\n", metrics.RetryCount)
	fmt.Printf("Error Count:        %d\n", metrics.ErrorCount)
	fmt.Printf("Progress Updates:   %d\n", metrics.ProgressUpdates)

	if len(milestones) > 0 {
		fmt.Println("\nProgress Milestones:")
		for _, m := range milestones {
			elapsed := m.Timestamp.Sub(metrics.StartTime)
			fmt.Printf("  %d%% at %s (%.2f MB/s)\n",
				m.Percentage,
				elapsed.Round(time.Second),
				m.Speed,
			)
		}
	}

	fmt.Println(strings.Repeat("=", 70))
}

func saveMetrics(metrics *TransferMetrics, milestones []ProgressMilestone) {
	type MetricsReport struct {
		Metrics    *TransferMetrics    `json:"metrics"`
		Milestones []ProgressMilestone `json:"milestones"`
	}

	report := MetricsReport{
		Metrics:    metrics,
		Milestones: milestones,
	}

	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		log.Printf("Failed to serialize metrics: %v\n", err)
		return
	}

	filename := fmt.Sprintf("transfer_metrics_%s.json", metrics.SessionID)
	if err := os.WriteFile(filename, data, 0644); err != nil {
		log.Printf("Failed to save metrics: %v\n", err)
		return
	}

	fmt.Printf("\nMetrics saved to: %s\n", filename)
}
