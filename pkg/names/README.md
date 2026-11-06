# ZNS Sovereign Name Service (`pkg/names`)

> **Autonomous, decentralized `.zoth` cryptographic domain registrar and resolver with zero ICANN authorities.**
> Engineered by **NullAI Platform** • [@1nc0gn30](https://github.com/1nc0gn30).

---

## 1. Overview & Problem Space

The traditional DNS ecosystem depends on centralized authorities (ICANN, root certificate authorities, Verisign) vulnerable to domain seizures, DNS hijacking, and ISP poisoning.

**ZNS (Zoth Name Service)** provides decentralized, human-readable `.zoth` domain names (e.g., `store.zoth`, `wallet.zoth`, `neal.zoth`) that resolve to cryptographic node public keys (`zoth:<box-pubkey>`) or sandboxed apps (`zoth://<slug>`):
- **Cryptographic Sovereignty**: Every domain record is immutably signed by the registrant's Ed25519 signing key.
- **P2P Gossip Synchronization**: Domain registrations propagate across all mesh nodes over the `#names` GossipSub channel.
- **Zero Renewal Fees**: Domains are owned mathematically by the private key holder.

---

## 2. Reserved System Genesis Domains

To guarantee platform stability, genesis domains are reserved and hardcoded at engine initialization:

| Domain | Target URI | Purpose |
| :--- | :--- | :--- |
| `store.zoth` | `zoth://storefront` | Decentralized merchant bazaar |
| `wallet.zoth` | `zoth://zoth-wallet` | Vaelor L1 DAG wallet & explorer |
| `pub.zoth` | `zoth://zoth-pub` | Censorship-resistant Markdown press |
| `names.zoth` | `zoth://names` | ZNS domain registrar and directory |
| `radio.zoth` | `zoth://zoth-radio` | Cybernetic synthesizer & visualizer |
| `chat.zoth` | `zoth://zoth-chat` | E2EE Sphinx mixnet messenger |
| `drive.zoth` | `zoth://zoth-drive` | CAS file vault & Merkle swarm |

Any attempt to re-register a reserved system domain or overwrite an existing registration without the valid registrant signature returns `ErrDomainTaken` or `ErrReservedDomain`.

---

## 3. Cryptographic Registration Payload

```go
type DomainRecord struct {
    Domain      string    `json:"domain"`      // e.g. "cyberpunk.zoth"
    Destination string    `json:"destination"` // "zoth://app" or "zoth:<pubkey>"
    OwnerPub    string    `json:"owner_pub"`   // Ed25519 public key in hex
    Signature   string    `json:"signature"`   // Signature over (Domain + ":" + Destination + ":" + Timestamp)
    RegisteredAt time.Time `json:"registered_at"`
}
```

### Verification Invariant:
When an inbound domain gossip announcement arrives:
$$\text{Verify}(\text{OwnerPub}, \text{Domain} \parallel \text{Destination} \parallel \text{Timestamp}, \text{Signature}) \stackrel{?}{=} \text{True}$$
If verification fails, the announcement is discarded immediately.

---

## 4. REST API Endpoints

| Endpoint | Method | Description |
| :--- | :--- | :--- |
| `/api/names/resolve?domain=<name>` | `GET` | Resolves a `.zoth` domain to its destination and owner details. |
| `/api/names/register` | `POST` | Registers a new `.zoth` domain with the node's signature and broadcasts to peers. |
| `/api/names/list` | `GET` | Lists all known registered domains on the local node. |

---

## 5. Verification & Testing

Execute the ZNS test suite:
```bash
go test -v ./pkg/names/...
```

Tests verify:
- Genesis domain seeding and immutability.
- Valid registration and resolution roundtrips.
- Collision resistance on duplicate domain registration attempts.
- GossipSub announcement verification and tamper rejection.
- Atomic disk persistence across node restarts.
