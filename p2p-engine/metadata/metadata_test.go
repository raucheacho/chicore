package metadata

import (
	"crypto/rand"
	"testing"
	"time"

	"github.com/raucheacho/chidrop/core/p2p-engine/session"
	"github.com/raucheacho/chidrop/core/protos"
)

func TestEncryptDecryptMetadata(t *testing.T) {
	// Generate a 32-byte key for AES-256
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("Failed to generate key: %v", err)
	}

	// Create a sample SessionState
	now := time.Now()
	state := &session.SessionState{
		ID:            "test-session-123",
		TransferToken: "test-token",
		Role:          session.RoleSender,
		FilePath:      "/path/to/file.txt",
		Recipient:     "test@example.com",
		Manifest: &protos.Manifest{
			Version:     "1.0",
			FileName:    "file.txt",
			FileSize:    1024,
			ChunkSize:   16777216,
			ChunksCount: 1,
			FileHash:    "abc123",
			ChunkHashes: []string{"hash1"},
		},
		ReceivedChunks: []int{0},
		State:          session.StateInProgress,
		Speed:          10.5,
		CreatedAt:      now,
		UpdatedAt:      now,
		ExpiresAt:      now.Add(24 * time.Hour),
	}

	// Encrypt the metadata
	encrypted, err := EncryptMetadata(state, key)
	if err != nil {
		t.Fatalf("EncryptMetadata failed: %v", err)
	}

	// Verify encrypted data is not empty
	if len(encrypted) == 0 {
		t.Fatal("Encrypted data is empty")
	}

	// Decrypt the metadata
	decrypted, err := DecryptMetadata(encrypted, key)
	if err != nil {
		t.Fatalf("DecryptMetadata failed: %v", err)
	}

	// Verify decrypted state matches original
	if decrypted.ID != state.ID {
		t.Errorf("ID mismatch: got %s, want %s", decrypted.ID, state.ID)
	}
	if decrypted.TransferToken != state.TransferToken {
		t.Errorf("TransferToken mismatch: got %s, want %s", decrypted.TransferToken, state.TransferToken)
	}
	if decrypted.Role != state.Role {
		t.Errorf("Role mismatch: got %s, want %s", decrypted.Role, state.Role)
	}
	if decrypted.FilePath != state.FilePath {
		t.Errorf("FilePath mismatch: got %s, want %s", decrypted.FilePath, state.FilePath)
	}
	if decrypted.Recipient != state.Recipient {
		t.Errorf("Recipient mismatch: got %s, want %s", decrypted.Recipient, state.Recipient)
	}
	if decrypted.State != state.State {
		t.Errorf("State mismatch: got %s, want %s", decrypted.State, state.State)
	}
	if decrypted.Speed != state.Speed {
		t.Errorf("Speed mismatch: got %f, want %f", decrypted.Speed, state.Speed)
	}

	// Verify manifest
	if decrypted.Manifest.FileName != state.Manifest.FileName {
		t.Errorf("Manifest.FileName mismatch: got %s, want %s", decrypted.Manifest.FileName, state.Manifest.FileName)
	}
	if decrypted.Manifest.FileSize != state.Manifest.FileSize {
		t.Errorf("Manifest.FileSize mismatch: got %d, want %d", decrypted.Manifest.FileSize, state.Manifest.FileSize)
	}
}

func TestEncryptMetadata_InvalidKey(t *testing.T) {
	state := &session.SessionState{
		ID:        "test-session",
		Role:      session.RoleSender,
		FilePath:  "/path/to/file.txt",
		State:     session.StateInitialized,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
		ExpiresAt: time.Now().Add(24 * time.Hour),
	}

	// Test with invalid key size
	invalidKey := make([]byte, 16) // Only 16 bytes instead of 32
	_, err := EncryptMetadata(state, invalidKey)
	if err == nil {
		t.Fatal("Expected error with invalid key size, got nil")
	}
}

