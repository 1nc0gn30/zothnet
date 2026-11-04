---
title: "Vaelor L1 DAG Ledger & Feeless Settlement Architecture"
created: "2026-11-04T07:30:00Z"
updated: "2026-11-04T07:30:00Z"
category: "LLM-Wiki"
tags: [wiki, vaelor, dag, account-lattice, feeless, l1, blockchain, p2p, settlement, karpathy-wiki]
aliases: ["Vaelor L1 DAG", "Account-Lattice Ledger", "Vaelor Protocol Spec"]
status: "CANONICAL"
confidence: 1.00
---

# ◈ Vaelor L1 DAG Ledger & Feeless Settlement Architecture

> [!ABSTRACT] Executive Summary
> **Vaelor (◈ VLR)** is a sovereign Layer-1 asynchronous **Account-Lattice Directed Acyclic Graph (DAG)** protocol integrated directly into the [[zothnet_overview|ZothNet mesh]]. Designed to eliminate blockchain gas fees, global mempools, and mining energy waste, Vaelor assigns every sovereign node an independent asynchronous micro-chain. Transactions settle in **under 20 milliseconds** through dual-block cryptographic pairs (`send` and `receive`), maintaining mathematical balance invariants with **$0.00 gas forever**. Native support for cryptographic memo invoices enables zero-fee peer-to-peer commerce and instant micro-settlements across the mesh.

---

## 🕸️ The Asynchronous Account-Lattice Paradigm

Traditional monolithic blockchains (Bitcoin, Ethereum, Solana) serialize all transactions into a single global block queue. This architecture introduces head-of-line blocking, miner extractable value (MEV) front-running, gas bidding wars, and network congestion.

In contrast, Vaelor's **Account-Lattice DAG** architecture decouples account state:
1. **Per-Account Micro-Chains:** Each node (`vlr_<boxpub>`) controls its own sequential chain of frontier blocks.
2. **Dual-Block Transactions:** Moving value requires two discrete blocks:
   - A **`SEND` block** appended to the sender's frontier chain (deducting balance).
   - A **`RECEIVE` block** appended to the recipient's frontier chain (crediting balance).
3. **Asynchronous Finality:** Accounts settle transactions independently without competing for global block inclusion.

```mermaid
flowchart LR
    subgraph AliceChain["Alice's Account Lattice (vlr_alice)"]
        direction TB
        A_Gen["Block 1: Genesis / Faucet<br/>Balance: 250.00 ◈"]
        A_Send["Block 2: SEND 25.00 ◈<br/>Target: Bob (vlr_bob)<br/>Balance: 225.00 ◈"]
        A_Gen -->|prev_hash| A_Send
    end

    subgraph BobChain["Bob's Account Lattice (vlr_bob)"]
        direction TB
        B_Gen["Block 1: Genesis / Faucet<br/>Balance: 100.00 ◈"]
        B_Recv["Block 2: RECEIVE 25.00 ◈<br/>Source: Alice SEND Block<br/>Balance: 125.00 ◈"]
        B_Gen -->|prev_hash| B_Recv
    end

    A_Send -.->|Cross-Lattice DAG Link<br/>Sub-20ms Cryptographic Settle| B_Recv
```

---

## 📜 Block Data Structure & Cryptographic Schema

Every block in the Vaelor ledger is an immutable cryptographic state transition:

```json
{
  "type": "send",
  "hash": "vlr_send_9a41f83c07e2",
  "prev": "vlr_gen_f10d48a2",
  "peer": "vlr_6b82c190a42f8819",
  "amount": 25.00,
  "balance": 225.00,
  "memo": "Invoice #8841: Sovereign Mesh Bandwidth Relay",
  "timestamp": "2026-11-04T07:22:15.891Z"
}
```

### Field Definitions

| Field | Type | Description |
| :--- | :--- | :--- |
| `type` | `string` | Block variant: `"send"`, `"receive"`, or `"faucet"` |
| `hash` | `string` | Unique cryptographic hash of this block |
| `prev` | `string` | Hash of the preceding block on this account's lattice (`"00000000"` for genesis) |
| `peer` | `string` | Target recipient or originating counterparty address (`vlr_<boxpub>`) |
| `amount` | `float64` | Transaction value denominated in Vaelor (◈ VLR) |
| `balance` | `float64` | Remaining balance of this account immediately following block execution |
| `memo` | `string` | Arbitrary encrypted or plaintext metadata (e.g. invoice ID, ZML receipt) |
| `timestamp` | `string` | ISO 8601 UTC timestamp of block execution |

