# ChiDrop P2P Engine Core

A stateless, event-driven Go library for peer-to-peer file transfer via WebRTC with end-to-end encryption.

## Features

- **Stateless Architecture**: No persistence in the core, all state management is delegated to client applications
- **Event-Driven**: Emits events for progress, errors, chunk completion, and transfer completion
- **End-to-End Encryption**: AES-256-GCM encryption with ECDH P-256 key exchange
- **Resumable Transfers**: Export/import session state for pause/resume functionality
- **Chunk Verification**: SHA-256 hash verification for each chunk with automatic retry
- **Adaptive Flow Control**: Dynamic sliding window with AIMD algorithm
- **Plan-Based Limits**: Support for free (2GB), premium, and pro plans
- **Cross-Platform**: Works on Linux, macOS, and Windows
- **JWT Token-Based**: Secure transfer tokens with 24-hour validity

## Installation

```bash
go get github.com/raucheacho/chidrop/core/p2p-engine
```

## Quick Start

### Sending a File

```go
package main

import (
    "context"
    "fmt"
    "log"

    p2p "github.com/raucheacho/chidrop/core/p2p-engine"
    "github.com/raucheacho/chidrop/core/p2p-engine/config"
    "github.com/raucheacho/chidrop/core/p2p-engine/session"
)

func main() {
    // Initialize engine with default config
    cfg := config.DefaultConfig()
    cfg.JWTSecret = "your-secret-key" // Required for token generation

    engine, err := p2p.NewEngine(cfg)
    if err != nil {
        log.Fatal(err)
    }
    defer engine.Close()

    // Create send session
    sendSession, err := engine.NewSendSession(
        context.Background(),
        "/path/to/file.pdf",
        "recipient@example.com",
        session.PlanFree,
    )
    if err != nil {
        log.Fatal(err)
    }

    // Set up event handlers
    sendSession.SetOnProgress(func(stats *p2p.TransferStats) {
        fmt.Printf("Progress: %.2f%% | Speed: %.2f MB/s | ETA: %s\n",
            stats.Percentage(), stats.Speed, stats.ETA)
    })

    sendSession.SetOnChunkCompleted(func(chunkIndex int) {
        fmt.Printf("Chunk %d completed\n", chunkIndex)
    })

    sendSession.SetOnCompleted(func() {
        fmt.Println("Transfer completed successfully!")
    })

    sendSession.SetOnError(func(err error) {
        log.Printf("Transfer error: %v\n", err)
    })

    // Generate transfer token for recipient
    metadata, err := engine.GenerateTokenMetadata(sendSession)
    if err != nil {
        log.Fatal(err)
    }

    token, err := engine.GenerateTransferToken(metadata)
    if err != nil {
        log.Fatal(err)
    }

    fmt.Printf("Transfer token: %s\n", token)
    fmt.Println("Send this token to the recipient")

    // Start transfer
    ctx := context.Background()
    if err := sendSession.Start(ctx); err != nil {
        log.Fatal(err)
    }

    // Wait for completion
    sendSession.Wait()
}
```

### Receiving a File

```go
package main

import (
    "context"
    "fmt"
    "log"

    p2p "github.com/raucheacho/chidrop/core/p2p-engine"
    "github.com/raucheacho/chidrop/core/p2p-engine/config"
)

func main() {
    // Initialize engine
    cfg := config.DefaultConfig()
    cfg.JWTSecret = "your-secret-key" // Must match sender's secret

    engine, err := p2p.NewEngine(cfg)
    if err != nil {
        log.Fatal(err)
    }
    defer engine.Close()

    // Transfer token received from sender
    transferToken := "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."

    // Create receive session
    receiveSession, err := engine.NewReceiveSession(
        context.Background(),
        transferToken,
        "./downloads", // Output directory
    )
    if err != nil {
        log.Fatal(err)
    }

    // Set up event handlers
    receiveSession.SetOnProgress(func(stats *p2p.TransferStats) {
        fmt.Printf("Progress: %.2f%% | Speed: %.2f MB/s\n",
            stats.Percentage(), stats.Speed)
    })

    receiveSession.SetOnChunkVerified(func(chunkIndex int, valid bool) {
        if valid {
            fmt.Printf("Chunk %d verified\n", chunkIndex)
        } else {
            fmt.Printf("Chunk %d failed verification, requesting retry\n", chunkIndex)
        }
    })

    receiveSession.SetOnCompleted(func() {
        fmt.Printf("File saved to: %s\n", receiveSession.OutputPath())
    })

    receiveSession.SetOnError(func(err error) {
        log.Printf("Transfer error: %v\n", err)
    })

    // Start receiving
    ctx := context.Background()
    if err := receiveSession.Start(ctx); err != nil {
        log.Fatal(err)
    }

    // Wait for completion
    receiveSession.Wait()
}
```

