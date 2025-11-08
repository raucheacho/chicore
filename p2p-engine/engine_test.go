package p2pengine

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/raucheacho/chidrop/core/p2p-engine/config"
	"github.com/raucheacho/chidrop/core/p2p-engine/session"
)

func TestNewEngine(t *testing.T) {
	// Test with default config
	engine, err := NewEngine(nil)
	if err != nil {
		t.Fatalf("Failed to create engine with default config: %v", err)
	}

	if engine == nil {
		t.Fatal("Engine is nil")
	}

	if engine.config == nil {
		t.Fatal("Engine config is nil")
	}

	// Test with custom config
	cfg := config.DefaultConfig()
	cfg.ChunkSize = 8 * 1024 * 1024 // 8 MB
	cfg.JWTSecret = "test-secret"

	engine, err = NewEngine(cfg)
	if err != nil {
		t.Fatalf("Failed to create engine with custom config: %v", err)
	}

	if engine.config.ChunkSize != 8*1024*1024 {
		t.Errorf("Expected chunk size 8MB, got %d", engine.config.ChunkSize)
	}

	// Test with invalid config
	invalidCfg := &config.Config{
		ChunkSize: -1, // Invalid
	}

	_, err = NewEngine(invalidCfg)
	if err == nil {
		t.Error("Expected error for invalid config, got nil")
	}
}

func TestNewSendSession(t *testing.T) {
	// Create test file
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "test.txt")
	testData := []byte("Hello, World!")

	if err := os.WriteFile(testFile, testData, 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	// Create engine
	cfg := config.DefaultConfig()
	cfg.JWTSecret = "test-secret"
	engine, err := NewEngine(cfg)
	if err != nil {
		t.Fatalf("Failed to create engine: %v", err)
	}

	// Create send session
	ctx := context.Background()
	sendSession, err := engine.NewSendSession(ctx, testFile, "test@example.com", session.PlanFree)
	if err != nil {
		t.Fatalf("Failed to create send session: %v", err)
	}

	if sendSession == nil {
		t.Fatal("Send session is nil")
	}

	if sendSession.ID() == "" {
		t.Error("Session ID is empty")
	}

	// Test with non-existent file
	_, err = engine.NewSendSession(ctx, "/non/existent/file.txt", "test@example.com", session.PlanFree)
	if err == nil {
		t.Error("Expected error for non-existent file, got nil")
	}

	// Test with directory instead of file
	_, err = engine.NewSendSession(ctx, tmpDir, "test@example.com", session.PlanFree)
	if err == nil {
		t.Error("Expected error for directory, got nil")
	}
}

func TestValidateToken(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.JWTSecret = "test-secret"
	engine, err := NewEngine(cfg)
	if err != nil {
		t.Fatalf("Failed to create engine: %v", err)
	}

	// Create a valid token
	metadata := &TransferTokenMetadata{
		SessionID:       "test-session",
		SenderSDP:       "test-sdp",
		FileHash:        "test-hash",
		FileName:        "test.txt",
		FileSize:        1024,
		SenderPublicKey: []byte("test-key"),
	}

	token, err := engine.GenerateTransferToken(metadata)
	if err != nil {
		t.Fatalf("Failed to generate token: %v", err)
	}

	// Validate the token
	claims, err := engine.ValidateToken(token)
	if err != nil {
		t.Fatalf("Failed to validate token: %v", err)
	}

	if claims.SessionID != metadata.SessionID {
		t.Errorf("Expected session ID %s, got %s", metadata.SessionID, claims.SessionID)
	}

	if claims.FileName != metadata.FileName {
		t.Errorf("Expected file name %s, got %s", metadata.FileName, claims.FileName)
	}

	// Test with invalid token
	_, err = engine.ValidateToken("invalid-token")
	if err == nil {
		t.Error("Expected error for invalid token, got nil")
	}

	// Test with wrong secret
	wrongEngine, _ := NewEngine(&config.Config{
		ChunkSize:     16 * 1024 * 1024,
		WindowSize:    10,
		MaxRetries:    3,
		RetryTimeout:  5 * time.Second,
		SignalingURL:  "wss://test.com",
		JWTSecret:     "wrong-secret",
		TokenValidity: 24 * time.Hour,
	})

	_, err = wrongEngine.ValidateToken(token)
	if err == nil {
		t.Error("Expected error for token with wrong secret, got nil")
	}
}

func TestClose(t *testing.T) {
	engine, err := NewEngine(nil)
	if err != nil {
		t.Fatalf("Failed to create engine: %v", err)
	}

	if err := engine.Close(); err != nil {
		t.Errorf("Failed to close engine: %v", err)
	}
}