---

## ⚡ Mathematical Invariants & State Transitions

### 1. Balance Conservation Law
For any transaction linking a `SEND` block on account $A$ to a `RECEIVE` block on account $B$:
$$\Delta \text{Balance}_A + \Delta \text{Balance}_B = 0$$
$$\text{Balance}_{A, \text{after}} = \text{Balance}_{A, \text{before}} - \text{Amount}$$
$$\text{Balance}_{B, \text{after}} = \text{Balance}_{B, \text{before}} + \text{Amount}$$
Since gas fees are strictly zero ($g = 0$), no value is burned or expropriated by network intermediaries:
$$\text{Fee} = \$0.00 \quad \forall \text{ transactions}$$

### 2. Lattice Monotonicity & Nonce Verification
Each account chain enforces strict linear progression:
$$\text{Block}_{n}.\text{prev} = \text{Hash}(\text{Block}_{n-1})$$
$$\text{Nonce}_n = \text{Nonce}_{n-1} + 1$$
Fork attempts (e.g., publishing two competing blocks referencing the same `prev` hash) are rejected by peers via O(1) frontier hash checks.

### 3. Sub-20ms DAG Finality
Unlike proof-of-work mining cycles (10 minutes in Bitcoin) or slot epochs (12 seconds in Ethereum), a Vaelor block is valid the instant it is signed and cryptographically paired:
$$t_{\text{finality}} < 20\text{ ms}$$
Validation requires verifying only:
1. The Ed25519 signature of the account holder.
2. The hash continuity against the latest frontier block (`prev_hash`).
3. That $\text{Balance} \ge \text{Amount}$.

---

## 💳 Cryptographic Memo Invoices & Merchant Direct-Pay Rails

Vaelor integrates native payment URIs and itemized cryptographic receipts, enabling instant commercial checkout without payment processors:

### 1. Shareable Payment URI Scheme
```text
vlr:pay?to=vlr_7f3a81c009d2e1b4&amount=45.00&memo=Order_4091
```

### 2. ZML Sovereign Storefront Direct Settlement
Decentralized ZML storefronts deployed on ZothNet lock checkout links directly to the merchant's hardware node address. When a buyer initiates settlement:
1. **Block Issuance:** The buyer's client signs a `send` block specifying the merchant's address and item memo.
2. **Mesh Broadcast:** The transaction is propagated across the mesh via [[sphinx_mixnet_specification|Sphinx Onion Routing]]:
   ```json
   {
     "type": "ZOTH_BROADCAST",
     "message": "[VAELOR L1] Buyer-Alpha sent 45.00 VLR to vlr_7f3a81c009d2.. ($0.00 gas)"
   }
   ```
3. **Cryptographic Receipt:** An immutable settlement receipt is generated directly within the buyer's browser:
   ```text
   ◈ CRYPTOGRAPHIC SETTLEMENT RECEIPT (VAELOR L1)
   Transaction Hash: vlr_send_84e1b9f02a
   DAG Finality: 17ms
   Interchange Fee: $0.00 (Zero Processor Cut)
   Merchant Node: vlr_7f3a81c009d2e1b4
   ```

---

## 🎨 Interactive In-Browser DAG Visualizer (ZothWallet)

Inside **ZothWallet** (`pkg/apps/starter_wallet.go`), users inspect their live account lattice through an interactive SVG DAG canvas:
- **Lattice Links:** Dashed gold lines connect sequential frontier blocks.
- **Node Provenance:** Red nodes represent outbound `SEND` blocks; emerald/gold nodes represent inbound `RECEIVE` or `FAUCET` blocks.
- **Block Inspector:** Clicking any DAG block reveals its cryptographic proof, previous block hash, balance ledger, and invoice memo.
- **Ambient Authentication Hook:** Upon initialization, ZothWallet automatically requests credentials from the parent shell via [[ambient_device_authentication|Ambient Device Auth]], dynamically deriving the local `vlr_<boxpub>` address from the node's hardware identity.

---

## 🔗 Bidirectional Knowledge Graph Links

- [[zothnet_overview]] — Sovereign zero-DNS mesh protocol architecture and five-layer stack.
- [[sphinx_mixnet_specification]] — Onion-routing transport protocol for propagating feeless DAG blocks.
- [[ambient_device_authentication]] — Zero-password Ed25519 passport protocol securing wallet key access.
