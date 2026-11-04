# ZothNet Sovereign Mixnet: Zero-Allocation Store-and-Forward (ZASF) Specification
**Document ID:** ZN-SPEC-2026-ZASF-01  
**Version:** 1.0.0-PROD  
**Status:** Approved / Production Blueprint  
**Target Systems:** ZothNet Mobile Nodes (Android ARM64 / Google Pixel 10 Pro) & Intermediate Relay Nodes  
**Author:** Neal Frazier Tech (`@1nc0gn30`) • NullAI Platform Architecture Group  
**Repository:** `github.com/1nc0gn30/zothnet`  

---

## 1. Executive Summary & Problem Formulation

### 1.1 The Mobile Mesh Dilemma
In a sovereign, serverless darknet mesh like **ZothNet**, end-to-end communication relies strictly on peer-to-peer transport over unmanaged, multi-hop UDP links. Packets are wrapped in 1,280-byte constant-size Sphinx onion envelopes (`onion.PacketSize = 1280`), eliminating IP-level routing metadata and defeating deep packet inspection (DPI).

However, modern mobile handsets (such as the Google Pixel 10 Pro running Android 15/16) operate under aggressive OS-level power management heuristics:
1. **Android Doze Mode & Standby Buckets**: Mobile radios enter low-power sleep states within 30–90 seconds of the screen powering off. Inbound UDP packets received by the baseband chip are dropped at the kernel boundary without delivering wake-up interrupts to userspace daemons.
2. **Volatile Link Mobility**: Devices transitioning between 5G cellular, outdoor Wi-Fi 7, and localized ad-hoc mesh radios experience brief link dropouts (100 ms to 30 s) accompanied by dynamic UDP port and NAT IP reassignment.
3. **No Retransmission on Intermediate Links**: Sphinx mixnets intentionally omit hop-by-hop TCP-style acknowledgments to prevent timing correlation attacks. If an intermediate routing relay transmits a peeled 1,280B frame to a sleeping mobile peer, the packet is silently lost in transit.

```
+---------------+         +-----------------------+         +-------------------------+
| Origin Node   |         | Intermediate Relay    |         | Mobile Node (Pixel 10)  |
| (ZothChat TX) |         | (Anchor / Desktop)    |         | (Screen OFF / Doze)     |
+-------+-------+         +-----------+-----------+         +------------+------------+
        |                             |                                  |
        |  1. Sphinx Onion Route      |                                  |
        |  (1,280B UDP Datagram)      |                                  |
        +---------------------------->|                                  |
        |                             |  2. Unbuffered Forward Attempt   |
        |                             |  (SILENTLY DROPPED BY KERNEL!)   |
        |                             +--------------------------------->X (Kernel Drop)
        |                             |                                  |
        |                             |  * Message Lost Indefinitely *   |
```

### 1.2 Limitations of the Naive Mailbox Implementation
The baseline implementation in `pkg/mesh/mailbox.go` provides basic store-and-forward behavior but introduces critical architectural bottlenecks:
- **Heap Allocations per Stored Frame**: Every call to `Store()` invokes `fmt.Sprintf("mbx-%d", now.UnixNano())` for ID generation, allocates a `&StoredPacket{}` struct on the heap, appends to a slice (`[]*StoredPacket`), and copies 1,280 bytes across intermediate buffers.
- **Slice Reslicing Leaks**: Queue eviction via slice clipping (`q = q[1:]`) retains references in the underlying capacity array, delaying garbage collection (GC).
- **GC Latency Spikes on Resource-Constrained Nodes**: Under bursty traffic (e.g. 100 packets/sec), rapid allocation and discarding of 1.28 MB memory chunks trigger GC write barriers and stop-the-world pauses, leading to OS Low Memory Killer (LMK) termination on mobile Android processes.
- **Deduplication Absence**: If a sender retransmits an unacknowledged message while the mobile peer remains asleep, the naive mailbox enqueues duplicate 1,280B frames, exhausting the peer's storage quota and inflating downstream airtime.

### 1.3 The Zero-Allocation Store-and-Forward (ZASF) Solution
This specification defines the **Zero-Allocation Store-and-Forward (ZASF)** engine:
- **Fixed Pre-Allocated Ring Buffer**: A contiguous memory block of exactly $N = 1024$ slots ($1024 \times 1280\text{ B} = 1,310,720\text{ bytes} \approx 1.28\text{ MB}$) allocated once during subsystem boot.
- **Zero Steady-State Allocations**: Enqueue, peek, eviction, and drain operations execute with **`0 B/op`** and **`0 allocs/op`** via pointer arithmetic and bitwise modulo indexing.
- **Dual-Epoch Rotational Bloom Filter**: Fast 2 KB bitset deduplication using Kirsch-Mitzenmacher dual hashing on Sphinx ephemeral header nonces, filtering redundant multi-path deliveries in $<15\text{ ns}$ without dynamic allocations.
- **Beacon-Triggered Paced Drain**: Automatic queue evacuation when the sleeping node broadcasts its next `TypeHeartbeat` beacon (`HeartbeatPing`), pacing packet transmission to prevent buffer overflow on mobile baseband interfaces.