func TestDecryptMetadata_InvalidKey(t *testing.T) {
	// Generate a valid key and encrypt some data
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("Failed to generate key: %v", err)
	}

	state := &session.SessionState{
		ID:        "test-session",
		Role:      session.RoleSender,
		FilePath:  "/path/to/file.txt",
		State:     session.StateInitialized,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
		ExpiresAt: time.Now().Add(24 * time.Hour),
	}

	encrypted, err := EncryptMetadata(state, key)
	if err != nil {
		t.Fatalf("EncryptMetadata failed: %v", err)
	}

	// Try to decrypt with wrong key
	wrongKey := make([]byte, 32)
	if _, err := rand.Read(wrongKey); err != nil {
		t.Fatalf("Failed to generate wrong key: %v", err)
	}

	_, err = DecryptMetadata(encrypted, wrongKey)
	if err == nil {
		t.Fatal("Expected error with wrong key, got nil")
	}
}

func TestDecryptMetadata_TamperedData(t *testing.T) {
	// Generate a valid key and encrypt some data
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("Failed to generate key: %v", err)
	}

	state := &session.SessionState{
		ID:        "test-session",
		Role:      session.RoleSender,
		FilePath:  "/path/to/file.txt",
		State:     session.StateInitialized,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
		ExpiresAt: time.Now().Add(24 * time.Hour),
	}

	encrypted, err := EncryptMetadata(state, key)
	if err != nil {
		t.Fatalf("EncryptMetadata failed: %v", err)
	}

	// Tamper with the encrypted data
	if len(encrypted) > 20 {
		encrypted[20] ^= 0xFF
	}

	// Try to decrypt tampered data
	_, err = DecryptMetadata(encrypted, key)
	if err == nil {
		t.Fatal("Expected error with tampered data, got nil")
	}
}

func TestDecryptMetadata_ShortCiphertext(t *testing.T) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("Failed to generate key: %v", err)
	}

	// Try to decrypt data that's too short
	shortData := []byte{1, 2, 3}
	_, err := DecryptMetadata(shortData, key)
	if err == nil {
		t.Fatal("Expected error with short ciphertext, got nil")
	}
}

func TestResolveConflict_RemoteNewer(t *testing.T) {
	now := time.Now()
	older := now.Add(-1 * time.Hour)

	local := &session.SessionState{
		ID:        "test-session",
		Role:      session.RoleSender,
		FilePath:  "/path/to/file.txt",
		State:     session.StateInProgress,
		CreatedAt: older,
		UpdatedAt: older,
		ExpiresAt: now.Add(24 * time.Hour),
	}

	remote := &session.SessionState{
		ID:        "test-session",
		Role:      session.RoleSender,
		FilePath:  "/path/to/file.txt",
		State:     session.StateCompleted,
		CreatedAt: older,
		UpdatedAt: now,
		ExpiresAt: now.Add(24 * time.Hour),
	}

	result := ResolveConflict(local, remote)

	// Remote should win because it has a newer UpdatedAt timestamp
	if result.State != session.StateCompleted {
		t.Errorf("Expected remote state (completed), got %s", result.State)
	}
	if !result.UpdatedAt.Equal(now) {
		t.Errorf("Expected remote UpdatedAt timestamp")
	}
}

func TestResolveConflict_LocalNewer(t *testing.T) {
	now := time.Now()
	older := now.Add(-1 * time.Hour)

	local := &session.SessionState{
		ID:        "test-session",
		Role:      session.RoleSender,
		FilePath:  "/path/to/file.txt",
		State:     session.StateCompleted,
		CreatedAt: older,
		UpdatedAt: now,
		ExpiresAt: now.Add(24 * time.Hour),
	}

	remote := &session.SessionState{
		ID:        "test-session",
		Role:      session.RoleSender,
		FilePath:  "/path/to/file.txt",
		State:     session.StateInProgress,
		CreatedAt: older,
		UpdatedAt: older,
		ExpiresAt: now.Add(24 * time.Hour),
	}

	result := ResolveConflict(local, remote)

	// Local should win because it has a newer UpdatedAt timestamp
	if result.State != session.StateCompleted {
		t.Errorf("Expected local state (completed), got %s", result.State)
	}
	if !result.UpdatedAt.Equal(now) {
		t.Errorf("Expected local UpdatedAt timestamp")
	}
}

