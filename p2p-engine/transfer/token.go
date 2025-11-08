package transfer

import (
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// TransferTokenClaims represents the JWT claims for a transfer token
type TransferTokenClaims struct {
	SessionID       string `json:"session_id"`
	SenderSDP       string `json:"sender_sdp"`
	FileHash        string `json:"file_hash"`
	FileName        string `json:"file_name"`
	FileSize        int64  `json:"file_size"`
	SenderPublicKey string `json:"sender_public_key"` // hex encoded
	jwt.RegisteredClaims
}

// GenerateTransferToken generates a JWT token containing transfer metadata
// Token validity: 24 hours by default
func GenerateTransferToken(
	sessionID string,
	senderSDP string,
	fileHash string,
	fileName string,
	fileSize int64,
	senderPublicKey []byte,
	jwtSecret string,
	validity time.Duration,
) (string, error) {
	if jwtSecret == "" {
		return "", fmt.Errorf("JWT secret is required")
	}

	if sessionID == "" {
		sessionID = uuid.New().String()
	}

	// Create claims
	now := time.Now()
	claims := TransferTokenClaims{
		SessionID:       sessionID,
		SenderSDP:       senderSDP,
		FileHash:        fileHash,
		FileName:        fileName,
		FileSize:        fileSize,
		SenderPublicKey: fmt.Sprintf("%x", senderPublicKey),
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(validity)),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ID:        sessionID,
		},
	}

	// Create token
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	// Sign token
	tokenString, err := token.SignedString([]byte(jwtSecret))
	if err != nil {
		return "", fmt.Errorf("failed to sign token: %w", err)
	}

	return tokenString, nil
}

// ValidateTransferToken validates a JWT token and returns the claims
func ValidateTransferToken(tokenString string, jwtSecret string) (*TransferTokenClaims, error) {
	if jwtSecret == "" {
		return nil, fmt.Errorf("JWT secret is required")
	}

	// Parse token
	token, err := jwt.ParseWithClaims(tokenString, &TransferTokenClaims{}, func(token *jwt.Token) (interface{}, error) {
		// Verify signing method
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(jwtSecret), nil
	})

	if err != nil {
		return nil, fmt.Errorf("failed to parse token: %w", err)
	}

	// Extract claims
	claims, ok := token.Claims.(*TransferTokenClaims)
	if !ok || !token.Valid {
		return nil, fmt.Errorf("invalid token")
	}

	// Check expiration
	if claims.ExpiresAt != nil && claims.ExpiresAt.Before(time.Now()) {
		return nil, fmt.Errorf("token has expired")
	}

	return claims, nil
}

// IsTokenExpired checks if a token is expired without full validation
func IsTokenExpired(tokenString string) (bool, error) {
	// Parse without validation to check expiration
	token, _, err := jwt.NewParser().ParseUnverified(tokenString, &TransferTokenClaims{})
	if err != nil {
		return false, fmt.Errorf("failed to parse token: %w", err)
	}

	claims, ok := token.Claims.(*TransferTokenClaims)
	if !ok {
		return false, fmt.Errorf("invalid token claims")
	}

	if claims.ExpiresAt != nil && claims.ExpiresAt.Before(time.Now()) {
		return true, nil
	}

	return false, nil
}
