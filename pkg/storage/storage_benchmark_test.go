package storage

import (
	"crypto/rand"
	"os"
	"testing"
)

func BenchmarkChunkData_100KB(b *testing.B) {
	tempDir, err := os.MkdirTemp("", "cas_bench_chunk_*")
	if err != nil {
		b.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	bs, err := NewBlockStore(tempDir)
	if err != nil {
		b.Fatal(err)
	}

	data := make([]byte, 100*1024)
	_, _ = rand.Read(data)

	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		mf, chunks, err := bs.ChunkData(data, "test.dat", "application/octet-stream")
		if err != nil || len(chunks) == 0 || mf == nil {
			b.Fatal("chunking failed")
		}
	}
}

func BenchmarkStoreAndReassemble_100KB(b *testing.B) {
	tempDir, err := os.MkdirTemp("", "cas_bench_store_reassemble_*")
	if err != nil {
		b.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	bs, err := NewBlockStore(tempDir)
	if err != nil {
		b.Fatal(err)
	}

	data := make([]byte, 100*1024)
	_, _ = rand.Read(data)

	mf, err := bs.StoreAndPublishFile(data, "doc.bin", "application/octet-stream")
	if err != nil {
		b.Fatal(err)
	}

	b.SetBytes(int64(len(data)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := bs.ReassembleFile(mf)
		if err != nil {
			b.Fatalf("ReassembleFile failed: %v", err)
		}
	}
}

func BenchmarkPutBlock_Disk(b *testing.B) {
	tempDir, err := os.MkdirTemp("", "cas_bench_put_*")
	if err != nil {
		b.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	bs, err := NewBlockStore(tempDir)
	if err != nil {
		b.Fatal(err)
	}

	payload := make([]byte, MaxBlockSize)
	_, _ = rand.Read(payload)

	b.SetBytes(int64(len(payload)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		payload[0] = byte(i)
		payload[1] = byte(i >> 8)
		_, err := bs.PutBlock(payload)
		if err != nil {
			b.Fatalf("PutBlock failed: %v", err)
		}
	}
}

func BenchmarkGetBlock_Disk(b *testing.B) {
	tempDir, err := os.MkdirTemp("", "cas_bench_get_*")
	if err != nil {
		b.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	bs, err := NewBlockStore(tempDir)
	if err != nil {
		b.Fatal(err)
	}

	payload := make([]byte, MaxBlockSize)
	_, _ = rand.Read(payload)
	blk, _ := bs.PutBlock(payload)

	b.SetBytes(int64(len(payload)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, err := bs.GetBlock(blk.CID)
		if err != nil {
			b.Fatalf("GetBlock failed: %v", err)
		}
	}
}
