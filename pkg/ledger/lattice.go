package ledger

import (
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/1nc0gn30/zothnet/pkg/identity"
)

// DefaultInitialFaucetBalance is the initial testnet balance granted to a new sovereign identity
const DefaultInitialFaucetBalance = 250.00

// DAGVertex represents a node on the SVG visualizer
type DAGVertex struct {
	ID        string    `json:"id"`
	Type      BlockType `json:"type"`
	Hash      string    `json:"hash"`
	Peer      string    `json:"peer"`
	Amount    float64   `json:"amount"`
	Balance   float64   `json:"balance"`
	Nonce     uint64    `json:"nonce"`
	Memo      string    `json:"memo"`
	Timestamp time.Time `json:"timestamp"`
}

// DAGEdge represents a directed transition in the account micro-chain
type DAGEdge struct {
	Source string `json:"source"`
	Target string `json:"target"`
}

// DAGGraph holds serialized vertices and edges for front-end rendering
type DAGGraph struct {
	Account  string      `json:"account"`
	Balance  float64     `json:"balance"`
	Nonce    uint64      `json:"nonce"`
	Vertices []DAGVertex `json:"vertices"`
	Edges    []DAGEdge   `json:"edges"`
}

// Lattice manages the local account-lattice micro-chain
type Lattice struct {
	mu         sync.RWMutex
	account    string
	id         *identity.Identity
	blocks     []*Block
	filePath   string
	receivedTx map[string]bool // Source send hashes already settled
}

// NewLattice initializes the account lattice for an identity
func NewLattice(id *identity.Identity, customDir string) (*Lattice, error) {
	if customDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			home = "."
		}
		customDir = filepath.Join(home, ".zothnet")
	}

	if err := os.MkdirAll(customDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create ledger directory: %w", err)
	}

	accountAddr := "vlr_" + id.BoxPubHex
	lat := &Lattice{
		account:    accountAddr,
		id:         id,
		blocks:     make([]*Block, 0),
		filePath:   filepath.Join(customDir, "ledger.json"),
		receivedTx: make(map[string]bool),
	}

	// Load existing ledger state or seed genesis
	if err := lat.load(); err != nil || len(lat.blocks) == 0 {
		_ = lat.seedGenesis(DefaultInitialFaucetBalance)
	}

	return lat, nil
}

// Account returns the canonical Vaelor address for this node
func (l *Lattice) Account() string {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.account
}

// Balance returns current available balance in ◈ VLR
func (l *Lattice) Balance() float64 {
	l.mu.RLock()
	defer l.mu.RUnlock()
	if len(l.blocks) == 0 {
		return 0.0
	}
	return l.blocks[len(l.blocks)-1].Balance
}

// Nonce returns the latest block sequence number
func (l *Lattice) Nonce() uint64 {
	l.mu.RLock()
	defer l.mu.RUnlock()
	if len(l.blocks) == 0 {
		return 0
	}
	return l.blocks[len(l.blocks)-1].Nonce
}

// Frontier returns the most recent block on this account's lattice
func (l *Lattice) Frontier() *Block {
	l.mu.RLock()
	defer l.mu.RUnlock()
	if len(l.blocks) == 0 {
		return nil
	}
	return l.blocks[len(l.blocks)-1]
}

// History returns a copy of all blocks in the account micro-chain
func (l *Lattice) History() []*Block {
	l.mu.RLock()
	defer l.mu.RUnlock()
	res := make([]*Block, len(l.blocks))
	copy(res, l.blocks)
	return res
}

