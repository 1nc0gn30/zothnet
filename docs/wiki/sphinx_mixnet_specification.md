---
title: "Sphinx Mixnet Specification & Onion Routing Protocol"
created: "2026-11-04T07:30:00Z"
updated: "2026-11-04T07:30:00Z"
category: "LLM-Wiki"
tags: [wiki, sphinx, mixnet, onion-routing, cryptography, curve25519, chacha20-poly1305, zothnet, karpathy-wiki]
aliases: ["Sphinx Mixnet Spec", "ZothNet Onion Protocol", "1280-Byte Packet Spec"]
status: "CANONICAL"
confidence: 1.00
---

# 🧅 Sphinx Mixnet Specification & Onion Routing Protocol

> [!ABSTRACT] Executive Summary
> The **ZothNet Sphinx Mixnet** provides cryptographic unlinkability, forward secrecy, and metadata privacy across untrusted overlay networks. Packets are encapsulated in concentric layers of **Curve25519** ECDH key exchange and **ChaCha20-Poly1305** AEAD encryption. Every transmission is padded with cryptographically secure pseudo-random bytes to a fixed wire size of **exactly 1,280 bytes** (the IPv6 minimum MTU). Intermediate relay nodes peel exactly one layer of encryption, inspect the routing header to identify the next hop, re-pad the remaining payload to 1,280 bytes, and forward the frame—achieving zero visibility into packet origin, final destination, hop count, or message content.

---

## 📐 Wire Frame Memory Layout (1,280 Bytes Fixed MTU)

All onion-routed packets (`TypeOnionRoute = 0x05`) strictly conform to a 1,280-byte memory envelope. Variable-length payloads are padded with cryptographically secure random bytes from `crypto/rand` to eliminate Deep Packet Inspection (DPI) and traffic fingerprinting.

```
 0                   1                   2                   3
 0 1 2 3 4 5 6 7 8 9 0 1 2 3 4 5 6 7 8 9 0 1 2 3 4 5 6 7 8 9 0 1
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|                       Magic: "ZOTH"                           |
|       0x5A    |     0x4F      |     0x54      |     0x48      |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
| Type (0x05)   |                                               |
+-+-+-+-+-+-+-+-+                                               +
|                                                               |
|             Ephemeral Curve25519 Public Key (32 Bytes)        |
|                       [Bytes 5 to 36]                         |
|                                               +-+-+-+-+-+-+-+-+
|                                               |               |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+               +
|                  ChaCha20-Poly1305 Nonce (12 Bytes)           |
|                       [Bytes 37 to 48]                        |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|      Header Length (uint16)   |  Encrypted Routing Header...  |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+                               |
|        [Routing Header: isFinal (1B) + nextHop (32B) + Tag]   |
|                    (Variable, offset 51 to 51+Hlen)           |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|     Payload Length (uint16)   |  Encrypted Onion Payload...   |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+                               |
|          [Next-Hop Onion Frame OR Decrypted Inner Data]       |
|                    (Offset 53+Hlen to 53+Hlen+Plen)           |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
|                                                               |
|        Cryptographically Secure Random Padding (PRNG)         |
|              Padding to fixed 1,280 bytes MTU boundary        |
|                                                               |
+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
```

### Byte Offset Field Index

| Offset Range | Field Name | Data Type | Description |
| :--- | :--- | :--- | :--- |
| `0x00 - 0x03` | `MagicBytes` | `[4]byte` | Protocol signature: `0x5A, 0x4F, 0x54, 0x48` (`"ZOTH"`) |
| `0x04` | `PacketType` | `uint8` | `0x05` (`TypeOnionRoute`) |
| `0x05 - 0x24` | `EphemPub` | `[32]byte` | Ephemeral Curve25519 public key generated for this hop |
| `0x25 - 0x30` | `Nonce` | `[12]byte` | Cryptographically random AEAD nonce |
| `0x31 - 0x32` | `HeaderLen` | `uint16` | Big-endian length of the encrypted routing header |
| `0x33 - OffsetA` | `EncHeader` | `[]byte` | Routing instructions encrypted via shared secret |
| `OffsetA - OffsetB` | `PayloadLen` | `uint16` | Big-endian length of the encrypted onion payload |
| `OffsetB - OffsetC` | `EncPayload` | `[]byte` | Layered onion payload (inner frame or final data) |
| `OffsetC - 1279` | `Padding` | `[]byte` | High-entropy random bytes filling frame to 1,280 bytes |

