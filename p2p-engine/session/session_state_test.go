package session

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/raucheacho/chidrop/core/protos"
)

func TestSessionState_ToJSON(t *testing.T) {
	now := time.Now().UTC()
	expiresAt := now.Add(24 * time.Hour)

	state := &SessionState{
		ID:            "test-session-123",
		TransferToken: "test-token",
		Role:          RoleSender,
		FilePath:      "/path/to/file.txt",
		Recipient:     "recipient@example.com",
		Manifest: &protos.Manifest{
			Version:     "1.0",
			FileName:    "file.txt",
			FileSize:    1024,
			ChunkSize:   512,
			ChunksCount: 2,
			FileHash:    "abc123",
			ChunkHashes: []string{"hash1", "hash2"},
		},
		ReceivedChunks: []int{0, 1},
		State:          StateInProgress,
		Speed:          10.5,
		CreatedAt:      now,
		UpdatedAt:      now,
		ExpiresAt:      expiresAt,
	}

	data, err := state.ToJSON()
	if err != nil {
		t.Fatalf("ToJSON() failed: %v", err)
	}

	if len(data) == 0 {
		t.Fatal("ToJSON() returned empty data")
	}

	// Verify it's valid JSON
	var result map[string]interface{}
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatalf("ToJSON() produced invalid JSON: %v", err)
	}

	// Verify key fields are present
	if result["id"] != state.ID {
		t.Errorf("Expected id=%s, got %v", state.ID, result["id"])
	}
	if result["role"] != string(state.Role) {
		t.Errorf("Expected role=%s, got %v", state.Role, result["role"])
	}
}

func TestSessionStateFromJSON(t *testing.T) {
	now := time.Now().UTC()
	expiresAt := now.Add(24 * time.Hour)

	original := &SessionState{
		ID:            "test-session-456",
		TransferToken: "test-token-456",
		Role:          RoleReceiver,
		FilePath:      "/path/to/received.txt",
		Recipient:     "receiver@example.com",
		Manifest: &protos.Manifest{
			Version:     "1.0",
			FileName:    "received.txt",
			FileSize:    2048,
			ChunkSize:   1024,
			ChunksCount: 2,
			FileHash:    "def456",
			ChunkHashes: []string{"hash3", "hash4"},
		},
		ReceivedChunks: []int{0},
		State:          StatePaused,
		Speed:          5.25,
		CreatedAt:      now,
		UpdatedAt:      now,
		ExpiresAt:      expiresAt,
	}

	data, err := original.ToJSON()
	if err != nil {
		t.Fatalf("ToJSON() failed: %v", err)
	}

	restored, err := SessionStateFromJSON(data)
	if err != nil {
		t.Fatalf("SessionStateFromJSON() failed: %v", err)
	}

	// Verify all fields match
	if restored.ID != original.ID {
		t.Errorf("ID mismatch: expected %s, got %s", original.ID, restored.ID)
	}
	if restored.TransferToken != original.TransferToken {
		t.Errorf("TransferToken mismatch: expected %s, got %s", original.TransferToken, restored.TransferToken)
	}
	if restored.Role != original.Role {
		t.Errorf("Role mismatch: expected %s, got %s", original.Role, restored.Role)
	}
	if restored.FilePath != original.FilePath {
		t.Errorf("FilePath mismatch: expected %s, got %s", original.FilePath, restored.FilePath)
	}
	if restored.Recipient != original.Recipient {
		t.Errorf("Recipient mismatch: expected %s, got %s", original.Recipient, restored.Recipient)
	}
	if restored.State != original.State {
		t.Errorf("State mismatch: expected %s, got %s", original.State, restored.State)
	}
	if restored.Speed != original.Speed {
		t.Errorf("Speed mismatch: expected %f, got %f", original.Speed, restored.Speed)
	}

	// Verify manifest
	if restored.Manifest == nil {
		t.Fatal("Manifest is nil after deserialization")
	}
	if restored.Manifest.FileName != original.Manifest.FileName {
		t.Errorf("Manifest.FileName mismatch: expected %s, got %s", original.Manifest.FileName, restored.Manifest.FileName)
	}
	if restored.Manifest.FileSize != original.Manifest.FileSize {
		t.Errorf("Manifest.FileSize mismatch: expected %d, got %d", original.Manifest.FileSize, restored.Manifest.FileSize)
	}

	// Verify received chunks
	if len(restored.ReceivedChunks) != len(original.ReceivedChunks) {
		t.Errorf("ReceivedChunks length mismatch: expected %d, got %d", len(original.ReceivedChunks), len(restored.ReceivedChunks))
	}
}

func TestSessionStateFromJSON_InvalidJSON(t *testing.T) {
	invalidJSON := []byte(`{"id": "test", "role": invalid}`)

	_, err := SessionStateFromJSON(invalidJSON)
	if err == nil {
		t.Fatal("Expected error for invalid JSON, got nil")
	}
}