func TestResolveConflict_SameUpdateTime_RemoteNewerCreation(t *testing.T) {
	now := time.Now()
	older := now.Add(-1 * time.Hour)

	local := &session.SessionState{
		ID:        "test-session",
		Role:      session.RoleSender,
		FilePath:  "/path/to/file.txt",
		State:     session.StateInProgress,
		CreatedAt: older,
		UpdatedAt: now,
		ExpiresAt: now.Add(24 * time.Hour),
	}

	remote := &session.SessionState{
		ID:        "test-session",
		Role:      session.RoleSender,
		FilePath:  "/path/to/file.txt",
		State:     session.StateCompleted,
		CreatedAt: now,
		UpdatedAt: now,
		ExpiresAt: now.Add(24 * time.Hour),
	}

	result := ResolveConflict(local, remote)

	// Remote should win because it has a newer CreatedAt timestamp (UpdatedAt is equal)
	if result.State != session.StateCompleted {
		t.Errorf("Expected remote state (completed), got %s", result.State)
	}
	if !result.CreatedAt.Equal(now) {
		t.Errorf("Expected remote CreatedAt timestamp")
	}
}

func TestResolveConflict_SameTimestamps(t *testing.T) {
	now := time.Now()

	local := &session.SessionState{
		ID:        "test-session",
		Role:      session.RoleSender,
		FilePath:  "/path/to/file.txt",
		State:     session.StateInProgress,
		CreatedAt: now,
		UpdatedAt: now,
		ExpiresAt: now.Add(24 * time.Hour),
	}

	remote := &session.SessionState{
		ID:        "test-session",
		Role:      session.RoleSender,
		FilePath:  "/path/to/file.txt",
		State:     session.StateCompleted,
		CreatedAt: now,
		UpdatedAt: now,
		ExpiresAt: now.Add(24 * time.Hour),
	}

	result := ResolveConflict(local, remote)

	// Local should win when all timestamps are equal
	if result.State != session.StateInProgress {
		t.Errorf("Expected local state (in_progress), got %s", result.State)
	}
}

func TestResolveConflict_NilLocal(t *testing.T) {
	now := time.Now()

	remote := &session.SessionState{
		ID:        "test-session",
		Role:      session.RoleSender,
		FilePath:  "/path/to/file.txt",
		State:     session.StateCompleted,
		CreatedAt: now,
		UpdatedAt: now,
		ExpiresAt: now.Add(24 * time.Hour),
	}

	result := ResolveConflict(nil, remote)

	// Should return remote when local is nil
	if result != remote {
		t.Error("Expected remote to be returned when local is nil")
	}
}

func TestResolveConflict_NilRemote(t *testing.T) {
	now := time.Now()

	local := &session.SessionState{
		ID:        "test-session",
		Role:      session.RoleSender,
		FilePath:  "/path/to/file.txt",
		State:     session.StateInProgress,
		CreatedAt: now,
		UpdatedAt: now,
		ExpiresAt: now.Add(24 * time.Hour),
	}

	result := ResolveConflict(local, nil)

	// Should return local when remote is nil
	if result != local {
		t.Error("Expected local to be returned when remote is nil")
	}
}

func TestResolveConflict_BothNil(t *testing.T) {
	result := ResolveConflict(nil, nil)

	// Should return nil when both are nil
	if result != nil {
		t.Error("Expected nil when both local and remote are nil")
	}
}
