# Vaelor L1 Feeless Account Lattice DAG Ledger (`pkg/ledger`)

> **Autonomous, zero-gas Layer-1 Account Lattice DAG ledger with sub-20ms finality and mathematical balance conservation.**
> Engineered by **NullAI Platform** • [@1nc0gn30](https://github.com/1nc0gn30).

---

## 1. Overview & Architecture

Traditional linear blockchains (Bitcoin, Ethereum) suffer from global mempool congestion, high gas fees, and energy-wasting mining races.

**Vaelor (◈ VLR)** utilizes an **Account Lattice Directed Acyclic Graph (DAG)** architecture (inspired by Block-Lattice principles):
- Every sovereign node owns and appends to its **own independent blockchain thread**.
- Only the account owner can sign and append blocks to their account thread using their private Ed25519 signing key.
- Transactions are decoupled into asynchronous **Send** and **Receive** block pairs.
- Transfers settle in **under 20 milliseconds** over the local mesh or Sphinx mixnet with **$0.00 network gas fees forever**.

```
                       VAELOR ACCOUNT LATTICE DAG
                      
Alice's Chain:    [ Genesis ] ---> [ Send 25 VLR ] ------------+
                       |                  |                     |
                       v                  v                     |
Bob's Chain:      [ Genesis ] ---> [ Recv 25 VLR ] <------------+ (Sub-20ms DAG Finality)
                                          |
                                          v
                                   [ Send 10 VLR ] ------------+
                                                                |
Charlie's Chain:  [ Genesis ] ---> [ Recv 10 VLR ] <------------+
```

---

## 2. Mathematical Balance Conservation Law

For every transaction in the lattice, strict balance conservation is enforced:

$$\sum_{i \in \text{Accounts}} \text{Balance}_i = \text{Total Genesis Supply} + \sum \text{Faucet}$$

When Account $A$ sends amount $M$ to Account $B$:
1. **Send Block** on Account $A$'s chain:
   $$\text{Balance}_A^{(k)} = \text{Balance}_A^{(k-1)} - M, \quad \text{where } M \le \text{Balance}_A^{(k-1)}$$
2. **Receive Block** on Account $B$'s chain:
   $$\text{Balance}_B^{(m)} = \text{Balance}_B^{(m-1)} + M$$
3. Balance cannot go negative. Any transaction attempting to overdraft triggers immediate rejection with `ErrInsufficientFunds`.

---

## 3. Block Structure & Cryptographic Integrity

Each block in an account's chain is uniquely identified by its SHA-256 hash:

```go
type Block struct {
    Hash        string    // SHA-256 digest of block contents
    Type        BlockType // "send", "receive", "genesis", "faucet"
    Account     string    // Sender's sovereign Node ID (zoth:...)
    Previous    string    // Hash of previous block in this account's chain (frontier)
    Representative string // Designated voting representative (for consensus)
    Balance     uint64    // Account balance remaining after this block
    Link        string    // Send block hash (if receive) or recipient Node ID (if send)
    Amount      uint64    // Transferred amount (in atomic units)
    Signature   string    // Ed25519 signature over (Type + Account + Previous + Balance + Link + Amount)
    Timestamp   time.Time // Block generation timestamp
}
```

---

## 4. REST API Endpoints

The native daemon serves the Vaelor ledger via embedded REST endpoints:

| Endpoint | Method | Description |
| :--- | :--- | :--- |
| `/api/ledger/account?id=<nodeID>` | `GET` | Retrieves account balance, frontier hash, block count, and history. |
| `/api/ledger/send` | `POST` | Dispatches an Ed25519-signed send block to a recipient node. |
| `/api/ledger/faucet` | `POST` | Requests a $+50\text{ ◈ VLR}$ testnet disbursement. |
| `/api/ledger/dag` | `GET` | Returns graph JSON format (nodes and directed edges) for interactive SVG visualization. |

---

## 5. Verification & Testing

Execute the ledger test suite:
```bash
go test -v ./pkg/ledger/...
```

Tests verify:
- Genesis initialization and account chain isolation.
- Balance conservation across multi-party send and receive block pairings.
- Immediate rejection of insufficient funds and invalid block signatures.
- Thread-safe concurrency and atomic disk persistence.
