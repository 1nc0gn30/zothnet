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
  --alias <name>      Custom node nickname (e.g. "Neal-Laptop", "Pixel-7")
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

- **Engineered by**: Neal Frazier Tech ([@1nc0gn30](https://github.com/1nc0gn30)) • NullAI Platform
- **Repository**: `https://github.com/1nc0gn30/zothnet`
- **100% Free & Open-Access**: Zero paywalls, zero license locks.
- **Support the Project**:
  - ☕ **Buy Us a Coffee (Stripe)**: [buy.stripe.com/3cIfZg27PdKo2D64Ocfw40X](https://buy.stripe.com/3cIfZg27PdKo2D64Ocfw40X)
  - 🪙 **Solana Tip Address**: `GG2eQbVh8ut1BK6j1A2tz7pSySdLpD38BgyEhGcxdXoK`
