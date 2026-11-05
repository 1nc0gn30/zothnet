package ledger

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// BlockType defines the variant of Vaelor L1 DAG block
type BlockType string

const (
	BlockTypeGenesis BlockType = "genesis"
	BlockTypeFaucet  BlockType = "faucet"
	BlockTypeSend    BlockType = "send"
	BlockTypeReceive BlockType = "receive"
)

// Block represents an immutable state transition on an account's micro-chain
type Block struct {
	Type      BlockType `json:"type"`      // "genesis", "faucet", "send", "receive"
	Hash      string    `json:"hash"`      // Cryptographic hash: "vlr_<type>_<hex>"
	Prev      string    `json:"prev"`      // Hash of preceding block ("00000000" for genesis)
	Account   string    `json:"account"`   // Account address: "vlr_<boxpub_hex>"
	Peer      string    `json:"peer"`      // Counterparty address
	Amount    float64   `json:"amount"`    // Transaction amount in ◈ VLR
	Balance   float64   `json:"balance"`   // Resulting balance immediately after block execution
	Nonce     uint64    `json:"nonce"`     // Monotonically increasing sequence number (1, 2, 3...)
	Memo      string    `json:"memo"`      // Optional invoice / transaction memo
	Timestamp time.Time `json:"timestamp"` // Execution timestamp UTC
	Signature string    `json:"signature"` // Hex-encoded Ed25519 signature
}

// Digest computes the canonical payload bytes to sign and hash
func (b *Block) Digest() []byte {
	// Canonical string serialization: type|prev|account|peer|amount|balance|nonce|memo|timestamp
	canon := fmt.Sprintf("%s|%s|%s|%s|%.4f|%.4f|%d|%s|%d",
		b.Type,
		b.Prev,
		b.Account,
		b.Peer,
		b.Amount,
		b.Balance,
		b.Nonce,
		b.Memo,
		b.Timestamp.UnixNano(),
	)
	h := sha256.Sum256([]byte(canon))
	return h[:]
}

// ComputeHash calculates the block's identifier hash
func (b *Block) ComputeHash() string {
	d := b.Digest()
	return fmt.Sprintf("vlr_%s_%s", b.Type, hex.EncodeToString(d[:8]))
}

// Sign computes the hash and generates the Ed25519 signature
func (b *Block) Sign(privKey ed25519.PrivateKey) error {
	if len(privKey) != ed25519.PrivateKeySize {
		return errors.New("invalid Ed25519 private key size")
	}
	b.Hash = b.ComputeHash()
	sig := ed25519.Sign(privKey, b.Digest())
	b.Signature = hex.EncodeToString(sig)
	return nil
}

// Verify verifies the block's hash, cryptographic signature, and mathematical invariants
func (b *Block) Verify(pubKey ed25519.PublicKey) error {
	if b.Hash == "" {
		return errors.New("block hash missing")
	}
	if b.ComputeHash() != b.Hash {
		return errors.New("block hash mismatch")
	}
	if b.Balance < 0 {
		return errors.New("invariant violation: balance cannot be negative")
	}
	if b.Amount < 0 {
		return errors.New("invariant violation: amount cannot be negative")
	}
	if b.Nonce == 0 {
		return errors.New("invariant violation: nonce must be >= 1")
	}

	sigBytes, err := hex.DecodeString(b.Signature)
	if err != nil || len(sigBytes) != ed25519.SignatureSize {
		return errors.New("invalid signature encoding")
	}

	if len(pubKey) == ed25519.PublicKeySize {
		if !ed25519.Verify(pubKey, b.Digest(), sigBytes) {
			return errors.New("invalid cryptographic signature for block")
		}
	}

	return nil
}

// SanitizeAddress formats and normalizes a Vaelor address
func SanitizeAddress(addr string) string {
	addr = strings.TrimSpace(addr)
	if !strings.HasPrefix(addr, "vlr_") {
		addr = "vlr_" + strings.TrimPrefix(addr, "zoth:")
	}
	return addr
}
