package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	// MaxBlockSize is 1,200 bytes to fit inside a single fixed 1,280-byte Sphinx onion wire frame
	MaxBlockSize = 1200
)

var (
	ErrBlockTooLarge   = errors.New("block data exceeds maximum 1,200 bytes")
	ErrBlockEmpty      = errors.New("block data cannot be empty")
	ErrBlockNotFound   = errors.New("block not found in local CAS store")
	ErrManifestNotFound = errors.New("file manifest not found in store")
	ErrInvalidCID      = errors.New("invalid CID format")
	ErrIntegrityCheck  = errors.New("block integrity check failed: sha256 mismatch")
)

// Block represents a single content-addressed data slice
type Block struct {
	CID       string    `json:"cid"` // zoth:blk:<sha256 hex>
	Size      int       `json:"size"`
	CreatedAt time.Time `json:"created_at"`
	Data      []byte    `json:"-"`
}

// FileManifest records the Merkle structure assembling an entire file from ordered block CIDs
type FileManifest struct {
	RootCID     string    `json:"root_cid"`     // zoth:cid:<merkle sha256 hex>
	FileName    string    `json:"file_name"`
	FileSize    int64     `json:"file_size"`
	MimeType    string    `json:"mime_type"`
	BlockCIDs   []string  `json:"block_cids"`
	TotalBlocks int       `json:"total_blocks"`
	CreatedAt   time.Time `json:"created_at"`
}

// BlockStore manages local disk-backed content-addressed blocks and file manifests
type BlockStore struct {
	mu         sync.RWMutex
	baseDir    string
	blocksDir  string
	mfDir      string
	manifests  map[string]FileManifest
	blockIndex map[string]Block
}

// ComputeBlockCID computes the deterministic SHA-256 content identifier for raw bytes
func ComputeBlockCID(data []byte) string {
	sum := sha256.Sum256(data)
	return "zoth:blk:" + hex.EncodeToString(sum[:])
}

// ComputeManifestRootCID computes the deterministic root Merkle CID for a sequence of block CIDs
func ComputeManifestRootCID(blockCIDs []string) string {
	h := sha256.New()
	for _, cid := range blockCIDs {
		h.Write([]byte(cid))
	}
	return "zoth:cid:" + hex.EncodeToString(h.Sum(nil))
}

// NewBlockStore initializes the disk-backed CAS store
func NewBlockStore(customBaseDir string) (*BlockStore, error) {
	if customBaseDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			home = "."
		}
		customBaseDir = filepath.Join(home, ".zothnet", "cas")
	}

	blocksDir := filepath.Join(customBaseDir, "blocks")
	mfDir := filepath.Join(customBaseDir, "manifests")

	if err := os.MkdirAll(blocksDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create blocks directory: %w", err)
	}
	if err := os.MkdirAll(mfDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create manifests directory: %w", err)
	}

	bs := &BlockStore{
		baseDir:    customBaseDir,
		blocksDir:  blocksDir,
		mfDir:      mfDir,
		manifests:  make(map[string]FileManifest),
		blockIndex: make(map[string]Block),
	}

	// Warm in-memory indexes from disk
	_ = bs.warmIndexes()

	return bs, nil
}

func (bs *BlockStore) warmIndexes() error {
	bs.mu.Lock()
	defer bs.mu.Unlock()

	// 1. Scan manifests
	mfEntries, err := os.ReadDir(bs.mfDir)
	if err == nil {
		for _, entry := range mfEntries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
				continue
			}
			path := filepath.Join(bs.mfDir, entry.Name())
			if data, err := os.ReadFile(path); err == nil {
				var mf FileManifest
				if err := json.Unmarshal(data, &mf); err == nil {
					bs.manifests[mf.RootCID] = mf
				}
			}
		}
	}

	// 2. Scan blocks
	_ = filepath.Walk(bs.blocksDir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		cid := info.Name()
		if strings.HasPrefix(cid, "zoth:blk:") {
			bs.blockIndex[cid] = Block{
				CID:       cid,
				Size:      int(info.Size()),
				CreatedAt: info.ModTime(),
			}
		}
		return nil
	})

	return nil
}

// PutBlock stores a chunk of data, verifies bounds, indexes CID, and persists to disk
func (bs *BlockStore) PutBlock(data []byte) (*Block, error) {
	if len(data) == 0 {
		return nil, ErrBlockEmpty
	}
	if len(data) > MaxBlockSize {
		return nil, ErrBlockTooLarge
	}

	cid := ComputeBlockCID(data)
	cleanHex := strings.TrimPrefix(cid, "zoth:blk:")
	shard := cleanHex[:2]

	shardDir := filepath.Join(bs.blocksDir, shard)
	_ = os.MkdirAll(shardDir, 0755)

	targetPath := filepath.Join(shardDir, cid)

	bs.mu.Lock()
	defer bs.mu.Unlock()

	// If block already exists on disk, return existing metadata
	if b, ok := bs.blockIndex[cid]; ok {
		return &b, nil
	}

	if err := os.WriteFile(targetPath, data, 0644); err != nil {
		return nil, fmt.Errorf("failed to write block file: %w", err)
	}

	blk := Block{
		CID:       cid,
		Size:      len(data),
		CreatedAt: time.Now().UTC(),
	}
	bs.blockIndex[cid] = blk

	return &blk, nil
}

