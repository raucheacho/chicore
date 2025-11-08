package metadata

import (
	"crypto/ed25519"
	"fmt"

	"github.com/pion/webrtc/v3"
	"github.com/raucheacho/chidrop/core/p2p-engine/session"
)

// MetadataSync handles synchronization of transfer metadata between paired devices
type MetadataSync struct {
	// PeerDevices maps device IDs to their Ed25519 public keys
	PeerDevices map[string]ed25519.PublicKey

	// SyncChannel is the WebRTC DataChannel used for metadata synchronization
	SyncChannel *webrtc.DataChannel

	// Event handlers (set by client applications)
	OnMetadataReceived func(metadata *session.SessionState)
	OnSyncCompleted    func()
	OnError            func(err error)

	// Encryption key for metadata (32 bytes for AES-256)
	// This should be derived from a shared secret between paired devices
	encryptionKey []byte
}

// NewMetadataSync creates a new MetadataSync instance with paired devices
func NewMetadataSync(devices map[string]ed25519.PublicKey, encryptionKey []byte) (*MetadataSync, error) {
	if len(encryptionKey) != 32 {
		return nil, fmt.Errorf("encryption key must be 32 bytes for AES-256")
	}

	if devices == nil {
		devices = make(map[string]ed25519.PublicKey)
	}

	return &MetadataSync{
		PeerDevices:   devices,
		encryptionKey: encryptionKey,
	}, nil
}

// AddPeerDevice adds a new peer device to the sync list
func (ms *MetadataSync) AddPeerDevice(deviceID string, publicKey ed25519.PublicKey) error {
	if deviceID == "" {
		return fmt.Errorf("device ID cannot be empty")
	}
	if len(publicKey) != ed25519.PublicKeySize {
		return fmt.Errorf("invalid public key size")
	}

	ms.PeerDevices[deviceID] = publicKey
	return nil
}

// RemovePeerDevice removes a peer device from the sync list
func (ms *MetadataSync) RemovePeerDevice(deviceID string) {
	delete(ms.PeerDevices, deviceID)
}

// SetSyncChannel sets the WebRTC DataChannel for metadata synchronization
func (ms *MetadataSync) SetSyncChannel(channel *webrtc.DataChannel) error {
	if channel == nil {
		return fmt.Errorf("data channel cannot be nil")
	}

	ms.SyncChannel = channel

	// Set up message handler for incoming metadata
	channel.OnMessage(func(msg webrtc.DataChannelMessage) {
		if err := ms.handleIncomingMetadata(msg.Data); err != nil {
			if ms.OnError != nil {
				ms.OnError(fmt.Errorf("failed to handle incoming metadata: %w", err))
			}
		}
	})

	// Set up close handler
	channel.OnClose(func() {
		if ms.OnSyncCompleted != nil {
			ms.OnSyncCompleted()
		}
	})

	return nil
}

// EncryptAndSendMetadata encrypts metadata and sends it via the sync channel
func (ms *MetadataSync) EncryptAndSendMetadata(metadata *session.SessionState) error {
	if ms.SyncChannel == nil {
		return fmt.Errorf("sync channel not set")
	}

	// Encrypt the metadata
	encrypted, err := EncryptMetadata(metadata, ms.encryptionKey)
	if err != nil {
		return fmt.Errorf("failed to encrypt metadata: %w", err)
	}

	// Send via DataChannel
	if err := ms.SyncChannel.Send(encrypted); err != nil {
		return fmt.Errorf("failed to send metadata: %w", err)
	}

	return nil
}

// handleIncomingMetadata handles incoming encrypted metadata
func (ms *MetadataSync) handleIncomingMetadata(data []byte) error {
	// Decrypt the metadata
	metadata, err := DecryptMetadata(data, ms.encryptionKey)
	if err != nil {
		return fmt.Errorf("failed to decrypt metadata: %w", err)
	}

	// Validate the metadata
	if err := metadata.Validate(); err != nil {
		return fmt.Errorf("invalid metadata: %w", err)
	}

	// Notify the client application
	if ms.OnMetadataReceived != nil {
		ms.OnMetadataReceived(metadata)
	}

	return nil
}

// SyncMetadata synchronizes metadata with conflict resolution
// This is a helper function that combines encryption, sending, and conflict resolution
func (ms *MetadataSync) SyncMetadata(local, remote *session.SessionState) (*session.SessionState, error) {
	// Resolve conflicts using last-write-wins strategy
	merged := ResolveConflict(local, remote)

	// If we have a sync channel and the merged state is different from local,
	// send the merged state to peers
	if ms.SyncChannel != nil && merged != local {
		if err := ms.EncryptAndSendMetadata(merged); err != nil {
			return nil, fmt.Errorf("failed to send merged metadata: %w", err)
		}
	}

	return merged, nil
}

// Close closes the sync channel
func (ms *MetadataSync) Close() error {
	if ms.SyncChannel != nil {
		return ms.SyncChannel.Close()
	}
	return nil
}
