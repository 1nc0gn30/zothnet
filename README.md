# ZothNet (Sovereign Darknet Mesh)

> **ZothNet** is an autonomous, zero-DNS, cryptographically sovereign darknet overlay mesh engineered for off-grid resilient peer-to-peer networking across laptops, phones, and mobile hotspots. Inspired by **ZothOS** and **Zoth Studio** by **NullAI Tech**.

```
  ███████╗ ██████╗ ████████╗██╗  ██╗███╗   ██╗███████╗████████╗
  ╚══███╔╝██╔═══██╗╚══██╔══╝██║  ██║████╗  ██║██╔════╝╚══██╔══╝
    ███╔╝ ██║   ██║   ██║   ███████║██╔██╗ ██║█████╗     ██║   
   ███╔╝  ██║   ██║   ██║   ██╔══██║██║╚██╗██║██╔══╝     ██║   
  ███████╗╚██████╔╝   ██║   ██║  ██║██║ ╚████║███████╗   ██║   
  ╚══════╝ ╚═════╝    ╚═╝   ╚═╝  ╚═╝╚═╝  ╚═══╝╚══════╝   ╚═╝   
    Sovereign Darknet Mesh • Zero-DNS • Sphinx Mixnet • v0.1.0-alpha
```

---

## Core Pillars & Bulletproof Architecture

1. **Zero-DNS / Cryptographic Addressing**:
   - Every node is identified by its **X25519 & Ed25519 public key**: `zoth:<hex-box-pub>`.
   - No ICANN, no domain names, no centralized directory authorities. Addresses are mathematical truths.

2. **Sphinx Onion Multi-Hop Routing**:
   - Packets route hop-by-hop through intermediate mesh nodes (`Node A -> Relay Node B -> Node C`).
   - Every relay peels exactly one cryptographic layer, forwards the blinded frame, and has zero visibility into the origin, final destination, or message content.

3. **Constant-Size Padded Frames (Anti-DPI / Traffic Analysis)**:
   - All wire packets are padded to **fixed 1,280 bytes** (matching the IPv6 minimum MTU).
   - Packet sniffers, ISPs, and eavesdroppers see identical size payloads, completely eliminating packet-length metadata leakage.

4. **Zero-Configuration LAN & Hotspot Discovery**:
   - Automatically broadcasts encrypted discovery beacons on UDP port `42069`.
   - Your laptop and phones discover each other and perform Diffie-Hellman key agreement in **under 100 milliseconds** over Wi-Fi or mobile hotspot.

5. **Cross-Compiled Static Binaries (Zero Dependencies)**:
   - Single static binaries for **Linux x86_64** (laptops/servers) and **Android ARM64** (Termux / ZothTermux on modern phones).

---

## Pre-Compiled Binaries

All binaries are located in `./bin/`:

| Target | Binary Path | Purpose |
| :--- | :--- | :--- |
| **Host (Native)** | `bin/zothnet` | Runs directly on your Linux host |
| **Laptop / PC** | `bin/zothnet-linux-amd64` | Linux x86_64 static binary |
| **Android Phones (ARM64)** | `bin/zothnet-android-arm64` | Android phones (Pixel, Galaxy, OnePlus via Termux) |
| **Legacy Phones (ARMv7)** | `bin/zothnet-android-armv7` | Older 32-bit ARM Android devices |

---

## Quickstart

### 1. Launch on Your Laptop

```bash
cd ~/NullAITech/zothnet
./bin/zothnet run --alias "Laptop-Commander"
```

This will:
- Generate your node keys at `~/.zothnet/identity.json` (if not already created).
- Bind the mesh socket to UDP port `42069`.
- Start the embedded mobile-friendly dashboard on `http://0.0.0.0:9900`.

To view your cryptographic node identity at any time:
```bash
./bin/zothnet id
```

---

### 2. Connect Your Phone(s)

You have two simple ways to connect your phone:

#### Method A: Native Node via Termux / ZothTermux (Recommended)
1. Transfer the ARM64 binary to your phone:
   - You can copy `bin/zothnet-android-arm64` via USB cable, or serve it on your laptop:
     ```bash
     cd ~/NullAITech/zothnet/bin && python3 -m http.server 8000
     ```
   - In Termux on your phone, download and run it:
     ```bash
     curl -O http://<LAPTOP-LOCAL-IP>:8000/zothnet-android-arm64
     chmod +x zothnet-android-arm64
     ./zothnet-android-arm64 --alias "Phone-Alpha"
     ```
2. **Instant Auto-Mesh**: As long as the phone and laptop are on the same Wi-Fi or mobile hotspot, they discover and link automatically!