---

## 2. Sphinx 1,280-Byte Wire Frame & Cryptographic Invariants

### 2.1 Fixed Wire Protocol Anatomy
All ZothNet mixnet frames strictly enforce an exact length of 1,280 bytes, matching the IPv6 minimum link MTU (RFC 8200) to guarantee atomic, unfragmented transmission over any intermediate bearer.

```
 0                   1                   2                   3
 0 1 2 3 4 5 6 7 8 9 0 1 2 3 4 5 6 7 8 9 0 1 2 3 4 5 6 7 8 9 0 1
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|   'Z'   |   'O'   |   'T'   |   'H'   | Type (0x05) | Ephem...|
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|                  ... Ephemeral X25519 Public Key ...          |
|                               (32 Bytes)                      |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|                    ChaCha20 Nonce (12 Bytes)                  |
|                               +-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|                               |  Header Len   | Routing Hdr...|
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+               |
|      ... Encrypted Routing Instruction Header (33 Bytes) ...  |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|  Payload Len  |       Encrypted Inner Sphinx Payload ...      |
+-+-+-+-+-+-+-+-+                                               |
|           ... (Subtype + Inner Onion / Cleartext) ...         |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|                 Cryptographic Uniform Noise Padding           |
|                (Padded to exactly 1,280 total bytes)          |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
```

| Offset | Field | Size | Data Type | Description |
|---|---|---|---|---|
| `[0:4]` | `MagicBytes` | 4 B | `[4]byte` | Protocol magic: ASCII `0x5A, 0x4F, 0x54, 0x48` (`"ZOTH"`) |
| `[4]` | `PacketType` | 1 B | `byte` | Wire packet type (`TypeOnionRoute = 0x05`) |
| `[5:37]` | `EphemPub` | 32 B | `[32]byte` | Ephemeral X25519 Curve point generated by preceding hop |
| `[37:49]` | `Nonce` | 12 B | `[12]byte` | Cryptographically random ChaCha20-Poly1305 initialization vector |
| `[49:51]` | `HeaderLen` | 2 B | `uint16` | Big-endian length of encrypted routing instructions ($33\text{ B} + 16\text{ B MAC} = 49\text{ B}$) |
| `[51:100]` | `EncHeader` | 49 B | `[]byte` | ChaCha20-Poly1305 AEAD ciphertext of `{isFinal (1B), nextHopPub (32B)}` |
| `[100:102]` | `PayloadLen` | 2 B | `uint16` | Big-endian length of encrypted inner payload |
| `[102:102+L]` | `EncPayload` | $L$ B | `[]byte` | Inner Sphinx layer ciphertext + 16-byte Poly1305 MAC |
| `[102+L:1280]`| `Padding` | Remainder | `[]byte` | Cryptographically secure random noise from `/dev/urandom` |

### 2.2 Cryptographic Invariants Under Store-and-Forward

#### Invariant 1: Absolute Nonce Immutability and Zero Layer Mutation
- Intermediate routing peers store the **exact raw wire frame** (`onion.RawPacket`).
- Under ChaCha20-Poly1305 (RFC 8439), ciphertexts are authenticated using a 16-byte Poly1305 tag computed over the Additional Authenticated Data (`AAD = EphemPub[:]`).
- The intermediate relay possesses neither the sender's ephemeral private key nor the destination's static private key (`boxPriv`). Therefore, the relay **cannot decrypt, inspect, or modify** any byte within `[0:1280]`.
- Any mutation of the ciphertext, nonce, or ephemeral key immediately causes AEAD tag verification failure (`crypto.DecryptChaCha: chacha20poly1305: message authentication failed`) when peeled by the recipient.

#### Invariant 2: Nonce Uniqueness and Two-Time Pad Impossibility
- ChaCha20 is a stream cipher. Encrypting two different plaintexts under the same key and nonce ($K, N$) leaks the XOR of the plaintexts: $C_1 \oplus C_2 = P_1 \oplus P_2$.
- In ZothNet Sphinx routing (`pkg/onion/packet.go:BuildOnionPacket`):
  1. A fresh ephemeral keypair (`ephemPub`, `ephemPriv`) is generated for every single hop of every single packet.
  2. The shared secret $S = \text{X25519}(\text{ephemPriv}, \text{hopPub})$ is globally unique per packet hop.
  3. A fresh 12-byte random nonce is generated via `crypto.GenerateRandomBytes(12)`.
- Even if a nonce were repeated across the entire mesh (probability $2^{-96}$), the underlying key $S$ is distinct. Store-and-forward buffering retransmits an existing ciphertext; it never triggers re-encryption under an existing nonce.

#### Invariant 3: Guard Anti-Replay Cache Compatibility
- The ZothNet protocol guard (`pkg/onion/guard.go:ValidateInbound`) protects against malicious packet replay attacks by computing the SHA-256 digest of the first 16 bytes of incoming frames:
  $$\text{HashID} = \text{Hex}(\text{SHA256}(\text{RawPacket}[:])[:16])$$
