# ChiDrop Protocol Buffers

Protocol Buffer definitions for ChiDrop's P2P communication protocol.

## Messages

### Signaling Messages

- **AuthMessage**: Authentication with signaling server
- **JoinRoomMessage**: Join a transfer room
- **SDPMessage**: WebRTC Session Description Protocol
- **ICECandidateMessage**: WebRTC ICE candidate

### Transfer Messages

- **TransferInitMessage**: Initiate file transfer with manifest
- **TransferAcceptMessage**: Accept file transfer
- **TransferAbortMessage**: Abort file transfer
- **StatsMessage**: Transfer statistics

### Data Messages

- **ChunkMessage**: Encrypted file chunk
- **ACKMessage**: Acknowledge chunk receipt
- **RetryMessage**: Request chunk retransmission

### Metadata

- **Manifest**: File metadata and chunk hashes

## Code Generation

### Go

```bash
protoc --go_out=. --go_opt=paths=source_relative messages.proto
```

### TypeScript (for web client)

```bash
protoc --ts_out=. messages.proto
```

### Swift (for iOS)

```bash
protoc --swift_out=. messages.proto
```

### Kotlin (for Android)

```bash
protoc --kotlin_out=. messages.proto
```

## Usage

```go
package main

import (
    "github.com/raucheacho/chidrop/core/protos"
    "google.golang.org/protobuf/proto"
)

func main() {
    // Create a manifest
    manifest := &protos.Manifest{
        Version:      "1.0",
        FileName:     "example.txt",
        FileSize:     1024,
        ChunkSize:    16777216,
        ChunksCount:  1,
        FileHash:     "abc123...",
        ChunkHashes:  []string{"def456..."},
    }

    // Serialize to bytes
    data, _ := proto.Marshal(manifest)

    // Deserialize from bytes
    var decoded protos.Manifest
    proto.Unmarshal(data, &decoded)
}
```

## License

MIT