---

## 🔄 3-Hop Onion Construction (Inside-Out)

When an originating node sends a message across a 3-hop route (`Node A -> Relay 1 -> Relay 2 -> Destination C`), it constructs the packet from the **innermost layer outward**.

```mermaid
sequenceDiagram
    autonumber
    actor Origin as Origin (Node A)
    participant R1 as Relay 1
    participant R2 as Relay 2
    participant Dest as Destination C

    Note over Origin: Step 1: Encrypt payload for Destination C<br/>(isFinal = 0x01, nextHop = 0x00..00)
    Note over Origin: Step 2: Encrypt result for Relay 2<br/>(isFinal = 0x02, nextHop = Dest.BoxPub)
    Note over Origin: Step 3: Encrypt result for Relay 1<br/>(isFinal = 0x02, nextHop = R2.BoxPub)
    Note over Origin: Pad entire outermost frame to 1,280 bytes

    Origin->>R1: Transmit 1,280-byte Frame
    Note over R1: Peels Layer 1 using R1 BoxPriv<br/>Discovers nextHop = R2<br/>Re-pads inner frame to 1,280 bytes
    R1->>R2: Forward 1,280-byte Frame
    Note over R2: Peels Layer 2 using R2 BoxPriv<br/>Discovers nextHop = Dest<br/>Re-pads inner frame to 1,280 bytes
    R2->>Dest: Forward 1,280-byte Frame
    Note over Dest: Peels Layer 3 using Dest BoxPriv<br/>Discovers isFinal = 0x01<br/>Processes decrypted inner payload
```

### Mathematical & Cryptographic Formulation

For each hop $i \in \{n-1, \dots, 0\}$ where $n = \text{len}(\text{hops})$:
1. **Ephemeral Key Generation:**
   Generate random scalar $k_{\text{ephem}} \in \mathbb{F}_{2^{255}-19}$. Apply RFC 7748 clamping:
   $$k_{\text{ephem}}[0] \gets k_{\text{ephem}}[0] \ \& \ 248, \quad k_{\text{ephem}}[31] \gets (k_{\text{ephem}}[31] \ \& \ 127) \ | \ 64$$
   Compute public point:
   $$P_{\text{ephem}} = k_{\text{ephem}} \times G$$
2. **ECDH Shared Secret Derivation:**
   $$S_i = \text{X25519}(k_{\text{ephem}}, P_{\text{hop}, i})$$
3. **Routing Header Encryption:**
   $$\text{HeaderPlain}_i = \begin{cases} 0x01 \mathbin{\Vert} 0^{32} & \text{if } i = n-1 \text{ (Final Hop)} \\ 0x02 \mathbin{\Vert} P_{\text{hop}, i+1} & \text{if } i < n-1 \text{ (Relay Hop)} \end{cases}$$
   $$\text{EncHeader}_i = \text{ChaCha20-Poly1305-Seal}(S_i, \text{Nonce}_i, \text{HeaderPlain}_i, \text{AAD}=P_{\text{ephem}})$$
4. **Concentric Payload Encryption:**
   $$\text{EncPayload}_i = \text{ChaCha20-Poly1305-Seal}(S_i, \text{Nonce}_i, \text{PayloadPlain}_i, \text{AAD}=P_{\text{ephem}})$$
5. **Frame Padding Invariant:**
   At layer $i = 0$, pad with random noise:
   $$\text{WireFrame} = \text{Encapsulate}(\text{EncHeader}_0, \text{EncPayload}_0) \mathbin{\Vert} \text{RandomBytes}(1280 - \text{Len})$$

---

## 🛡️ Relay Peeling Algorithm (`PeelOnionLayer`)

When an intermediate or destination node receives a 1,280-byte packet with type `0x05`, it invokes `PeelOnionLayer`:

