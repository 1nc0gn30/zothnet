<div align="center">

![ZothNet Hero Banner](docs/assets/images/zothnet_hero_banner.svg)

# ZothNet v1.3.0 — Sovereign Darknet Overlay Mesh & Multi-Circuit Sphinx Mixnet

> **Zero-DNS, zero-cloud Go mesh daemon with 3-hop/5-hop Sphinx 1,280B onion routing, pinned entry guards, per-domain stream isolation, pluggable transports, adaptive cover-traffic chaff, RFC 1928 SOCKS5 onion proxy, feeless Vaelor L1 DAG, and 11 sandboxed ZothApps.**

[![Web Hub](https://img.shields.io/badge/Web%20Hub-zothnet.nullai.tech-00FFA3?style=for-the-badge&logo=google-chrome&logoColor=000)](https://zothnet.nullai.tech)
[![ZML Studio](https://img.shields.io/badge/ZML%20Studio-Live%20IDE-FFD700?style=for-the-badge&logo=visual-studio-code&logoColor=000)](https://zothnet.nullai.tech/zml/)
[![Release](https://img.shields.io/badge/Version-v1.3.0-B8860B?style=for-the-badge)](https://zothnet.nullai.tech/#downloads)
[![Multi-Platform](https://img.shields.io/badge/Binaries-Linux%20%7C%20Win%20%7C%20macOS%20%7C%20Android-7928CA?style=for-the-badge)](https://zothnet.nullai.tech/#downloads)
[![License: MIT](https://img.shields.io/badge/License-MIT-38BDF8?style=for-the-badge)](LICENSE)
[![Buy Us a Coffee](https://img.shields.io/badge/☕%20Support-Buy%20Us%20a%20Coffee-F59E0B?style=for-the-badge)](https://buy.stripe.com/3cIfZg27PdKo2D64Ocfw40X)

</div>

---

## System Architecture

ZothNet compiles into a single Go binary (`cmd/zothnet`) backed by twelve focused packages (`pkg/*`) with an embedded web workstation (`http://127.0.0.1:9900`), optional hardened Electron/Chromium shell (`cmd/zothnet-browser`, `electron/`), optional loopback RFC 1928 SOCKS5 onion proxy (`--socks5`), and a stdio MCP JSON-RPC server (`zothnet mcp`).

<div align="center">

![ZothNet Architecture Blueprint](docs/assets/images/zothnet_architecture_blueprint.svg)

</div>

```mermaid
flowchart TD
    subgraph Client["Layer 1: Local Surfaces (Loopback Only)"]
        CLI["CLI & Braille TUI<br/>zothnet run | monitor | circuits | zns | ledger | cas"]
        WEB["Embedded Web Workstation<br/>127.0.0.1:9900 (CSRF Gate + Dynamic Shield CSP)"]
        SOCKS["RFC 1928 SOCKS5 Proxy<br/>--socks5 127.0.0.1:19281 (DNS-Leak Guard)"]
        MCP["MCP JSON-RPC Stdio Server<br/>15 Agent Tools (zothnet mcp)"]
    end

    subgraph Onion["Layer 2: Multi-Circuit Sphinx Mixnet (pkg/onion)"]
        CKT["CircuitManager<br/>3-Hop / 5-Hop / Direct · Pinned Entry Guard (60d)"]
        ISO["Per-Domain Stream Isolation<br/>Dedicated Circuit + Ephemeral X25519 per Host"]
        PT["Pluggable Transports<br/>ChaCha-OBFS4 · TLS 1.3 Mimic · QUIC-Noise · Direct UDP"]
        CHAFF["Cover-Traffic Chaff Shaper<br/>1,280B Dummy Cells (Off / Low / Stealth / Max)"]
    end

    subgraph Services["Layer 3: Sovereign Protocol Services"]
        APPS["11 Sandboxed ZothApps & ZML Compiler<br/>pkg/apps (Standard / Safer / Safest 0-JS)"]
        ZNS["ZNS .zoth Name Registry<br/>Ed25519 Signed Records + #names GossipSub"]
        DAG["Vaelor L1 Account-Lattice DAG<br/>Feeless $0.00 Async Settlement (pkg/ledger)"]
        CAS["CAS Merkle BlockStore & Swarm<br/>1,200B Chunks · Parallel Scheduler c=6 (pkg/storage)"]
    end

    subgraph Transport["Layer 4: Mesh Overlay & NAT Traversal"]
        MESH["1,280B Constant-MTU UDP Mesh<br/>GossipSub D=6 · ZASF 1,024-Slot Ring Buffer"]
        DHT["Kademlia DHT (256 Buckets, k=20, alpha=3)<br/>RFC 5389 STUN + LAN UDP :42069 Beacons"]
    end

    Client --> Onion
    Client --> Services
    Onion --> Transport
    Services --> Transport
```

---

## Multi-Circuit Sphinx Mixnet (`pkg/onion`)

| Mechanism | Implementation | Concrete Invariant |
|---|---|---|
| **Packet Framing** | `pkg/onion/packet.go` (`PacketSize = 1280`) | Every UDP wire frame is padded with `crypto/rand` bytes to exactly **1,280 bytes** (IPv6 minimum MTU), eliminating packet-size side channels. |
| **Layered AEAD** | X25519 ECDH + ChaCha20-Poly1305 | Per-hop ephemeral keypair with domain-separated SHA-256 subkeys (`ZOTH_ONION_HDR_V1:` and `ZOTH_ONION_PAY_V1:`) so header and payload never reuse a `(key, nonce)` pair. |
| **Hop Topologies** | `standard-3hop` · `paranoid-5hop` · `lan-direct` | Switchable live via `/api/circuits/config`, dashboard command panel, CLI (`zothnet circuits config --hops 5hop`), or MCP. Each circuit runs real Sphinx wrap/peel timing (`sphinx_wrap_us`, `sphinx_peel_us`). |
| **Pinned Entry Guard** | `~/.zothnet/pinned_guard.json` | Persists the Entry Guard for **60 days** across restarts and across **New Identity** rotations to prevent guard-discovery / Sybil correlation. |
| **Per-Domain Stream Isolation** | `CircuitManager.IsolateDomain(host)` | Assigns each destination hostname / `.zoth` domain its own circuit with independent Mix/Exit relays and fresh ephemeral X25519 keys. |
| **Atomic New Identity** | `POST /api/circuits/new-identity` | Tears down active circuits, scrubs all per-domain isolation mappings, rotates ephemeral session X25519 keys, increments `identity_epoch`, and rebuilds a fresh primary circuit while keeping the pinned Entry Guard. |
| **Adaptive Cover-Traffic Chaff** | `CircuitManager.chaffLoop()` | Emits genuine 1,280B padded dummy cells wrapped in the active pluggable transport: `off` (0/min), `low` (6/min Poisson), `stealth` (30/min Poisson, default), `max` (120/min constant 500ms). |
| **Security Shield** | `standard` · `safer` · `safest` (0-JS) | Enforced at both HTTP and DOM layers: `/apps/` responses dynamically adjust `Content-Security-Policy` (`script-src 'none'; object-src 'none'; media-src 'none'` in `safest`) and the dashboard strips `allow-scripts` from ZothApp `<iframe>` sandboxes. |
| **Inbound Guard** | `pkg/onion/guard.go` | Per-IP token-bucket flood limiter (60 pkt/s default, 60s ban backoff) + 5-minute SHA-256 frame anti-replay cache. |

### Pluggable Transports (`WrapTransportFrame` / `UnwrapTransportFrame`)

All obfuscated profiles strip the plaintext `ZOTH` (`0x5A 0x4F 0x54 0x48`) magic bytes before touching the wire (verified by `VerifyNoMagicLeak`):

| Profile | Wire Format | Overhead | Purpose |
|---|---|---|---|
| `chacha-obfs4` *(default)* | `[4B random salt][12B nonce][AEAD(1280B pkt, aad=salt)]` | +32 B (1,312 B) | Uniform random wire entropy with zero magic bytes or protocol markers. |
| `tls-1.3-mimic` | `[0x17 0x03 0x03][uint16 len][12B nonce][AEAD(1280B pkt, aad=hdr)]` | +33 B (1,313 B) | RFC 8446 TLS 1.3 Application Data record lookalike framing. |
| `quic-noise` | `[0x43][8B CID][4B pktNum][12B nonce][AEAD(1280B pkt, aad=hdr)]` | +41 B (1,321 B) | RFC 9000 QUIC v1 short-header UDP framing. |
| `direct-udp` | Raw 1,280B Sphinx frame | +0 B (1,280 B) | Low-overhead local LAN / ad-hoc mesh transport. |

---

## Local RFC 1928 SOCKS5 Onion Proxy (`pkg/onion/socks5.go`)

Start the optional loopback proxy alongside the daemon:

```bash
zothnet run --port 42069 --web 127.0.0.1:9900 --socks5 127.0.0.1:19281
```

Test sovereign `.zoth` resolution without touching OS DNS:

```bash
curl --socks5-hostname 127.0.0.1:19281 http://portal.zoth/api/status
```

Proxy invariants:
- **Loopback-only bind guard**: `NewSOCKS5Proxy` rejects non-loopback addresses (`0.0.0.0`, LAN IPs).
- **Zero-OS-DNS `.zoth` resolution**: Trailing FQDN dots (`vault.zoth.`) are stripped before matching; registered `.zoth` names route through the local ZNS gateway (`ZothGatewayAddr`), and unregistered `.zoth` names return RFC 1928 `0x04 Host Unreachable` immediately without ever falling back to OS DNS.
- **DNS-leak guard**: Blocks ports `53` (DNS), `5353` (mDNS), `853` (DoT), and `.local` / `.lan` / `.home.arpa` suffixes with `0x02 Connection Not Allowed` and increments `blocked_dns_leaks`.
- **Per-domain circuit isolation**: Every SOCKS5 `CONNECT` binds a dedicated circuit via `CircuitManager.IsolateDomain(targetHost)`.
- **Active tunnel teardown**: `SOCKS5Proxy.Stop()` tracks and closes active client and upstream sockets so shutdown never hangs on long-lived streams.

---

## Core Protocol Subsystems

| Package | Subsystem | Concrete Parameters |
|---|---|---|
| `pkg/identity` | Cryptographic Passport & OpSec Cloaking | Ed25519 (signing) + X25519 (encryption) persisted with `0600` perms at `~/.zothnet/identity.json`. Strips hardware/OS keywords (`pixel`, `laptop`, `macbook`, etc.) into randomized stealth aliases. |
| `pkg/mesh` | GossipSub + ZASF Store-and-Forward | Bounded degree `D=6` topic forwarding with Ed25519 signature verification; preallocated `1,024`-slot ZASF ring buffer (`1.34 MB`) with Kirsch-Mitzenmacher Bloom deduplication, 24h TTL, and baseband pacing (`16` burst / `8ms`). |
| `pkg/discovery` | Kademlia DHT + STUN + LAN Beacons | 256-bit XOR routing table (`k=20`, parallel iterative lookup `alpha=3`), RFC 5389 STUN reflexive WAN detection (`stun.cloudflare.com:3478`, `stun.l.google.com:19302`), and UDP `:42069` LAN broadcast beacons. |
| `pkg/ledger` | Vaelor L1 Account-Lattice DAG | Per-account asynchronous hash chain (`GENESIS`, `SEND`, `RECEIVE`, `FAUCET`) signed with Ed25519; strict balance conservation ($\Delta B_{\text{send}} + \Delta B_{\text{recv}} = 0$), `$0.00` fees, instant local frontier finality. |
| `pkg/storage` | Content-Addressed BlockStore & Swarm | `1,200B` max blocks (`zoth:blk:<sha256>`), Merkle manifests (`zoth:cid:<sha256>`), strict 64-hex CID validation preventing path traversal, and parallel swarm fetch scheduler (`c=6`, 3 retries, SHA-256 verification per chunk). |
| `pkg/names` | ZNS Sovereign Name Service | Ed25519-signed `.zoth` records gossiped over `#names` with 14 immutable genesis routes (`portal.zoth`, `store.zoth`, `drive.zoth`, `radio.zoth`, `chat.zoth`, `wallet.zoth`, `board.zoth`, `notes.zoth`, `academy.zoth`, `dht.zoth`, `search.zoth`, `studio.zoth`, `keys.zoth`, `names.zoth`). |
| `pkg/apps` | Sandboxed ZothApps & ZML Compiler | 11 built-in apps served under `/apps/<slug>/` with `filepath.Abs` containment checks, `X-Content-Type-Options: nosniff`, `Referrer-Policy: no-referrer`, and Security Shield CSP. Native Go ZML compiler (`pkg/apps/zml.go`). |
| `pkg/auth` | Ambient Device Auth | Challenge/response (`ZOTHNET_AUTH_V1`) signed with the node's Ed25519 key (5-minute validity window, 60s future-skew bound). |
| `pkg/web` | Embedded Workstation & Control Plane | Default loopback bind `127.0.0.1:9900`, `ReadHeaderTimeout: 10s`, CSRF origin gate rejecting cross-origin writes (`403`), loopback-only CORS reflection, `1 MiB` JSON body cap, `RemoteAddr`-based IP rate limiter (`60 req/s`, `120` burst), zero inline `onclick` handlers. |

---

## Built-in Sovereign ZothApps (11)

Every node automatically seeds 11 sandboxed applications accessible via `zoth://<slug>` or `http://127.0.0.1:9900/apps/<slug>/`:

| Slug | Application | Backing Packages |
|---|---|---|
| `welcome` | **ZothNet Sovereign Portal** | `pkg/mesh`, `pkg/discovery`, ZothSDK `postMessage` bridge |
| `ghost-notes` | **Ghost Notes Vault** | Amnesic local scratchpad with instant wipe |
| `mesh-board` | **Mesh Bulletin Board** | GossipSub `#general`, `#dev`, `#trade` + Ed25519 signatures |
| `storefront` | **Sovereign Storefront** | Ambient device auth + Vaelor DAG / Stripe coffee rail |
| `zoth-drive` | **ZothDrive Vault** | `pkg/storage` 1,200B CAS chunked vault & Merkle swarm |
| `zoth-radio` | **ZothRadio Darknet Synth** | Generative WebAudio synthesizer & visualizer |
| `zoth-chat` | **ZothChat E2EE Messenger** | `pkg/onion` multi-hop Sphinx messaging + burn timers |
| `zoth-wallet` | **ZothWallet & DAG Explorer** | `pkg/ledger` Vaelor account-lattice explorer |
| `names` | **ZNS Sovereign Name Service** | `pkg/names` `.zoth` domain registrar & directory |
| `zoth-vault` | **ZothVault Sovereign Vault** | Client-side WebCrypto AES-256-GCM / PBKDF2 vault |
| `zoth-pub` | **ZothPub Sovereign Press** | Ed25519-signed Markdown publishing + CAS seeding |

---

## CLI Command Reference

```bash
# Start mesh daemon on loopback dashboard + optional SOCKS5 onion proxy
zothnet run --port 42069 --web 127.0.0.1:9900 --socks5 127.0.0.1:19281

# Real-time Braille telemetry TUI monitor
zothnet monitor

# Cryptographic identity and live/offline node status
zothnet id [--json]
zothnet status [--json]
zothnet peers [--json]

# Multi-circuit onion mixnet controls
zothnet circuits status
zothnet circuits new-identity
zothnet circuits isolate vault.zoth
zothnet circuits config --hops 5hop --shield safest --transport tls-1.3-mimic --chaff max

# Onion messaging & GossipSub broadcasts
zothnet send <zoth:pubkey_or_#topic> "Encrypted payload"
zothnet broadcast "Announcement to #general"

# ZML applications
zothnet apps list
zothnet apps compile app.zml app.html
zothnet apps save my-app --zml app.zml --name "My App"

# ZNS domains, Vaelor L1 DAG, and CAS Swarm
zothnet zns lookup portal.zoth
zothnet zns register mynode.zoth zoth://welcome
zothnet ledger balance
zothnet ledger faucet 50
zothnet ledger transfer <vlr_addr> 10 "settlement memo"
zothnet cas stats
zothnet cas put whitepaper.pdf
zothnet cas get <cid> output.bin

# Model Context Protocol stdio server (15 JSON-RPC tools)
zothnet mcp
```

### Loopback HTTP Control Plane (`http://127.0.0.1:9900`)

| Endpoint | Method | Description |
|---|---|---|
| `/api/status`, `/api/peers` | `GET` | Node identity, STUN endpoint, peer table, atomic traffic counters |
| `/api/circuits` | `GET` | Full circuit snapshot: pinned guard, primary/isolated circuits, Sphinx wrap/peel µs, chaff & SOCKS5 stats |
| `/api/circuits/new-identity` | `POST` | Atomic identity rotation + session isolation scrub (guard preserved) |
| `/api/circuits/config` | `POST` | Update `hop_mode`, `security_shield`, `transport`, `chaff_level` |
| `/api/circuits/isolate` | `POST` | Bind or reuse an isolated Sphinx circuit for `{ "domain": "..." }` |
| `/api/send`, `/api/broadcast`, `/api/topics` | `GET`/`POST` | Onion direct messages and GossipSub topic pub/sub |
| `/api/names`, `/api/resolve` | `GET`/`POST` | ZNS `.zoth` registration and resolution |
| `/api/blocks/{put,get,manifest,stats,publish,swarm/fetch}` | `GET`/`POST` | Content-Addressed BlockStore and parallel swarm retrieval |
| `/api/ledger/{account,faucet,send,history,dag}` | `GET`/`POST` | Vaelor L1 account-lattice DAG operations |
| `/api/apps`, `/api/apps/save`, `/api/apps/delete`, `/apps/<slug>/` | `GET`/`POST` | ZothApp catalog, publishing, and sandboxed serving |
| `/api/auth/{challenge,sign,verify}`, `/api/identity/{rotate,set-alias}` | `POST` | Ambient Ed25519 auth and stealth alias rotation |
| `/api/events` | `GET` | Server-Sent Events (SSE) live incoming frame stream |

### MCP Stdio Tools (`zothnet mcp`)

Exposes 15 tools over JSON-RPC 2.0 stdio (`protocolVersion: "2024-11-05"`):
`zothnet_status`, `zothnet_peers`, `zothnet_send_message`, `zothnet_gossip_publish`, `zothnet_vaelor_balance`, `zothnet_vaelor_transfer`, `zothnet_vaelor_faucet`, `zothnet_zns_resolve`, `zothnet_zns_register`, `zothnet_cas_publish`, `zothnet_cas_fetch`, `zothnet_circuits`, `zothnet_new_identity`, `zothnet_isolate_domain`, `zothnet_circuit_config`.

---

## Build, Test & Verification

Requires **Go 1.26+** (standard library + `golang.org/x/crypto` and `golang.org/x/sys`).

```bash
# Static analysis, race-detector test suite, and host build
go vet ./...
go test -race -count=1 ./...
make build          # -> ./bin/zothnet
make desktop        # -> ./bin/zothnet-desktop
make cross-compile  # -> Linux amd64, Android arm64/armv7, Windows/macOS desktop

# Guardrail test suite (Go tests, CLI help, templates, delegation, loopback bind)
pytest -v tests/test_zothnet_guardrails.py

# Headless browser verification against an ephemeral instance
./bin/zothnet run --port 48440 --web 127.0.0.1:18440 --socks5 127.0.0.1:19440 &
ZOTHNET_URL=http://127.0.0.1:18440/ node scripts/verify_headless.mjs
```

---

## Security & Operational Scope

- **Control plane isolation**: The HTTP dashboard and SOCKS5 proxy bind loopback (`127.0.0.1`) by default. Cross-origin state-changing HTTP requests receive `403 Forbidden`; CORS reflects loopback origins only.
- **No plaintext magic leakage on obfuscated transports**: `chacha-obfs4`, `tls-1.3-mimic`, and `quic-noise` wrap the entire 1,280B Sphinx frame inside authenticated ChaCha20-Poly1305 ciphertext.
- **Mesh vs. clearnet egress**: `.zoth` traffic resolves strictly via local ZNS + mesh gateway with zero OS DNS fallback. Non-`.zoth` clearnet TCP connections through the local SOCKS5 proxy track per-domain circuit isolation and block DNS leaks (`53`/`5353`/`853`/`.local`/`.lan`/`.home.arpa`), while exiting over the host TCP stack unless routed through a dedicated external exit relay.
- **Synthetic fallback relays**: When a node has fewer than 3 or 5 live UDP mesh peers connected, `CircuitManager` supplements the circuit graph with local verification relays so Sphinx 1,280B wrap/peel timing and circuit isolation remain testable offline; once live peers connect via UDP `:42069` or DHT, live peers are prioritized by score.

---

## Motion Highlights

Inline previews and 60fps MP4 clips with procedural audio (−14 LUFS):

| Subsystem | Preview | Video Asset |
|---|---|---|
| **Sphinx Mixnet (1,280B Constant MTU)** | <img src="docs/assets/videos/highlight1_mixnet.gif" width="220" alt="Sphinx Mixnet" /> | [Watch MP4](https://zothnet.nullai.tech/assets/videos/highlight1_mixnet.mp4) |
| **Vaelor L1 Account-Lattice DAG** | <img src="docs/assets/videos/highlight2_dag.gif" width="220" alt="Vaelor DAG" /> | [Watch MP4](https://zothnet.nullai.tech/assets/videos/highlight2_dag.mp4) |
| **ZML Declarative App Runtime** | <img src="docs/assets/videos/highlight3_zml.gif" width="220" alt="ZML Engine" /> | [Watch MP4](https://zothnet.nullai.tech/assets/videos/highlight3_zml.mp4) |
| **3D Mixnet Topology & Kademlia DHT** | <img src="docs/assets/videos/highlight4_globe.gif" width="220" alt="3D Globe and DHT" /> | [Watch MP4](https://zothnet.nullai.tech/assets/videos/highlight4_globe.mp4) |
| **CLI Braille Radar Monitor** | <img src="docs/assets/videos/highlight5_tui.gif" width="220" alt="CLI Monitor" /> | [Watch MP4](https://zothnet.nullai.tech/assets/videos/highlight5_tui.mp4) |

---

## Install & Downloads

One-line installers (hosted at [`zothnet.nullai.tech/#downloads`](https://zothnet.nullai.tech/#downloads) with `SHA256SUMS.txt`):

```bash
# Linux & macOS
curl -fsSL https://zothnet.nullai.tech/install.sh | bash

# Windows PowerShell
irm https://zothnet.nullai.tech/install.ps1 | iex
```

---

## Open-Access Guarantee & Support

Every binary, APK, CLI subcommand, MCP tool, and ZothApp in ZothNet is **100% free and unlocked by default** — zero paywalls, zero license keys, zero telemetry.

Optional support:
- ☕ **Buy Us a Coffee (Stripe)**: [buy.stripe.com/3cIfZg27PdKo2D64Ocfw40X](https://buy.stripe.com/3cIfZg27PdKo2D64Ocfw40X)
- 🪙 **Solana Tip Address**: `GG2eQbVh8ut1BK6j1A2tz7pSySdLpD38BgyEhGcxdXoK` (`solana:GG2eQbVh8ut1BK6j1A2tz7pSySdLpD38BgyEhGcxdXoK`)

---

## Attribution

- **Engineered by**: Neal Frazier Tech ([@1nc0gn30](https://github.com/1nc0gn30)) • [NullAI Platform](https://nullai.tech)
- **Repository**: [github.com/1nc0gn30/zothnet](https://github.com/1nc0gn30/zothnet)
- **Web Hub**: [https://zothnet.nullai.tech](https://zothnet.nullai.tech)
- **ZML IDE & Spec**: [https://zothnet.nullai.tech/zml/](https://zothnet.nullai.tech/zml/)

## Sovereign Surfaces

**What it does.** ZothNet — Zero-DNS P2P darknet mesh with 3-hop/5-hop Sphinx 1,280B multi-circuit onion routing, pinned entry guards, per-domain stream isolation, pluggable transports, adaptive cover-traffic chaff, RFC 1928 SOCKS5 onion proxy, feeless Vaelor L1 DAG, Kademlia DHT, CAS parallel swarm, and 11 sandboxed ZothApps.

**Category.** Swarm & Core · **Version.** 1.3.0 · **Execution type.** `local_cli`

**Architecture & ports.** Assigned loopback HTTP `localPort` **9900** (`http://127.0.0.1:9900`), UDP mesh `:42069`, optional loopback SOCKS5 (`--socks5 127.0.0.1:19281`).

**ZothOS CLI usage.**

```bash
zothnet --help     # exit 0
zothnet --json     # exit 0
zothnet circuits status
```

**Zoth Studio route.** https://zoth.nullai.tech/tools/zothnet
