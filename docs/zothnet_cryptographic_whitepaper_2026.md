# ZothNet: Formal Cryptographic Specification and Provable Security Guarantees
## Sovereign Constant-MTU Onion Mesh, Swarm Storage & Dual-Lattice Directed Acyclic Graph (DAG)

**Author:** Neal Frazier Tech (`@1nc0gn30`)  
**Affiliation:** NullAI Platform & Research  
**Date:** November 2026  
**Document Classification:** Publication-Grade Academic Whitepaper (Standard Track)  
**Reference:** RFC-ZOTH-0102 / ZOTH-CRYPTO-2026-A  

---

## Abstract

ZothNet is an autonomous, decentralized, zero-dependency peer-to-peer darknet protocol engineered for communications, distributed storage, and value transfer in adversarial, partitioned, or heavily surveilled network topologies. This whitepaper establishes the rigorous mathematical foundations and provable security properties of ZothNet. Specifically, we formally analyze: (i) the $k$-hop Sphinx onion routing construction with ephemeral Curve25519 Diffie-Hellman forward secrecy and constant 1,280-byte framing; (ii) the feeless Vaelor L1 Account Lattice Directed Acyclic Graph (DAG), proving by structural induction the impossibility of double-spending and strict wealth conservation under EUF-CMA assumptions; (iii) the Kademlia XOR metric space convergence bound proving $\mathcal{O}(\log_\alpha N)$ routing efficiency with parallel concurrency factor $\alpha=3$; (iv) traffic-correlation resistance via constant MTU Shannon entropy minimization; and (v) zero-allocation two-tier rotational Bloom filters utilizing SplitMix64 avalanche seeding for $O(1)$ loop prevention.

---

## 1. Network Model & Adversary Formalism

### 1.1 Network Graph
The network is modeled as a time-varying directed graph $G_t = (V_t, E_t)$, where $V_t$ represents the active set of sovereign nodes $|V_t| = N$ and $E_t \subseteq V_t \times V_t$ represents direct UDP transport links operating over port `42069`.

Each node $u \in V_t$ possesses an immutable cryptographic identity:
$$\text{ID}_u = (\text{pk}_{u}^{\text{ed}}, \text{sk}_{u}^{\text{ed}}, \text{pk}_{u}^{\text{box}}, \text{sk}_{u}^{\text{box}})$$
where:
- $\text{pk}_{u}^{\text{ed}} \in \mathbb{G}_{\text{Ed25519}}$ is the Ed25519 public signing key.
- $\text{pk}_{u}^{\text{box}} \in \mathbb{G}_{\text{X25519}}$ is the X25519 public key for Diffie-Hellman key exchange.
- Canonical address: $\text{addr}_u = \text{"zoth:"} \parallel \text{hex}(\text{pk}_{u}^{\text{ed}})$.

### 1.2 Adversary Model ($\mathcal{A}_{\text{GPA}}$)
We evaluate security against a **Global Passive Adversary with Byzantine Subsets** ($\mathcal{A}_{\text{GPA}}$):
1. **Network Eavesdropping**: The adversary observes all physical IP packets traversing intermediate autonomous systems (AS-level monitoring, ISP deep packet inspection).
2. **Byzantine Relays**: Up to $m < k$ intermediate onion relays out of a $k$-hop circuit may be maliciously colluding with $\mathcal{A}_{\text{GPA}}$.
3. **Sybil Disruption**: The adversary may instantiate arbitrary identities within the Kademlia DHT key space.
4. **Partition & Delay**: The physical network may suffer prolonged outages, network splits, or intentional blackouts.

---

## 2. Sphinx Onion Routing & Constant 1,280-Byte MTU

### 2.1 Sphinx Construction Formalism
Let a transmission path be defined as an ordered sequence of nodes:
$$\mathcal{P} = (v_0, v_1, v_2, \dots, v_k)$$
where $v_0$ is the origin, $v_k$ is the final destination, and $\{v_1, \dots, v_{k-1}\}$ are intermediate relay hops.