// Faucet claims testnet VLR tokens and appends a signed faucet block
func (l *Lattice) Faucet(amount float64) (*Block, error) {
	if amount <= 0 {
		return nil, errors.New("faucet amount must be positive")
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	var prevHash string
	var nextNonce uint64
	var currentBalance float64

	if len(l.blocks) > 0 {
		frontier := l.blocks[len(l.blocks)-1]
		prevHash = frontier.Hash
		nextNonce = frontier.Nonce + 1
		currentBalance = frontier.Balance
	} else {
		prevHash = "0000000000000000"
		nextNonce = 1
		currentBalance = 0.0
	}

	newBalance := currentBalance + amount
	blk := &Block{
		Type:      BlockTypeFaucet,
		Prev:      prevHash,
		Account:   l.account,
		Peer:      "vlr_genesis_faucet",
		Amount:    amount,
		Balance:   newBalance,
		Nonce:     nextNonce,
		Memo:      "Testnet Faucet Dispensation",
		Timestamp: time.Now().UTC(),
	}

	if err := blk.Sign(l.id.SignPriv[:]); err != nil {
		return nil, fmt.Errorf("failed to sign faucet block: %w", err)
	}

	l.blocks = append(l.blocks, blk)
	_ = l.save()
	return blk, nil
}

// Send creates, validates, signs, and commits a SEND block deducting funds
func (l *Lattice) Send(recipient string, amount float64, memo string) (*Block, error) {
	recipient = SanitizeAddress(recipient)
	if recipient == "" {
		return nil, errors.New("recipient address cannot be empty")
	}
	if amount <= 0 {
		return nil, errors.New("transfer amount must be positive")
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	if len(l.blocks) == 0 {
		return nil, errors.New("account lattice not initialized")
	}

	frontier := l.blocks[len(l.blocks)-1]
	if frontier.Balance < amount {
		return nil, fmt.Errorf("insufficient funds: available %.2f, required %.2f", frontier.Balance, amount)
	}

	newBalance := frontier.Balance - amount
	blk := &Block{
		Type:      BlockTypeSend,
		Prev:      frontier.Hash,
		Account:   l.account,
		Peer:      recipient,
		Amount:    amount,
		Balance:   newBalance,
		Nonce:     frontier.Nonce + 1,
		Memo:      memo,
		Timestamp: time.Now().UTC(),
	}

	if err := blk.Sign(l.id.SignPriv[:]); err != nil {
		return nil, fmt.Errorf("failed to sign send block: %w", err)
	}

	l.blocks = append(l.blocks, blk)
	_ = l.save()
	return blk, nil
}

// Receive processes an incoming verified SEND block addressed to us and commits a RECEIVE block
func (l *Lattice) Receive(sendBlock *Block) (*Block, error) {
	if sendBlock == nil {
		return nil, errors.New("nil send block")
	}
	if sendBlock.Type != BlockTypeSend {
		return nil, errors.New("expected send block type")
	}

	// Verify target address
	if SanitizeAddress(sendBlock.Peer) != l.account {
		return nil, fmt.Errorf("send block recipient (%s) does not match our account (%s)", sendBlock.Peer, l.account)
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	// Replay protection: has this send block already been settled?
	if l.receivedTx[sendBlock.Hash] {
		return nil, errors.New("send block has already been settled in this lattice")
	}

	frontier := l.blocks[len(l.blocks)-1]
	newBalance := frontier.Balance + sendBlock.Amount

	blk := &Block{
		Type:      BlockTypeReceive,
		Prev:      frontier.Hash,
		Account:   l.account,
		Peer:      sendBlock.Account,
		Amount:    sendBlock.Amount,
		Balance:   newBalance,
		Nonce:     frontier.Nonce + 1,
		Memo:      fmt.Sprintf("Settled send block %s", sendBlock.Hash),
		Timestamp: time.Now().UTC(),
	}

	if err := blk.Sign(l.id.SignPriv[:]); err != nil {
		return nil, fmt.Errorf("failed to sign receive block: %w", err)
	}

	l.blocks = append(l.blocks, blk)
	l.receivedTx[sendBlock.Hash] = true
	_ = l.save()
	return blk, nil
}

// DAGGraph produces vertices and edges for SVG DAG rendering
func (l *Lattice) DAGGraph() (*DAGGraph, error) {
	l.mu.RLock()
	defer l.mu.RUnlock()

	graph := &DAGGraph{
		Account:  l.account,
		Balance:  l.Balance(),
		Nonce:    l.Nonce(),
		Vertices: make([]DAGVertex, 0, len(l.blocks)),
		Edges:    make([]DAGEdge, 0, len(l.blocks)),
	}

	for i, b := range l.blocks {
		graph.Vertices = append(graph.Vertices, DAGVertex{
			ID:        b.Hash,
			Type:      b.Type,
			Hash:      b.Hash,
			Peer:      b.Peer,
			Amount:    b.Amount,
			Balance:   b.Balance,
			Nonce:     b.Nonce,
			Memo:      b.Memo,
			Timestamp: b.Timestamp,
		})

		if i > 0 {
			graph.Edges = append(graph.Edges, DAGEdge{
				Source: l.blocks[i-1].Hash,
				Target: b.Hash,
			})
		}
	}

	return graph, nil
}

func (l *Lattice) seedGenesis(initialBalance float64) error {
	blk := &Block{
		Type:      BlockTypeGenesis,
		Prev:      "0000000000000000",
		Account:   l.account,
		Peer:      "vlr_genesis_root",
		Amount:    initialBalance,
		Balance:   initialBalance,
		Nonce:     1,
		Memo:      "Genesis Account Lattice Initialization",
		Timestamp: time.Now().UTC(),
	}

	var privKey ed25519.PrivateKey
	if l.id != nil && len(l.id.SignPriv) == ed25519.PrivateKeySize {
		privKey = l.id.SignPriv[:]
	} else {
		_, privKey, _ = ed25519.GenerateKey(nil)
	}

	if err := blk.Sign(privKey); err != nil {
		return err
	}

	l.blocks = []*Block{blk}
	return l.save()
}

func (l *Lattice) save() error {
	data, err := json.MarshalIndent(l.blocks, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(l.filePath, data, 0644)
}

func (l *Lattice) load() error {
	data, err := os.ReadFile(l.filePath)
	if err != nil {
		return err
	}
	var loaded []*Block
	if err := json.Unmarshal(data, &loaded); err != nil {
		return err
	}
	l.blocks = loaded
	l.receivedTx = make(map[string]bool)
	for _, b := range loaded {
		if b.Type == BlockTypeReceive && b.Memo != "" {
			var sourceHash string
			_, _ = fmt.Sscanf(b.Memo, "Settled send block %s", &sourceHash)
			if sourceHash != "" {
				l.receivedTx[sourceHash] = true
			}
		}
	}
	return nil
}