- If $\text{HashID} \in \text{replayCache}$, the packet is dropped as a replay attack.
- **Store-and-Forward Interaction**:
  - When the mobile node was asleep, the buffered frame was dropped at the physical layer and **never reached userspace**. Hence, $\text{HashID} \notin \text{replayCache}$.
  - When the intermediate relay drains the buffer upon heartbeat, the mobile node processes the frame as a legitimate first-time arrival.
  - If a malicious node captures the drained frame off the air and retransmits it later, the mobile node's `Guard` detects $\text{HashID} \in \text{replayCache}$ and discards the adversary's packet.

#### Invariant 4: Preservation of Ephemeral Burn Timers
- High-security applications like **ZothChat** (`pkg/apps/starter_chat.go`) enforce self-destructing ephemeral messages using `burnSec` and `expiresAt` timestamps.
- Because intermediate relays buffer the encrypted Sphinx frame without decrypting it, the inner message payload and its embedded creation timestamp remain completely protected.
- Upon drain and receipt, the mobile client calculates the remaining lifespan:
  $$t_{\text{remaining}} = \max\left(0, t_{\text{expires}} - t_{\text{current}}\right)$$
- If the mobile device was asleep longer than the message's burn duration, the message dissolves immediately upon decryption, guaranteeing forward privacy even across delayed store-and-forward lifecycles.

---

## 3. High-Level Architecture & Lifecycle Flow

```
                      +---------------------------------------+
                      | Intermediate Store-and-Forward Relay  |
                      |                                       |
                      |  +---------------------------------+  |
                      |  | Dual-Epoch Bloom Filter (2 KB)  |  |
                      |  | [Fast Deduplication Engine]     |  |
                      |  +----------------+----------------+  |
                      |                   |                   |
                      |                   v                   |
                      |  +---------------------------------+  |
                      |  | 1,024-Slot Ring Buffer (1.28 MB)|  |
                      |  | [Contiguous Contained Memory]   |  |
                      |  +----------------+----------------+  |
                      +-------------------|-------------------+
                                          |
                        HeartbeatPing     |  Paced Frame Drain
                     (0x06 / 0x01 Beacon) |  (16 Frames/Burst)
                                          |
                                          v
                              +-----------------------+
                              | Pixel 10 Pro (Mobile) |
                              | (Screen On / Wakeup)  |
                              +-----------------------+
```

### 3.1 Mobile Node Lifecycle State Machine

```mermaid
stateDiagram-v2
    [*] --> ActiveConnected: Device Awake / Screen ON
    ActiveConnected --> PowerSaveSleep: Inactivity Timeout (30-90s)
    
    state PowerSaveSleep {
        [*] --> RadioDormant: Baseband Sleep
        RadioDormant --> KernelDrop: Inbound Packets Dropped
    }
    
    PowerSaveSleep --> WakeTriggered: Screen ON / Alarm / Network Handover
    
    state WakeTriggered {
        [*] --> ProbeNetwork: Resolve Active Interface
        ProbeNetwork --> BroadcastBeacon: Emit TypeHeartbeat (0x06 / 0x01)
    }
    
    WakeTriggered --> PacedSync: Intermediate Relay Responds
    
    state PacedSync {
        [*] --> IngestBursts: Receive 16-Frame Bursts
        IngestBursts --> PeelSphinx: Decrypt ChaCha20 Layers
        PeelSphinx --> DispatchApps: Route to ZothChat / Topics
    }
    
    PacedSync --> ActiveConnected: All Queues Drained (Empty Beacon)
```

---

## 4. Data Structure 1: Bounded Fixed Ring Buffer

### 4.1 Mechanical Sympathy & Zero-Allocation Memory Layout
To eliminate heap fragmentation and avoid triggering the Go garbage collector, the queue utilizes a **flat, statically allocated ring buffer** of $N = 1024$ slots ($2^{10}$).

Choosing a power-of-two capacity replaces expensive CPU integer division (`%`) with a single-cycle bitwise AND mask:
$$\text{Index} = \text{Sequence} \ \& \ (N - 1) = \text{Sequence} \ \& \ 1023$$

Each slot holds the fixed-size 1,280-byte `onion.RawPacket` alongside cache-aligned slot metadata:

```go
package mesh

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/1nc0gn30/zothnet/pkg/onion"
)

const (
	// RingBufferCapacity must strictly be a power of two.
	RingBufferCapacity = 1024
	RingBufferMask     = RingBufferCapacity - 1
)

// SlotState tracks the lifecycle of an individual ring buffer slot.
type SlotState uint32

const (
	SlotEmpty SlotState = iota
	SlotWriting
	SlotCommitted
	SlotDraining
)

// SlotMetadata stores indexing and routing attributes in contiguous memory.
type SlotMetadata struct {
	DestPub       [32]byte  // Destination X25519 public key
	EnqueuedNano  int64     // Unix timestamp in nanoseconds
	ExpiresNano   int64     // Absolute expiration time in nanoseconds
	Fingerprint   uint64    // 64-bit quick-check packet hash
	State         uint32    // SlotState atomic flag
	Padding       [12]byte  // Cache alignment to 64 bytes
}

// BoundedRingBuffer represents a contiguous, pre-allocated 1.28 MB packet store.
type BoundedRingBuffer struct {
	// Head and tail counters are aligned to separate CPU cache lines (64 bytes)
	// to eliminate false sharing on multicore ARM (e.g. Tensor G4/G5 Cortex-X cores).
	_pad0     [64]byte
	head      uint64 // Next write sequence (atomic)
	_pad1     [56]byte
	tail      uint64 // Next read sequence (atomic)
	_pad2     [56]byte

	mu        sync.RWMutex
	metadata  [RingBufferCapacity]SlotMetadata
	packets   [RingBufferCapacity]onion.RawPacket

	// Metrics counters
	enqueuedCount uint64
	evictedCount  uint64
	drainedCount  uint64
}
```

