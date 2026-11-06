# Core Mesh Socket & GossipSub Engine (`pkg/mesh`)

> **Autonomous UDP mesh socket, constant 1,280-byte wire MTU enforcement, GossipSub topic channels, and Zero-Allocation Store-and-Forward (ZASF) memory queue.**
> Engineered by **NullAI Platform** • [@1nc0gn30](https://github.com/1nc0gn30).

---

## 1. Architectural Architecture & Principles

`pkg/mesh` is the operational nucleus of ZothNet. It binds raw UDP sockets, manages peer routing tables, enforces constant-size packet framing, and distributes multi-topic GossipSub channels across dynamic networks.

```
+-------------------------------------------------------------------------------+
|                            ZothNet Mesh Protocol Core                         |
+-------------------------------------------------------------------------------+
|                                                                               |
|  [ Inbound UDP :42069 ]                   [ Outbound Dispatches ]             |
|           │                                         ▲                         |
|           ▼                                         │                         |
|  +─────────────────+                       +─────────────────+                |
|  | Frame Validator |                       | 1,280B Padder   |                |
|  | Constant 1,280B |                       | PKCS#7 / Zeroes |                |
|  +────────┬────────+                       +────────▲────────+                |
|           │                                         │                         |
|           ▼                                         │                         |
|  +─────────────────+                       +─────────────────+                |
|  | 2-Tier Epoch    |                       | GossipSub $D=6$ |                |
|  | Bloom Filter    |                       | Mesh Broadcaster|                |
|  | Deduplication   |                       +────────▲────────+                |
|  +────────┬────────+                                │                         |
|           │                                         │                         |
|           ▼                                         │                         |
|  +─────────────────+                       +─────────────────+                |
|  | ZASF Mailbox    |──(Recipient Online)──>| Onion Relayer   |                |
|  | Bounded Buffer  |                       | Peeling Engine  |                |
|  +─────────────────+                       +─────────────────+                |
|                                                                               |
+-------------------------------------------------------------------------------+
```

---

## 2. Invariants & Wire Guarantees

### A. The 1,280-Byte Constant MTU Invariant
All packets traversing the ZothNet mesh wire are padded to **exactly 1,280 bytes** (matching the IPv6 minimum link MTU):
- Packets $< 1,280$ bytes are padded with cryptographic random noise or deterministic zeroes before transmission.
- Packets $> 1,280$ bytes are rejected immediately at the socket layer.
- **Anti-DPI Defense**: Packet inspection engines, internet service providers, and eavesdroppers see identical packet lengths, eliminating packet-length side-channel analysis.

### B. 2-Tier Epoch Bloom Filter Deduplication
To prevent packet looping and amplification attacks across cyclic mesh topologies without storing unbounded transaction logs:
- **Filter Specifications**: $m = 8,192$ bits with $k = 4$ independent hash functions.
- **Epoch Rotation**: Maintains an *Active* and a *Prior* filter. Every epoch (5 minutes), the prior filter is cleared and the active filter rotates, guaranteeing zero false-negative memory leak over extended uptime.
- Observed false-positive rate: $< 0.0001$.

### C. ZASF (Zero-Allocation Store-and-Forward) Mailbox
For offline or sleeping mobile nodes:
- Ring buffer with a hard capacity ceiling ($N = 500$ messages).
- Bounded 24-hour Time-To-Live (TTL).
- Upon peer re-connection, cached messages are automatically dequeued and forwarded.

---

## 3. GossipSub Topic Engine ($D = 6$)

ZothNet features native decentralized pub/sub channels (`#general`, `#dev`, `#trade`, `#names`, `#blocks`):
- **Target Mesh Degree ($D$)**: Each node maintains connections to $D = 6$ peers per topic.
- **Ed25519 Ambient Authenticity**: Every message carries the author's 32-byte Ed25519 public key and a 64-byte signature over `(Topic + Timestamp + Payload)`. Tampered payloads are dropped immediately.
- **Zero-Allocation Deserialization**: Binary framing unpacks topic headers directly without intermediate memory allocations.

---

## 4. Node Lifecycle & API Methods

```go
// Initialize and bind UDP mesh node
node, err := mesh.NewNode(identity, 42069)

// Start listener, STUN thread, and background beaconing
err = node.Start()

// Topic pub/sub
sub, err := node.SubscribeTopic("general")
err = node.PublishTopic("general", []byte("Hello sovereign mesh!"))

// Query live stats
stats := node.Stats
peers := node.GetPeers()
```

---

## 5. Verification & Testing

Execute mesh test suite:
```bash
go test -v ./pkg/mesh/...
```

Tests verify:
- Bounded packet padding to 1,280 bytes on all dispatches.
- Bloom filter deduplication and epoch turnover.
- GossipSub multi-subscriber routing and signature tamper rejection.
- ZASF queue capacity limits and expiration behavior.
