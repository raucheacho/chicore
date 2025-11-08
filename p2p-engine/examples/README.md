# P2P Engine Examples

This directory contains complete working examples demonstrating various features of the ChiDrop P2P Engine Core.

## Important Note

⚠️ **These examples demonstrate API usage but cannot complete actual file transfers without a signaling server.**

The P2P Engine Core requires a WebRTC connection between sender and receiver. This requires:

- A signaling server to exchange WebRTC connection information (SDP, ICE candidates)
- Both sender and receiver connected to the signaling server simultaneously
- Network connectivity between peers (direct P2P or via TURN relay)

**What works in these examples:**

- ✅ Token generation and validation
- ✅ Session creation (send/receive)
- ✅ Manifest creation and validation
- ✅ Event handler setup
- ✅ State export/import

**What doesn't work without a signaling server:**

- ❌ Actual file transfer (will timeout waiting for WebRTC data channel)
- ❌ Progress updates during transfer
- ❌ Completion events

For a complete working implementation with signaling server, see the [CLI application](../../apps/cli/) or [signaling server](../../services/signaling/).

## Examples

### 1. Basic Send

**Location:** `basic_send/`

Demonstrates the simplest way to send a file using the P2P engine.

**Features:**

- Create a send session
- Set up basic event handlers
- Generate transfer token
- Handle graceful shutdown with state export

**Usage:**

```bash
cd basic_send
go run main.go <file_path> <recipient_email>

# Example
go run main.go ./document.pdf user@example.com
```

### 2. Basic Receive

**Location:** `basic_receive/`

Demonstrates how to receive a file using a transfer token.

**Features:**

- Validate transfer token
- Create receive session
- Handle chunk verification
- Save received file

**Usage:**

```bash
cd basic_receive
go run main.go <transfer_token> [output_directory]

# Example
go run main.go eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9... ./downloads
```

### 3. Pause and Resume

**Location:** `pause_resume/`

Demonstrates pause/resume functionality with state persistence.

**Features:**

- Automatic pause after 30 seconds
- Export session state to JSON file
- Resume from saved state
- Support both send and receive sessions

**Usage:**

```bash
cd pause_resume

# Start a transfer (will auto-pause after 30s)
go run main.go send ./large_file.zip

# Resume the transfer
go run main.go resume ./session_state.json
```

### 4. Custom Configuration

**Location:** `custom_config/`

Demonstrates how to customize engine configuration for specific use cases.

**Features:**

- Custom chunk size (32 MB)
- Larger sliding window (20 chunks)
- Bandwidth limiting
- Multiple STUN/TURN servers
- Extended token validity
- Premium plan limits

**Usage:**

```bash
cd custom_config
go run main.go <file_path> <recipient_email>

# Example
go run main.go ./video.mp4 user@example.com
```

**Configuration Highlights:**

- 32 MB chunks for large files
- 20 chunks in flight for high-bandwidth connections
- 10 MB/s bandwidth limit
- 48-hour token validity
- Unlimited file size (premium plan)

### 5. Event Handling

**Location:** `event_handling/`

Demonstrates comprehensive event handling and metrics collection.

**Features:**

- Detailed progress tracking
- Milestone notifications (25%, 50%, 75%, 100%)
- Automatic state saving at milestones
- Error tracking and retry counting
- Performance metrics (average speed, peak speed)
- Metrics export to JSON

**Usage:**

```bash
cd event_handling
go run main.go <file_path> <recipient_email>

# Example
go run main.go ./presentation.pptx team@example.com
```

**Output Files:**

- `session_state_<percentage>_percent.json` - State saved at milestones
- `session_error_<timestamp>.json` - State saved on errors
- `transfer_metrics_<session_id>.json` - Complete metrics report

## Common Patterns

### Setting Up Event Handlers

All examples demonstrate proper event handler setup:

```go
// Progress updates
session.SetOnProgress(func(stats *transfer.TransferStats) {
    fmt.Printf("Progress: %.2f%%\n", stats.Percentage())
})

// Error handling
session.SetOnError(func(err error) {
    log.Printf("Error: %v\n", err)
})

// Completion
session.SetOnCompleted(func() {
    fmt.Println("Transfer completed!")
})
```

### Exporting and Saving State

For pause/resume functionality:

```go
// Export state
state, err := session.ExportState()
if err != nil {
    log.Fatal(err)
}

// Serialize to JSON
stateJSON, err := state.ToJSON()
if err != nil {
    log.Fatal(err)
}

// Save to file or database
os.WriteFile("session_state.json", stateJSON, 0644)
```

### Resuming from State

```go
// Load state
stateJSON, err := os.ReadFile("session_state.json")
if err != nil {
    log.Fatal(err)
}

// Deserialize
state, err := session.SessionStateFromJSON(stateJSON)
if err != nil {
    log.Fatal(err)
}

// Validate
if err := state.Validate(); err != nil {
    log.Fatal(err)
}

// Resume
if state.Role == session.RoleSender {
    resumedSession, err := engine.ResumeSendSession(ctx, state)
} else {
    resumedSession, err := engine.ResumeReceiveSession(ctx, state)
}
```

### Error Handling

Proper error type checking:

```go
session.SetOnError(func(err error) {
    if p2pErr, ok := err.(*p2p.P2PError); ok {
        switch p2pErr.Code {
        case p2p.ErrConnectionFailed:
            // Handle connection failure
        case p2p.ErrDiskFull:
            // Handle disk full
        case p2p.ErrChunkVerificationFailed:
            // Handle verification failure
        }
    }
})
```

## Building Examples

Each example can be built as a standalone binary:

```bash
cd <example_directory>
go build -o example main.go
./example <arguments>
```

## Dependencies

All examples require:

- Go 1.21 or later
- The P2P Engine Core module
- The Crypto module
- The Protos module

Install dependencies:

```bash
cd core/p2p-engine
go mod download
```

## Testing Examples

### Test Basic Send/Receive

1. Terminal 1 (Sender):

```bash
cd basic_send
go run main.go ./test_file.txt sender@example.com
# Copy the transfer token
```

2. Terminal 2 (Receiver):

```bash
cd basic_receive
go run main.go <paste_transfer_token> ./downloads
```

### Test Pause/Resume

1. Start transfer:

```bash
cd pause_resume
go run main.go send ./large_file.zip
# Wait for auto-pause after 30s
```

2. Resume transfer:

```bash
go run main.go resume ./session_state.json
```

## Best Practices Demonstrated

1. **Always set error handlers** - All examples include comprehensive error handling
2. **Validate configuration** - Custom config example shows validation
3. **Export state regularly** - Pause/resume and event handling examples show state persistence
4. **Handle graceful shutdown** - Basic examples show signal handling
5. **Log important events** - Event handling example shows detailed logging
6. **Collect metrics** - Event handling example shows metrics collection
7. **Use typed errors** - All examples demonstrate proper error type checking

## Troubleshooting

### "Failed to create engine: invalid configuration"

- Ensure `JWTSecret` is set in configuration
- Validate all required configuration fields

### "Failed to create send session: file not found"

- Check file path is correct and file exists
- Ensure file is readable

### "Failed to create receive session: invalid transfer token"

- Ensure token is complete and not truncated
- Verify JWT secret matches between sender and receiver
- Check token hasn't expired (24h default validity)

### "Transfer failed: connection failed"

- Check network connectivity
- Verify STUN/TURN servers are accessible
- Consider using `ForceTURN: true` for restrictive networks

## Additional Resources

- [API Reference](../API.md)
- [Event Handlers Guide](../EVENTS.md)
- [Session State Format](../SESSION_STATE.md)
- [Main README](../README.md)
