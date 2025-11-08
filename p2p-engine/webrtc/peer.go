package webrtc

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/pion/webrtc/v3"
)

// PeerState represents the state of a peer connection
type PeerState int

const (
	StateNew PeerState = iota
	StateConnecting
	StateConnected
	StateDisconnected
	StateFailed
)

// String returns the string representation of PeerState
func (s PeerState) String() string {
	switch s {
	case StateNew:
		return "new"
	case StateConnecting:
		return "connecting"
	case StateConnected:
		return "connected"
	case StateDisconnected:
		return "disconnected"
	case StateFailed:
		return "failed"
	default:
		return "unknown"
	}
}

// PeerConfig holds the configuration for a peer connection
type PeerConfig struct {
	STUNServers []string
	TURNServers []TURNServer
	ForceTURN   bool
	ICETimeout  int // seconds
}

// TURNServer represents a TURN server configuration
type TURNServer struct {
	URLs       []string
	Username   string
	Credential string
}

// Peer represents a WebRTC peer connection
type Peer struct {
	ID              string
	Connection      *webrtc.PeerConnection
	DataChannel     *webrtc.DataChannel
	ICECandidates   []webrtc.ICECandidateInit
	State           PeerState
	Config          *PeerConfig
	SignalingClient *SignalingClient
	RoomID          string
	
	mu              sync.RWMutex
	
	// Event handlers
	onICECandidate          func(candidate *webrtc.ICECandidate)
	onDataChannel           func(channel *webrtc.DataChannel)
	onConnectionStateChange func(state PeerState)
	
	// Signaling state
	dataChannelReady chan struct{}
}

// NewPeer creates a new peer connection
func NewPeer(id string, config *PeerConfig) (*Peer, error) {
	if config == nil {
		config = DefaultPeerConfig()
	}

	// Build WebRTC configuration
	rtcConfig := webrtc.Configuration{
		ICEServers: buildICEServers(config),
	}

	// Create peer connection
	peerConnection, err := webrtc.NewPeerConnection(rtcConfig)
	if err != nil {
		return nil, fmt.Errorf("failed to create peer connection: %w", err)
	}

	peer := &Peer{
		ID:               id,
		Connection:       peerConnection,
		ICECandidates:    make([]webrtc.ICECandidateInit, 0),
		State:            StateNew,
		Config:           config,
		dataChannelReady: make(chan struct{}),
	}

	// Set up connection state change handler
	peerConnection.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		peer.handleConnectionStateChange(state)
	})
	
	// Set up ICE candidate handler
	peerConnection.OnICECandidate(func(candidate *webrtc.ICECandidate) {
		if candidate != nil {
			peer.handleICECandidate(candidate)
		}
	})

	// Set up ICE candidate handler
	peerConnection.OnICECandidate(func(candidate *webrtc.ICECandidate) {
		if candidate != nil {
			peer.mu.Lock()
			peer.ICECandidates = append(peer.ICECandidates, candidate.ToJSON())
			peer.mu.Unlock()

			if peer.onICECandidate != nil {
				peer.onICECandidate(candidate)
			}
		}
	})

	// Set up data channel handler
	peerConnection.OnDataChannel(func(channel *webrtc.DataChannel) {
		peer.mu.Lock()
		peer.DataChannel = channel
		peer.mu.Unlock()

		// Signal that data channel is ready
		select {
		case <-peer.dataChannelReady:
			// Already closed
		default:
			close(peer.dataChannelReady)
		}

		if peer.onDataChannel != nil {
			peer.onDataChannel(channel)
		}
	})

	return peer, nil
}

// CreateOffer creates an SDP offer
func (p *Peer) CreateOffer() (string, error) {
	offer, err := p.Connection.CreateOffer(nil)
	if err != nil {
		return "", fmt.Errorf("failed to create offer: %w", err)
	}

	if err := p.Connection.SetLocalDescription(offer); err != nil {
		return "", fmt.Errorf("failed to set local description: %w", err)
	}

	return offer.SDP, nil
}

