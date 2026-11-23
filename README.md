<div align="center">

![ZothNet Hero Banner](docs/assets/images/zothnet_hero_banner.svg)

# ZothNet — Sovereign Darknet Overlay Mesh

> **Autonomous, Zero-DNS, Cryptographically Sovereign P2P Mesh with Sphinx 1,280B Onion Routing & Feeless Vaelor L1 DAG**

[![Live Web Hub](https://img.shields.io/badge/Web%20Hub-zothnet.nullai.tech-00FFA3?style=for-the-badge&logo=google-chrome&logoColor=000)](https://zothnet.nullai.tech)
[![Production Netlify](https://img.shields.io/badge/Production%20Mirror-zothnet--mesh.netlify.app-00E5FF?style=for-the-badge&logo=netlify&logoColor=000)](https://zothnet-mesh.netlify.app)
[![ZML Studio](https://img.shields.io/badge/ZML%20Studio-Live%20IDE-FFD700?style=for-the-badge&logo=visual-studio-code&logoColor=000)](https://zothnet.nullai.tech/zml/)
[![Android APK](https://img.shields.io/badge/Android%20APK-v1.2.2%20Signed-FFB800?style=for-the-badge&logo=android&logoColor=000)](https://zothnet.nullai.tech/downloads/zothnet-arm64.apk)
[![Multi-Platform](https://img.shields.io/badge/Binaries-Linux%20%7C%20Win%20%7C%20macOS-7928CA?style=for-the-badge)](https://zothnet.nullai.tech/#downloads)
[![License: MIT](https://img.shields.io/badge/License-MIT-38BDF8?style=for-the-badge)](LICENSE)
[![Buy Us a Coffee](https://img.shields.io/badge/☕%20Support-Buy%20Us%20a%20Coffee-F59E0B?style=for-the-badge)](https://buy.stripe.com/3cIfZg27PdKo2D64Ocfw40X)

</div>

---

## 🎬 Motion Edit Video Highlights

Experience the core technological breakthroughs of ZothNet in full motion. Each highlight below features an inline preview and a link to the **mastered 60fps MP4 motion video with zero-dependency procedural audio synthesis** (−14 LUFS):

---

### 1. Sphinx 3-Hop Onion Mixnet & 1,280B Constant Framing
> *Eliminates metadata surveillance, packet-size correlation attacks, and DPI eavesdropping through 3-hop cryptographic peeling and constant WireGuard MTU padding.*

<div align="center">

![Highlight 1: Sphinx Mixnet](docs/assets/videos/highlight1_mixnet.gif)

<p>
  <a href="https://zothnet.nullai.tech/assets/videos/highlight1_mixnet.mp4"><b>▶ Watch 60fps MP4 (With Mastered Procedural Audio)</b></a> &nbsp;•&nbsp; 
  <a href="https://zothnet.nullai.tech/assets/videos/highlight1_mixnet.mp4" download><b>📥 Download Video (468 KB)</b></a>
</p>

</div>

| Parameter | Specification | Cryptographic Invariant |
|---|---|---|
| **Hop Architecture** | 3 Cryptographic Relays | `Origin ➔ Guard Node ➔ Mix Relay ➔ Exit Node ➔ Recipient` |
| **Encryption Core** | ChaCha20-Poly1305 + Curve25519 | Layered symmetric payload wraps with ephemeral ECDH per hop |
| **Wire MTU Framing** | **1,280 Bytes Constant** | Fixed IPv6 minimum MTU; zero packet-length DPI leakage |
| **Forward Secrecy** | Per-Session Ephemeral Keys | Compromising relay $N$ reveals nothing about hop $N-1$ or $N+1$ |

---

### 2. Vaelor Feeless L1 DAG Account Lattice (<18ms Finality)
> *Asynchronous dual-state block lattice delivering sub-18 millisecond transaction settlement and permanent $0.00 gas fees with strict mathematical balance conservation.*

<div align="center">

![Highlight 2: Vaelor DAG](docs/assets/videos/highlight2_dag.gif)

<p>
  <a href="https://zothnet.nullai.tech/assets/videos/highlight2_dag.mp4"><b>▶ Watch 60fps MP4 (With Mastered Procedural Audio)</b></a> &nbsp;•&nbsp; 
  <a href="https://zothnet.nullai.tech/assets/videos/highlight2_dag.mp4" download><b>📥 Download Video (286 KB)</b></a>
</p>

</div>

| Metric | Measured Value | Guarantee |
|---|---|---|
| **Confirmation Finality** | **14.2 ms** (Sub-18ms average) | Instant local frontier confirmation across account lattice |
| **Transaction Fees** | **$0.0000 Forever** | Zero commission fees, zero gas token speculation |
| **Conservation Law** | $\sum \Delta B = 0$ | Cryptographically verified balance conservation ($\Delta B_{send} + \Delta B_{recv} = 0$) |
| **Double-Spend Defense** | Ed25519 Frontier Monotonicity | Asynchronous linear block order per account ledger thread |

---

### 3. ZML (Zoth Markup Language) Sovereign Reactive Engine
> *Declarative, reactive markup language for building fully decentralized peer-to-peer web applications that compile client-side in 1.4ms with zero cloud or backend servers.*

<div align="center">

![Highlight 3: ZML Engine](docs/assets/videos/highlight3_zml.gif)

<p>
  <a href="https://zothnet.nullai.tech/assets/videos/highlight3_zml.mp4"><b>▶ Watch 60fps MP4 (With Mastered Procedural Audio)</b></a> &nbsp;•&nbsp; 
  <a href="https://zothnet.nullai.tech/assets/videos/highlight3_zml.mp4" download><b>📥 Download Video (320 KB)</b></a> &nbsp;•&nbsp;
  <a href="https://zothnet.nullai.tech/zml/"><b>🚀 Open Live ZML IDE Studio</b></a>
</p>

</div>

| Capability | In-Browser Engine | Go CLI Native Compiler |
|---|---|---|
| **Compilation Speed** | **1.4 ms** AST compilation | Native Go `pkg/apps/zml.go` parser (`CompileZML()`) |
| **Execution Sandbox** | Strict HTML5 `srcdoc` isolation | Sandboxed userspace runtime with Ed25519 signing bridge |
| **Mesh Reactivity** | Bidirectional GossipSub binding | Automatically syncs `<state>` across peer nodes over `#topics` |
| **Cloud Dependency** | **0% Zero-Cloud Required** | Works 100% offline, on local Wi-Fi mesh, or across air-gapped nodes |

---

### 4. 3D Mixnet Topology & Kademlia $\alpha=3$ DHT Routing
> *Interactive 3D Fibonacci sphere topology mapping live planetary mixnet nodes with 256-bit XOR metric routing and RFC 5389 STUN reflexive WAN hole punching.*

<div align="center">

![Highlight 4: 3D Globe & DHT](docs/assets/videos/highlight4_globe.gif)

<p>
  <a href="https://zothnet.nullai.tech/assets/videos/highlight4_globe.mp4"><b>▶ Watch 60fps MP4 (With Mastered Procedural Audio)</b></a> &nbsp;•&nbsp; 
  <a href="https://zothnet.nullai.tech/assets/videos/highlight4_globe.mp4" download><b>📥 Download Video (709 KB)</b></a> &nbsp;•&nbsp;
  <a href="https://zothnet.nullai.tech"><b>🌐 Launch Interactive 3D Globe</b></a>
</p>

</div>

| Subsystem | Architecture | Metric |
|---|---|---|
| **DHT Table** | 256 XOR Buckets ($k=20$) | $O(\log n)$ lookup convergence via parallel $\alpha=3$ queries |
| **NAT Traversal** | RFC 5389 STUN + NAT-PMP / UPnP | Reflexive WAN IP/port discovery on port `42069` (UDP) |
| **Mixnet Arcs** | Cobe 5KB WebGL Fibonacci Sphere | Real-time intercontinental Sphinx flight-path visualizer |
| **Local Discovery** | UDP Broadcast Beacon | Sub-100ms peer discovery across local LAN & mobile hotspots |

---

### 5. ZothNet CLI Terminal Monitor & Braille Radar Telemetry
> *60fps Unicode U+2800 2x4 sub-pixel Braille radar telemetry monitor with real-time DAG transaction stream and TrueColor terminal styling.*

<div align="center">

![Highlight 5: CLI Monitor](docs/assets/videos/highlight5_tui.gif)

<p>
  <a href="https://zothnet.nullai.tech/assets/videos/highlight5_tui.mp4"><b>▶ Watch 60fps MP4 (With Mastered Procedural Audio)</b></a> &nbsp;•&nbsp; 
  <a href="https://zothnet.nullai.tech/assets/videos/highlight5_tui.mp4" download><b>📥 Download Video (358 KB)</b></a>
</p>

</div>

| Command | Output Interface | Primary Feature |
|---|---|---|
| `zothnet monitor` | 60fps Braille Radar TUI | Live telemetry, peer table, WireGuard MTU status, and DAG height |
| `zothnet status` | Unicode Rounded Box Card | Fast reflexive WAN check, connected peers, and routed packet bytes |
| `zothnet apps compile` | Native ZML Compiler CLI | Compiles `.zml` markup into standalone zero-dependency HTML |
| `zothnet id --json` | Cryptographic Passport | Ed25519 and Curve25519 identity export in standard JSON |

---

## 🏛️ System Architecture Blueprint

<div align="center">

![ZothNet Architecture Blueprint](docs/assets/images/zothnet_architecture_blueprint.svg)

</div>

```mermaid
flowchart TD
    subgraph Layer1["📱 Layer 1: Client & Application Runtime"]
        CLI["ZothOS CLI / TUI<br/><code>zothnet run / id / monitor</code>"]
        DASH["Embedded Web Dashboard<br/><code>http://127.0.0.1:9900</code>"]
        APK["Android Native APK<br/>Foreground Service + WakeLock"]
        ZML["ZML Sovereign Apps<br/><code>zoth://welcome, storefront, pub...</code>"]
    end

    subgraph Layer2["⚙️ Layer 2: Protocol Services"]
        ZNS["🏷️ ZNS Sovereign Names<br/><code>.zoth</code> Domain Registrar"]
        VAELOR["◈ Vaelor L1 DAG<br/>Feeless Account Lattice (<18ms)"]
        CAS["💾 CAS Swarm Engine<br/>1,200B Chunks · Merkle CIDs · Parallel (c=6)"]
        AUTH["🔑 Ambient Device Auth<br/>Ed25519 Zero-Password Passport"]
    end

    subgraph Layer3["🧅 Layer 3: Onion Transport & Overlay"]
        SPHINX["Sphinx Mixnet Onion Routing<br/>3 Hops · ChaCha20-Poly1305 · Anti-Replay"]
        MTU["Fixed 1,280-Byte MTU Wire Framing<br/>Zero Packet-Length DPI Leakage"]
        GOSSIP["GossipSub Pub/Sub Mesh ($D=6$)<br/>#general, #dev, #trade, #names, #blocks"]
        ZASF["ZASF Store-and-Forward Mailbox<br/>Bounded Ring Buffer (500) · 24h TTL"]
    end

    subgraph Layer4["📡 Layer 4: Physical & NAT Discovery"]
        LAN["Local LAN & Hotspot UDP Beacons<br/>Port 42069 · Sub-100ms Handshake"]
        DHT["Kademlia DHT (256 Buckets, k=20)<br/>Alpha=3 Parallel Iterative Lookups"]
        STUN["RFC 5389 STUN Traversal<br/>Reflexive WAN Discovery (Auto Hole-Punch)"]
    end

    Layer1 --> Layer2
    Layer2 --> Layer3
    Layer3 --> Layer4
```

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

## 🚀 Pre-Compiled Universal Native Binaries

Static, zero-dependency release binaries with SHA-256 verification digests hosted at [`zothnet.nullai.tech/downloads/`](https://zothnet.nullai.tech/#downloads):

| Platform / Target | Binary Package | Size | SHA-256 Digest |
|---|---|---|---|
| **Linux (x86_64)** | [`zothnet-linux-amd64`](https://zothnet.nullai.tech/downloads/zothnet-linux-amd64) | 8.1 MB | `d51519302d2e6219f7f4daa96a09c605824c5a29fe59ba06d6f2cd98d8288825` |
| **Linux (ARM64 / RPi)** | [`zothnet-linux-arm64`](https://zothnet.nullai.tech/downloads/zothnet-linux-arm64) | 7.6 MB | `b16a5691274ddf4799f7c0bf6657616d9eec6dd701816f55e5976dc9226bd2ae` |
| **Windows (x64)** | [`zothnet-windows-amd64.exe`](https://zothnet.nullai.tech/downloads/zothnet-windows-amd64.exe) | 8.3 MB | `364bec8beceee49e21cc50d1a4cf405874ec41e71fcab64d9e09a73417ec7814` |
| **macOS (Apple Silicon)** | [`zothnet-darwin-arm64`](https://zothnet.nullai.tech/downloads/zothnet-darwin-arm64) | 7.7 MB | `be797cf5e5d1df6757b2ce980815e61f9e387c781a812c34299936886c7cbd84` |
| **macOS (Intel x86_64)** | [`zothnet-darwin-amd64`](https://zothnet.nullai.tech/downloads/zothnet-darwin-amd64) | 8.3 MB | `a9e961934a8881391540bc955ca816d7c1d5acd4a7e1960c4a9c54a57927ea5d` |
| **Android (APK Signed)** | [`zothnet-arm64.apk`](https://zothnet.nullai.tech/downloads/zothnet-arm64.apk) | 9.0 MB | `4600915e5837a6cf504401dbc158d02f5fd0d02d33e9de7097c9ed264332e69c` |

### ⚡ 1-Liner Automated Installers

```bash
# Linux & macOS (Auto-detects architecture amd64 vs arm64)
curl -fsSL https://zothnet.nullai.tech/install.sh | bash

# Windows PowerShell
irm https://zothnet.nullai.tech/install.ps1 | iex
```

---

## 💻 CLI Command Reference

```bash
# 1. Start the live darknet mesh daemon
zothnet run --alias "Laptop-Primary" --port 42069

# 2. Launch 60fps Braille radar telemetry monitor
zothnet monitor

# 3. Inspect cryptographic identity (human-readable or JSON)
zothnet id
zothnet id --json

# 4. Check reflexive WAN IP and connected peers
zothnet status

# 5. Compile a ZML app into standalone zero-cloud HTML
zothnet apps compile app.zml -o app.html

# 6. Query feeless Vaelor L1 DAG balance
zothnet ledger balance
```

---

## ☕ 100% Free & Open-Access Guarantee

Every tool, APK, binary, download, and feature across ZothNet is **100% free, unlocked, and open-access by default**. 
Zero paywalls, zero license keys, zero artificial tier restrictions.

If you value sovereign open-source engineering and want to support continued development:
- ☕ **Buy Us a Coffee (Stripe)**: [buy.stripe.com/3cIfZg27PdKo2D64Ocfw40X](https://buy.stripe.com/3cIfZg27PdKo2D64Ocfw40X)
- 🪙 **Solana Tip Address**: `GG2eQbVh8ut1BK6j1A2tz7pSySdLpD38BgyEhGcxdXoK` (`solana:GG2eQbVh8ut1BK6j1A2tz7pSySdLpD38BgyEhGcxdXoK`)

---

## 📜 Attribution

- **Engineered by**: 1nc0gn30 ([@1nc0gn30](https://github.com/1nc0gn30)) • NullAI Platform
- **Repository**: [github.com/1nc0gn30/zothnet](https://github.com/1nc0gn30/zothnet)
- **Web Hub**: [https://zothnet.nullai.tech](https://zothnet.nullai.tech)
- **ZML Specification**: [https://zothnet.nullai.tech/zml/](https://zothnet.nullai.tech/zml/)

## Sovereign Surfaces

_Machine-generated surface inventory (docs/tools/layerD_probe.py). Do not hand-edit; re-run the probe instead.

**What it does.** ZothNet (Sovereign Darknet Mesh) — Autonomous, Zero-DNS, Cryptographically Sovereign P2P Mesh with Sphinx 1,280B Onion Routing & Feeless Vaelor L1 DAG

**Category.** Swarm & Core  ·  **Version.** 1.2.0  ·  **Execution type.** `local_cli`

**Architecture & port.** Canonical source: `~/NullAITech/zothnet`. Assigned `localPort` **9900** (`http://127.0.0.1:9900`).

**ZothOS CLI usage.**

```bash
zothnet --help     # exit 0
zothnet --json     # exit 0
```

**Zoth Studio route.** https://zoth.nullai.tech/tools/zothnet

_Verified 2026-11-15 across the three install surfaces (`/usr/local/bin`, `~/.local/bin`, `zoth-os/config/includes.chroot/usr/local/bin`)._