```go
func PeelOnionLayer(p RawPacket, ourBoxPriv [32]byte) (*OnionProcessResult, error) {
    // 1. Verify Magic header 0x5A, 0x4F, 0x54, 0x48 ('ZOTH') and TypeOnionRoute
    // 2. Extract ephemeral Curve25519 pubkey (bytes 5..37) and 12-byte nonce (bytes 37..49)
    // 3. Compute shared secret:
    sharedSecret, err := crypto.ComputeSharedSecret(ourBoxPriv, ephemPub)
    
    // 4. Decrypt routing header with ChaCha20-Poly1305 (AAD = ephemPub[:])
    decHeader, err := crypto.DecryptChaCha(sharedSecret, nonce, encHeader, ephemPub[:])
    isFinalByte := decHeader[0]
    nextHopPub := decHeader[1:33]

    // 5. Decrypt inner payload with ChaCha20-Poly1305
    decPayload, err := crypto.DecryptChaCha(sharedSecret, nonce, encPayload, ephemPub[:])

    if isFinalByte == 0x01 {
        // Final destination reached: return decrypted subtype and payload
        return &OnionProcessResult{IsFinal: true, Subtype: decPayload[0], Payload: decPayload[1:]}, nil
    }

    // Intermediate relay: re-pad inner payload to 1280 bytes and forward
    nextFrame, err := PadPacket(decPayload)
    return &OnionProcessResult{
        IsFinal: false,
        NextHopHex: hex.EncodeToString(nextHopPub[:]),
        NextHopFrame: nextFrame,
    }, nil
}
```

> [!TIP] Metadata Invariance across Relays
> Because every relay re-pads the stripped payload back to exactly 1,280 bytes using `PadPacket(decPayload)`, an external observer watching packets entering and exiting Relay 1 sees identical 1,280-byte wire sizes with uncorrelated cryptographic ciphertext.

---

## 🛑 Guard Subsystem & Replay Protection (`pkg/onion/guard.go`)

To defend against replay attacks, Denial of Service (DoS), and amplification vectors, all inbound UDP frames pass through the protocol `Guard`:

```mermaid
flowchart TD
    Inbound["Inbound UDP Datagram<br/>(1,280 Bytes)"] --> CheckBan{"Is Remote IP<br/>Temporarily Banned?"}
    CheckBan -->|Yes| Drop1["DROP Datagram Immediately"]
    CheckBan -->|No| RateLimit{"Token Bucket<br/>Tokens Available?<br/>(Max 60 pkts/sec)"}
    RateLimit -->|No| BanPeer["Add IP to bannedIPs (60s backoff)<br/>DROP Datagram"]
    RateLimit -->|Yes| ConsumeToken["Decrement Token Bucket"]
    ConsumeToken --> ReplayCheck{"SHA-256 Frame Hash<br/>in replayCache?<br/>(5-minute sliding TTL)"}
    ReplayCheck -->|Duplicate Seen| Drop2["DROP Replay Attack"]
    ReplayCheck -->|Unique| RecordHash["Insert Hash into replayCache"]
    RecordHash --> Dispatch["Dispatch to Packet Router / Decryptor"]
```

### 1. SHA-256 Frame Hash Replay Protection
Every inbound frame is hashed:
$$\text{FrameFingerprint} = \text{Truncate}_{16}(\text{SHA-256}(\text{RawPacket}))$$
- Hashes are recorded in `g.replayCache` with a timestamp.
- If a hash is re-submitted within 5 minutes, it is dropped immediately without invoking cryptographic decryptors.
- A background goroutine cleans entries older than 5 minutes every 120 seconds.

### 2. Token-Bucket Rate Limiter
- **Capacity & Refill Rate:** 60 packets per second per IP address.
- **Violation Penalty:** If an IP exhausts its token bucket, it is placed on a temporary **60-second blacklist** (`bannedIPs`).
- **Dynamic Ban Escalation:** Misbehaving peers failing AEAD MAC authentication repeatedly are banned via `PenalizePeer(remoteAddr, duration)`.

---

## 🔗 Bidirectional Knowledge Graph Links

- [[zothnet_overview]] — Overall darknet architecture and multi-layer protocol stack.
- [[vaelor_l1_dag_ledger]] — Asynchronous account-lattice ledger running atop onion circuits.
- [[ambient_device_authentication]] — Hardware Ed25519 passport protocol securing node communications.