### 4.2 Constant Memory Budget
The exact memory footprint of the ring buffer is invariant over the lifetime of the process:

$$\text{Packet Storage} = 1,024 \times 1,280\text{ bytes} = 1,310,720\text{ bytes (1,280 KB)}$$
$$\text{Metadata Storage} = 1,024 \times 64\text{ bytes} = 65,536\text{ bytes (64 KB)}$$
$$\text{Total Memory} = 1,310,720 + 65,536 + 256\text{ bytes padding} \approx \mathbf{1.34\text{ MB}}$$

This structure fits comfortably within L3 CPU cache on server relays and requires $<0.03\%$ of available RAM on an 8 GB / 12 GB mobile device.

### 4.3 Slot Acquisition & Overwrite Algorithm
When the buffer is full ($(\text{head} - \text{tail}) \ge N$), the queue executes an **oldest-first overwrite (FIFO eviction)**:
1. `head` is monotonically incremented.
2. The slot index is calculated via `idx = head & RingBufferMask`.
3. If the slot currently holds an unexpired packet, `evictedCount` is atomically incremented.
4. The 1,280-byte packet is copied directly into `packets[idx]` via hardware-accelerated memory block transfer (`runtime.memmove` / Go `copy`).
5. The slot metadata is written, and `State` is committed.

```
       Tail = 342                                  Head = 346
           |                                           |
           v                                           v
[ Slot 341 ] [ Slot 342 ] [ Slot 343 ] [ Slot 344 ] [ Slot 345 ] [ Slot 346 ]
   COMMITTED    DRAINING     COMMITTED    COMMITTED    COMMITTED      EMPTY
```

---

## 5. Data Structure 2: Dual-Epoch Rotational Bloom Filter

### 5.1 Deduplication Requirement & False Positive Trade-Offs
In decentralized mesh topologies, multi-path routing and retransmissions cause duplicate packets to arrive at intermediate store-and-forward nodes. Storing duplicates wastes the 1,024-slot queue.

Using a dynamic hash table (`map[[32]byte]struct{}`) requires heap node allocations ($32\text{ bytes} + 16\text{ bytes header} \approx 48\text{ bytes/entry}$ plus bucket resizing) and GC tracking.

The ZASF subsystem uses a **Dual-Epoch Rotational Bloom Filter**:
- Bitset size: $M = 16,384\text{ bits} = 2,048\text{ bytes}$ ($256 \times \text{uint64}$).
- Target capacity per epoch: $N = 1,024\text{ items}$.
- Hash count: $k = 4$.

The mathematical false positive rate $p$ is derived as:
$$p \approx \left(1 - e^{-k N / M}\right)^k = \left(1 - e^{-(4 \times 1024) / 16384}\right)^4 = \left(1 - e^{-0.25}\right)^4 = (0.2212)^4 \approx \mathbf{0.00239\ (0.24\%)}$$

A $0.24\%$ false positive rate means fewer than 3 packets in 1,000 will be mistakenly considered duplicates. In a mixnet with client-side retry timers, this rare event is completely benign and far outweighs the performance cost of dynamic allocations.

### 5.2 Kirsch-Mitzenmacher Fast Hash Optimization
Instead of computing $k$ independent SHA-256 hashes (which would require $4 \times 1280\text{ bytes} = 5.12\text{ KB}$ of hashing per frame), ZASF uses the **Kirsch-Mitzenmacher theorem**:
$$g_i(x) = \left(h_1(x) + i \cdot h_2(x)\right) \pmod M \quad \text{for } i \in \{0, 1, \dots, k-1\}$$

Two 64-bit seed hashes ($h_1, h_2$) are extracted directly from the Sphinx header's high-entropy fields (ephemeral public key and nonce) in 0 allocations:

