# Vaelor L1: Asynchronous Account-Lattice DAG Specification

> **Version**: 1.2.0  
> **Status**: Production / Live  
> **Package**: `github.com/1nc0gn30/zothnet/pkg/ledger`  
> **Engineered by**: Neal Frazier Tech (@1nc0gn30) • NullAI Platform

---

## 1. Abstract

Traditional blockchain architectures (e.g. Bitcoin, Ethereum) enforce total linear transaction ordering across a single monolithic chain. Every validator node worldwide must execute every contract, leading to gas auctions, front-running (MEV), throughput limits, and expensive transaction fees.

**Vaelor L1** fundamentally rejects global block-mining queues in favor of an **Asynchronous Dual-State Account Lattice (Directed Acyclic Graph)**. Each account owns and controls an independent micro-blockchain (an "account lattice"). Transactions settle asynchronously between sender and receiver in under 20 milliseconds at **$0.00 gas forever**.

---

## 2. Core Mathematical Invariants

### 2.1 Balance Conservation Law
For every send-receive transaction pair between account $A$ and account $B$:
$$\Delta \text{Balance}_A + \Delta \text{Balance}_B = 0$$

Value is neither created nor destroyed during peer transfers. Only the designated genesis and faucet dispensation blocks may introduce circulating supply.

### 2.2 Monotonic Nonces & Double-Spend Prevention
Every account lattice tracks a strictly increasing 64-bit integer nonce:
$$\text{Nonce}_{k+1} = \text{Nonce}_k + 1$$

Because only the private key holder of account $A$ can sign blocks on account $A$'s lattice, conflicts and double-spends are mathematically impossible without forging an Ed25519 signature. If an account attempts to fork its own frontier with conflicting nonces, the gossip network rejects all blocks with nonces $\le \text{Frontier.Nonce}$.

### 2.3 Deterministic Block Hashing
Blocks are hashed using SHA-256 over canonical serialization fields:
```go
func ComputeBlockHash(b Block) string {
    payload := fmt.Sprintf("%s:%s:%s:%s:%d:%d:%d:%s",
        b.Type, b.Prev, b.Account, b.Peer, b.Amount, b.Balance, b.Nonce, b.Timestamp.UTC().Format(time.RFC3339Nano),
    )
    sum := sha256.Sum256([]byte(payload))
    return "vlr_" + b.Type + "_" + hex.EncodeToString(sum[:8])
}
```

---

## 3. Block Structure & State Transitions

### 3.1 Block Types
Vaelor L1 defines four canonical block types:

| Type | Purpose | Balance Impact | Signer |
| :--- | :--- | :--- | :--- |
| `genesis` | Initializes account lattice with initial allocation | $\text{Balance} = \text{Amount}$ | Self / Root Key |
| `faucet` | Testnet dispensation for testing | $\text{Balance} = \text{Balance}_{\text{prev}} + \text{Amount}$ | Self |
| `send` | Decreases sender's balance, targets recipient | $\text{Balance} = \text{Balance}_{\text{prev}} - \text{Amount}$ | Sender |
| `receive` | Increases recipient's balance, references send hash | $\text{Balance} = \text{Balance}_{\text{prev}} + \text{Amount}$ | Recipient |

### 3.2 Canonical Block Struct
```go
type Block struct {
    Type      string    `json:"type"`      // "genesis", "faucet", "send", "receive"
    Hash      string    `json:"hash"`      // vlr_<type>_<sha256>
    Prev      string    `json:"prev"`      // Previous block hash on this account's lattice
    Account   string    `json:"account"`   // vlr_<boxpub_hex>
    Peer      string    `json:"peer"`      // Recipient or Sender account
    Amount    uint64    `json:"amount"`    // Transferred units
    Balance   uint64    `json:"balance"`   // Account balance following block execution
    Nonce     uint64    `json:"nonce"`     // Monotonic counter (1, 2, 3...)
    Memo      string    `json:"memo,omitempty"`
    Timestamp time.Time `json:"timestamp"`
    Signature string    `json:"signature"` // Hex-encoded Ed25519 signature
}
```

---

## 4. REST API & Integration Endpoints

The Vaelor daemon exposes REST endpoints on `http://127.0.0.1:9900`:

| Endpoint | Method | Description |
| :--- | :--- | :--- |
| `/api/ledger/account` | `GET` | Returns current account ID, balance, nonce, and frontier block |
| `/api/ledger/faucet` | `POST` | Mints testnet allocation (+50 VLR) onto account frontier |
| `/api/ledger/send` | `POST` | Dispatches feeless transfer to recipient account |
| `/api/ledger/history` | `GET` | Returns full sequential block history for the account |
| `/api/ledger/dag` | `GET` | Returns JSON vertices and edges for visual SVG DAG rendering |

### Example Faucet Call
```bash
curl -X POST http://127.0.0.1:9900/api/ledger/faucet
```
```json
{
  "status": "ok",
  "balance": 300,
  "block": {
    "type": "faucet",
    "hash": "vlr_faucet_4c6d39f2794058ae",
    "prev": "vlr_genesis_14a686df90e2f9cf",
    "account": "vlr_81d5bf241b152eaf151b47fc962e0014d954148ecc620b33af7ff801bd512539",
    "peer": "vlr_genesis_faucet",
    "amount": 50,
    "balance": 300,
    "nonce": 2,
    "memo": "Testnet Faucet Dispensation",
    "timestamp": "2026-11-05T16:15:23Z",
    "signature": "d668966301e63e2ab7930f54afe..."
  }
}
```

---

## 5. Mobile & Embedded Footprint

Because each node only needs to track its own frontier block and verify the send block of incoming transfers, the storage footprint of a Vaelor light node is **less than 5 MB**, making it ideal for mobile phones and embedded IoT hardware.
