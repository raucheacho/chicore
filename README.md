# P2P Core

Open-source peer-to-peer communication engine with end-to-end encryption.

## 🎯 What is this?

This is the **core P2P engine** that powers our file transfer platform. We're open-sourcing the protocol, cryptography, and networking layer so developers can:

- Build their own P2P applications
- Audit our security implementation
- Contribute improvements to the protocol
- Learn from production-grade P2P code

## ✨ Features

- **End-to-End Encryption**: ECDH P-256 key exchange + AES-256-GCM
- **Device Authentication**: Ed25519 signatures without passwords
- **File Integrity**: SHA-256 hashing for chunks and complete files
- **P2P Protocol**: WebRTC-based direct peer connections
- **Signaling**: Protocol buffers for efficient peer discovery

## 📦 Modules

### `/crypto`

Cryptography primitives for secure communication:

- ECDH key exchange (P-256)
- AES-256-GCM encryption
- SHA-256 hashing
- Ed25519 signatures

[See crypto documentation](./crypto/README.md)

### `/p2p-engine`

WebRTC-based peer-to-peer networking engine

### `/protos`

Protocol buffer definitions for signaling and data transfer

## 🚀 Quick Start

```bash
go get github.com/raucheacho/chicore/crypto
```

```go
package main

import (
    "fmt"
    "github.com/raucheacho/chicore/crypto"
)

func main() {
    // Create encrypted connection
    alice, _ := crypto.NewE2EEncryption()
    bob, _ := crypto.NewE2EEncryption()

    alice.SetPeerPublicKey(bob.GetPublicKey())
    bob.SetPeerPublicKey(alice.GetPublicKey())

    alice.DeriveSharedKey()
    bob.DeriveSharedKey()

    // Send encrypted message
    ciphertext, _ := alice.Encrypt([]byte("Hello!"))
    plaintext, _ := bob.Decrypt(ciphertext)

    fmt.Println(string(plaintext)) // "Hello!"
}
```

## 🔒 Security

- **FIPS-approved algorithms**: P-256, AES-256, SHA-256
- **Cryptographically secure RNG**: All randomness via `crypto/rand`
- **Authenticated encryption**: AES-GCM prevents tampering
- **Perfect forward secrecy**: New keys for each session
- **No password storage**: Ed25519 device keys only

## 🧪 Testing

```bash
cd crypto
go test -v
```

All modules include comprehensive test coverage.

## 📖 Documentation

- [Crypto Module](./crypto/README.md)
- [Protocol Specification](./protos/README.md)
- [P2P Engine](./p2p-engine/README.md)

## 🤝 Contributing

We welcome contributions! Please:

1. Fork the repository
2. Create a feature branch
3. Add tests for new functionality
4. Submit a pull request

## 📜 License

Apache 2.0 - See [LICENSE](./LICENSE)

## 💼 Commercial Use

This core engine is open-source. Our commercial platform includes:

- Desktop & mobile applications
- Cloud relay infrastructure
- Premium TURN servers
- Enterprise features
- SLA & support

For commercial licensing inquiries: [YOUR EMAIL]

## 🌟 Why Open Source?

We believe in:

- **Transparency**: Security through peer review
- **Community**: Better software through collaboration
- **Trust**: Users can verify our encryption claims
- **Innovation**: Enable the next generation of P2P apps

The protocol should be open. The platform can be commercial.

---

Built with ❤️ by [YOUR COMPANY]
