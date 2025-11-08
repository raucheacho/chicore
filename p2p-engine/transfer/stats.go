package transfer

import "time"

// TransferStats holds statistics about a transfer
type TransferStats struct {
	BytesSent      int64         `json:"bytes_sent"`
	BytesReceived  int64         `json:"bytes_received"`
	BytesTotal     int64         `json:"bytes_total"`
	ChunksSent     int           `json:"chunks_sent"`
	ChunksReceived int           `json:"chunks_received"`
	ChunksTotal    int           `json:"chunks_total"`
	ChunksDropped  int           `json:"chunks_dropped"`
	Speed          float64       `json:"speed"` // MB/s
	ETA            time.Duration `json:"eta"`
	StartTime      time.Time     `json:"start_time"`
}

// Percentage returns the transfer progress as a percentage (0-100)
func (s *TransferStats) Percentage() float64 {
	if s.BytesTotal == 0 {
		return 0
	}
	return float64(s.BytesSent) / float64(s.BytesTotal) * 100
}
