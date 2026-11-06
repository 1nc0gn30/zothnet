# Cryptographic Identity & Hardware Sanitization (`pkg/identity`)

> **Autonomous dual X25519/Ed25519 keypairs, hardware leak sanitization, and stealth alias generation for ZothNet.**
> Engineered by **NullAI Platform** • [@1nc0gn30](https://github.com/1nc0gn30).

---

## 1. Cryptographic Design Philosophy

In traditional operating systems and networks, device hostnames (`johns-macbook-pro.local`, `DESKTOP-9X87A2`) and MAC addresses leak critical operational security (OpSec) metadata to local networks and ISPs.

**ZothNet Identity** decouples nodes from physical hardware identifiers:
1. **Zero-DNS Addressing**: Every node is identified by its mathematical public key: `zoth:<hex-box-pub>`.
2. **Dual-Key Architecture**: Independent keys for encryption (X25519) and signing (Ed25519).
3. **Hardware Sanitization**: Automatically scrubs hardware identifiers, hostnames, and user accounts, replacing them with rotating cyberpunk stealth aliases.

```
                      +-----------------------------+
                      |    Node Physical Hardware   |
                      +--------------+--------------+
                                     |
                                     v
                      +-----------------------------+
                      | Hardware Leak Sanitization  |
                      |   - Strips MAC / Hostnames  |
                      |   - Generates Stealth Alias |
                      +--------------+--------------+
                                     |
                    +----------------+----------------+
                    |                                 |
                    v                                 v
        +-----------------------+         +-----------------------+
        |   Curve25519 (X25519) |         |        Ed25519        |
        |   Encryption Keypair  |         |    Signing Keypair    |
        |   - Sphinx ECDH Hops  |         |   - Ledger DAG Blocks |
        |   - P2P Noise Handshake|        |   - ZNS Registrations |
        +-----------------------+         +-----------------------+
```

---

## 2. Keypair Roles & Specifications

| Key Type | Algorithm | Size | Primary Purpose |
| :--- | :--- | :--- | :--- |
| **Box Keypair** | Curve25519 (X25519) | 32-byte Private / 32-byte Public | Ephemeral Diffie-Hellman key exchange for Sphinx onion frames and P2P session keys. |
| **Sign Keypair** | Ed25519 | 64-byte Private / 32-byte Public | Cryptographic signing for Vaelor L1 DAG transactions, ZNS domain registrations, and GossipSub announcements. |

---

## 3. Hardware Sanitization & Stealth Alias Generation

When a node initializes without an explicit nickname, or when a legacy configuration contains hardware leaks:
- Detects and filters default OS hostnames matching patterns like `*macbook*`, `*desktop*`, `*laptop*`, `*iphone*`, `*galaxy*`.
- Generates a hardware-shielded stealth alias using high-entropy prefixes and 6-character hex digests:
  - Examples: `Quantum-1F4892`, `Obsidian-979459`, `Cipher-99392E`, `Enclave-746171`.
- Protects the physical operator's identity when broadcasting UDP discovery beacons across public Wi-Fi and mobile hotspots.

---

## 4. Identity Serialization (`identity.json`)

Identities are persisted locally with `0600` permissions (read/write by owner only):

```json
{
  "alias": "Ghost-Operator",
  "box_pub_hex": "81d5bf241b152eaf151b47fc962e0014d954148ecc620b33af7ff801bd512539",
  "box_priv_hex": "7c14... (32-byte hex)",
  "sign_pub_hex": "4f9f428aa517da7857ecfa4bef57293ae9a7af70c75e6817a3f8ee013a380e5d",
  "sign_priv_hex": "8e12... (64-byte hex)",
  "created_at": "2026-11-04T12:00:00Z"
}
```

Helper methods:
- `id.NodeID()`: Full address string (`zoth:81d5bf241b15...2539`).
- `id.ShortID()`: Formatted abbreviation (`zoth:81d5bf..2539`).
- `id.Fingerprint()`: 16-character SHA-256 fingerprint (`a9e39a8844f9fa91`).

---

## 5. Verification & Testing

Execute identity test suite:
```bash
go test -v ./pkg/identity/...
```

Tests verify:
- Cryptographic key generation and format validation.
- Sanitization of hardware-leaking hostnames across operating systems.
- Re-alias rotation and identity file upgrades.
