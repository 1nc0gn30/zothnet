# Kademlia DHT, RFC 5389 STUN NAT Traversal & GossipSub Routing

> **Version**: 1.2.0  
> **Status**: Production / Live  
> **Packages**: `github.com/1nc0gn30/zothnet/pkg/discovery`, `github.com/1nc0gn30/zothnet/pkg/mesh`  
> **Engineered by**: Neal Frazier Tech (@1nc0gn30) • NullAI Platform

---

## 1. Abstract

Decentralized peer-to-peer networks must solve three fundamental transport challenges without relying on centralized servers:
1. **Network Address Translation (NAT) Traversal**: Traversing residential firewalls and mobile carrier-grade NATs (CGNAT) without port-forwarding.
2. **Logarithmic Node Discovery ($O(\log N)$)**: Locating any arbitrary 32-byte target node among millions of peers with bounded search hops.
3. **Bandwidth Saturation Control**: Preventing flood broadcast storms in mesh topologies as network scale increases.

ZothNet implements a zero-dependency Go networking pipeline combining **RFC 5389 STUN Binding**, **Kademlia $\alpha=3$ Iterative Parallel Lookups**, and **GossipSub v1.1 Bounded Fanout ($D=6$)**.

---

## 2. RFC 5389 STUN Reflexive WAN Traversal

### 2.1 The STUN Binding Protocol
To establish peer-to-peer connections across the public internet, each node must discover its reflexive external public IP and port mapped by its local router or NAT gateway.

ZothNet constructs standard RFC 5389 20-byte STUN Binding Requests sent over UDP to well-known public STUN servers (e.g. `stun.cloudflare.com:3478`, `stun.l.google.com:19302`):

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

### 2.2 XOR-MAPPED-ADDRESS Decoding
When the STUN server responds with Attribute `0x0020` (XOR-MAPPED-ADDRESS), the node decodes the mapped port and IPv4 address by XORing the payload bytes with the STUN Magic Cookie (`0x2112A442`):

$$\text{Port}_{\text{public}} = \text{EncodedPort} \oplus 0x2112$$
$$\text{IP}_{\text{public}}[0..3] = \text{EncodedIP}[0..3] \oplus 0x2112A442$$

The discovered reflexive endpoint (e.g. `160.19.0.125:44509`) is stored on `Node.PublicEndpoint` and embedded into pairing links:
```
zoth://mesh/connect?addr=160.19.0.125:44509&pub=<boxpub>&alias=<alias>
```

---

## 3. Kademlia Distributed Hash Table & Iterative $\alpha=3$ Lookups

### 3.1 XOR Metric & Routing Table
Every node occupies a point in a 256-bit metric space. Distance between node $A$ and node $B$ is calculated using bitwise XOR:
$$d(A, B) = A \oplus B$$

The routing table is organized into 256 $k$-buckets ($k=20$), where bucket $i$ stores contacts sharing an $i$-bit common prefix length with the local node.

### 3.2 Iterative $\alpha=3$ Lookup Algorithm
When searching for an arbitrary 32-byte target key:
1. **Shortlist Initialization**: Select the $\alpha=3$ closest known nodes to `target` from local routing table.
2. **Concurrent Dispatch**: Send asynchronous `TypeDHTQuery` packets to the $\alpha$ closest unqueried candidates in parallel.
3. **Response Processing**: As responses return with closer neighbors, update the candidate shortlist, ingest newly discovered nodes into the local routing table, and continue querying closer nodes.
4. **Termination & Convergence**: The search terminates when all $k=20$ closest candidates have been queried and no closer nodes are discovered.

```
       [Local Node]
         /   |   \   (α = 3 Parallel Workers)
        /    |    \
     Peer1 Peer2 Peer3
       |     |     |
    [Closer Candidates Discovered]
       \     |     /
     [Convergence in O(log N) Hops]
```

---

## 4. GossipSub v1.1 Bounded Degree Fanout ($D=6$)

Naive mesh networks broadcast messages to all connected peers ($O(N)$ flooding), causing severe broadcast storms and saturating cellular uplinks as network size grows.

ZothNet implements **degree-bounded topic fanout**:
- When publishing to a topic (e.g. `#general`, `#blocks`, `#names`), the node sorts active topic peers by their **reliability score** (based on ping success rates, packet latency, and uptime).
- Messages are dispatched exclusively to the **top $D=6$ highest-scoring peers**.
- Epoch bloom filters deduplicate message IDs, ensuring packets cycle through the mesh with zero re-broadcast loops.