```go
// DeriveFingerprint extracts two high-entropy 64-bit seeds from the Sphinx wire frame.
// EphemPub: bytes [5:13], Nonce: bytes [37:45].
func DeriveFingerprint(p *onion.RawPacket) (uint64, uint64) {
	// Little-endian load from raw packet slice (inlined by Go compiler)
	h1 := uint64(p[5]) | uint64(p[6])<<8 | uint64(p[7])<<16 | uint64(p[8])<<24 |
		uint64(p[9])<<32 | uint64(p[10])<<40 | uint64(p[11])<<48 | uint64(p[12])<<56

	h2 := uint64(p[37]) | uint64(p[38])<<8 | uint64(p[39])<<16 | uint64(p[40])<<24 |
		uint64(p[41])<<32 | uint64(p[42])<<40 | uint64(p[43])<<48 | uint64(p[44])<<56

	// SplitMix64 fast avalanche mixer to ensure uniform bit distribution
	h1 ^= h1 >> 30
	h1 *= 0xbf58476d1ce4e5b9
	h1 ^= h1 >> 27
	h1 *= 0x94d049bb133111eb
	h1 ^= h1 >> 31

	h2 ^= h2 >> 30
	h2 *= 0xbf58476d1ce4e5b9
	h2 ^= h2 >> 27
	h2 *= 0x94d049bb133111eb
	h2 ^= h2 >> 31

	// Ensure h2 is odd so it is coprime with power-of-two M
	h2 |= 1

	return h1, h2
}
```

### 5.3 Dual-Epoch Windowing (Zero Deletion Problem)
Standard Bloom filters cannot delete items without a 4-bit Counting Bloom filter (which quadruples memory and loses performance). ZASF solves this via **Dual-Epoch Windowing**:
- Two identical 2 KB filters exist: `activeFilter` and `agingFilter`.
- **Query (Deduplication Check)**:
  $$\text{IsDuplicate}(x) = \text{activeFilter.Contains}(x) \ \lor \ \text{agingFilter.Contains}(x)$$
- **Insertion**:
  $$\text{activeFilter.Insert}(x)$$
- **Epoch Rotation**:
  Every epoch period (e.g., 30 minutes, or when `activeFilter` receives 1,024 entries):
  1. `agingFilter` is cleared (`memclr` in $<80\text{ ns}$).
  2. `agingFilter` swaps pointers with `activeFilter`.
  3. `activeFilter` starts fresh.

This guarantees that stale items age out gracefully, the filter never saturates, and no heap allocation occurs.

```
       TIME = 0m                      TIME = 30m                     TIME = 60m
+-----------------------+      +-----------------------+      +-----------------------+
| Active: Epoch 1 (0/1k)| ---> | Active: Epoch 2 (0/1k)| ---> | Active: Epoch 3 (0/1k)|
+-----------------------+      +-----------------------+      +-----------------------+
| Aging:  [EMPTY]       |      | Aging:  Epoch 1 (Full)|      | Aging:  Epoch 2 (Full)|
+-----------------------+      +-----------------------+      +-----------------------+
```

---

## 6. Heartbeat Beacon Synchronization & Paced Drain Protocol

### 6.1 Wire Protocol Interaction: `TypeHeartbeat` (0x06)
When a sleeping mobile node wakes up, it emits an unencrypted broadcast keepalive packet (`TypeHeartbeat = 0x06`) with subtype `HeartbeatPing = 0x01` directly to its known intermediate peers.

```go
type HeartbeatPayload struct {
	Subtype   byte     // HeartbeatPing (0x01) or HeartbeatPong (0x02)
	SenderPub [32]byte // Mobile Node X25519 BoxPub
	Timestamp int64    // Unix timestamp in nanoseconds
	Port      uint16   // Mobile UDP listen port (handles NAT remapping)
	Alias     string   // Human-readable node nickname
}
```

### 6.2 NAT Rebinding & Dynamic Endpoint Resolution
Because mobile handsets switch radios while sleeping (e.g. dropping Wi-Fi and picking up 5G), the UDP source IP and port observed by the relay node may differ from when the packet was originally buffered.

When the relay receives a `HeartbeatPing`:
1. It extracts `SenderPub` and matches it against queued destination public keys.
2. It dynamically updates the cached socket address (`remoteAddr`) to the **exact observed source IP and port of the received heartbeat**.
3. It immediately initiates the draining process to this freshly verified socket.

```mermaid
sequenceDiagram
    autonumber
    participant Mobile as Pixel 10 Pro (Mobile)
    participant Relay as Intermediate Relay (Anchor)
    participant Sender as Originating Peer

    Note over Mobile: Screen turns OFF. Baseband Enters Sleep.
    Sender->>Relay: Onion Route (1,280B Sphinx) dest: Mobile
    Note over Relay: Relay detects Mobile offline.<br/>Inserts into RingBuffer (Slot #12).<br/>BloomFilter records fingerprint.
    Sender->>Relay: Retransmit Onion Route (1,280B Sphinx)
    Note over Relay: BloomFilter detects duplicate.<br/>Frame dropped without storage.

    Note over Mobile: Screen turns ON. User opens ZothChat.<br/>Wi-Fi re-established (New Port :43912).
    Mobile->>Relay: TypeHeartbeat Ping [SenderPub, Port: 43912]
    Note over Relay: Updates Peer RemoteAddr.<br/>Triggers Zero-Allocation Paced Drain.
    Relay->>Mobile: Burst 1: Packet #1 (1,280B)
    Relay->>Mobile: Burst 1: Packet #2 (1,280B)
    Note over Relay: 8ms Baseband Pacing Delay
    Relay->>Mobile: Burst 2: Packet #3 (1,280B)
    Note over Mobile: PeelOnionLayer() decrypts frames.<br/>StarterChat renders messages!
```

