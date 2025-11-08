# Metadata Synchronization Package

This package provides primitives for synchronizing transfer metadata between paired devices in the ChiDrop P2P Engine.

## Features

- **Metadata Encryption/Decryption**: Serialize SessionState to JSON and encrypt with AES-256-GCM
- **Conflict Resolution**: Last-write-wins strategy based on timestamps
- **MetadataSync**: Manage peer devices and synchronize metadata via WebRTC DataChannel

## Usage

### Encrypting and Decrypting Metadata

```go
import (
    "github.com/raucheacho/chidrop/core/p2p-engine/metadata"
    "github.com/raucheacho/chidrop/core/p2p-engine/session"
)

// Generate a 32-byte encryption key (AES-256)
key := make([]byte, 32)
rand.Read(key)

// Create a session state
state := &session.SessionState{
    ID:        "session-123",
    Role:      session.RoleSender,
    FilePath:  "/path/to/file.txt",
    State:     session.StateInProgress,
    CreatedAt: time.Now(),
    UpdatedAt: time.Now(),
    ExpiresAt: time.Now().Add(24 * time.Hour),
}

// Encrypt metadata
encrypted, err := metadata.EncryptMetadata(state, key)
if err != nil {
    log.Fatal(err)
}

// Decrypt metadata
decrypted, err := metadata.DecryptMetadata(encrypted, key)
if err != nil {
    log.Fatal(err)
}
```

### Resolving Conflicts

```go
import "github.com/raucheacho/chidrop/core/p2p-engine/metadata"

// Compare two session states and get the most recent one
merged := metadata.ResolveConflict(localState, remoteState)

// The function uses last-write-wins strategy:
// 1. Compares UpdatedAt timestamps
// 2. If equal, compares CreatedAt timestamps
// 3. If still equal, returns local state
```

### Using MetadataSync

```go
import (
    "crypto/ed25519"
    "github.com/raucheacho/chidrop/core/p2p-engine/metadata"
)

// Create peer devices map
devices := map[string]ed25519.PublicKey{
    "device-1": publicKey1,
    "device-2": publicKey2,
}

// Create MetadataSync instance
ms, err := metadata.NewMetadataSync(devices, encryptionKey)
if err != nil {
    log.Fatal(err)
}

// Set up event handlers
ms.OnMetadataReceived = func(state *session.SessionState) {
    // Handle received metadata
    log.Printf("Received metadata for session: %s", state.ID)
}

ms.OnSyncCompleted = func() {
    log.Println("Sync completed")
}

ms.OnError = func(err error) {
    log.Printf("Sync error: %v", err)
}

// Set the WebRTC DataChannel for synchronization
err = ms.SetSyncChannel(dataChannel)
if err != nil {
    log.Fatal(err)
}

// Send metadata to peers
err = ms.EncryptAndSendMetadata(sessionState)
if err != nil {
    log.Fatal(err)
}

// Sync with conflict resolution
merged, err := ms.SyncMetadata(localState, remoteState)
if err != nil {
    log.Fatal(err)
}

// Close when done
ms.Close()
```

## Security Considerations

- **Encryption**: All metadata is encrypted with AES-256-GCM before transmission
- **Authentication**: GCM mode provides both confidentiality and authenticity
- **Key Management**: Encryption keys should be derived from a shared secret between paired devices
- **Device Authentication**: Ed25519 public keys are used to identify and authenticate peer devices

## Requirements

This package implements the following requirements from the design document:

- **Requirement 14.2**: Establish DataChannel for metadata synchronization
- **Requirement 14.3**: Serialize and encrypt metadata with AES-256-GCM
- **Requirement 14.4**: Decrypt and deserialize received metadata
- **Requirement 14.5**: Resolve conflicts using last-write-wins strategy
- **Requirement 14.6**: Provide event handlers for metadata sync events

## Notes

- The core library is stateless - client applications are responsible for persisting metadata
- Metadata synchronization only transmits SessionState, not the actual file data
- Conflict resolution uses timestamps, so devices should have synchronized clocks
- The package uses crypto/rand for secure random number generation
