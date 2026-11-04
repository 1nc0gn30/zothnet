---
title: "Ambient Device Authentication & Ed25519 Passport Protocol"
created: "2026-11-04T07:30:00Z"
updated: "2026-11-04T07:30:00Z"
category: "LLM-Wiki"
tags: [wiki, auth, ed25519, challenge-response, zero-password, passports, identity, zothnet, karpathy-wiki]
aliases: ["Ambient Device Auth", "Ed25519 Passport Spec", "Zero-Password Protocol"]
status: "CANONICAL"
confidence: 1.00
---

# 🛡️ Ambient Device Authentication & Ed25519 Passport Protocol

> [!ABSTRACT] Executive Summary
> **Ambient Device Authentication** is ZothNet's zero-password, zero-cloud identity verification protocol (`pkg/auth/auth.go`). Replacing centralized OAuth servers, email sign-in magic links, and vulnerable password databases, Ambient Auth uses hardware-anchored **Ed25519 digital signatures** to issue cryptographic session passports. Sandboxed browser applications (ZothChat, [[vaelor_l1_dag_ledger|ZothWallet]], ZML Storefronts) interact with the local node daemon across an asynchronous event bus, completing cryptographic challenge-response authentication in **under 5 milliseconds** without human friction.

---

## 🚫 Why Passwords & Centralized Identity Fail

Traditional web applications rely on fragmented, custodial identity systems:
- **Centralized OAuth (Google/Apple/GitHub):** Single points of failure subject to corporate de-platforming, surveillance, and tracking.
- **Passwords & Seed Phrases:** Vulnerable to phishing, credential stuffing, and catastrophic user memory failure.
- **Email Magic Links:** Dependent on centralized SMTP delivery and DNS MX records.

ZothNet resolves this by treating the **physical device as the cryptographic root of trust**:
1. Every node generates a sovereign cryptographic identity (`~/.zothnet/identity.json`) upon first initialization.
2. The node holds a 32-byte Ed25519 signing keypair (`SignPub` / `SignPriv`) and an X25519 key exchange keypair (`BoxPub` / `BoxPriv`).
3. Applications request authentication ambiently: the daemon signs ephemeral challenges locally, verifying device provenance without exposing private keys.

---

## 🔄 Protocol Flow & Challenge-Response Sequence

```mermaid
sequenceDiagram
    autonumber
    participant App as Decentralized App (Iframe)
    participant Shell as Parent Dashboard Shell
    participant Daemon as ZothNet Local Daemon (:9900)

    App->>Shell: postMessage({ type: "ZOTH_REQUEST_AUTH", appSlug: "zoth-wallet" })
    Shell->>Daemon: POST /api/auth/challenge { app_slug, domain }
    Note over Daemon: Generates 16-byte random nonce<br/>Sets UTC timestamp
    Daemon-->>Shell: 200 OK: Challenge JSON { nonce, app_slug, timestamp, domain }
    
    Shell->>Daemon: POST /api/auth/sign { challenge }
    Note over Daemon: Computes SHA-256 payload digest<br/>Signs with Node Ed25519 SignPriv
    Daemon-->>Shell: 200 OK: { device_pub, node_id, alias, signature }

    Shell->>Daemon: POST /api/auth/verify { device_pub, challenge, signature }
    Note over Daemon: Verifies freshness (5-min window)<br/>Verifies Ed25519 signature
    Daemon-->>Shell: 200 OK: { valid: true, status: "authenticated" }

    Shell->>App: postMessage({ type: "ZOTH_AUTH_SUCCESS", auth: { node_id, alias, ... } })
    Note over App: App derives vlr_<boxpub> address<br/>Unlocks UI & displays verified badge
```

---

## 🧬 Challenge Structure & Canonical Payload Preimage

### 1. Challenge Data Structure
```go
type Challenge struct {
    Nonce     string `json:"nonce"`     // 16 cryptographically random bytes (hex-encoded)
    AppSlug   string `json:"app_slug"`  // Registered app identifier (e.g., "zoth-wallet")
    Timestamp int64  `json:"timestamp"` // UTC Unix epoch timestamp in seconds
    Domain    string `json:"domain"`    // Execution domain or origin context
}
```

### 2. Canonical Preimage Formulation
To prevent signature ambiguity and cross-protocol replay attacks, the challenge is formatted into a strict prefix-bounded canonical string before hashing:
$$\text{Preimage} = \text{"ZOTHNET\_AUTH\_V1:"} \mathbin{\Vert} \text{Nonce} \mathbin{\Vert} \text{":"} \mathbin{\Vert} \text{AppSlug} \mathbin{\Vert} \text{":"} \mathbin{\Vert} \text{Timestamp} \mathbin{\Vert} \text{":"} \mathbin{\Vert} \text{Domain}$$

### 3. SHA-256 Payload Digest
The preimage is hashed with SHA-256 to produce the 32-byte signature payload:
$$\text{PayloadDigest} = \text{SHA-256}(\text{Preimage})$$