func TestSessionState_Validate(t *testing.T) {
	now := time.Now().UTC()
	expiresAt := now.Add(24 * time.Hour)

	tests := []struct {
		name    string
		state   *SessionState
		wantErr bool
		errMsg  string
	}{
		{
			name: "valid sender state",
			state: &SessionState{
				ID:            "valid-id",
				TransferToken: "token",
				Role:          RoleSender,
				FilePath:      "/path/to/file.txt",
				Recipient:     "user@example.com",
				State:         StateInProgress,
				CreatedAt:     now,
				UpdatedAt:     now,
				ExpiresAt:     expiresAt,
			},
			wantErr: false,
		},
		{
			name: "valid receiver state with manifest",
			state: &SessionState{
				ID:            "valid-id-2",
				TransferToken: "token-2",
				Role:          RoleReceiver,
				FilePath:      "/path/to/received.txt",
				Recipient:     "user@example.com",
				Manifest: &protos.Manifest{
					FileName:    "received.txt",
					FileSize:    1024,
					ChunkSize:   512,
					ChunksCount: 2,
				},
				ReceivedChunks: []int{0, 1},
				State:          StateCompleted,
				CreatedAt:      now,
				UpdatedAt:      now,
				ExpiresAt:      expiresAt,
			},
			wantErr: false,
		},
		{
			name: "missing ID",
			state: &SessionState{
				Role:      RoleSender,
				FilePath:  "/path/to/file.txt",
				State:     StateInProgress,
				CreatedAt: now,
				UpdatedAt: now,
				ExpiresAt: expiresAt,
			},
			wantErr: true,
			errMsg:  "session ID is required",
		},
		{
			name: "invalid role",
			state: &SessionState{
				ID:        "test-id",
				Role:      "invalid-role",
				FilePath:  "/path/to/file.txt",
				State:     StateInProgress,
				CreatedAt: now,
				UpdatedAt: now,
				ExpiresAt: expiresAt,
			},
			wantErr: true,
			errMsg:  "invalid role",
		},
		{
			name: "missing file path",
			state: &SessionState{
				ID:        "test-id",
				Role:      RoleSender,
				State:     StateInProgress,
				CreatedAt: now,
				UpdatedAt: now,
				ExpiresAt: expiresAt,
			},
			wantErr: true,
			errMsg:  "file path is required",
		},
		{
			name: "invalid state",
			state: &SessionState{
				ID:        "test-id",
				Role:      RoleSender,
				FilePath:  "/path/to/file.txt",
				State:     "invalid-state",
				CreatedAt: now,
				UpdatedAt: now,
				ExpiresAt: expiresAt,
			},
			wantErr: true,
			errMsg:  "invalid state",
		},
		{
			name: "missing created_at",
			state: &SessionState{
				ID:        "test-id",
				Role:      RoleSender,
				FilePath:  "/path/to/file.txt",
				State:     StateInProgress,
				UpdatedAt: now,
				ExpiresAt: expiresAt,
			},
			wantErr: true,
			errMsg:  "created_at timestamp is required",
		},
		{
			name: "missing updated_at",
			state: &SessionState{
				ID:        "test-id",
				Role:      RoleSender,
				FilePath:  "/path/to/file.txt",
				State:     StateInProgress,
				CreatedAt: now,
				ExpiresAt: expiresAt,
			},
			wantErr: true,
			errMsg:  "updated_at timestamp is required",
		},
		{
			name: "missing expires_at",
			state: &SessionState{
				ID:        "test-id",
				Role:      RoleSender,
				FilePath:  "/path/to/file.txt",
				State:     StateInProgress,
				CreatedAt: now,
				UpdatedAt: now,
			},
			wantErr: true,
			errMsg:  "expires_at timestamp is required",
		},
		{
			name: "updated_at before created_at",
			state: &SessionState{
				ID:        "test-id",
				Role:      RoleSender,
				FilePath:  "/path/to/file.txt",
				State:     StateInProgress,
				CreatedAt: now,
				UpdatedAt: now.Add(-1 * time.Hour),
				ExpiresAt: expiresAt,
			},
			wantErr: true,
			errMsg:  "updated_at cannot be before created_at",
		},
		{
			name: "invalid manifest - empty file name",
			state: &SessionState{
				ID:       "test-id",
				Role:     RoleSender,
				FilePath: "/path/to/file.txt",
				Manifest: &protos.Manifest{
					FileSize:    1024,
					ChunkSize:   512,
					ChunksCount: 2,
				},
				State:     StateInProgress,
				CreatedAt: now,
				UpdatedAt: now,
				ExpiresAt: expiresAt,
			},
			wantErr: true,
			errMsg:  "manifest file name is required",
		},
		{
			name: "invalid manifest - zero file size",
			state: &SessionState{
				ID:       "test-id",
				Role:     RoleSender,
				FilePath: "/path/to/file.txt",
				Manifest: &protos.Manifest{
					FileName:    "file.txt",
					ChunkSize:   512,
					ChunksCount: 2,
				},
				State:     StateInProgress,
				CreatedAt: now,
				UpdatedAt: now,
				ExpiresAt: expiresAt,
			},
			wantErr: true,
			errMsg:  "manifest file size must be positive",
		},
		{
			name: "invalid chunk index",
			state: &SessionState{
				ID:       "test-id",
				Role:     RoleReceiver,
				FilePath: "/path/to/file.txt",
				Manifest: &protos.Manifest{
					FileName:    "file.txt",
					FileSize:    1024,
					ChunkSize:   512,
					ChunksCount: 2,
				},
				ReceivedChunks: []int{0, 5}, // 5 is out of range
				State:          StateInProgress,
				CreatedAt:      now,
				UpdatedAt:      now,
				ExpiresAt:      expiresAt,
			},
			wantErr: true,
			errMsg:  "invalid chunk index",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.state.Validate()
			if tt.wantErr {
				if err == nil {
					t.Errorf("Validate() expected error containing '%s', got nil", tt.errMsg)
				} else if tt.errMsg != "" && !contains(err.Error(), tt.errMsg) {
					t.Errorf("Validate() error = %v, want error containing '%s'", err, tt.errMsg)
				}
			} else {
				if err != nil {
					t.Errorf("Validate() unexpected error: %v", err)
				}
			}
		})
	}
}

