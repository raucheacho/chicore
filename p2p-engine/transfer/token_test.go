package transfer

import (
	"testing"
	"time"
)

const testJWTSecret = "test-secret-key-for-jwt-signing"

func TestGenerateTransferToken(t *testing.T) {
	sessionID := "test-session-123"
	senderSDP := "v=0\r\no=- 123 456 IN IP4 127.0.0.1\r\n"
	fileHash := "abc123def456"
	fileName := "test.txt"
	fileSize := int64(1024)
	senderPublicKey := []byte{1, 2, 3, 4, 5}
	validity := 24 * time.Hour

	token, err := GenerateTransferToken(
		sessionID,
		senderSDP,
		fileHash,
		fileName,
		fileSize,
		senderPublicKey,
		testJWTSecret,
		validity,
	)

	if err != nil {
		t.Fatalf("GenerateTransferToken failed: %v", err)
	}

	if token == "" {
		t.Error("Generated token is empty")
	}

	// Token should be a valid JWT (3 parts separated by dots)
	// This is a basic check, full validation is tested separately
	if len(token) < 10 {
		t.Error("Generated token seems too short")
	}
}

func TestGenerateTransferTokenWithoutSecret(t *testing.T) {
	_, err := GenerateTransferToken(
		"session",
		"sdp",
		"hash",
		"file.txt",
		1024,
		[]byte{1, 2, 3},
		"", // empty secret
		24*time.Hour,
	)

	if err == nil {
		t.Error("Expected error when generating token without secret")
	}
}

func TestGenerateTransferTokenAutoSessionID(t *testing.T) {
	token, err := GenerateTransferToken(
		"", // empty session ID - should be auto-generated
		"sdp",
		"hash",
		"file.txt",
		1024,
		[]byte{1, 2, 3},
		testJWTSecret,
		24*time.Hour,
	)

	if err != nil {
		t.Fatalf("GenerateTransferToken failed: %v", err)
	}

	// Validate to check if session ID was auto-generated
	claims, err := ValidateTransferToken(token, testJWTSecret)
	if err != nil {
		t.Fatalf("ValidateTransferToken failed: %v", err)
	}

	if claims.SessionID == "" {
		t.Error("Session ID was not auto-generated")
	}
}

func TestValidateTransferToken(t *testing.T) {
	sessionID := "test-session-456"
	senderSDP := "v=0\r\no=- 789 012 IN IP4 192.168.1.1\r\n"
	fileHash := "xyz789abc012"
	fileName := "document.pdf"
	fileSize := int64(2048)
	senderPublicKey := []byte{10, 20, 30, 40, 50}
	validity := 24 * time.Hour

	// Generate token
	token, err := GenerateTransferToken(
		sessionID,
		senderSDP,
		fileHash,
		fileName,
		fileSize,
		senderPublicKey,
		testJWTSecret,
		validity,
	)
	if err != nil {
		t.Fatalf("GenerateTransferToken failed: %v", err)
	}

	// Validate token
	claims, err := ValidateTransferToken(token, testJWTSecret)
	if err != nil {
		t.Fatalf("ValidateTransferToken failed: %v", err)
	}

	// Verify claims
	if claims.SessionID != sessionID {
		t.Errorf("Expected session ID %s, got %s", sessionID, claims.SessionID)
	}

	if claims.SenderSDP != senderSDP {
		t.Error("Sender SDP mismatch")
	}

	if claims.FileHash != fileHash {
		t.Errorf("Expected file hash %s, got %s", fileHash, claims.FileHash)
	}

	if claims.FileName != fileName {
		t.Errorf("Expected file name %s, got %s", fileName, claims.FileName)
	}

	if claims.FileSize != fileSize {
		t.Errorf("Expected file size %d, got %d", fileSize, claims.FileSize)
	}

	expectedPublicKey := "0a141e2832"
	if claims.SenderPublicKey != expectedPublicKey {
		t.Errorf("Expected public key %s, got %s", expectedPublicKey, claims.SenderPublicKey)
	}
}

func TestValidateTransferTokenWithWrongSecret(t *testing.T) {
	token, err := GenerateTransferToken(
		"session",
		"sdp",
		"hash",
		"file.txt",
		1024,
		[]byte{1, 2, 3},
		testJWTSecret,
		24*time.Hour,
	)
	if err != nil {
		t.Fatalf("GenerateTransferToken failed: %v", err)
	}

	// Try to validate with wrong secret
	_, err = ValidateTransferToken(token, "wrong-secret")
	if err == nil {
		t.Error("Expected error when validating with wrong secret")
	}
}

func TestValidateTransferTokenExpired(t *testing.T) {
	// Generate token with very short validity (1 millisecond)
	token, err := GenerateTransferToken(
		"session",
		"sdp",
		"hash",
		"file.txt",
		1024,
		[]byte{1, 2, 3},
		testJWTSecret,
		1*time.Millisecond,
	)
	if err != nil {
		t.Fatalf("GenerateTransferToken failed: %v", err)
	}

	// Wait for token to expire
	time.Sleep(10 * time.Millisecond)

	// Try to validate expired token
	_, err = ValidateTransferToken(token, testJWTSecret)
	if err == nil {
		t.Error("Expected error when validating expired token")
	}
}

func TestValidateTransferTokenInvalid(t *testing.T) {
	invalidToken := "invalid.jwt.token"

	_, err := ValidateTransferToken(invalidToken, testJWTSecret)
	if err == nil {
		t.Error("Expected error when validating invalid token")
	}
}

func TestValidateTransferTokenWithoutSecret(t *testing.T) {
	token, _ := GenerateTransferToken(
		"session",
		"sdp",
		"hash",
		"file.txt",
		1024,
		[]byte{1, 2, 3},
		testJWTSecret,
		24*time.Hour,
	)

	_, err := ValidateTransferToken(token, "")
	if err == nil {
		t.Error("Expected error when validating without secret")
	}
}

func TestIsTokenExpired(t *testing.T) {
	// Generate valid token
	validToken, err := GenerateTransferToken(
		"session",
		"sdp",
		"hash",
		"file.txt",
		1024,
		[]byte{1, 2, 3},
		testJWTSecret,
		24*time.Hour,
	)
	if err != nil {
		t.Fatalf("GenerateTransferToken failed: %v", err)
	}

	// Check if valid token is expired
	expired, err := IsTokenExpired(validToken)
	if err != nil {
		t.Fatalf("IsTokenExpired failed: %v", err)
	}

	if expired {
		t.Error("Valid token should not be expired")
	}

	// Generate expired token
	expiredToken, err := GenerateTransferToken(
		"session",
		"sdp",
		"hash",
		"file.txt",
		1024,
		[]byte{1, 2, 3},
		testJWTSecret,
		1*time.Millisecond,
	)
	if err != nil {
		t.Fatalf("GenerateTransferToken failed: %v", err)
	}

	// Wait for expiration
	time.Sleep(10 * time.Millisecond)

	// Check if expired token is detected
	expired, err = IsTokenExpired(expiredToken)
	if err != nil {
		t.Fatalf("IsTokenExpired failed: %v", err)
	}

	if !expired {
		t.Error("Expired token should be detected as expired")
	}
}

func TestIsTokenExpiredInvalidToken(t *testing.T) {
	_, err := IsTokenExpired("invalid.token")
	if err == nil {
		t.Error("Expected error for invalid token")
	}
}