#### Method B: Zero-Install Mobile Browser Dashboard
If you don't have Termux on a particular phone:
1. Connect the phone to the same Wi-Fi network (or your phone's personal hotspot).
2. Open your phone's browser (Chrome, Safari, Firefox) and navigate to:
   ```
   http://<LAPTOP-LOCAL-IP>:9900
   ```
3. You get the full dark-glassmorphic terminal with live peer graphs, packet counters, and end-to-end encrypted messaging!

---

## CLI Options

```bash
zothnet [command] [options]

Commands:
  run [options]       Start the ZothNet mesh node daemon (default)
  id                  Display this node's cryptographic keys and address
  version             Print version information
  help                Show help

Options:
  --port <port>       UDP port for mesh listening and beacons (default: 42069)
  --web <addr>        Mobile web dashboard address (default: 0.0.0.0:9900)
  --alias <name>      Custom node nickname (e.g. "Laptop-Main", "Pixel-7")
  --key <path>        Custom identity file path (default: ~/.zothnet/identity.json)
  --connect <ip:port> Manual remote peer endpoint to probe
```

---

## Building from Source

```bash
# Build native binary
make build

# Cross-compile for laptop and mobile phones
make cross-compile

# Run unit tests
make test
```

---

## Attribution & Support

- **Engineered by**: NullAI Platform ([@1nc0gn30](https://github.com/1nc0gn30))
- **Repository**: `https://github.com/1nc0gn30/zothnet`
- **100% Free & Open-Access**: Zero paywalls, zero license locks.
- **Support the Project**:
  - ☕ **Buy Us a Coffee (Stripe)**: [buy.stripe.com/3cIfZg27PdKo2D64Ocfw40X](https://buy.stripe.com/3cIfZg27PdKo2D64Ocfw40X)
  - 🪙 **Solana Tip Address**: `GG2eQbVh8ut1BK6j1A2tz7pSySdLpD38BgyEhGcxdXoK`

---

## 🏛️ ZothOS v3.4, Zoth Studio v2 & Obsidian Second Brain Ecosystem

```mermaid
flowchart LR
    subgraph ZothOS["🐧 ZothOS v3.4 CLI & Braille TUI"]
        CLI["zothnet --help / --json"]
        TUI["zothnet-tui<br/>Unicode U+2800 2x4 Braille"]
    end

    subgraph Workstation["⚡ Sovereign Workstation"]
        WEB["https://zoth.nullai.tech<br/>REST API & /health"]
    end

    subgraph Studio["🌌 Zoth Studio v2 & ZothOS-Lite"]
        GODMODE["http://127.0.0.1:3000<br/>God-Mode Workstation"]
        LITE["http://127.0.0.1:8145<br/>ZothOS-Lite Web Desktop"]
    end

    subgraph SecondBrain["💎 Obsidian Second Brain & STDP"]
        TRACKER["http://127.0.0.1:8151<br/>Zoth Obsidian Tracker"]
        NEURO["http://127.0.0.1:8094<br/>Neuro-Memory STDP Cortex"]
        NOTE["00 Home.md"]
    end

    CLI --> WEB
    TUI --> WEB
    WEB <--> GODMODE
    WEB <--> LITE
    WEB --> TRACKER
    TRACKER <--> NOTE
    NOTE <--> NEURO
```

### Cross-Surface Integration Matrix

| Surface | Endpoint / Binary | Capabilities |
| :--- | :--- | :--- |
| **Standalone Workstation** | `https://zoth.nullai.tech` | 100% Free & Open-Access Web Deck, live `/health` & REST telemetry |
| **Zoth Studio v2 Route** | `http://127.0.0.1:3000` | Interactive God-Mode component inside Zoth Studio (`https://zoth.nullai.tech`) |
| **ZothOS v3.4 CLI & TUI** | `zothnet` / `zothnet-tui` | Global binary in `/usr/local/bin/` with Unicode `U+2800` Braille TUI & `--json` output |
| **ZothOS-Lite Web Desktop** | `http://127.0.0.1:8145` | Browser-native KDE-style window manager & terminal launcher |
| **Zoth Obsidian Tracker** | `http://127.0.0.1:8151` | Interactive Obsidian Second Brain vault explorer (`~/Documents/Obsidian Vault/00 Home.md`) |
| **Neuro-Memory STDP Cortex** | `http://127.0.0.1:8094` | 3-Factor STDP synaptic memory daemon & 21-tool MCP server |

```bash
# Inspect CLI & Unicode U+2800 Braille TUI on ZothOS v3.4
zothnet --help
zothnet-tui --status
zothnet-tui --json

# Verify Second Brain Vault & 12-Step Verification Gallery on :8151
zoth-obsidian-tracker --verify
```