// isValidHex64 reports whether s is exactly 64 hexadecimal characters (SHA-256).
// Enforcing strict hex prevents path traversal via crafted CID query params.
func isValidHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// GetBlock retrieves block bytes by CID, verifying content hash integrity
func (bs *BlockStore) GetBlock(cid string) ([]byte, *Block, error) {
	cleanCID := strings.ToLower(strings.TrimSpace(cid))
	if !strings.HasPrefix(cleanCID, "zoth:blk:") {
		cleanCID = "zoth:blk:" + cleanCID
	}

	cleanHex := strings.TrimPrefix(cleanCID, "zoth:blk:")
	if !isValidHex64(cleanHex) {
		return nil, nil, ErrInvalidCID
	}

	bs.mu.RLock()
	blk, indexed := bs.blockIndex[cleanCID]
	bs.mu.RUnlock()

	shard := cleanHex[:2]
	targetPath := filepath.Join(bs.blocksDir, shard, cleanCID)

	data, err := os.ReadFile(targetPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil, ErrBlockNotFound
		}
		return nil, nil, err
	}

	// Cryptographic integrity verification
	computed := ComputeBlockCID(data)
	if computed != cleanCID {
		return nil, nil, ErrIntegrityCheck
	}

	if !indexed {
		blk = Block{
			CID:       cleanCID,
			Size:      len(data),
			CreatedAt: time.Now().UTC(),
		}
		bs.mu.Lock()
		bs.blockIndex[cleanCID] = blk
		bs.mu.Unlock()
	}

	return data, &blk, nil
}

// HasBlock checks if a block exists locally without reading data into memory
func (bs *BlockStore) HasBlock(cid string) bool {
	cleanCID := strings.TrimSpace(cid)
	if !strings.HasPrefix(cleanCID, "zoth:blk:") {
		cleanCID = "zoth:blk:" + cleanCID
	}

	bs.mu.RLock()
	_, ok := bs.blockIndex[cleanCID]
	bs.mu.RUnlock()
	return ok
}

// PutManifest stores a file manifest assembling blocks into a file
func (bs *BlockStore) PutManifest(mf FileManifest) (*FileManifest, error) {
	if len(mf.BlockCIDs) == 0 {
		return nil, errors.New("manifest must contain at least one block CID")
	}

	computedRoot := ComputeManifestRootCID(mf.BlockCIDs)
	if mf.RootCID == "" {
		mf.RootCID = computedRoot
	} else {
		mf.RootCID = strings.ToLower(strings.TrimSpace(mf.RootCID))
		if !strings.HasPrefix(mf.RootCID, "zoth:cid:") {
			mf.RootCID = "zoth:cid:" + mf.RootCID
		}
		cleanHex := strings.TrimPrefix(mf.RootCID, "zoth:cid:")
		if !isValidHex64(cleanHex) || mf.RootCID != computedRoot {
			return nil, ErrInvalidCID
		}
	}
	mf.TotalBlocks = len(mf.BlockCIDs)
	if mf.CreatedAt.IsZero() {
		mf.CreatedAt = time.Now().UTC()
	}

	cleanHex := strings.TrimPrefix(mf.RootCID, "zoth:cid:")
	filename := cleanHex + ".json"
	targetPath := filepath.Join(bs.mfDir, filename)

	data, err := json.MarshalIndent(mf, "", "  ")
	if err != nil {
		return nil, err
	}

	if err := os.WriteFile(targetPath, data, 0644); err != nil {
		return nil, fmt.Errorf("failed to save manifest: %w", err)
	}

	bs.mu.Lock()
	bs.manifests[mf.RootCID] = mf
	bs.mu.Unlock()

	return &mf, nil
}

// GetManifest retrieves a file manifest by its root CID
func (bs *BlockStore) GetManifest(rootCID string) (*FileManifest, error) {
	cleanRoot := strings.ToLower(strings.TrimSpace(rootCID))
	if !strings.HasPrefix(cleanRoot, "zoth:cid:") {
		cleanRoot = "zoth:cid:" + cleanRoot
	}
	if !isValidHex64(strings.TrimPrefix(cleanRoot, "zoth:cid:")) {
		return nil, ErrInvalidCID
	}

	bs.mu.RLock()
	defer bs.mu.RUnlock()

	if mf, ok := bs.manifests[cleanRoot]; ok {
		return &mf, nil
	}

	return nil, ErrManifestNotFound
}

// ListBlocks returns all locally indexed blocks, newest first
func (bs *BlockStore) ListBlocks() []Block {
	bs.mu.RLock()
	defer bs.mu.RUnlock()

	var list []Block
	for _, b := range bs.blockIndex {
		list = append(list, b)
	}

	sort.Slice(list, func(i, j int) bool {
		return list[i].CreatedAt.After(list[j].CreatedAt)
	})

	return list
}

// ListManifests returns all stored file manifests, newest first
func (bs *BlockStore) ListManifests() []FileManifest {
	bs.mu.RLock()
	defer bs.mu.RUnlock()

	var list []FileManifest
	for _, mf := range bs.manifests {
		list = append(list, mf)
	}

	sort.Slice(list, func(i, j int) bool {
		return list[i].CreatedAt.After(list[j].CreatedAt)
	})

	return list
}

// Stats returns an aggregate overview of the CAS store
func (bs *BlockStore) Stats() map[string]interface{} {
	bs.mu.RLock()
	defer bs.mu.RUnlock()

	var totalBytes int64
	for _, b := range bs.blockIndex {
		totalBytes += int64(b.Size)
	}

	return map[string]interface{}{
		"total_blocks":    len(bs.blockIndex),
		"total_bytes":     totalBytes,
		"total_manifests": len(bs.manifests),
	}
}