```go
func (c *Challenge) FormatPayload() []byte {
    raw := fmt.Sprintf("ZOTHNET_AUTH_V1:%s:%s:%d:%s", c.Nonce, c.AppSlug, c.Timestamp, c.Domain)
    sum := sha256.Sum256([]byte(raw))
    return sum[:]
}
```

---

## ✍️ Signing & Verification Algorithms

### Signing Phase (`auth.SignChallenge`)
The node daemon signs the 32-byte digest using its internal `ed25519.PrivateKey`:
$$\sigma = \text{Ed25519-Sign}(K_{\text{sign\_priv}}, \text{PayloadDigest})$$
- Returns 64-byte signature hex-encoded (128 hexadecimal characters).
- Private keys never cross the process boundary into the browser sandbox.

### Verification Phase (`auth.VerifyChallenge`)
When an application or remote peer verifies an authentication passport:

```go
func VerifyChallenge(deviceSignPubHex string, c *Challenge, sigHex string) (bool, error) {
    // Step 1: Clock skew & freshness validation (5-minute sliding window)
    now := time.Now().UTC().Unix()
    if now - c.Timestamp > 300 || c.Timestamp - now > 60 {
        return false, errors.New("challenge expired or clock skewed")
    }

    // Step 2: Decode 32-byte Ed25519 public key
    pubBytes, err := hex.DecodeString(deviceSignPubHex)
    if err != nil || len(pubBytes) != ed25519.PublicKeySize {
        return false, errors.New("invalid device public key")
    }

    // Step 3: Decode 64-byte signature
    sigBytes, err := hex.DecodeString(sigHex)
    if err != nil || len(sigBytes) != ed25519.SignatureSize {
        return false, errors.New("invalid signature length")
    }

    // Step 4: Verify Ed25519 mathematical assertion
    payload := c.FormatPayload()
    return ed25519.Verify(ed25519.PublicKey(pubBytes), payload, sigBytes), nil
}
```

> [!IMPORTANT] Freshness & Skew Defenses
> Challenges expire strictly after **300 seconds (5 minutes)**. Challenges with timestamps exceeding **60 seconds into the future** are immediately rejected to neutralize clock-manipulation replay attacks.

---

## 🌐 Local REST API Interface

The ZothNet daemon exposes three core HTTP endpoints on `http://127.0.0.1:9900`:

### 1. `POST /api/auth/challenge`
Generates a fresh cryptographically random challenge:
```bash
curl -s -X POST http://127.0.0.1:9900/api/auth/challenge \
  -H "Content-Type: application/json" \
  -d '{"app_slug":"zoth-wallet","domain":"localhost"}' | jq .
```
```json
{
  "nonce": "a79f182c401e69b03f9208a17682bc14",
  "app_slug": "zoth-wallet",
  "timestamp": 1793777400,
  "domain": "localhost"
}
```

### 2. `POST /api/auth/sign`
Signs an active challenge using the local node's sovereign keys:
```bash
curl -s -X POST http://127.0.0.1:9900/api/auth/sign \
  -H "Content-Type: application/json" \
  -d '{"nonce":"a79f182c401e69b03f9208a17682bc14","app_slug":"zoth-wallet","timestamp":1793777400,"domain":"localhost"}' | jq .
```
```json
{
  "device_pub": "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
  "node_id": "zoth:7f3a81c009d2e1b40285a9bc019f",
  "alias": "Laptop-Commander",
  "signature": "8a32f9104b92c81...64_bytes_hex...",
  "challenge": { ... }
}
```

### 3. `POST /api/auth/verify`
Validates a signed challenge and confirms authentication status:
```bash
curl -s -X POST http://127.0.0.1:9900/api/auth/verify \
  -H "Content-Type: application/json" \
  -d '{"device_pub":"...","challenge":{...},"signature":"..."}' | jq .
```
```json
{
  "valid": true,
  "device_pub": "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
  "status": "authenticated"
}
```

---

## 📱 Cross-Application Sovereign Integration

Ambient Device Authentication unifies all applications running across ZothNet:

| Application | Manifest Slug | Authenticated Capabilities |
| :--- | :--- | :--- |
| **[[vaelor_l1_dag_ledger\|ZothWallet]]** | `zoth-wallet` | Derives `vlr_<boxpub>` address, signs DAG transfer blocks, unlocks testnet faucet |
| **ZothChat** | `zoth-chat` | Signs GossipSub topic messages (`ComputeTopicSignData`), verifies sender aliases |
| **ZothDrive** | `zoth-drive` | Authorizes blockstore storage allocations and encrypted file stream chunks |
| **MeshBoard** | `mesh-board` | Authenticates peer posts and bulletin updates across local mesh swarms |
| **ZML Storefronts** | `storefront` | Locks checkout revenue rails directly to the merchant's authenticated public key |

---

## 🔗 Bidirectional Knowledge Graph Links

- [[zothnet_overview]] — Sovereign zero-DNS mesh protocol architecture and five-layer stack.
- [[sphinx_mixnet_specification]] — Multi-hop onion routing encrypting transport datagrams.
- [[vaelor_l1_dag_ledger]] — Feeless L1 DAG ledger secured by ambient device signatures.
