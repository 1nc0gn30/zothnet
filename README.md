# ZothNet (Sovereign Darknet Mesh)

> **ZothNet** is an autonomous, zero-DNS, cryptographically sovereign darknet overlay mesh engineered for off-grid resilient peer-to-peer networking across laptops, phones, and mobile hotspots. Featuring **Sphinx 1,280-byte constant-MTU onion mixnet routing**, **Vaelor Feeless L1 DAG account lattice**, **Kademlia DHT $\alpha=3$ routing**, **RFC 5389 STUN NAT traversal**, and a **parallel CAS BitTorrent-style swarm**.
> Engineered by **NullAI Platform** • [@1nc0gn30](https://github.com/1nc0gn30).

```
  ███████╗ ██████╗ ████████╗██╗  ██╗███╗   ██╗███████╗████████╗
  ╚══███╔╝██╔═══██╗╚══██╔══╝██║  ██║████╗  ██║██╔════╝╚══██╔══╝
    ███╔╝ ██║   ██║   ██║   ███████║██╔██╗ ██║█████╗     ██║   
   ███╔╝  ██║   ██║   ██║   ██╔══██║██║╚██╗██║██╔══╝     ██║   
  ███████╗╚██████╔╝   ██║   ██║  ██║██║ ╚████║███████╗   ██║   
  ╚══════╝ ╚═════╝    ╚═╝   ╚═╝  ╚═╝╚═╝  ╚═══╝╚══════╝   ╚═╝   
    Sovereign Darknet Mesh • Zero-DNS • Sphinx Mixnet • v1.2.0
```

[![Live Web Hub](https://img.shields.io/badge/Web%20Hub-zothnet.nullai.tech-00FFA3?style=for-the-badge)](https://zothnet.nullai.tech)
[![Production Netlify](https://img.shields.io/badge/Mirror-zothnet--mesh.netlify.app-00E5FF?style=for-the-badge)](https://zothnet-mesh.netlify.app)
[![Android APK](https://img.shields.io/badge/Android%20APK-v1.2.0%20Signed-FFB800?style=for-the-badge)](https://zothnet.nullai.tech/downloads/zothnet-arm64.apk)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue?style=for-the-badge)](LICENSE)

---

## 🏛️ System Architecture

```mermaid
flowchart TD
    subgraph ClientLayer["📱 Client & Application Layer"]
        CLI["ZothOS CLI / TUI<br/><code>zothnet run / id / status</code>"]
        DASH["Embedded Web Dashboard<br/><code>http://127.0.0.1:9900</code>"]
        APK["Android Native APK<br/>Foreground Service + WakeLock"]
        APPS["11 Sovereign ZothApps<br/><code>zoth://welcome, storefront, pub...</code>"]
    end

    subgraph ServiceLayer["⚙️ Core Subsystem Services"]
        ZNS["🏷️ ZNS Sovereign Names<br/><code>.zoth</code> Domain Registrar"]
        VAELOR["◈ Vaelor L1 DAG<br/>Feeless Account Lattice (<20ms)"]
        CAS["💾 CAS Swarm Engine<br/>1,200B Chunks · Merkle CIDs · Parallel (c=6)"]
        AUTH["🔑 Ambient Device Auth<br/>Ed25519 Zero-Password Passport"]
    end

    subgraph TransportLayer["🧅 Overlay & Transport Mesh Layer"]
        SPHINX["Sphinx Mixnet Onion Routing<br/>3 Hops · ChaCha20-Poly1305 · Anti-Replay"]
        MTU["Fixed 1,280-Byte MTU Wire Framing<br/>Zero Packet-Length DPI Leakage"]
        GOSSIP["GossipSub Pub/Sub Mesh ($D=6$)<br/>#general, #dev, #trade, #names, #blocks"]
        ZASF["ZASF Store-and-Forward Mailbox<br/>Bounded Ring Buffer (500) · 24h TTL"]
        BLOOM["2-Tier Epoch Bloom Filter<br/>m=8192, k=4 · Zero-Leak Deduplication"]
    end

    subgraph PhysicalLayer["📡 Physical & NAT Discovery Layer"]
        LAN["Local LAN & Hotspot UDP Beacons<br/>Port 42069 · Sub-100ms Handshake"]
        DHT["Kademlia DHT (256 Buckets, k=20)<br/>Alpha=3 Parallel Iterative Lookups"]
        STUN["RFC 5389 STUN Traversal<br/>Reflexive WAN Discovery (Auto Hole-Punch)"]
    end

    ClientLayer --> ServiceLayer
    ServiceLayer --> TransportLayer
    TransportLayer --> PhysicalLayer
```

---

## ⚡ Core Pillars & Operational Invariants

1. **Zero-DNS & Cryptographic Addressing**:
   - Every node address is an immutable mathematical public key: `zoth:<hex-box-pub>`.
   - Zero centralized domain authorities, zero ICANN registries, zero certificate authorities.

2. **Sphinx 3-Hop Onion Mixnet & Constant 1,280B Wire Framing**:
   - Traffic routes through 3 cryptographic hops (`Origin -> Guard -> Middle -> Exit -> Recipient`).
   - Every intermediate relay peels one ChaCha20-Poly1305 layer and repads the frame with cryptographic random noise.
   - All packets across the wire are **fixed at exactly 1,280 bytes** (IPv6 minimum MTU), completely blinding Deep Packet Inspection (DPI) and metadata analysis.

3. **Vaelor Feeless L1 Account-Lattice DAG**:
   - Each account possesses its own asynchronous blockchain thread.
   - Transactions settle in **sub-20 milliseconds** with **$0.00 gas fees forever**.
   - Strict mathematical balance conservation law ($\sum \Delta B = 0$).

4. **Kademlia DHT ($\alpha=3$) & RFC 5389 STUN NAT Traversal**:
   - 256-bit XOR metric routing table ($k=20$ buckets) with $\alpha=3$ concurrent lookups.
   - Built-in Go STUN client automatically queries `stun.cloudflare.com` and `stun.l.google.com` to resolve reflexive WAN endpoints.

5. **BitTorrent-Style CAS Parallel Swarm Scheduler**:
   - Files are split into 1,200-byte content-addressable blocks with SHA-256 digests and Merkle root CIDs (`zoth:cid:...`).
   - Parallel worker pool (`concurrency = 6`) downloads chunks simultaneously across multi-peer swarms.

6. **ZNS (Zoth Name Service)**:
   - Decentralized `.zoth` domain registrar (e.g., `store.zoth`, `wallet.zoth`, `pub.zoth`).
   - Registrations carry Ed25519 signature proof of ownership and sync over the `#names` GossipSub topic.

7. **Android Foreground Service & Deep-Sleep WakeLock Hardening**:
   - Native APK runs the compiled ARM64 Go engine as an isolated native binary.
   - Calls `startForeground()` with a persistent notification and holds `PowerManager.PARTIAL_WAKE_LOCK`, ensuring background UDP mesh connectivity when the screen is locked.

---

## 📦 The 11 Built-in Sovereign ZothApps

Every ZothNet node automatically hosts 11 sandboxed decentralized applications accessible via `zoth://<slug>` in the Omnibar or directly via `http://127.0.0.1:9900/apps/<slug>/`:

| App | Name | Description | Key Technologies |
| :---: | :--- | :--- | :--- |
| `welcome` | **ZothNet Sovereign Portal** | Quickstart onboarding, network telemetry, and ZothSDK bridge demo. | `pkg/mesh`, `pkg/discovery` |
| `ghost-notes` | **Ghost Notes Vault** | 1-Bit Monotone amnesic encrypted scratchpad with instant local wipe. | Local RAM / WebCrypto |
| `mesh-board` | **Mesh Bulletin Board** | Decentralized multi-channel forum with ambient Ed25519 signatures. | GossipSub `#general`, `#dev`, `#trade` |
| `storefront` | **Sovereign Storefront** | Merchant marketplace with device sign-in and dual VLR/Stripe checkout. | `pkg/ledger` (Vaelor L1 DAG) |
| `zoth-drive` | **ZothDrive Vault** | Encrypted 1,280B chunked file vault with SHA-256 CIDs and mesh sharing. | `pkg/storage` (CAS Swarm) |
| `zoth-radio` | **ZothRadio Darknet Synth** | Cybernetic generative synthesizer and ambient frequency visualizer. | WebAudio API (-14 LUFS) |
| `zoth-chat` | **ZothChat E2EE Messenger** | Sovereign messenger with 3-hop Sphinx onion routing & burn timers. | `pkg/onion` (Sphinx 1,280B) |
| `zoth-wallet` | **ZothWallet & DAG Explorer** | Feeless Vaelor L1 account lattice wallet with interactive SVG DAG visualizer. | `pkg/ledger` (Account Lattice) |
| `names` | **ZNS Sovereign Name Service** | Decentralized `.zoth` domain registrar and cryptographic directory. | `pkg/names` (ZNS Registry) |
| `zoth-vault` | **ZothVault Sovereign Vault** | Client-side encrypted notebook & credentials vault with AES-256-GCM. | WebCrypto PBKDF2 / AES-GCM |
| `zoth-pub` | **ZothPub Sovereign Press** | Censorship-resistant Markdown publishing with signed articles. | `pkg/storage`, `pkg/names` |

---

## 🚀 Pre-Compiled Cross-Platform Binaries

All binaries are located in `./bin/` and downloadable from [zothnet.nullai.tech](https://zothnet.nullai.tech):

| Target Platform | Binary / Package | Architecture | Description |
| :--- | :--- | :--- | :--- |
| **Android (APK)** | `bin/zothnet-arm64.apk` | ARM64 | Complete signed Android app with foreground daemon service & UI |
| **Linux (Host)** | `bin/zothnet` | x86_64 / arm64 | Native host CLI binary for ZothOS and Linux |
| **Linux (Static)** | `bin/zothnet-linux-amd64` | x86_64 | Portable static Linux binary (zero dependencies) |
| **Android (Termux)** | `bin/zothnet-android-arm64` | ARM64 | CLI daemon for Termux / ZothTermux on modern phones |
| **Legacy Android** | `bin/zothnet-android-armv7` | ARMv7 | 32-bit ARM binary for older mobile devices |
| **Windows** | `bin/zothnet-desktop-windows.exe` | x86_64 | Standalone Chromium desktop client for Windows |
| **macOS (Apple Silicon)** | `bin/zothnet-desktop-darwin-arm64` | Apple M1/M2/M3/M4 | Standalone Chromium desktop client for macOS ARM64 |
| **macOS (Intel)** | `bin/zothnet-desktop-darwin-amd64` | Intel x86_64 | Standalone Chromium desktop client for macOS Intel |

---

## 💻 Quickstart & CLI Reference

### 1. Launch on Linux / ZothOS

```bash
# Start daemon with custom alias
zothnet run --alias "Laptop-Main"

# Display cryptographic identity in human format
zothnet id

# Display cryptographic identity in machine-readable JSON
zothnet id --json

# Query live mesh daemon status, peer count, and STUN reflexive WAN address
zothnet status --json
```

### 2. Connect via Mobile Phone (Android)

- **Option A (Native APK)**: Download and install [`zothnet-arm64.apk`](https://zothnet.nullai.tech/downloads/zothnet-arm64.apk). Tap **Start Node** — it will run continuously in the background with foreground notification and wake lock.
- **Option B (Termux)**:
  ```bash
  curl -O https://zothnet.nullai.tech/downloads/zothnet-android-arm64
  chmod +x zothnet-android-arm64
  ./zothnet-android-arm64 --alias "Phone-Alpha"
  ```
- **Option C (Mobile Browser)**: Connect your phone to your laptop's Wi-Fi hotspot and navigate to:
  ```
  http://<LAPTOP-LOCAL-IP>:9900
  ```

### 3. One-Liner Quick Installer

```bash
curl -sSL https://zothnet.nullai.tech/install.sh | bash
```

---

## 📡 Complete REST API Reference

The ZothNet daemon exposes a comprehensive REST API on port `9900`:

| Category | Endpoint | Method | Parameters | Description |
| :--- | :--- | :---: | :--- | :--- |
| **System** | `/health` | `GET` | — | Health check, returns `"ok"`. |
| **System** | `/api/status` | `GET` | — | Returns live node ID, alias, peer count, stats, and STUN WAN address. |
| **Identity** | `/api/identity` | `GET` | — | Returns public keys, fingerprint, and short address. |
| **Peers** | `/api/peers` | `GET` | — | Returns list of connected peers and round-trip latencies. |
| **Peers** | `/api/connect` | `POST` | `peer` (`ip:port`) | Manually triggers connection probe to a remote peer. |
| **Messaging** | `/api/send` | `POST` | `to`, `payload` | Dispatches an encrypted message over the Sphinx mixnet. |
| **Pub/Sub** | `/api/topics` | `GET` | — | Lists active GossipSub topic subscriptions. |
| **Pub/Sub** | `/api/topics/publish` | `POST` | `topic`, `message` | Publishes Ed25519-signed message to a GossipSub channel. |
| **Pub/Sub** | `/api/topics/messages`| `GET` | `topic` | Retrieves recent messages for a topic. |
| **Vaelor DAG** | `/api/ledger/account` | `GET` | `id` | Returns Vaelor balance, frontier block, and history. |
| **Vaelor DAG** | `/api/ledger/send` | `POST` | `to`, `amount` | Sends feeless Vaelor transaction with Ed25519 signature. |
| **Vaelor DAG** | `/api/ledger/faucet` | `POST` | — | Dispenses $+50\text{ ◈ VLR}$ testnet funds. |
| **Vaelor DAG** | `/api/ledger/dag` | `GET` | — | Returns account lattice graph JSON for SVG visualizer. |
| **ZNS Names** | `/api/names/resolve` | `GET` | `domain` | Resolves `.zoth` domain to destination URI. |
| **ZNS Names** | `/api/names/register`| `POST` | `domain`, `destination` | Registers `.zoth` domain and broadcasts to `#names`. |
| **ZNS Names** | `/api/names/list` | `GET` | — | Lists all registered `.zoth` domains. |
| **CAS Swarm** | `/api/blocks/publish` | `POST` | `filename`, `content` | Chunks file into 1,200B blocks and returns root CID. |
| **CAS Swarm** | `/api/blocks/swarm/fetch`| `GET`| `cid` | Reassembles file via parallel swarm scheduler (`c=6`). |
| **CAS Swarm** | `/api/blocks/get` | `GET` | `cid` | Returns raw block binary or manifest JSON. |
| **Apps** | `/api/apps/list` | `GET` | — | Lists installed sandboxed ZothApps. |
| **Apps** | `/api/apps/search` | `GET` | `q` | Full-text search across apps and merchant product catalogs. |

---

## 🛠️ Building & Cross-Compiling

```bash
# 1. Run full test suite (100% pass across all packages)
make test

# 2. Build native daemon binary
make build

# 3. Cross-compile all daemons and desktop browsers
make cross-compile

# 4. Install binary to ~/.local/bin and /usr/local/bin
make install
```

---

## 🏛️ Ecosystem Integration

- **ZothOS v3.4**: Global binary in `/usr/local/bin/zothnet` and `/home/zoth/.local/bin/zothnet`.
- **Zoth Studio v2**: Integrated into God-Mode tools suite (`https://zoth.nullai.tech`).
- **Obsidian Second Brain**: Bidirectional synchronization with Neuro-Memory Daemon (`:8094`).

---

## ☕ 100% Free & Open-Access Guarantee

Every tool, APK, binary, download, and feature across ZothNet is **100% free, unlocked, and open-access by default**. 
Zero paywalls, zero license keys, zero artificial tier restrictions.

If you value sovereign open-source engineering and want to support continued development:
- ☕ **Buy Us a Coffee (Stripe)**: [buy.stripe.com/3cIfZg27PdKo2D64Ocfw40X](https://buy.stripe.com/3cIfZg27PdKo2D64Ocfw40X)
- 🪙 **Solana Tip Address**: `GG2eQbVh8ut1BK6j1A2tz7pSySdLpD38BgyEhGcxdXoK` (`solana:GG2eQbVh8ut1BK6j1A2tz7pSySdLpD38BgyEhGcxdXoK`)

---

## 📜 Attribution

- **Engineered by**: Neal Frazier Tech ([@1nc0gn30](https://github.com/1nc0gn30)) • NullAI Platform
- **Repository**: [github.com/1nc0gn30/zothnet](https://github.com/1nc0gn30/zothnet)
- **Web Hub**: [zothnet.nullai.tech](https://zothnet.nullai.tech)
