package p2pengine

import "time"

// TransferToken represents the JWT token metadata
type TransferToken struct {
	SessionID       string    `json:"session_id"`
	FileHash        string    `json:"file_hash"`
	FileName        string    `json:"file_name"`
	FileSize        int64     `json:"file_size"`
	SenderPublicKey []byte    `json:"sender_public_key"`
	ExpiresAt       time.Time `json:"expires_at"`
}

// IsExpired checks if the token has expired
func (t *TransferToken) IsExpired() bool {
	return time.Now().After(t.ExpiresAt)
}