### Pause and Resume

```go
// Pause a transfer
if err := sendSession.Pause(); err != nil {
    log.Fatal(err)
}

// Export session state for persistence
state, err := sendSession.ExportState()
if err != nil {
    log.Fatal(err)
}

// Serialize to JSON
stateJSON, err := state.ToJSON()
if err != nil {
    log.Fatal(err)
}

// Save to database or file
// ... (client application responsibility)

// Later, resume the transfer
// Load state from storage
stateJSON := loadFromDatabase()

// Deserialize
state, err := session.SessionStateFromJSON(stateJSON)
if err != nil {
    log.Fatal(err)
}

// Resume session
resumedSession, err := engine.ResumeSendSession(context.Background(), state)
if err != nil {
    log.Fatal(err)
}

// Continue transfer
if err := resumedSession.Start(context.Background()); err != nil {
    log.Fatal(err)
}
```

## Architecture

The P2P Engine Core is organized into modular packages:

```
core/p2p-engine/
├── config/          # Configuration management
├── session/         # Session state serialization
├── transfer/        # File transfer logic (sender, receiver, manifest)
├── webrtc/          # WebRTC peer connection and signaling
└── metadata/        # Metadata synchronization primitives

core/crypto/         # Standalone encryption module (AES-GCM, ECDH, SHA-256, Ed25519)
core/protos/         # Protocol Buffers definitions
```

### Design Philosophy

1. **Stateless Core**: The engine does not persist any data. Client applications are responsible for:

   - Persisting session state (using `ExportState()`)
   - Storing cryptographic keys (using Keychain/Keystore)
   - Managing transfer history
   - Tracking plan limits

2. **Event-Driven**: The engine emits events that client applications listen to:

   - `OnProgress`: Transfer progress updates
   - `OnChunkCompleted`: Individual chunk completion
   - `OnChunkVerified`: Chunk verification results
   - `OnError`: Error notifications
   - `OnCompleted`: Transfer completion

3. **Modular Design**: Each package has a single responsibility and minimal dependencies

## API Reference

See [API.md](./API.md) for complete API documentation.

## Event Handlers

See [EVENTS.md](./EVENTS.md) for detailed event handler documentation.

## Session State Format

See [SESSION_STATE.md](./SESSION_STATE.md) for SessionState serialization format and examples.

## Important: Signaling Server Required

⚠️ **The P2P Engine Core requires a signaling server for actual file transfers.**

The core library provides the transfer logic, encryption, and session management, but **does not include** the signaling server needed to establish WebRTC connections between peers.

**To use this library in production, you need:**

1. A signaling server (WebSocket server) - see [services/signaling/](../../services/signaling/)
2. A client application that connects to the signaling server - see [apps/cli/](../../apps/cli/)

The examples in this repository demonstrate API usage but will timeout without a signaling server.

## Examples

See the [examples/](./examples/) directory for complete working examples:

- [Basic Send](./examples/basic_send/)
- [Basic Receive](./examples/basic_receive/)
- [Pause and Resume](./examples/pause_resume/)
- [Custom Configuration](./examples/custom_config/)
- [Event Handling](./examples/event_handling/)

## Configuration

The engine is highly configurable. See [config/config.go](./config/config.go) for all options:

```go
cfg := &config.Config{
    ChunkSize:     16 * 1024 * 1024, // 16 MB chunks
    WindowSize:    10,                // 10 chunks in flight
    MaxRetries:    3,                 // 3 retries per chunk
    RetryTimeout:  5 * time.Second,   // 5s retry timeout
    MaxRate:       0,                 // Unlimited bandwidth
    STUNServers:   []string{"stun:stun.l.google.com:19302"},
    TURNServers:   []config.TURNServer{},
    ForceTURN:     false,
    SignalingURL:  "wss://signal.example.com",
    JWTSecret:     "your-secret-key",
    TokenValidity: 24 * time.Hour,
}
```

## Error Handling

The engine provides typed errors for different failure scenarios:

```go
import "github.com/raucheacho/chidrop/core/p2p-engine"

switch err := err.(type) {
case *p2p.P2PError:
    switch err.Code {
    case p2p.ErrConnectionFailed:
        // Handle connection failure
    case p2p.ErrChunkVerificationFailed:
        // Handle chunk verification failure
    case p2p.ErrFileSizeExceeded:
        // Handle file size limit exceeded
    }
}
```

## Testing

Run all tests:

```bash
cd core/p2p-engine
go test ./...
```

Run integration tests:

```bash
go test -v -run TestIntegration
```

## License

MIT

## Contributing

Contributions are welcome! Please read the contributing guidelines before submitting PRs.

## Support

For issues and questions, please open an issue on GitHub.
