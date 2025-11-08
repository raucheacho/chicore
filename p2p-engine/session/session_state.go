package session

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/raucheacho/chidrop/core/protos"
)

// PlanType represents the user's subscription plan
type PlanType string

const (
	PlanFree    PlanType = "free"
	PlanPremium PlanType = "premium"
	PlanPro     PlanType = "pro"
)

// SessionRole represents the role in a transfer session
type SessionRole string

const (
	RoleSender   SessionRole = "sender"
	RoleReceiver SessionRole = "receiver"
)

// State represents the state of a transfer session
type State string

const (
	StateInitialized State = "initialized"
	StateInProgress  State = "in_progress"
	StatePaused      State = "paused"
	StateCompleted   State = "completed"
	StateFailed      State = "failed"
)

// SessionState represents the serializable state of a transfer session
// Client applications are responsible for persisting this state
type SessionState struct {
	ID             string           `json:"id"`
	TransferToken  string           `json:"transfer_token"`
	Role           SessionRole      `json:"role"`
	FilePath       string           `json:"file_path"`
	Recipient      string           `json:"recipient"`
	Manifest       *protos.Manifest `json:"manifest"`
	ReceivedChunks []int            `json:"received_chunks"`
	State          State            `json:"state"`
	Speed          float64          `json:"speed"`
	CreatedAt      time.Time        `json:"created_at"`
	UpdatedAt      time.Time        `json:"updated_at"`
	ExpiresAt      time.Time        `json:"expires_at"`
}

// ToJSON serializes the session state to JSON
func (s *SessionState) ToJSON() ([]byte, error) {
	return json.Marshal(s)
}

// SessionStateFromJSON deserializes session state from JSON
func SessionStateFromJSON(data []byte) (*SessionState, error) {
	var state SessionState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("failed to unmarshal session state: %w", err)
	}
	return &state, nil
}

// Validate validates the session state
func (s *SessionState) Validate() error {
	if s.ID == "" {
		return fmt.Errorf("session ID is required")
	}
	
	if s.Role != RoleSender && s.Role != RoleReceiver {
		return fmt.Errorf("invalid role: %s", s.Role)
	}
	
	if s.FilePath == "" {
		return fmt.Errorf("file path is required")
	}
	
	// Validate state
	switch s.State {
	case StateInitialized, StateInProgress, StatePaused, StateCompleted, StateFailed:
		// Valid states
	default:
		return fmt.Errorf("invalid state: %s", s.State)
	}
	
	// Validate timestamps
	if s.CreatedAt.IsZero() {
		return fmt.Errorf("created_at timestamp is required")
	}
	
	if s.UpdatedAt.IsZero() {
		return fmt.Errorf("updated_at timestamp is required")
	}
	
	if s.ExpiresAt.IsZero() {
		return fmt.Errorf("expires_at timestamp is required")
	}
	
	// Validate that UpdatedAt is not before CreatedAt
	if s.UpdatedAt.Before(s.CreatedAt) {
		return fmt.Errorf("updated_at cannot be before created_at")
	}
	
	// Validate manifest if present
	if s.Manifest != nil {
		if s.Manifest.FileName == "" {
			return fmt.Errorf("manifest file name is required")
		}
		if s.Manifest.FileSize <= 0 {
			return fmt.Errorf("manifest file size must be positive")
		}
		if s.Manifest.ChunkSize <= 0 {
			return fmt.Errorf("manifest chunk size must be positive")
		}
		if s.Manifest.ChunksCount <= 0 {
			return fmt.Errorf("manifest chunks count must be positive")
		}
	}
	
	// Validate received chunks for receiver role
	if s.Role == RoleReceiver && s.Manifest != nil {
		for _, chunkIndex := range s.ReceivedChunks {
			if chunkIndex < 0 || chunkIndex >= int(s.Manifest.ChunksCount) {
				return fmt.Errorf("invalid chunk index %d: must be between 0 and %d", chunkIndex, s.Manifest.ChunksCount-1)
			}
		}
	}
	
	return nil
}
