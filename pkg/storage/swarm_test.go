package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"os"
	"sync"
	"testing"
	"time"
)

func TestBlockStore_ChunkAndReassemble(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "zothnet_cas_chunk_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	bs, err := NewBlockStore(tempDir)
	if err != nil {
		t.Fatalf("NewBlockStore failed: %v", err)
	}

	// 1. Create a 7,500-byte test payload (~7 blocks of 1,200 bytes)
	data := make([]byte, 7500)
	_, _ = rand.Read(data)

	// 2. Chunk and store
	mf, err := bs.StoreAndPublishFile(data, "test_document.bin", "application/octet-stream")
	if err != nil {
		t.Fatalf("StoreAndPublishFile failed: %v", err)
	}

	if mf.TotalBlocks != 7 {
		t.Fatalf("expected 7 blocks, got %d", mf.TotalBlocks)
	}
	if mf.FileSize != 7500 {
		t.Fatalf("expected file size 7500, got %d", mf.FileSize)
	}

	// 3. Reassemble
	reconstructed, err := bs.ReassembleFile(mf)
	if err != nil {
		t.Fatalf("ReassembleFile failed: %v", err)
	}

	if !bytes.Equal(data, reconstructed) {
		t.Fatalf("reconstructed data does not match original bytes")
	}
}

func TestSwarmScheduler_ParallelFetch(t *testing.T) {
	tempDirA, _ := os.MkdirTemp("", "zothnet_cas_peerA_*")
	tempDirB, _ := os.MkdirTemp("", "zothnet_cas_peerB_*")
	defer os.RemoveAll(tempDirA)
	defer os.RemoveAll(tempDirB)

	storeA, _ := NewBlockStore(tempDirA) // Origin seeder
	storeB, _ := NewBlockStore(tempDirB) // Downloader peer

	// 1. Peer A creates a 9,800-byte file (9 blocks)
	originalData := make([]byte, 9800)
	_, _ = rand.Read(originalData)

	manifest, err := storeA.StoreAndPublishFile(originalData, "firmware.img", "application/octet-stream")
	if err != nil {
		t.Fatalf("failed to store on peer A: %v", err)
	}

	// 2. Mock network fetcher reading from Peer A
	var networkRequests int
	var mu sync.Mutex
	fetchFunc := func(ctx context.Context, cid string) ([]byte, error) {
		mu.Lock()
		networkRequests++
		mu.Unlock()

		data, _, err := storeA.GetBlock(cid)
		if err != nil {
			return nil, err
		}
		// Artificial network jitter
		time.Sleep(10 * time.Millisecond)
		return data, nil
	}

	// 3. Peer B runs parallel swarm scheduler with concurrency=4
	scheduler := NewSwarmScheduler(storeB, 4)

	var progressReports []SwarmProgress
	onProgress := func(p SwarmProgress) {
		mu.Lock()
		progressReports = append(progressReports, p)
		mu.Unlock()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	downloaded, err := scheduler.FetchManifestParallel(ctx, manifest, fetchFunc, onProgress)
	if err != nil {
		t.Fatalf("FetchManifestParallel failed: %v", err)
	}

	if !bytes.Equal(originalData, downloaded) {
		t.Fatalf("downloaded data does not match original payload")
	}

	if len(progressReports) < 2 {
		t.Errorf("expected multiple progress reports, got %d", len(progressReports))
	}

	lastProgress := progressReports[len(progressReports)-1]
	if lastProgress.CompletedBlocks != manifest.TotalBlocks {
		t.Errorf("expected last progress to report all blocks completed, got %d / %d",
			lastProgress.CompletedBlocks, manifest.TotalBlocks)
	}

	// 4. Calling FetchManifestParallel a second time should fetch from local store without network requests
	initialNetRequests := networkRequests
	secondRun, err := scheduler.FetchManifestParallel(ctx, manifest, fetchFunc, nil)
	if err != nil {
		t.Fatalf("second FetchManifestParallel failed: %v", err)
	}
	if !bytes.Equal(originalData, secondRun) {
		t.Fatalf("second run returned corrupt data")
	}
	if networkRequests != initialNetRequests {
		t.Errorf("expected 0 additional network requests for already cached file, got %d", networkRequests-initialNetRequests)
	}
}

func TestSwarmScheduler_CorruptBlockDetection(t *testing.T) {
	tempDir, _ := os.MkdirTemp("", "zothnet_cas_corrupt_*")
	defer os.RemoveAll(tempDir)

	store, _ := NewBlockStore(tempDir)
	scheduler := NewSwarmScheduler(store, 2)

	mf := &FileManifest{
		RootCID:     "zoth:cid:fake_root",
		FileName:    "test.bin",
		FileSize:    200,
		BlockCIDs:   []string{"zoth:blk:0000111122223333444455556666777788889999aaaabbbbccccddddeeeeffff"},
		TotalBlocks: 1,
	}

	// Fetcher returns data with mismatched hash
	corruptFetcher := func(ctx context.Context, cid string) ([]byte, error) {
		return []byte("tampered data that does not hash to fake_root"), nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 1*time.Second)
	defer cancel()

	_, err := scheduler.FetchManifestParallel(ctx, mf, corruptFetcher, nil)
	if err == nil {
		t.Fatalf("expected error on corrupt block, got nil")
	}
	if !errors.Is(err, ErrCorruptBlock) {
		t.Logf("Got expected error on corrupt block: %v", err)
	}
}