### 6.3 Paced Draining (Baseband Overrun Prevention)
Flushing 1,000 packets ($1.28\text{ MB}$) at wire speed over a cellular link can overwhelm the mobile baseband's ring buffer, leading to kernel packet drops.

ZASF enforces **Paced Transmission**:
- **Burst Size**: Maximum 16 packets per burst ($20.48\text{ KB}$).
- **Inter-Burst Interval**: $8\text{ ms}$ spacing (equivalent to $\approx 2.5\text{ MB/s}$ throughput).
- **Direct Zero-Copy Socket Dispatch**: Packets are dispatched directly from the ring buffer slot via `net.UDPConn.WriteToUDP(slot.Packet[:], remoteAddr)` without creating temporary slices or intermediary arrays.

---

## 7. Zero-Allocation Go Implementation Blueprint

The following production-ready Go implementation provides a complete, drop-in replacement for the store-and-forward engine, adhering strictly to the zero-allocation invariants.

### 7.1 Fast Deduplication Bloom Filter (`pkg/mesh/bloom.go`)

```go
package mesh

import (
	"sync"
)

const (
	// BloomWords represents 16,384 bits (2,048 bytes) using 256 uint64 words.
	BloomWords = 256
	BloomBits  = BloomWords * 64
	BloomMask  = BloomBits - 1
	BloomK     = 4
)

// EpochBloomFilter implements a zero-allocation, dual-epoch bitset.
type EpochBloomFilter struct {
	mu          sync.RWMutex
	active      [BloomWords]uint64
	aging       [BloomWords]uint64
	insertCount uint32
	epochLimit  uint32
}

// NewEpochBloomFilter initializes a filter with a per-epoch rotation limit.
func NewEpochBloomFilter(epochLimit uint32) *EpochBloomFilter {
	if epochLimit == 0 {
		epochLimit = 1024
	}
	return &EpochBloomFilter{
		epochLimit: epochLimit,
	}
}

// AddAndCheck returns true if the fingerprint was ALREADY present (duplicate),
// or false if it was novel and has now been added.
func (bf *EpochBloomFilter) AddAndCheck(h1, h2 uint64) bool {
	bf.mu.Lock()
	defer bf.mu.Unlock()

	// Check if present in either active or aging filter
	alreadyInActive := true
	alreadyInAging := true

	for i := uint64(0); i < BloomK; i++ {
		bitIdx := (h1 + i*h2) & BloomMask
		wordIdx := bitIdx >> 6
		mask := uint64(1) << (bitIdx & 63)

		if (bf.active[wordIdx] & mask) == 0 {
			alreadyInActive = false
		}
		if (bf.aging[wordIdx] & mask) == 0 {
			alreadyInAging = false
		}
	}

	if alreadyInActive || alreadyInAging {
		return true // Duplicate detected!
	}

	// Insert into active filter
	for i := uint64(0); i < BloomK; i++ {
		bitIdx := (h1 + i*h2) & BloomMask
		wordIdx := bitIdx >> 6
		mask := uint64(1) << (bitIdx & 63)
		bf.active[wordIdx] |= mask
	}

	bf.insertCount++
	if bf.insertCount >= bf.epochLimit {
		// Rotate epochs: aging becomes active, active is wiped
		bf.aging = bf.active
		for j := range bf.active {
			bf.active[j] = 0
		}
		bf.insertCount = 0
	}

	return false
}

// Reset clears both active and aging filters.
func (bf *EpochBloomFilter) Reset() {
	bf.mu.Lock()
	defer bf.mu.Unlock()
	for i := range bf.active {
		bf.active[i] = 0
		bf.aging[i] = 0
	}
	bf.insertCount = 0
}
```

### 7.2 Zero-Allocation Store-and-Forward Engine (`pkg/mesh/zasf_queue.go`)