// CreateAnswer creates an SDP answer
func (p *Peer) CreateAnswer(offerSDP string) (string, error) {
	// Set remote description (offer)
	if err := p.SetRemoteDescription(offerSDP, "offer"); err != nil {
		return "", fmt.Errorf("failed to set remote description: %w", err)
	}

	// Create answer
	answer, err := p.Connection.CreateAnswer(nil)
	if err != nil {
		return "", fmt.Errorf("failed to create answer: %w", err)
	}

	if err := p.Connection.SetLocalDescription(answer); err != nil {
		return "", fmt.Errorf("failed to set local description: %w", err)
	}

	return answer.SDP, nil
}

// SetRemoteDescription sets the remote SDP
func (p *Peer) SetRemoteDescription(sdp string, sdpType string) error {
	var rtcSDPType webrtc.SDPType
	switch sdpType {
	case "offer":
		rtcSDPType = webrtc.SDPTypeOffer
	case "answer":
		rtcSDPType = webrtc.SDPTypeAnswer
	default:
		return fmt.Errorf("invalid SDP type: %s", sdpType)
	}

	sessionDesc := webrtc.SessionDescription{
		Type: rtcSDPType,
		SDP:  sdp,
	}

	if err := p.Connection.SetRemoteDescription(sessionDesc); err != nil {
		return fmt.Errorf("failed to set remote description: %w", err)
	}

	return nil
}

// AddICECandidate adds an ICE candidate
func (p *Peer) AddICECandidate(candidate webrtc.ICECandidateInit) error {
	if err := p.Connection.AddICECandidate(candidate); err != nil {
		return fmt.Errorf("failed to add ICE candidate: %w", err)
	}
	return nil
}

// OpenDataChannel opens a data channel
func (p *Peer) OpenDataChannel(label string) error {
	// Create data channel with unordered delivery for better performance
	dataChannel, err := p.Connection.CreateDataChannel(label, &webrtc.DataChannelInit{
		Ordered: boolPtr(false),
	})
	if err != nil {
		return fmt.Errorf("failed to create data channel: %w", err)
	}

	p.mu.Lock()
	p.DataChannel = dataChannel
	p.mu.Unlock()

	// Set up OnOpen handler to signal when ready
	dataChannel.OnOpen(func() {
		select {
		case <-p.dataChannelReady:
			// Already closed
		default:
			close(p.dataChannelReady)
		}
	})

	return nil
}

// Close closes the peer connection
func (p *Peer) Close() error {
	if p.Connection != nil {
		return p.Connection.Close()
	}
	return nil
}

// OnICECandidate sets the ICE candidate handler
func (p *Peer) OnICECandidate(handler func(candidate *webrtc.ICECandidate)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.onICECandidate = handler
}

// OnDataChannel sets the data channel handler
func (p *Peer) OnDataChannel(handler func(channel *webrtc.DataChannel)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.onDataChannel = handler
}

// OnConnectionStateChange sets the connection state change handler
func (p *Peer) OnConnectionStateChange(handler func(state PeerState)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.onConnectionStateChange = handler
}

// GetState returns the current peer state
func (p *Peer) GetState() PeerState {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.State
}

// handleConnectionStateChange handles WebRTC connection state changes
func (p *Peer) handleConnectionStateChange(state webrtc.PeerConnectionState) {
	var newState PeerState

	switch state {
	case webrtc.PeerConnectionStateNew:
		newState = StateNew
	case webrtc.PeerConnectionStateConnecting:
		newState = StateConnecting
	case webrtc.PeerConnectionStateConnected:
		newState = StateConnected
	case webrtc.PeerConnectionStateDisconnected:
		newState = StateDisconnected
	case webrtc.PeerConnectionStateFailed:
		newState = StateFailed
	case webrtc.PeerConnectionStateClosed:
		newState = StateDisconnected
	default:
		newState = StateNew
	}

	p.mu.Lock()
	p.State = newState
	handler := p.onConnectionStateChange
	p.mu.Unlock()

	if handler != nil {
		handler(newState)
	}
}

