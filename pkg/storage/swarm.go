package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

var (
	ErrSwarmTimeout      = errors.New("swarm download timed out before all blocks converged")
	ErrIncompleteFile    = errors.New("cannot reassemble file: missing blocks in local store")
	ErrCorruptBlock      = errors.New("downloaded block failed cryptographic SHA-256 verification")
	ErrEmptyManifest     = errors.New("manifest contains no blocks")
)

// SwarmProgress tracks parallel file download progress across the mesh
type SwarmProgress struct {
	RootCID         string  `json:"root_cid"`
	FileName        string  `json:"file_name"`
	TotalBlocks     int     `json:"total_blocks"`
	CompletedBlocks int     `json:"completed_blocks"`
	TotalBytes      int64   `json:"total_bytes"`
	DownloadedBytes int64   `json:"downloaded_bytes"`
	PercentComplete float64 `json:"percent_complete"`
	SpeedBps        int64   `json:"speed_bps"`
	ElapsedMs       int64   `json:"elapsed_ms"`
}

// BlockFetchFunc is the callback signature to fetch a block CID from the mesh
type BlockFetchFunc func(ctx context.Context, cid string) ([]byte, error)

// SwarmScheduler orchestrates concurrent multi-peer chunk downloading
type SwarmScheduler struct {
	store       *BlockStore
	concurrency int
}

// NewSwarmScheduler creates a new parallel swarm download manager
func NewSwarmScheduler(store *BlockStore, concurrency int) *SwarmScheduler {
	if concurrency <= 0 {
		concurrency = 6
	}
	return &SwarmScheduler{
		store:       store,
		concurrency: concurrency,
	}
}

// ChunkData splits a byte buffer into ordered <= 1,200 byte blocks and builds a FileManifest
func (bs *BlockStore) ChunkData(data []byte, fileName string, mimeType string) (*FileManifest, [][]byte, error) {
	if len(data) == 0 {
		return nil, nil, errors.New("data buffer cannot be empty")
	}

	var blockCIDs []string
	var rawBlocks [][]byte
	var totalSize int64

	for offset := 0; offset < len(data); offset += MaxBlockSize {
		end := offset + MaxBlockSize
		if end > len(data) {
			end = len(data)
		}
		chunk := data[offset:end]
		cid := ComputeBlockCID(chunk)
		blockCIDs = append(blockCIDs, cid)
		rawBlocks = append(rawBlocks, chunk)
		totalSize += int64(len(chunk))
	}

	mf := FileManifest{
		RootCID:     ComputeManifestRootCID(blockCIDs),
		FileName:    fileName,
		FileSize:    totalSize,
		MimeType:    mimeType,
		BlockCIDs:   blockCIDs,
		TotalBlocks: len(blockCIDs),
		CreatedAt:   time.Now().UTC(),
	}

	return &mf, rawBlocks, nil
}

// StoreAndPublishFile chunks a file, saves all blocks + manifest into local CAS, and returns the manifest
func (bs *BlockStore) StoreAndPublishFile(data []byte, fileName string, mimeType string) (*FileManifest, error) {
	mf, chunks, err := bs.ChunkData(data, fileName, mimeType)
	if err != nil {
		return nil, err
	}

	for _, chunk := range chunks {
		if _, err := bs.PutBlock(chunk); err != nil {
			return nil, fmt.Errorf("failed to put block: %w", err)
		}
	}

	savedMf, err := bs.PutManifest(*mf)
	if err != nil {
		return nil, fmt.Errorf("failed to put manifest: %w", err)
	}

	return savedMf, nil
}

// ReassembleFile reads all blocks of a manifest in sequence from local store and reconstructs the byte buffer
func (bs *BlockStore) ReassembleFile(manifest *FileManifest) ([]byte, error) {
	if manifest == nil || len(manifest.BlockCIDs) == 0 {
		return nil, ErrEmptyManifest
	}

	var buf bytes.Buffer
	for idx, cid := range manifest.BlockCIDs {
		data, _, err := bs.GetBlock(cid)
		if err != nil {
			return nil, fmt.Errorf("%w: block %d (%s)", ErrIncompleteFile, idx, cid)
		}
		buf.Write(data)
	}

	return buf.Bytes(), nil
}