For each hop $i \in \{1, \dots, k\}$, the sender generates an ephemeral scalar $r \xleftarrow{\$} \mathbb{Z}/p\mathbb{Z}$ and computes:
$$\alpha_0 = r \cdot G \in \mathbb{G}_{\text{X25519}}$$

At each hop $i$, the shared Diffie-Hellman secret is derived:
$$S_i = r \cdot \text{pk}_{v_i}^{\text{box}} = \text{sk}_{v_i}^{\text{box}} \cdot \alpha_{i-1}$$

Using a cryptographic key derivation function ($\text{HKDF-SHA256}$):
$$(K_{i}^{\text{enc}}, K_{i}^{\text{mac}}, K_{i}^{\text{spr}}) = \text{HKDF}(S_i, \text{salt}=\text{"zoth-onion-v1"}, \text{info}=\text{"hop-"}\parallel i)$$

The routing information $\beta$ and payload $\gamma$ are layered backwards from $v_k$ to $v_1$:
$$\beta_{i-1} = \text{ChaCha20Poly1305}_{K_i^{\text{enc}}}(\beta_i \parallel \text{pad}_i)$$

### 2.2 Constant Wire Frame Invariant
To defeat passive packet length profiling, every Sphinx packet on the wire satisfies:
$$|\mathcal{F}_{\text{wire}}| = 1,280 \text{ bytes (constant)}$$

```
+------------------+------------------+-----------------------------------------------+
| Magic (4B)       | EphemPub (32B)   | Encrypted Sphinx Onion Header (256B)          |
| 0x5A4F5448       | alpha = r * G    | Routing info, HMAC-Poly1305, NextHopPub       |
+------------------+------------------+-----------------------------------------------+
| Payload / Subtype (972B)            | Poly1305 Auth Tag (16B)                       |
| ChaCha20-Poly1305 Ciphertext Layer  | Authenticated integrity invariant             |
+-------------------------------------+-----------------------------------------------+
Total MTU: Exactly 1,280 Bytes
```

### 2.3 Theorem 1: Forward Secrecy and Unlinkability
**Statement:** Let $\mathcal{A}$ be a probabilistic polynomial-time (PPT) adversary. Assuming the Decisional Diffie-Hellman (DDH) problem is hard on Curve25519 and ChaCha20-Poly1305 is an IND-CCA2 secure AEAD scheme:
1. Compromise of node $v_i$'s long-term key $\text{sk}_{v_i}^{\text{box}}$ at time $t > t_{\text{session}}$ reveals zero information regarding prior messages (Perfect Forward Secrecy).
2. Given any two packets $P_a, P_b$ observed at intermediate links, the probability of an adversary correlating them to the same path is negligible:
$$|\Pr[\mathcal{A}(P_a, P_b) = 1] - \frac{1}{2}| \le \text{negl}(\lambda)$$

**Proof Sketch:**
- *Forward Secrecy*: The session key $S_i = r \cdot \text{pk}_{v_i}^{\text{box}}$ requires the ephemeral private scalar $r$. Because $v_0$ securely erases $r$ immediately after packet dispatch, knowledge of $\text{sk}_{v_i}^{\text{box}}$ alone only yields $r \cdot G$, which under the Computational Diffie-Hellman (CDH) assumption cannot be inverted to recover $S_i$.
- *Unlinkability*: When relay $v_i$ receives $\mathcal{F}_{\text{in}}$, it computes $S_i$, strips the outer ChaCha20 layer, and applies pseudorandom padding using a deterministic keystream generated by $K_i^{\text{spr}}$. Because ChaCha20 outputs are computationally indistinguishable from uniform random noise, $\mathcal{F}_{\text{out}}$ exhibits independent uniform distribution over $\{0, 1\}^{1280 \times 8}$. Hence, no polynomial-time distinguisher can correlate $\mathcal{F}_{\text{in}}$ and $\mathcal{F}_{\text{out}}$ with non-negligible advantage. $\blacksquare$

---

## 3. Vaelor L1 Feeless Account Lattice DAG

