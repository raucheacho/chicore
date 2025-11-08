package p2pengine

import "fmt"

// ErrorCode represents an error code
type ErrorCode int

const (
	ErrConnectionFailed ErrorCode = iota
	ErrICETimeout
	ErrChunkVerificationFailed
	ErrEncryptionFailed
	ErrDecryptionFailed
	ErrFileNotFound
	ErrInvalidManifest
	ErrSessionNotFound
	ErrDiskFull
	ErrNetworkTimeout
	ErrPeerDisconnected
	ErrFileSizeExceeded
	ErrMonthlyLimitReached
	ErrInvalidToken
	ErrTokenExpired
)

// P2PError represents a P2P engine error
type P2PError struct {
	Code    ErrorCode
	Message string
	Cause   error
}

// Error implements the error interface
func (e *P2PError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Cause)
	}
	return e.Message
}

// Unwrap returns the underlying error
func (e *P2PError) Unwrap() error {
	return e.Cause
}

// NewError creates a new P2PError
func NewError(code ErrorCode, message string, cause error) *P2PError {
	return &P2PError{
		Code:    code,
		Message: message,
		Cause:   cause,
	}
}