// FetchManifestParallel retrieves all missing blocks of a manifest concurrently across the swarm
func (s *SwarmScheduler) FetchManifestParallel(
	ctx context.Context,
	manifest *FileManifest,
	fetchFunc BlockFetchFunc,
	onProgress func(SwarmProgress),
) ([]byte, error) {
	if manifest == nil || len(manifest.BlockCIDs) == 0 {
		return nil, ErrEmptyManifest
	}

	// 1. Identify which blocks are already present in local store
	type blockTask struct {
		index int
		cid   string
	}

	var missingTasks []blockTask
	var completedCount int
	var completedBytes int64

	for idx, cid := range manifest.BlockCIDs {
		if s.store.HasBlock(cid) {
			completedCount++
			if blkData, _, err := s.store.GetBlock(cid); err == nil {
				completedBytes += int64(len(blkData))
			}
		} else {
			missingTasks = append(missingTasks, blockTask{index: idx, cid: cid})
		}
	}

	startTime := time.Now()

	emitProgress := func() {
		if onProgress == nil {
			return
		}
		elapsed := time.Since(startTime)
		elapsedMs := elapsed.Milliseconds()
		var speed int64
		if elapsed.Seconds() > 0 {
			speed = int64(float64(completedBytes) / elapsed.Seconds())
		}
		percent := 0.0
		if manifest.TotalBlocks > 0 {
			percent = (float64(completedCount) / float64(manifest.TotalBlocks)) * 100.0
		}

		onProgress(SwarmProgress{
			RootCID:         manifest.RootCID,
			FileName:        manifest.FileName,
			TotalBlocks:     manifest.TotalBlocks,
			CompletedBlocks: completedCount,
			TotalBytes:      manifest.FileSize,
			DownloadedBytes: completedBytes,
			PercentComplete: percent,
			SpeedBps:        speed,
			ElapsedMs:       elapsedMs,
		})
	}

	emitProgress()

	// If all blocks already present, reassemble and return immediately
	if len(missingTasks) == 0 {
		return s.store.ReassembleFile(manifest)
	}

	// 2. Worker pool distribution
	taskChan := make(chan blockTask, len(missingTasks))
	for _, t := range missingTasks {
		taskChan <- t
	}
	close(taskChan)

	var workerWg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error

	workers := s.concurrency
	if workers > len(missingTasks) {
		workers = len(missingTasks)
	}

	for w := 0; w < workers; w++ {
		workerWg.Add(1)
		go func() {
			defer workerWg.Done()

			for task := range taskChan {
				select {
				case <-ctx.Done():
					mu.Lock()
					if firstErr == nil {
						firstErr = ctx.Err()
					}
					mu.Unlock()
					return
				default:
				}

				// Retry up to 3 times per block
				var blockData []byte
				var fetchErr error
				for attempt := 0; attempt < 3; attempt++ {
					blockData, fetchErr = fetchFunc(ctx, task.cid)
					if fetchErr == nil && blockData != nil {
						// Verify cryptographic CID hash
						computed := ComputeBlockCID(blockData)
						if computed == task.cid {
							break
						}
						fetchErr = ErrCorruptBlock
					}
					time.Sleep(50 * time.Millisecond)
				}

				if fetchErr != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = fmt.Errorf("failed fetching block %s: %w", task.cid, fetchErr)
					}
					mu.Unlock()
					return
				}

				// Store verified block into CAS
				if _, err := s.store.PutBlock(blockData); err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = fmt.Errorf("failed saving block %s: %w", task.cid, err)
					}
					mu.Unlock()
					return
				}

				mu.Lock()
				completedCount++
				completedBytes += int64(len(blockData))
				emitProgress()
				mu.Unlock()
			}
		}()
	}

	workerWg.Wait()

	if firstErr != nil {
		return nil, firstErr
	}

	// Store manifest in store as well if not present
	_, _ = s.store.PutManifest(*manifest)

	// Reassemble file
	return s.store.ReassembleFile(manifest)
}
