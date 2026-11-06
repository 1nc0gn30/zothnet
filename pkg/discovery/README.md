# Kademlia DHT & STUN NAT Discovery Engine (`pkg/discovery`)

> **Autonomous 256-bit XOR routing table, $\alpha=3$ iterative lookups, and RFC 5389 STUN NAT traversal for ZothNet.**
> Engineered by **NullAI Platform** • [@1nc0gn30](https://github.com/1nc0gn30).

---

## 1. Mathematical Architecture & Fundamentals

`pkg/discovery` powers zero-configuration peer discovery across two complementary planes:
1. **Local Area Networks (LAN / Wi-Fi / Hotspots)**: Sub-100ms multi-subnet UDP broadcast beaconing on port `42069`.
2. **Global Wide Area Networks (WAN / Internet)**: 256-bit Kademlia Distributed Hash Table (DHT) coupled with RFC 5389 STUN reflexive address discovery.

```
+-----------------------------------------------------------------------------------+
|                           ZothNet Discovery Architecture                          |
+-----------------------------------------------------------------------------------+
|                                                                                   |
|  [ Local LAN / Hotspots ]                [ Wide Area Network / Internet ]         |
|  • UDP Broadcast :42069                  • RFC 5389 STUN Reflexive WAN Discovery  |
|  • Sub-100ms Diffie-Hellman              • 256 K-Buckets (k=20, XOR metric)       |
|  • Direct Zero-Config Peering            • Alpha=3 Concurrent Iterative Lookups   |
|                                                                                   |
+-----------------------------------------------------------------------------------+
```

---

## 2. Kademlia Routing Table Specifications

### A. XOR Metric
The distance $d(x, y)$ between two 256-bit node addresses $x$ and $y$ (X25519 public keys) is defined as the bitwise exclusive-OR interpreted as an unsigned integer:
$$d(x, y) = x \oplus y$$

Properties satisfied:
- $d(x, x) = 0$ (Identity)
- $d(x, y) = d(y, x)$ (Symmetry)
- $d(x, z) \le d(x, y) \oplus d(y, z)$ (Triangle Inequality)

### B. Routing Table Structure
- **Bucket Count**: 256 buckets, where bucket $i$ stores nodes whose XOR distance prefix matches the local node up to bit $i$.
- **Bucket Capacity ($k$)**: $k = 20$.
- **Replacement Policy**: Least-Recently Seen (LRS) pinging with eviction resistance.

### C. $\alpha=3$ Concurrent Iterative Lookups
When searching for target node address $T$:
1. Select $\alpha = 3$ closest known peers from the routing table.
2. Dispatch asynchronous `FIND_NODE(T)` RPC queries concurrently.
3. As responses return with up to $k=20$ closer peers, immediately re-sort and dispatch queries to the closest unqueried peers.
4. Lookup terminates when no closer peers are discovered or the target is reached within $O(\log N)$ hops.

---

## 3. RFC 5389 STUN NAT Traversal

Mobile devices and home routers sit behind Network Address Translation (NAT) firewalls. ZothNet implements RFC 5389 STUN client probing directly in Go without third-party C libraries:

1. **Binding Request**: A 20-byte STUN header with Magic Cookie `0x2112A442` and a 12-byte random cryptographic transaction ID:
   ```
    0                   1                   2                   3
    0 1 2 3 4 5 6 7 8 9 0 1 2 3 4 5 6 7 8 9 0 1 2 3 4 5 6 7 8 9 0 1
   +-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
   |0 0|     STUN Message Type     |         Message Length        |
   +-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
   |                         Magic Cookie                          |
   +-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
   |                                                               |
   |                     Transaction ID (96 bits)                  |
   |                                                               |
   +-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+-+
   ```
2. **XOR-MAPPED-ADDRESS Decoding**: Parses Attribute `0x0020`, XORs the port with the most significant 16 bits of the Magic Cookie (`0x2112`), and XORs the 32-bit IPv4 address with the Magic Cookie to obtain the reflexive WAN IP and port.
3. **STUN Servers**: Redundant probes to `stun.cloudflare.com:3478`, `stun.l.google.com:19302`, and `stun1.l.google.com:19302`.

---

## 4. Multi-Factor Peer Scoring

Peers are evaluated on a dynamic score $S \in [0.0, 1.0]$:
$$S = w_{lat} \cdot S_{lat} + w_{pkt} \cdot S_{pkt} + w_{dht} \cdot S_{dht}$$

- **Latency ($w_{lat} = 0.45$)**: Penalizes round-trip times $> 150\text{ms}$.
- **Packet Reliability ($w_{pkt} = 0.35$)**: Success ratio of relayed Sphinx frames.
- **DHT Responsiveness ($w_{dht} = 0.20$)**: Timely reply to `FIND_NODE` requests.

---

## 5. Verification & Testing

Run discovery test suite:
```bash
go test -v ./pkg/discovery/...
```

Tests verify:
- XOR metric prefix alignment across 256 bits.
- $k=20$ bucket insertion, sorting, and eviction.
- $\alpha=3$ parallel lookup convergence and offline node tolerance.
- RFC 5389 STUN binary header encoding and live WAN IP resolution.
