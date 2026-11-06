# RFC-ZOTH-0102: ZothNet Sovereign Darknet Overlay Protocol Specification v1.2

> **Document Status**: Standard Track / Production RFC  
> **Authors**: Neal Frazier ([@1nc0gn30](https://github.com/1nc0gn30)), NullAI Platform  
> **Published**: November 2026  
> **Version**: `v1.2.0`  
> **Repository**: [`https://github.com/1nc0gn30/zothnet`](https://github.com/1nc0gn30/zothnet)  
> **Public Web Hub**: [`https://zothnet.nullai.tech`](https://zothnet.nullai.tech)  

---

## Abstract

This document specifies the architecture, wire format, cryptographic primitives, and distributed algorithms of **ZothNet**—an autonomous, zero-DNS, zero-cloud peer-to-peer darknet overlay mesh designed for off-grid resilient communication across laptops, mobile phones, and portable hardware.

ZothNet operates entirely over user datagrams (UDP) without domain name registries, certificate authorities, or corporate cloud infrastructure. It blends a **constant 1,280-byte Sphinx onion mixnet**, a **feeless Layer-1 account lattice directed acyclic graph (DAG) called Vaelor**, a **256-bit Kademlia distributed hash table (DHT)** with **RFC 5389 STUN reflexive WAN address mapping**, **parallel BitTorrent-style content-addressable storage (CAS)**, and an **in-browser sandboxed application runtime (ZothApps)**.

---

## 1. Terminology & Core Primitives

- **Node ID**: A 64-character hexadecimal representation of an X25519 public key prefixed by `zoth:`. Example: `zoth:81d5bf241b152eaf151b47fc962e0014d954148ecc620b33af7ff801bd512539`.
- **Short ID**: A formatted, human-readable abbreviation displaying the first 10 and last 4 characters: `zoth:81d5bf..2539`.
- **Wire MTU**: Constant packet size strictly fixed at **1,280 bytes** (matching the IPv6 minimum link MTU).
- **Sphinx Circuit**: An encrypted 3-hop path (`Guard -> Middle -> Exit`) utilizing layered ChaCha20-Poly1305 AEAD shells.
- **Account Lattice**: A distributed directed acyclic graph where every account controls an independent sequential blockchain thread.
- **Vaelor (◈ VLR)**: The native feeless settlement token with $0.00 gas fees and sub-20ms DAG finality.
- **ZNS**: The Zoth Name Service for decentralized `.zoth` domain name resolution.
- **CAS Block**: A content-addressable storage chunk sized at 1,200 bytes, identified by its SHA-256 digest.

---

## 2. Wire Framing & Transport Layer

### 2.1 The 1,280-Byte Constant MTU Invariant

To defeat Deep Packet Inspection (DPI) and traffic analysis heuristics based on packet length distributions, **every packet transmitted over the ZothNet wire is padded to exactly 1,280 bytes**:

```
 0                   1                   2                   3
 0 1 2 3 4 5 6 7 8 9 0 1 2 3 4 5 6 7 8 9 0 1 2 3 4 5 6 7 8 9 0 1
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|  Magic (0x5A) |  Version (01) |          Packet Type          |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|                     Ephemeral Public Key                      |
|                           (32 bytes)                          |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|                     Layered Routing Header                    |
|                          (192 bytes)                          |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|                   ChaCha20-Poly1305 Payload                   |
|                          (1,038 bytes)                        |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|                        Poly1305 MAC Tag                       |
|                           (16 bytes)                          |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|                      Total: 1,280 Bytes                       |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
```

### 2.2 Deduplication: 2-Tier Epoch Bloom Filter

To eliminate duplicate packets and routing loops in cyclic mesh topologies without unbounded memory growth:
- **Parameters**: $m = 8,192$ bit vector, $k = 4$ independent murmur3-derived hash functions.
- **Rotation**: Two filters are maintained: `Active` and `Prior`. Every 5 minutes, `Prior` is cleared, `Active` becomes `Prior`, and a fresh `Active` filter is allocated.
- **False-Positive Bound**: $< 0.0001$ for 10,000 distinct packets per epoch.

---

## 3. Sphinx Onion Routing Protocol

### 3.1 Layered Peeling & Re-Padding

When Node $A$ sends a message to Node $D$ through Relays $B$ (Guard) and $C$ (Middle):
1. Node $A$ derives three independent shared secrets:
   $$S_B = \text{ECDH}(x, Y_B), \quad S_C = \text{ECDH}(x, Y_C), \quad S_D = \text{ECDH}(x, Y_D)$$
2. Node $A$ constructs layered headers where each layer contains the next hop's encrypted address and MAC.
3. Relay $B$ receives 1,280 bytes, validates the outer MAC, decrypts the next hop ($C$), peels the outer shell, appends cryptographic pseudo-random padding to restore the packet to 1,280 bytes, and forwards to $C$.
4. Relay $C$ repeats the peeling and re-padding, forwarding to $D$.
5. Recipient $D$ peels the final layer, recovering the plaintext payload.
6. **Zero Visibility Guarantee**: Relays $B$ and $C$ never learn the identity of the original sender, the final recipient, or the plaintext payload.

---

## 4. Vaelor Feeless L1 DAG Account Lattice

### 4.1 Account Lattice Architecture

Unlike monolithic blockchains requiring global block mining, Vaelor decomposes state into per-account sequential chains:
- **Send Block**: Deducts balance and specifies recipient public key.
- **Receive Block**: References the hash of the corresponding send block and credits balance.
- **Finality**: Instantaneous upon local block signature verification ($< 20\text{ms}$).

### 4.2 Mathematical Balance Conservation Law

$$\forall t, \quad \sum_{i \in \text{Accounts}} B_i(t) = S_{\text{genesis}} + \sum \text{Faucet}$$

Overdraft invariant:
$$M \le B_A^{(k-1)} \implies \text{Valid}; \quad M > B_A^{(k-1)} \implies \text{ErrInsufficientFunds}$$

---

## 5. Kademlia DHT & RFC 5389 STUN NAT Traversal

### 5.1 XOR Distance Metric

For two 256-bit public keys $x$ and $y$:
$$d(x, y) = x \oplus y$$

- **Bucket Allocation**: 256 buckets, $k = 20$ peers per bucket.
- **Lookup Concurrency**: $\alpha = 3$ concurrent queries per iterative step.

### 5.2 RFC 5389 STUN NAT Discovery

1. Dispatches binary STUN Binding Request (Method `0x0001`, Magic Cookie `0x2112A442`) to public STUN reflectors (`stun.cloudflare.com:3478`, `stun.l.google.com:19302`).
2. Parses Attribute `0x0020` (XOR-MAPPED-ADDRESS):
   $$\text{Port}_{\text{wan}} = \text{Port}_{\text{raw}} \oplus \text{0x2112}$$
   $$\text{IPv4}_{\text{wan}} = \text{IPv4}_{\text{raw}} \oplus \text{0x2112A442}$$
3. Reflexive endpoints are cached and refreshed every 5 minutes.

---

## 6. Content-Addressable Storage (CAS) Parallel Swarm

### 6.1 Chunk Sizing & Merkle Root CIDs

Files are partitioned into chunks of at most **1,200 bytes**:
- 1,200 bytes fit cleanly into a single 1,280-byte Sphinx frame along with onion headers and routing metadata.
- Each chunk is addressed by $\text{CID}_i = \text{SHA256}(\text{Chunk}_i)$.
- The dataset root CID is defined as:
  $$\text{Root CID} = \text{"zoth:cid:"} + \text{SHA256}(\text{CID}_0 \parallel \text{CID}_1 \parallel \dots \parallel \text{CID}_{N-1})$$

### 6.2 Parallel Swarm Scheduler

- Multi-worker pool (`concurrency = 6`).
- Asynchronous block dispatch across available peer swarms.
- Per-chunk SHA-256 integrity verification with automatic fallback on corrupted chunks.

---

## 7. Model Context Protocol (MCP) Integration

ZothNet exposes a native stdio JSON-RPC 2.0 server (`zothnet mcp`) implementing the open Model Context Protocol standard:
- Enables AI assistants (Antigravity, Claude, Cursor) to manage darknet overlay operations directly through structured tool calling.
- Supported methods: `initialize`, `notifications/initialized`, `ping`, `tools/list`, and `tools/call`.

---

## 8. Security & Operational Considerations (OpSec)

1. **Hardware Sanitization**: Machine hostnames and MAC addresses are never leaked in beacons; rotating stealth nicknames are enforced.
2. **Amnesic Wipe**: Ephemeral scratchpads and chat transcripts can be purged from local RAM with zero residual disk footprint.
3. **Android W^X Compliance**: Executable Go binaries are packed as shared libraries (`libzothnet.so`) inside APK `jniLibs/arm64-v8a` to comply with SELinux non-executable storage invariants.