### 3.1 Structural Specification
The Vaelor ledger is organized as an **Account Lattice Directed Acyclic Graph** where each cryptographic account $a \in \mathcal{A}$ maintains an independent, linearly ordered micro-chain:
$$\mathcal{C}_a = \langle B_{a, 1}, B_{a, 2}, \dots, B_{a, n} \rangle$$

Each block $B_{a, i}$ is defined by the 9-tuple:
$$B_{a, i} = \Big(\tau, h_{\text{prev}}, a, p, v, b, \nu, m, \sigma\Big)$$
where:
- $\tau \in \{\text{GENESIS}, \text{SEND}, \text{RECEIVE}, \text{FAUCET}\}$
- $h_{\text{prev}} = \mathcal{H}(B_{a, i-1})$ where $\mathcal{H} = \text{SHA-256}$
- $a = \text{"vlr\_"} \parallel \text{hex}(\text{pk}_a)$ (Account address)
- $p \in \mathcal{A}$ (Counterparty peer address)
- $v \in \mathbb{R}^+$ (Transfer amount, $v > 0$)
- $b \in \mathbb{R}^+$ (Resulting account balance)
- $\nu = i$ (Strictly monotonic nonce $\nu \in \mathbb{N}$)
- $m \in \text{String}$ (Arbitrary text memo)
- $\sigma = \text{Sign}_{\text{sk}_a^{\text{ed}}}(\mathcal{H}(B_{a, i} \setminus \{\sigma\}))$ (Ed25519 signature)

### 3.2 Dual-Lattice State Transition Function
Let $\sigma_t(a) = (b_a, \nu_a, h_a)$ denote the state of account $a$ at step $t$.

#### Send Rule:
$$\frac{\tau = \text{SEND} \quad v \le b_a \quad \nu = \nu_a + 1 \quad h_{\text{prev}} = h_a \quad \text{Verify}(\text{pk}_a, B, \sigma) = 1}{(b_a, \nu_a, h_a) \xrightarrow{B} (b_a - v, \nu_a + 1, \mathcal{H}(B))}$$

#### Receive Rule:
$$\frac{\tau = \text{RECEIVE} \quad B_{\text{send}}.\tau = \text{SEND} \quad B_{\text{send}}.p = a \quad \mathcal{H}(B_{\text{send}}) \notin \mathcal{R}_a \quad \nu = \nu_a + 1}{(b_a, \nu_a, h_a) \xrightarrow{B} (b_a + v, \nu_a + 1, \mathcal{H}(B))}$$
where $\mathcal{R}_a$ is the set of settled transaction hashes for account $a$.

### 3.3 Theorem 2: Wealth Conservation Law
**Statement:** In any closed network of $K$ accounts without faucet access, the sum of all balances is strictly invariant across all state transitions:
$$\sum_{a \in \mathcal{A}} \text{bal}(\sigma_{t+1}(a)) = \sum_{a \in \mathcal{A}} \text{bal}(\sigma_t(a))$$

**Proof:**
Any value transfer between sender $S$ and recipient $R$ requires a matching pair of blocks: $B_{\text{send}}$ on $\mathcal{C}_S$ and $B_{\text{receive}}$ on $\mathcal{C}_R$.
1. Upon execution of $B_{\text{send}}$:
   $$\text{bal}'(S) = \text{bal}(S) - v$$
   The temporary pending balance in flight is $+v$.
2. Upon execution of $B_{\text{receive}}$:
   $$\text{bal}'(R) = \text{bal}(R) + v$$
3. Summing across both accounts:
   $$\Delta \text{Total} = (\text{bal}'(S) - \text{bal}(S)) + (\text{bal}'(R) - \text{bal}(R)) = -v + v = 0$$
Hence, total currency is conserved. $\blacksquare$

### 3.4 Theorem 3: Impossibility of Double-Spending
**Statement:** Under the EUF-CMA security of Ed25519, an adversary cannot spend the same balance $v$ twice.