// buildICEServers builds the ICE servers configuration
func buildICEServers(config *PeerConfig) []webrtc.ICEServer {
	servers := make([]webrtc.ICEServer, 0)

	// Add STUN servers (unless TURN is forced)
	if !config.ForceTURN && len(config.STUNServers) > 0 {
		servers = append(servers, webrtc.ICEServer{
			URLs: config.STUNServers,
		})
	}

	// Add TURN servers
	for _, turn := range config.TURNServers {
		servers = append(servers, webrtc.ICEServer{
			URLs:       turn.URLs,
			Username:   turn.Username,
			Credential: turn.Credential,
		})
	}

	return servers
}

// DefaultPeerConfig returns the default peer configuration
func DefaultPeerConfig() *PeerConfig {
	return &PeerConfig{
		STUNServers: []string{"stun:stun.l.google.com:19302"},
		TURNServers: []TURNServer{},
		ForceTURN:   false,
		ICETimeout:  30,
	}
}

// boolPtr returns a pointer to a bool
func boolPtr(b bool) *bool {
	return &b
}

// ConnectSignaling connects to the signaling server and sets up message handlers
func (p *Peer) ConnectSignaling(signalingURL string, sessionID string, authToken string) error {
	// Create signaling client
	client, err := NewSignalingClient(signalingURL, authToken)
	if err != nil {
		return fmt.Errorf("failed to create signaling client: %w", err)
	}
	
	p.mu.Lock()
	p.SignalingClient = client
	p.RoomID = sessionID
	p.mu.Unlock()
	
	// Send AUTH message
	// For development, send a dummy token if none provided
	token := authToken
	if token == "" {
		token = "dev-token-skip-auth"
	}
	if err := client.Send(MsgAuth, map[string]string{"token": token}); err != nil {
		return fmt.Errorf("failed to authenticate: %w", err)
	}
	
	// Set up message handlers
	client.On(MsgSDPOffer, p.handleSDPOffer)
	client.On(MsgSDPAnswer, p.handleSDPAnswer)
	client.On(MsgICECandidate, p.handleRemoteICECandidate)
	
	// No JOIN_ROOM needed - peers are identified by session_id in SDP messages
	
	return nil
}

// CreateOffer creates an SDP offer and sends it through signaling
func (p *Peer) CreateOfferAndSignal() error {
	offer, err := p.Connection.CreateOffer(nil)
	if err != nil {
		return fmt.Errorf("failed to create offer: %w", err)
	}
	
	if err := p.Connection.SetLocalDescription(offer); err != nil {
		return fmt.Errorf("failed to set local description: %w", err)
	}
	
	// Send offer through signaling
	if p.SignalingClient != nil {
		payload := map[string]interface{}{
			"session_id": p.RoomID,
			"peer_id":    "receiver", // Receiver will be the peer
			"sdp":        offer.SDP,
		}
		if err := p.SignalingClient.Send(MsgSDPOffer, payload); err != nil {
			return fmt.Errorf("failed to send offer: %w", err)
		}
	}
	
	return nil
}

// CreateAnswer creates an SDP answer and sends it through signaling
func (p *Peer) CreateAnswerAndSignal() error {
	answer, err := p.Connection.CreateAnswer(nil)
	if err != nil {
		return fmt.Errorf("failed to create answer: %w", err)
	}
	
	if err := p.Connection.SetLocalDescription(answer); err != nil {
		return fmt.Errorf("failed to set local description: %w", err)
	}
	
	// Send answer through signaling
	if p.SignalingClient != nil {
		payload := map[string]interface{}{
			"session_id": p.RoomID,
			"peer_id":    "sender", // Sender will be the peer
			"sdp":        answer.SDP,
		}
		if err := p.SignalingClient.Send(MsgSDPAnswer, payload); err != nil {
			return fmt.Errorf("failed to send answer: %w", err)
		}
	}
	
	return nil
}

