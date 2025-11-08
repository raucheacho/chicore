package metadata

import (
	"crypto/ed25519"
	"crypto/rand"
	"testing"
	"time"

	"github.com/raucheacho/chidrop/core/p2p-engine/session"
)

func TestNewMetadataSync(t *testing.T) {
	// Generate a 32-byte encryption key
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("Failed to generate key: %v", err)
	}

	// Create peer devices map
	devices := make(map[string]ed25519.PublicKey)
	pubKey, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("Failed to generate Ed25519 key: %v", err)
	}
	devices["device-1"] = pubKey

	// Create MetadataSync
	ms, err := NewMetadataSync(devices, key)
	if err != nil {
		t.Fatalf("NewMetadataSync failed: %v", err)
	}

	// Verify initialization
	if ms == nil {
		t.Fatal("MetadataSync is nil")
	}
	if len(ms.PeerDevices) != 1 {
		t.Errorf("Expected 1 peer device, got %d", len(ms.PeerDevices))
	}
}

func TestNewMetadataSync_InvalidKey(t *testing.T) {
	// Test with invalid key size
	invalidKey := make([]byte, 16)
	_, err := NewMetadataSync(nil, invalidKey)
	if err == nil {
		t.Fatal("Expected error with invalid key size, got nil")
	}
}

func TestNewMetadataSync_NilDevices(t *testing.T) {
	// Generate a valid key
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("Failed to generate key: %v", err)
	}

	// Create MetadataSync with nil devices
	ms, err := NewMetadataSync(nil, key)
	if err != nil {
		t.Fatalf("NewMetadataSync failed: %v", err)
	}

	// Should initialize with empty map
	if ms.PeerDevices == nil {
		t.Fatal("PeerDevices should not be nil")
	}
	if len(ms.PeerDevices) != 0 {
		t.Errorf("Expected 0 peer devices, got %d", len(ms.PeerDevices))
	}
}

func TestAddPeerDevice(t *testing.T) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("Failed to generate key: %v", err)
	}

	ms, err := NewMetadataSync(nil, key)
	if err != nil {
		t.Fatalf("NewMetadataSync failed: %v", err)
	}

	// Generate a public key
	pubKey, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("Failed to generate Ed25519 key: %v", err)
	}

	// Add peer device
	err = ms.AddPeerDevice("device-1", pubKey)
	if err != nil {
		t.Fatalf("AddPeerDevice failed: %v", err)
	}

	// Verify device was added
	if len(ms.PeerDevices) != 1 {
		t.Errorf("Expected 1 peer device, got %d", len(ms.PeerDevices))
	}
	if _, exists := ms.PeerDevices["device-1"]; !exists {
		t.Error("Device not found in PeerDevices map")
	}
}

func TestAddPeerDevice_EmptyDeviceID(t *testing.T) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("Failed to generate key: %v", err)
	}

	ms, err := NewMetadataSync(nil, key)
	if err != nil {
		t.Fatalf("NewMetadataSync failed: %v", err)
	}

	pubKey, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("Failed to generate Ed25519 key: %v", err)
	}

	// Try to add device with empty ID
	err = ms.AddPeerDevice("", pubKey)
	if err == nil {
		t.Fatal("Expected error with empty device ID, got nil")
	}
}

func TestAddPeerDevice_InvalidPublicKey(t *testing.T) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("Failed to generate key: %v", err)
	}

	ms, err := NewMetadataSync(nil, key)
	if err != nil {
		t.Fatalf("NewMetadataSync failed: %v", err)
	}

	// Try to add device with invalid public key
	invalidPubKey := make([]byte, 16) // Wrong size
	err = ms.AddPeerDevice("device-1", invalidPubKey)
	if err == nil {
		t.Fatal("Expected error with invalid public key, got nil")
	}
}

func TestRemovePeerDevice(t *testing.T) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("Failed to generate key: %v", err)
	}

	pubKey, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("Failed to generate Ed25519 key: %v", err)
	}

	devices := map[string]ed25519.PublicKey{
		"device-1": pubKey,
	}

	ms, err := NewMetadataSync(devices, key)
	if err != nil {
		t.Fatalf("NewMetadataSync failed: %v", err)
	}

	// Remove device
	ms.RemovePeerDevice("device-1")

	// Verify device was removed
	if len(ms.PeerDevices) != 0 {
		t.Errorf("Expected 0 peer devices, got %d", len(ms.PeerDevices))
	}
}

func TestSyncMetadata_ConflictResolution(t *testing.T) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("Failed to generate key: %v", err)
	}

	ms, err := NewMetadataSync(nil, key)
	if err != nil {
		t.Fatalf("NewMetadataSync failed: %v", err)
	}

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

	// Sync metadata (without actual channel, just conflict resolution)
	merged, err := ms.SyncMetadata(local, remote)
	if err != nil {
		t.Fatalf("SyncMetadata failed: %v", err)
	}

	// Remote should win because it has a newer UpdatedAt timestamp
	if merged.State != session.StateCompleted {
		t.Errorf("Expected remote state (completed), got %s", merged.State)
	}
}

func TestEncryptAndSendMetadata_NoChannel(t *testing.T) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("Failed to generate key: %v", err)
	}

	ms, err := NewMetadataSync(nil, key)
	if err != nil {
		t.Fatalf("NewMetadataSync failed: %v", err)
	}

	now := time.Now()
	state := &session.SessionState{
		ID:        "test-session",
		Role:      session.RoleSender,
		FilePath:  "/path/to/file.txt",
		State:     session.StateInProgress,
		CreatedAt: now,
		UpdatedAt: now,
		ExpiresAt: now.Add(24 * time.Hour),
	}

	// Try to send without setting channel
	err = ms.EncryptAndSendMetadata(state)
	if err == nil {
		t.Fatal("Expected error when sync channel is not set, got nil")
	}
}

func TestClose_NoChannel(t *testing.T) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("Failed to generate key: %v", err)
	}

	ms, err := NewMetadataSync(nil, key)
	if err != nil {
		t.Fatalf("NewMetadataSync failed: %v", err)
	}

	// Close without channel should not error
	err = ms.Close()
	if err != nil {
		t.Errorf("Close failed: %v", err)
	}
}