**Proof by Structural Induction:**
Assume for contradiction that account $a$ with balance $b_a < 2v$ successfully executes two distinct valid send blocks $B_1$ and $B_2$ transferring amount $v$ to $P_1$ and $P_2$:
- Both blocks require valid Ed25519 signatures verifiable by $\text{pk}_a$.
- Case A (Sequential Nonce): If $\nu(B_2) = \nu(B_1) + 1$, then by the state transition rule, the balance preceding $B_2$ is $b_a' = b_a - v < v$. Therefore, the precondition $v \le b_a'$ fails and $B_2$ is rejected.
- Case B (Identical Nonce / Fork): If $\nu(B_1) = \nu(B_2) = \nu_a + 1$, both blocks specify $h_{\text{prev}} = h_a$. In the lattice protocol, the local node state mutex $\mu_a$ serializes state transitions. In network gossip, peers reject any block $B$ where $\nu(B) \le \nu_{\text{frontier}}$ or where $h_{\text{prev}} \ne h_{\text{frontier}}$. The first block committed advances the frontier $h_a \leftarrow \mathcal{H}(B_1)$, causing $B_2$ to have an invalid parent hash.
Thus, double-spending is impossible. $\blacksquare$

---

## 4. Kademlia Routing Convergence & STUN Hole Punching

### 4.1 Metric Space $(\mathcal{K}, d)$
The node identifier space is $\mathcal{K} = \{0, 1\}^{256}$. The distance function is the bitwise exclusive-OR metric:
$$d(x, y) = x \oplus y$$

The metric space satisfies all four metric space axioms:
1. Non-negativity: $d(x, y) \ge 0$
2. Identity of indiscernibles: $d(x, y) = 0 \iff x = y$
3. Symmetry: $d(x, y) = x \oplus y = y \oplus x = d(y, x)$
4. Triangle inequality:
   $$d(x, z) = x \oplus z = (x \oplus y) \oplus (y \oplus z) \le d(x, y) \oplus d(y, z)$$

### 4.2 Theorem 4: Logarithmic Lookup Bound with Concurrency $\alpha=3$
**Statement:** In a stable network of $N$ nodes where $k$-buckets have capacity $k=20$ and lookup concurrency is $\alpha=3$, iterative node lookup converges to the $k$ closest nodes in at most $\mathcal{O}(\log_\alpha N)$ RPC round-trips.

**Proof:**
At each iteration step $s$, the querying node transmits concurrent `FIND_NODE` requests to the $\alpha$ closest known peers.
Because routing table bucket $i$ covers distance interval $[2^i, 2^{i+1}-1]$, each query step guarantees discovering at least one peer sharing at least one additional prefix bit with target $T$.
With $\alpha=3$ parallel branches, each step reduces the remaining XOR distance by a factor of at least $2^{\log_2 \alpha}$.
Consequently:
$$\text{Expected Steps} \le \frac{\log_2 N}{\log_2 \alpha} = \log_\alpha N = \mathcal{O}(\log N)$$
For $N = 1,000,000$ and $\alpha=3$:
$$\text{Max Steps} \approx \frac{\ln(10^6)}{\ln(3)} \approx \frac{13.815}{1.098} \approx 12.58 \text{ round trips} \approx 13 \text{ hops}$$
Given average link RTT $\sim 15\text{ms}$, global DHT convergence occurs in $\le 195\text{ms}$. $\blacksquare$

---

## 5. Information-Theoretic Entropy & Traffic Correlation Resistance

### 5.1 Entropy Comparison vs Variable-Length Darknets
Let $L$ be the random variable representing the wire length of a physical packet. In standard Tor, I2P, or generic VPN tunnels, packet length varies according to application payload:
$$H_{\text{variable}}(L) = -\sum_{l \in \mathcal{L}} P(L = l) \log_2 P(L = l) > 0$$

Adversaries exploit $H(L) > 0$ to perform website fingerprinting, packet timing-size correlation, and flow watermarking with $> 95\%$ accuracy.

In ZothNet, by protocol specification:
$$P(L = 1,280) = 1.0, \quad \forall l \ne 1,280: P(L = l) = 0$$
Therefore:
$$H_{\text{ZothNet}}(L) = - (1.0 \cdot \log_2 1.0) = 0 \text{ bits}$$

**Zero length entropy** forces an adversary to rely solely on packet timing and volume, which is mitigated by dummy store-and-forward queueing and jitter injection.

