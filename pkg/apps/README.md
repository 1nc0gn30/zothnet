# ZothApps Ecosystem & Sandboxed Runtime (`pkg/apps`)

> **Autonomous, decentralized web application container and declarative publishing engine for ZothNet.**
> Engineered by **NullAI Platform** • [@1nc0gn30](https://github.com/1nc0gn30).

---

## 1. Overview & Architectural Philosophy

Traditional web applications rely on centralized DNS registries, corporate cloud hosts (AWS/GCP/Cloudflare), and user tracking systems (cookies, identity providers, OAuth). 

**ZothApps** revolutionizes decentralized distribution by turning every ZothNet mesh node into a sandboxed, zero-cloud application server. Applications are stored locally in `~/.zothnet/apps/<slug>/`, served directly over the local loopback and Sphinx mixnet at `zoth://<slug>` (or `http://127.0.0.1:9900/apps/<slug>/`), and discovered peer-to-peer via Kademlia DHT and GossipSub topic channels.

```
                      +-----------------------------+
                      |   ZothNet Omnibar (Client)  |
                      |        zoth://<slug>        |
                      +--------------+--------------+
                                     |
                                     v
                      +-----------------------------+
                      |  pkg/apps Manager & Sandbox |
                      |    - CSP Isolation          |
                      |    - Ambient Auth Injection |
                      |    - Local CAS Indexing     |
                      +--------------+--------------+
                                     |
        +----------------------------+----------------------------+
        |                            |                            |
        v                            v                            v
+---------------+            +---------------+            +---------------+
| Starter Apps  |            |  ZML Runtime  |            | Full-Text     |
| 11 Built-in   |            | Declarative   |            | Search Engine |
| Sovereign Apps|            | Strict Pay    |            | Products & ZML|
+---------------+            +---------------+            +---------------+
```

---

## 2. Core Capabilities

### A. Strict Sandboxing & Content Security Policy (CSP)
Every request served by `Manager.ServeHTTP()` enforces strict, air-gapped HTTP response headers:
- `X-Content-Type-Options: nosniff`: Prevents MIME-sniffing exploits.
- `Referrer-Policy: no-referrer`: Guarantees zero referrer metadata leakage between apps.
- `Content-Security-Policy: default-src 'self' 'unsafe-inline' 'unsafe-eval' data: blob:;`: Prevents unauthorized cross-origin exfiltration to clear-net tracking endpoints.

### B. Ambient Device Authentication
Apps can authenticate users with **zero signups, zero passwords, and zero cookies**. 
Using the native `ZothSDK` injected bridge, apps query the node's local cryptographic passport (`id.NodeID()`), requesting cryptographic Ed25519 signatures over challenge nonces.

### C. ZML (Zoth Markup Language) Declarative Compiler
Non-developers can declare store catalogs, blogs, and communication rooms in plain text:
```zml
@app "Cyber Emporium"
HEADER "◈ OFF-GRID MESH STORE"
AMBIENT_DEVICE_AUTH
GRID(2)
  ITEM "Hardware Node" "50 VLR" "Air-gapped mesh binary"
  ITEM "Mesh Antenna" "120 VLR" "Long-range 915MHz directional"
CART_BAR
```

### D. Zero-Cloud Full-Text Search Engine
`Manager.Search(query)` parses installed HTML headings (`<title>`, `<h1>..<h3>`), ZML tokens, and merchant product cards (`<h3>`, `<p>`, `.price`). Queries match with multi-tiered scoring:
- Direct slug/title match: $+100$ pts
- Product catalog keyword match: $+60$ pts
- General body text occurrence: $+10$ pts

---

## 3. The 11 Built-in Sovereign Starter Apps

| Slug | Name | Description | Protocol Integration |
| :--- | :--- | :--- | :--- |
| `welcome` | **ZothNet Portal** | Network onboarding, interactive ping tool, and ZothSDK bridge demo. | `pkg/mesh`, `pkg/discovery` |
| `ghost-notes` | **Ghost Notes Vault** | 1-Bit Monotone amnesic encrypted scratchpad with instant local wipe. | Local RAM / WebCrypto |
| `mesh-board` | **Mesh Bulletin Board** | Decentralized multi-channel forum with ambient Ed25519 signatures. | GossipSub `#general`, `#dev`, `#trade` |
| `storefront` | **Sovereign Storefront** | Merchant marketplace with device sign-in and dual VLR/Stripe rails. | `pkg/ledger` (Vaelor L1 DAG) |
| `zoth-drive` | **ZothDrive Vault** | Client-side encrypted 1,280B chunked file vault with SHA-256 CIDs. | `pkg/storage` (CAS Swarm) |
| `zoth-radio` | **ZothRadio Darknet Synth** | Cybernetic generative synthesizer & procedural ambient audio visualizer. | WebAudio API (-14 LUFS) |
| `zoth-chat` | **ZothChat E2EE Messenger** | Sovereign messenger with 3-hop Sphinx mixnet onion routing & burn timers. | `pkg/onion` (Sphinx 1,280B) |
| `zoth-wallet` | **ZothWallet & DAG Explorer** | Feeless Vaelor L1 account lattice wallet with interactive SVG DAG visualizer. | `pkg/ledger` (Account Lattice) |
| `names` | **ZNS Sovereign Name Service** | Decentralized `.zoth` domain registrar and cryptographic directory. | `pkg/names` (ZNS Registry) |
| `zoth-vault` | **ZothVault Sovereign Vault** | Client-side encrypted notebook & credentials vault with AES-256-GCM. | WebCrypto PBKDF2 / AES-GCM |
| `zoth-pub` | **ZothPub Sovereign Press** | Censorship-resistant Markdown publishing, Ed25519 signed articles. | `pkg/storage`, `pkg/names` |

---

## 4. Manifest Schema (`manifest.json`)

Every app directory in `~/.zothnet/apps/<slug>/` contains a `manifest.json`:

```json
{
  "slug": "storefront",
  "name": "Sovereign Storefront",
  "description": "Decentralized merchant storefront with device Ed25519 sign-in and Vaelor/Stripe rails",
  "author": "NullAI Platform",
  "author_pub": "zoth:81d5bf241b152eaf151b47fc962e0014d954148ecc620b33af7ff801bd512539",
  "version": "1.0.0",
  "icon_braille": "◈",
  "created_at": "2026-11-05T12:00:00Z",
  "updated_at": "2026-11-05T12:00:00Z"
}
```

---

## 5. Verification & Testing

Run the unit test suite:
```bash
go test -v ./pkg/apps/...
```

Test coverage includes:
- Default app directory seeding and index initialization.
- Full-text search and ranking across apps and merchant catalogs.
- Path traversal sanitization (`../` access denial).
- HTTP header and CSP assertion.