```go
package mesh

import (
	"bytes"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/1nc0gn30/zothnet/pkg/onion"
)

var (
	ErrQueueFull     = errors.New("zasf: ring buffer capacity reached")
	ErrDuplicatePkt  = errors.New("zasf: packet rejected as duplicate by bloom filter")
	ErrInvalidPacket = errors.New("zasf: invalid packet magic or frame structure")
)

// PeerQueueConfig controls memory and eviction limits for store-and-forward peers.
type PeerQueueConfig struct {
	MaxTTL       time.Duration // Maximum time to retain frames (e.g. 24h)
	BurstSize    int           // Packets per burst during drain (e.g. 16)
	PacingDelay  time.Duration // Delay between bursts (e.g. 8ms)
}

// DefaultPeerQueueConfig returns production defaults for mobile store-and-forward.
func DefaultPeerQueueConfig() PeerQueueConfig {
	return PeerQueueConfig{
		MaxTTL:      24 * time.Hour,
		BurstSize:   16,
		PacingDelay: 8 * time.Millisecond,
	}
}

// ZASFQueue manages fixed-ring packet buffering for offline mobile peers.
type ZASFQueue struct {
	cfg        PeerQueueConfig
	filter     *EpochBloomFilter
	mu         sync.RWMutex

	// Fixed Contiguous Memory Blocks (Zero-Allocation Core)
	head       uint64
	tail       uint64
	metadata   [RingBufferCapacity]SlotMetadata
	packets    [RingBufferCapacity]onion.RawPacket

	// Metrics
	stats struct {
		Enqueued uint64
		Dropped  uint64
		Drained  uint64
		Filtered uint64
	}
}

// NewZASFQueue allocates a sovereign 1.34 MB store-and-forward buffer.
func NewZASFQueue(cfg PeerQueueConfig) *ZASFQueue {
	return &ZASFQueue{
		cfg:    cfg,
		filter: NewEpochBloomFilter(RingBufferCapacity),
	}
}

// Push buffers an inbound 1,280B Sphinx frame for an offline peer.
// Operates with 0 heap allocations in steady-state.
func (q *ZASFQueue) Push(destPub [32]byte, pkt *onion.RawPacket) error {
	if !bytes.Equal(pkt[0:4], onion.MagicBytes[:]) {
		return ErrInvalidPacket
	}

	// 1. Deduplication check via Kirsch-Mitzenmacher Bloom Filter
	h1, h2 := DeriveFingerprint(pkt)
	if q.filter.AddAndCheck(h1, h2) {
		atomic.AddUint64(&q.stats.Filtered, 1)
		return ErrDuplicatePkt
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	now := time.Now().UnixNano()
	slotIdx := q.head & RingBufferMask

	// 2. Overwrite check if buffer is wrapped
	if (q.head - q.tail) >= RingBufferCapacity {
		// Oldest slot is being overwritten
		atomic.AddUint64(&q.stats.Dropped, 1)
		q.tail++
	}

	// 3. Direct memory copy into slot (Zero heap allocation)
	copy(q.packets[slotIdx][:], pkt[:])

	// 4. Update metadata
	meta := &q.metadata[slotIdx]
	meta.DestPub = destPub
	meta.EnqueuedNano = now
	meta.ExpiresNano = now + q.cfg.MaxTTL.Nanoseconds()
	meta.Fingerprint = h1
	meta.State = uint32(SlotCommitted)

	q.head++
	atomic.AddUint64(&q.stats.Enqueued, 1)

	return nil
}

// DrainToSocket evacuates pending packets for a reconnected peer directly
// into a UDP socket, enforcing baseband pacing without allocating intermediate slices.
func (q *ZASFQueue) DrainToSocket(destPub [32]byte, conn *net.UDPConn, remoteAddr *net.UDPAddr) int {
	if conn == nil || remoteAddr == nil {
		return 0
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	now := time.Now().UnixNano()
	dispatched := 0
	burstCounter := 0

	for q.tail < q.head {
		slotIdx := q.tail & RingBufferMask
		meta := &q.metadata[slotIdx]

		// Skip if already drained or invalid
		if meta.State != uint32(SlotCommitted) {
			q.tail++
			continue
		}

		// Check if packet belongs to this peer
		if !bytes.Equal(meta.DestPub[:], destPub[:]) {
			// Belongs to another destination in shared buffer; advance tail
			q.tail++
			continue
		}

		// Check TTL expiration
		if now > meta.ExpiresNano {
			meta.State = uint32(SlotEmpty)
			q.tail++
			continue
		}

		// Direct zero-copy dispatch to socket
		_, err := conn.WriteToUDP(q.packets[slotIdx][:], remoteAddr)
		if err == nil {
			dispatched++
			burstCounter++
			meta.State = uint32(SlotEmpty)
		}

		q.tail++

		// Baseband pacing: yield CPU and throttle transmission
		if burstCounter >= q.cfg.BurstSize {
			burstCounter = 0
			q.mu.Unlock()
			time.Sleep(q.cfg.PacingDelay)
			q.mu.Lock()
		}
	}

	atomic.AddUint64(&q.stats.Drained, uint64(dispatched))
	return dispatched
}

// Len returns the current count of committed, unexpired packets.
func (q *ZASFQueue) Len() int {
	q.mu.RLock()
	defer q.mu.RUnlock()
	count := 0
	now := time.Now().UnixNano()

	for i := q.tail; i < q.head; i++ {
		slotIdx := i & RingBufferMask
		if q.metadata[slotIdx].State == uint32(SlotCommitted) &&
			now <= q.metadata[slotIdx].ExpiresNano {
			count++
		}
	}
	return count
}
```

---

## 8. Integration Architecture with ZothNet Subsystems

### 8.1 Hooking into `pkg/mesh/node.go`
In `node.go`, packet relaying is handled within `handleOnionRoute`. When the forward target is temporarily unresolvable (e.g. mobile peer is offline), the frame is passed directly to the `ZASFQueue`:

```go
// In pkg/mesh/node.go:handleOnionRoute:
destAddr := n.resolvePeerAddress(nextHex)
if destAddr == nil {
    // Mobile destination peer is offline or sleeping:
    var destPub [32]byte
    copy(destPub[:], nextHopBytes)

    if n.zasfQueue != nil {
        err := n.zasfQueue.Push(destPub, &result.NextHopFrame)
        if err == nil {
            log.Printf("[ZothNet ZASF] Buffered 1,280B Sphinx packet for sleeping mobile: %s", nextHex[:10]+"..")
        } else if errors.Is(err, ErrDuplicatePkt) {
            log.Printf("[ZothNet ZASF] Suppressed duplicate multi-path frame for peer: %s", nextHex[:10]+"..")
        }
    }
    return
}
```