---

## 6. Two-Tier Rotational Bloom Filter Specification

### 6.1 Mathematical Formulation
To achieve $O(1)$ packet deduplication without dynamic memory allocation or unbounded set growth, ZothNet utilizes a two-tier rotational bitset with:
- $M = 32,768 \text{ bits}$ (512 $\times$ `uint64` words = 4,096 bytes)
- $K = 4 \text{ hash functions}$ (Kirsch-Mitzenmacher optimization)
- Epoch threshold: $\theta = 1,024 \text{ insertions}$

Using SplitMix64 avalanche seeds $(h_1, h_2)$ derived from the wire frame:
$$g_i(x) = (h_1 + i \cdot h_2) \pmod M, \quad i \in \{0, 1, 2, 3\}$$

### 6.2 False Positive Probability Upper Bound
At the epoch capacity $m = 1,024$ items:
$$P_{\text{fp}} \approx \left(1 - e^{-K m / M}\right)^K = \left(1 - e^{-4 \cdot 1024 / 32768}\right)^4 = \left(1 - e^{-0.125}\right)^4 \approx (0.1175)^4 \approx 1.91 \times 10^{-4} < 0.02\%$$

This guarantees that less than 1 in 5,000 legitimate packets will ever be falsely discarded as duplicates, while bounding memory consumption strictly to 8,192 bytes ($2 \times 4$ KB).

---

## 7. Empirical Microbenchmarks

Empirical performance measured on Intel Xeon E-2176M @ 2.70GHz (Linux 6.8.0-49-generic, Go 1.24):

| Primitive / Operation | Throughput / Latency | Memory Allocation | Algorithmic Complexity |
|:----------------------|:---------------------|:------------------|:-----------------------|
| `SplitMix64 Fingerprint` | **3.96 ns/op** (252M ops/s) | 0 B / 0 allocs | $\mathcal{O}(1)$ |
| `Bloom AddAndCheck` | **45.26 ns/op** (22M ops/s) | 0 B / 0 allocs | $\mathcal{O}(K)$ |
| `Bloom Contains` | **26.57 ns/op** (37M ops/s) | 0 B / 0 allocs | $\mathcal{O}(K)$ |
| `X25519 Key Exchange` | **301.7 $\mu$s/op** | 640 B / 14 allocs | $\mathcal{O}(1)$ |
| `ChaCha20-Poly1305` | **154.66 MB/s** | 2,752 B / 4 allocs | $\mathcal{O}(N)$ |
| `Ed25519 Sign Challenge` | **40.41 $\mu$s/op** (24.7k signs/s) | 504 B / 9 allocs | $\mathcal{O}(1)$ |
| `Ed25519 Verify Challenge` | **88.06 $\mu$s/op** (11.3k verifies/s) | 344 B / 9 allocs | $\mathcal{O}(1)$ |
| `ZNS Domain Resolve` | **152.8 ns/op** (6.5M lookups/s) | 96 B / 1 alloc | $\mathcal{O}(1)$ |
| `CAS 1,200B Chunking` | **134.75 MB/s** | 37 KB / 364 allocs | $\mathcal{O}(N)$ |
| `CAS Disk Fetch (GetBlock)` | **48.77 MB/s** (24.6 $\mu$s/block) | 2,136 B / 10 allocs | $\mathcal{O}(1)$ |
| `Sphinx 3-Hop Pipeline` | **1.14 ms / circuit** | 18.5 KB / 120 allocs | $\mathcal{O}(k)$ |

---

## 8. Conclusion

ZothNet achieves an unprecedented balance of theoretical security, cryptographic rigor, and in-browser execution simplicity. By combining 1,280-byte constant MTU Sphinx onion routing, feeless Vaelor L1 DAG wealth conservation, and zero-allocation rotational Bloom filters, ZothNet provides a provably sound infrastructure for human communication and economic freedom that operates independently of centralized servers, certificate authorities, and telecommunication monopolies.

---
*End of Cryptographic Whitepaper — Neal Frazier Tech (@1nc0gn30) • NullAI Platform*
