package storage

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestBlockStore_PutGetBlock(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "zoth_cas_test_*")
	if err != nil {
		t.Fatalf("temp dir failed: %v", err)
	}
	defer os.RemoveAll(tempDir)

	bs, err := NewBlockStore(tempDir)
	if err != nil {
		t.Fatalf("NewBlockStore failed: %v", err)
	}

	payload := []byte("Hello, sovereign ZothNet darknet block store! This is block 0.")
	blk, err := bs.PutBlock(payload)
	if err != nil {
		t.Fatalf("PutBlock failed: %v", err)
	}

	if blk.Size != len(payload) {
		t.Errorf("expected size %d, got %d", len(payload), blk.Size)
	}
	if !bs.HasBlock(blk.CID) {
		t.Errorf("expected HasBlock to return true for %s", blk.CID)
	}

	// Retrieve block data
	data, retrievedBlk, err := bs.GetBlock(blk.CID)
	if err != nil {
		t.Fatalf("GetBlock failed: %v", err)
	}
	if !bytes.Equal(data, payload) {
		t.Errorf("retrieved data does not match original payload")
	}
	if retrievedBlk.CID != blk.CID {
		t.Errorf("expected CID %s, got %s", blk.CID, retrievedBlk.CID)
	}
}

func TestBlockStore_BlockTooLarge(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "zoth_cas_large_*")
	if err != nil {
		t.Fatalf("temp dir failed: %v", err)
	}
	defer os.RemoveAll(tempDir)

	bs, err := NewBlockStore(tempDir)
	if err != nil {
		t.Fatalf("NewBlockStore failed: %v", err)
	}

	hugePayload := make([]byte, MaxBlockSize+1)
	_, err = bs.PutBlock(hugePayload)
	if err != ErrBlockTooLarge {
		t.Errorf("expected ErrBlockTooLarge, got: %v", err)
	}

	_, err = bs.PutBlock([]byte{})
	if err != ErrBlockEmpty {
		t.Errorf("expected ErrBlockEmpty, got: %v", err)
	}
}

func TestBlockStore_IntegrityTamperRejection(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "zoth_cas_tamper_*")
	if err != nil {
		t.Fatalf("temp dir failed: %v", err)
	}
	defer os.RemoveAll(tempDir)

	bs, err := NewBlockStore(tempDir)
	if err != nil {
		t.Fatalf("NewBlockStore failed: %v", err)
	}

	payload := []byte("Authentic uncorrupted content block.")
	blk, err := bs.PutBlock(payload)
	if err != nil {
		t.Fatalf("PutBlock failed: %v", err)
	}

	cleanHex := blk.CID[len("zoth:blk:"):]
	shard := cleanHex[:2]
	blockFilePath := filepath.Join(tempDir, "blocks", shard, blk.CID)

	// Tamper directly with the block byte on disk
	tamperedData := []byte("MALICIOUS CORRUPTED TAMPERED BLOCK CONTENT!")
	if err := os.WriteFile(blockFilePath, tamperedData, 0644); err != nil {
		t.Fatalf("failed to write tampered data: %v", err)
	}

	// GetBlock must catch the hash mismatch and reject
	_, _, err = bs.GetBlock(blk.CID)
	if err != ErrIntegrityCheck {
		t.Errorf("expected ErrIntegrityCheck on tampered block, got: %v", err)
	}
}

func TestBlockStore_PutGetManifest(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "zoth_cas_mf_*")
	if err != nil {
		t.Fatalf("temp dir failed: %v", err)
	}
	defer os.RemoveAll(tempDir)

	bs, err := NewBlockStore(tempDir)
	if err != nil {
		t.Fatalf("NewBlockStore failed: %v", err)
	}

	chunk1 := []byte("Chunk 1 of sovereign secret document.")
	chunk2 := []byte("Chunk 2 with cryptographic key material.")
	chunk3 := []byte("Chunk 3 end of transmission.")

	b1, _ := bs.PutBlock(chunk1)
	b2, _ := bs.PutBlock(chunk2)
	b3, _ := bs.PutBlock(chunk3)

	mf := FileManifest{
		FileName: "secret_manifesto.txt",
		FileSize: int64(len(chunk1) + len(chunk2) + len(chunk3)),
		MimeType: "text/plain",
		BlockCIDs: []string{
			b1.CID,
			b2.CID,
			b3.CID,
		},
	}

	saved, err := bs.PutManifest(mf)
	if err != nil {
		t.Fatalf("PutManifest failed: %v", err)
	}

	if saved.TotalBlocks != 3 {
		t.Errorf("expected TotalBlocks 3, got %d", saved.TotalBlocks)
	}
	if saved.RootCID == "" {
		t.Errorf("expected non-empty RootCID")
	}

	// Retrieve manifest
	retrieved, err := bs.GetManifest(saved.RootCID)
	if err != nil {
		t.Fatalf("GetManifest failed: %v", err)
	}
	if retrieved.FileName != "secret_manifesto.txt" {
		t.Errorf("expected filename secret_manifesto.txt, got %s", retrieved.FileName)
	}
	if len(retrieved.BlockCIDs) != 3 {
		t.Errorf("expected 3 block CIDs, got %d", len(retrieved.BlockCIDs))
	}
}

func TestBlockStore_PersistenceWarmIndex(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "zoth_cas_persist_*")
	if err != nil {
		t.Fatalf("temp dir failed: %v", err)
	}
	defer os.RemoveAll(tempDir)

	bs1, err := NewBlockStore(tempDir)
	if err != nil {
		t.Fatalf("NewBlockStore 1 failed: %v", err)
	}

	b, _ := bs1.PutBlock([]byte("Persistent block test payload"))
	mf, _ := bs1.PutManifest(FileManifest{
		FileName:  "test.dat",
		BlockCIDs: []string{b.CID},
	})

	// Reinitialize second instance on same directory
	bs2, err := NewBlockStore(tempDir)
	if err != nil {
		t.Fatalf("NewBlockStore 2 failed: %v", err)
	}

	if !bs2.HasBlock(b.CID) {
		t.Errorf("expected bs2 to have block %s in warm index", b.CID)
	}

	retrievedMf, err := bs2.GetManifest(mf.RootCID)
	if err != nil {
		t.Fatalf("expected bs2 to have manifest %s: %v", mf.RootCID, err)
	}
	if retrievedMf.FileName != "test.dat" {
		t.Errorf("expected filename test.dat, got %s", retrievedMf.FileName)
	}

	stats := bs2.Stats()
	if stats["total_blocks"].(int) != 1 {
		t.Errorf("expected 1 total block, got %v", stats["total_blocks"])
	}
}

func TestBlockStore_PathTraversalRejection(t *testing.T) {
	bs, err := NewBlockStore(t.TempDir())
	if err != nil {
		t.Fatalf("NewBlockStore failed: %v", err)
	}

	if _, _, err := bs.GetBlock("zoth:blk:../../../../etc/passwd"); err != ErrInvalidCID {
		t.Fatalf("expected ErrInvalidCID for traversal GetBlock, got %v", err)
	}
	if _, err := bs.GetManifest("zoth:cid:../../evil"); err != ErrInvalidCID {
		t.Fatalf("expected ErrInvalidCID for traversal GetManifest, got %v", err)
	}
	if _, err := bs.PutManifest(FileManifest{
		RootCID:   "zoth:cid:../../evil",
		FileName:  "evil.txt",
		BlockCIDs: []string{"zoth:blk:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
	}); err != ErrInvalidCID {
		t.Fatalf("expected ErrInvalidCID for traversal PutManifest, got %v", err)
	}
}