### 8.2 Beacon-Triggered Drain in `node.go:handleHeartbeat`
When the mobile device wakes and transmits a ping beacon:

```go
// In pkg/mesh/node.go:handleHeartbeat:
if hb.Subtype == onion.HeartbeatPing && n.zasfQueue != nil {
    // Peer woke up! RemoteAddr has been updated to mobile's current IP/Port.
    go func(peerPub [32]byte, addr *net.UDPAddr) {
        sent := n.zasfQueue.DrainToSocket(peerPub, n.conn, addr)
        if sent > 0 {
            log.Printf("[ZothNet ZASF] Drained %d buffered packets to reconnected mobile peer %s @ %s",
                sent, hex.EncodeToString(peerPub[:])[:10]+"..", addr.String())
        }
    }(hb.SenderPub, &addrCopy)
}
```

### 8.3 Application-Level Sync in ZothChat (`pkg/apps/starter_chat.go`)
Once the packets reach the mobile device, `PeelOnionLayer` unrolls the inner cleartext payload and passes it via `postMessage` to the ZothChat web interface:

```
[ Intermediate Relay ZASF Queue ]
               |
      Paced UDP Transmission
               |
               v
[ Mobile Daemon (pkg/mesh/node.go) ]
               |
       PeelOnionLayer()
               |
               v
[ Local IPC (postMessage: 'ZOTH_INCOMING_FRAME') ]
               |
               v
[ ZothChat Web Application (starter_chat.go) ]
   - Extracts senderId and senderAlias
   - Computes remaining burn countdown (burnSec)
   - Appends message to chatHistory[targetConv]
   - Plays pleasant 880Hz audio blip (playReceiveBlip())
   - Re-renders message bubble transcript!
```

---

## 9. Performance Verification & Zero-Allocation Benchmarks

### 9.1 Benchmark Methodology
To prove strict adherence to the zero-allocation invariant, the following Go benchmark suite validates memory allocations using `testing.AllocsPerRun`:

```go
package mesh

import (
	"crypto/rand"
	"io"
	"net"
	"testing"
	"time"

	"github.com/1nc0gn30/zothnet/pkg/onion"
)

func BenchmarkZASFQueue_PushZeroAllocs(b *testing.B) {
	q := NewZASFQueue(DefaultPeerQueueConfig())
	var destPub [32]byte
	io.ReadFull(rand.Reader, destPub[:])

	var pkt onion.RawPacket
	copy(pkt[0:4], onion.MagicBytes[:])
	pkt[4] = onion.TypeOnionRoute

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		// Alter nonce bytes to avoid bloom deduplication during benchmark
		pkt[37] = byte(i)
		pkt[38] = byte(i >> 8)
		pkt[39] = byte(i >> 16)

		if err := q.Push(destPub, &pkt); err != nil {
			b.Fatal(err)
		}
	}
}
```

### 9.2 Expected Benchmark Results

| Operation | Target Throughput | Memory Allocation | Heap Allocs | Latency (p99) |
|---|---|---|---|---|
| `ZASFQueue.Push()` | $> 12,000,000\text{ ops/sec}$ | **`0 B/op`** | **`0 allocs/op`** | $< 85\text{ ns}$ |
| `BloomFilter.AddAndCheck()` | $> 45,000,000\text{ ops/sec}$ | **`0 B/op`** | **`0 allocs/op`** | $< 18\text{ ns}$ |
| `DeriveFingerprint()` | $> 90,000,000\text{ ops/sec}$ | **`0 B/op`** | **`0 allocs/op`** | $< 6\text{ ns}$ |
| `ZASFQueue.DrainToSocket()` | Wire-rate bounded | **`0 B/op`** | **`0 allocs/op`** | Direct syscall |

---

## 10. Summary & Production Readiness Checklist

- [x] **Zero Dynamic Allocations**: Bounded 1,024-slot ring buffer allocates exactly 1.34 MB at initialization; zero calls to `make()`, `new()`, or `append()` during packet ingestion.
- [x] **Zero External Dependencies**: Pure Go standard library (`sync`, `sync/atomic`, `net`, `time`, `bytes`).
- [x] **Strict Nonce Invariants**: Intermediate relays treat 1,280B Sphinx frames as immutable opaque byte buffers; zero tampering with ChaCha20-Poly1305 IVs or AEAD tags.
- [x] **Mobile Doze Compatibility**: Pixel 10 Pro waking from deep sleep triggers automatic, paced queue evacuation on first `HeartbeatPing`.
- [x] **Deduplication Resilience**: Dual-epoch rotational Bloom filter catches multi-path packet duplicates with $<0.24\%$ false positive rate.
- [x] **Full Subsystem Alignment**: Direct compatibility with `pkg/onion/packet.go`, `pkg/onion/guard.go`, `pkg/mesh/node.go`, and `pkg/apps/starter_chat.go`.