func TestSessionState_RoundTrip(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Millisecond) // Truncate to avoid precision issues
	expiresAt := now.Add(24 * time.Hour)

	original := &SessionState{
		ID:            "roundtrip-test",
		TransferToken: "token-roundtrip",
		Role:          RoleSender,
		FilePath:      "/path/to/roundtrip.txt",
		Recipient:     "roundtrip@example.com",
		Manifest: &protos.Manifest{
			Version:     "1.0",
			FileName:    "roundtrip.txt",
			FileSize:    4096,
			ChunkSize:   1024,
			ChunksCount: 4,
			FileHash:    "roundtrip-hash",
			ChunkHashes: []string{"h1", "h2", "h3", "h4"},
		},
		ReceivedChunks: []int{},
		State:          StateInitialized,
		Speed:          0.0,
		CreatedAt:      now,
		UpdatedAt:      now,
		ExpiresAt:      expiresAt,
	}

	// Validate original
	if err := original.Validate(); err != nil {
		t.Fatalf("Original state validation failed: %v", err)
	}

	// Serialize
	data, err := original.ToJSON()
	if err != nil {
		t.Fatalf("ToJSON() failed: %v", err)
	}

	// Deserialize
	restored, err := SessionStateFromJSON(data)
	if err != nil {
		t.Fatalf("SessionStateFromJSON() failed: %v", err)
	}

	// Validate restored
	if err := restored.Validate(); err != nil {
		t.Fatalf("Restored state validation failed: %v", err)
	}

	// Compare all fields
	if restored.ID != original.ID {
		t.Errorf("ID mismatch after round trip")
	}
	if restored.TransferToken != original.TransferToken {
		t.Errorf("TransferToken mismatch after round trip")
	}
	if restored.Role != original.Role {
		t.Errorf("Role mismatch after round trip")
	}
	if restored.FilePath != original.FilePath {
		t.Errorf("FilePath mismatch after round trip")
	}
	if restored.Recipient != original.Recipient {
		t.Errorf("Recipient mismatch after round trip")
	}
	if restored.State != original.State {
		t.Errorf("State mismatch after round trip")
	}
	if restored.Speed != original.Speed {
		t.Errorf("Speed mismatch after round trip")
	}

	// Compare timestamps (truncated to millisecond precision)
	if !restored.CreatedAt.Truncate(time.Millisecond).Equal(original.CreatedAt.Truncate(time.Millisecond)) {
		t.Errorf("CreatedAt mismatch after round trip: got %v, want %v", restored.CreatedAt, original.CreatedAt)
	}
	if !restored.UpdatedAt.Truncate(time.Millisecond).Equal(original.UpdatedAt.Truncate(time.Millisecond)) {
		t.Errorf("UpdatedAt mismatch after round trip: got %v, want %v", restored.UpdatedAt, original.UpdatedAt)
	}
	if !restored.ExpiresAt.Truncate(time.Millisecond).Equal(original.ExpiresAt.Truncate(time.Millisecond)) {
		t.Errorf("ExpiresAt mismatch after round trip: got %v, want %v", restored.ExpiresAt, original.ExpiresAt)
	}

	// Compare manifest
	if restored.Manifest.FileName != original.Manifest.FileName {
		t.Errorf("Manifest.FileName mismatch after round trip")
	}
	if restored.Manifest.FileSize != original.Manifest.FileSize {
		t.Errorf("Manifest.FileSize mismatch after round trip")
	}
	if restored.Manifest.ChunksCount != original.Manifest.ChunksCount {
		t.Errorf("Manifest.ChunksCount mismatch after round trip")
	}
}

// Helper function to check if a string contains a substring
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(substr) == 0 || 
		(len(s) > 0 && len(substr) > 0 && findSubstring(s, substr)))
}

func findSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