// handleSDPOffer handles incoming SDP offer
func (p *Peer) handleSDPOffer(payload []byte) error {
	var data map[string]interface{}
	if err := json.Unmarshal(payload, &data); err != nil {
		return err
	}
	
	sdp, ok := data["sdp"].(string)
	if !ok {
		return fmt.Errorf("invalid SDP in offer")
	}
	
	offer := webrtc.SessionDescription{
		Type: webrtc.SDPTypeOffer,
		SDP:  sdp,
	}
	
	if err := p.Connection.SetRemoteDescription(offer); err != nil {
		return fmt.Errorf("failed to set remote description: %w", err)
	}
	
	// Create and send answer
	return p.CreateAnswerAndSignal()
}

// handleSDPAnswer handles incoming SDP answer
func (p *Peer) handleSDPAnswer(payload []byte) error {
	var data map[string]interface{}
	if err := json.Unmarshal(payload, &data); err != nil {
		return err
	}
	
	sdp, ok := data["sdp"].(string)
	if !ok {
		return fmt.Errorf("invalid SDP in answer")
	}
	
	answer := webrtc.SessionDescription{
		Type: webrtc.SDPTypeAnswer,
		SDP:  sdp,
	}
	
	if err := p.Connection.SetRemoteDescription(answer); err != nil {
		return fmt.Errorf("failed to set remote description: %w", err)
	}
	
	return nil
}

// handleRemoteICECandidate handles incoming ICE candidate
func (p *Peer) handleRemoteICECandidate(payload []byte) error {
	var data map[string]interface{}
	if err := json.Unmarshal(payload, &data); err != nil {
		return err
	}
	
	candidate, ok := data["candidate"].(string)
	if !ok {
		return fmt.Errorf("invalid candidate")
	}
	
	sdpMLineIndex, ok := data["sdpMLineIndex"].(float64)
	if !ok {
		return fmt.Errorf("invalid sdpMLineIndex")
	}
	
	sdpMid, ok := data["sdpMid"].(string)
	if !ok {
		return fmt.Errorf("invalid sdpMid")
	}
	
	iceCandidate := webrtc.ICECandidateInit{
		Candidate:     candidate,
		SDPMLineIndex: uint16Ptr(uint16(sdpMLineIndex)),
		SDPMid:        &sdpMid,
	}
	
	return p.AddICECandidate(iceCandidate)
}

// handleICECandidate handles local ICE candidates and sends them through signaling
func (p *Peer) handleICECandidate(candidate *webrtc.ICECandidate) {
	p.mu.RLock()
	handler := p.onICECandidate
	signalingClient := p.SignalingClient
	sessionID := p.RoomID
	p.mu.RUnlock()
	
	// Call user handler if set
	if handler != nil {
		handler(candidate)
	}
	
	// Send through signaling
	if signalingClient != nil && candidate != nil {
		init := candidate.ToJSON()
		payload := map[string]interface{}{
			"session_id":    sessionID,
			"peer_id":       "peer", // Generic peer ID
			"candidate":     init.Candidate,
			"sdpMLineIndex": init.SDPMLineIndex,
			"sdpMid":        init.SDPMid,
		}
		signalingClient.Send(MsgICECandidate, payload)
	}
}

// WaitForDataChannel waits for the data channel to be ready
func (p *Peer) WaitForDataChannel(timeout time.Duration) error {
	select {
	case <-p.dataChannelReady:
		return nil
	case <-time.After(timeout):
		return fmt.Errorf("timeout waiting for data channel")
	}
}

func uint16Ptr(v uint16) *uint16 {
	return &v
}
