package config

import (
	"fmt"
	"time"
)

// Config holds the configuration for the P2P engine
type Config struct {
	ChunkSize     int           `json:"chunk_size" yaml:"chunk_size"`           // Default: 16 Mo (16777216 bytes)
	WindowSize    int           `json:"window_size" yaml:"window_size"`         // Default: 10 chunks
	MaxRetries    int           `json:"max_retries" yaml:"max_retries"`         // Default: 3
	RetryTimeout  time.Duration `json:"retry_timeout" yaml:"retry_timeout"`     // Default: 5s
	MaxRate       int64         `json:"max_rate" yaml:"max_rate"`               // bytes per second, 0 = unlimited
	STUNServers   []string      `json:"stun_servers" yaml:"stun_servers"`
	TURNServers   []TURNServer  `json:"turn_servers" yaml:"turn_servers"`
	ForceTURN     bool          `json:"force_turn" yaml:"force_turn"`
	SignalingURL  string        `json:"signaling_url" yaml:"signaling_url"`
	JWTSecret     string        `json:"jwt_secret" yaml:"jwt_secret"`           // For token generation/validation
	TokenValidity time.Duration `json:"token_validity" yaml:"token_validity"`   // Default: 24h

	// Plan limits
	MaxFileSize  int64 `json:"max_file_size" yaml:"max_file_size"`   // Gratuit: 2 GB, Premium: 0 (unlimited)
	MaxTransfers int   `json:"max_transfers" yaml:"max_transfers"`   // Gratuit: 10/month, Premium: 0 (unlimited)
}

// TURNServer represents a TURN server configuration
type TURNServer struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username"`
	Credential string   `json:"credential"`
}

// DefaultConfig returns the default configuration
func DefaultConfig() *Config {
	return &Config{
		ChunkSize:     16 * 1024 * 1024, // 16 Mo
		WindowSize:    10,
		MaxRetries:    3,
		RetryTimeout:  5 * time.Second,
		MaxRate:       0, // unlimited
		STUNServers:   []string{"stun:stun.l.google.com:19302"},
		TURNServers:   []TURNServer{},
		ForceTURN:     false,
		SignalingURL:  "wss://signal.fileflash.io",
		JWTSecret:     "", // Must be set by client
		TokenValidity: 24 * time.Hour,
		MaxFileSize:   2 * 1024 * 1024 * 1024, // 2 GB for free plan
		MaxTransfers:  10,                      // 10 transfers/month for free plan
	}
}

// Validate validates the configuration
func (c *Config) Validate() error {
	if c.ChunkSize <= 0 {
		return fmt.Errorf("chunk_size must be positive")
	}
	if c.WindowSize <= 0 {
		return fmt.Errorf("window_size must be positive")
	}
	if c.MaxRetries < 0 {
		return fmt.Errorf("max_retries must be non-negative")
	}
	if c.RetryTimeout <= 0 {
		return fmt.Errorf("retry_timeout must be positive")
	}
	if c.SignalingURL == "" {
		return fmt.Errorf("signaling_url is required")
	}
	if c.TokenValidity <= 0 {
		return fmt.Errorf("token_validity must be positive")
	}
	return nil
}
