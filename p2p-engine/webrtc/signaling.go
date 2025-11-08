package webrtc

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// MessageType represents the type of signaling message
type MessageType string

const (
	MsgAuth         MessageType = "AUTH"
	MsgSDPOffer     MessageType = "SDP_OFFER"
	MsgSDPAnswer    MessageType = "SDP_ANSWER"
	MsgICECandidate MessageType = "ICE_CANDIDATE"
)

// MessageHandler is a function that handles a signaling message
type MessageHandler func(payload []byte) error

// SignalingMessage represents a signaling message
type SignalingMessage struct {
	Type    MessageType     `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

// SignalingClient manages WebSocket connection to the signaling server
type SignalingClient struct {
	URL        string
	Connection *websocket.Conn
	AuthToken  string

	handlers map[MessageType]MessageHandler
	mu       sync.RWMutex

	closeChan chan struct{}
	closed    bool
}

// NewSignalingClient creates a new signaling client
func NewSignalingClient(url string, authToken string) (*SignalingClient, error) {
	// Create a dialer with TLS config that skips verification for localhost
	dialer := websocket.DefaultDialer
	dialer.TLSClientConfig = &tls.Config{
		InsecureSkipVerify: true, // Skip TLS verification for development
	}
	
	// Connect to signaling server
	conn, _, err := dialer.Dial(url, http.Header{})
	if err != nil {
		return nil, fmt.Errorf("failed to connect to signaling server: %w", err)
	}

	client := &SignalingClient{
		URL:        url,
		Connection: conn,
		AuthToken:  authToken,
		handlers:   make(map[MessageType]MessageHandler),
		closeChan:  make(chan struct{}),
		closed:     false,
	}

	return client, nil
}

// Send sends a message to the signaling server
func (sc *SignalingClient) Send(msgType MessageType, payload interface{}) error {
	sc.mu.RLock()
	if sc.closed {
		sc.mu.RUnlock()
		return fmt.Errorf("signaling client is closed")
	}
	sc.mu.RUnlock()

	// Marshal payload
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal payload: %w", err)
	}

	// Create message with timestamp
	msg := map[string]interface{}{
		"type":      msgType,
		"payload":   json.RawMessage(payloadBytes),
		"timestamp": time.Now().Unix(),
	}

	// Marshal message
	msgBytes, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("failed to marshal message: %w", err)
	}

	// Send message
	sc.mu.Lock()
	defer sc.mu.Unlock()

	if err := sc.Connection.WriteMessage(websocket.TextMessage, msgBytes); err != nil {
		return fmt.Errorf("failed to send message: %w", err)
	}

	return nil
}

// On registers a message handler
func (sc *SignalingClient) On(msgType MessageType, handler MessageHandler) {
	sc.mu.Lock()
	defer sc.mu.Unlock()
	sc.handlers[msgType] = handler
}

// Listen starts listening for messages from the signaling server
func (sc *SignalingClient) Listen(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-sc.closeChan:
			return nil
		default:
			// Set read deadline
			if err := sc.Connection.SetReadDeadline(time.Now().Add(30 * time.Second)); err != nil {
				return fmt.Errorf("failed to set read deadline: %w", err)
			}

			// Read message
			_, msgBytes, err := sc.Connection.ReadMessage()
			if err != nil {
				if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
					return nil
				}
				return fmt.Errorf("failed to read message: %w", err)
			}

			// Parse message
			var msg SignalingMessage
			if err := json.Unmarshal(msgBytes, &msg); err != nil {
				// Log error but continue listening
				continue
			}

			// Handle message
			sc.mu.RLock()
			handler, exists := sc.handlers[msg.Type]
			sc.mu.RUnlock()

			if exists {
				if err := handler(msg.Payload); err != nil {
					// Log error but continue listening
					continue
				}
			}
		}
	}
}

// Close closes the signaling client
func (sc *SignalingClient) Close() error {
	sc.mu.Lock()
	defer sc.mu.Unlock()

	if sc.closed {
		return nil
	}

	sc.closed = true
	close(sc.closeChan)

	if sc.Connection != nil {
		// Send close message
		err := sc.Connection.WriteMessage(
			websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""),
		)
		if err != nil {
			// Ignore error, just close
		}

		return sc.Connection.Close()
	}

	return nil
}
