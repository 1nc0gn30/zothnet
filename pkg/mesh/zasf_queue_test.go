package mesh

import (
	"bytes"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/1nc0gn30/zothnet/pkg/onion"
)

func newTestSphinxPacket() onion.RawPacket {
	var p onion.RawPacket
	copy(p[0:4], onion.MagicBytes[:])
	p[4] = onion.TypeOnionRoute
	_, _ = rand.Read(p[5:37])  // EphemPub
	_, _ = rand.Read(p[37:49]) // Nonce
	_, _ = rand.Read(p[49:1280])
	return p
}

func TestZASFQueue_PushAndDrain(t *testing.T) {
	cfg := DefaultZASFConfig()
	q := NewZASFQueue(cfg)

	var peerA [32]byte
	copy(peerA[:], "peer-alpha-target-00000000000001")

	var peerB [32]byte
	copy(peerB[:], "peer-beta-target-000000000000002")

	p1 := newTestSphinxPacket()
	p2 := newTestSphinxPacket()
	p3 := newTestSphinxPacket()

	if err := q.Push(peerA, &p1); err != nil {
		t.Fatalf("push p1 failed: %v", err)
	}
	if err := q.Push(peerA, &p2); err != nil {
		t.Fatalf("push p2 failed: %v", err)
	}
	if err := q.Push(peerB, &p3); err != nil {
		t.Fatalf("push p3 failed: %v", err)
	}

	if q.Len() != 3 {
		t.Fatalf("expected total len 3, got %d", q.Len())
	}
	if q.LenForDest(peerA) != 2 {
		t.Fatalf("expected peerA len 2, got %d", q.LenForDest(peerA))
	}
	if q.LenForDest(peerB) != 1 {
		t.Fatalf("expected peerB len 1, got %d", q.LenForDest(peerB))
	}

	// Test Deduplication: Pushing p1 again must be rejected
	err := q.Push(peerA, &p1)
	if !errors.Is(err, ErrDuplicatePkt) {
		t.Fatalf("expected ErrDuplicatePkt on re-pushing p1, got %v", err)
	}

	// Drain peerA
	outA, countA := q.DrainPackets(peerA, make([]onion.RawPacket, 0, 4))
	if countA != 2 {
		t.Fatalf("expected 2 packets drained for peerA, got %d", countA)
	}
	if !bytes.Equal(outA[0][:], p1[:]) || !bytes.Equal(outA[1][:], p2[:]) {
		t.Fatalf("drained packets content mismatch")
	}

	// peerB should still remain in queue
	if q.LenForDest(peerA) != 0 {
		t.Fatalf("expected peerA len 0 after drain, got %d", q.LenForDest(peerA))
	}
	if q.LenForDest(peerB) != 1 {
		t.Fatalf("expected peerB len 1, got %d", q.LenForDest(peerB))
	}

	// Drain peerB
	outB, countB := q.DrainPackets(peerB, nil)
	if countB != 1 || !bytes.Equal(outB[0][:], p3[:]) {
		t.Fatalf("expected peerB packet p3, got count %d", countB)
	}
	if q.Len() != 0 {
		t.Fatalf("expected empty queue, got %d", q.Len())
	}
}

func TestZASFQueue_CapacityWrapOverwrite(t *testing.T) {
	cfg := DefaultZASFConfig()
	q := NewZASFQueue(cfg)

	var target [32]byte
	copy(target[:], "constant-target-peer-00000000000")

	// Push RingBufferCapacity + 10 distinct packets
	pushed := 0
	targetPushes := RingBufferCapacity + 10
	for pushed < targetPushes {
		p := newTestSphinxPacket()
		err := q.Push(target, &p)
		if err == nil {
			pushed++
		} else if !errors.Is(err, ErrDuplicatePkt) {
			t.Fatalf("push at %d failed with unexpected error: %v", pushed, err)
		}
	}

	if q.Len() != RingBufferCapacity {
		t.Fatalf("expected queue capped at RingBufferCapacity %d, got %d", RingBufferCapacity, q.Len())
	}

	stats := q.Stats()
	if stats.Dropped != 10 {
		t.Fatalf("expected 10 dropped (overwritten) packets, got %d", stats.Dropped)
	}
	if stats.Enqueued != uint64(targetPushes) {
		t.Fatalf("expected %d enqueued, got %d", targetPushes, stats.Enqueued)
	}
}

func TestZASFQueue_Expiration(t *testing.T) {
	cfg := ZASFConfig{
		MaxTTL:      50 * time.Millisecond,
		BurstSize:   16,
		PacingDelay: 1 * time.Millisecond,
	}
	q := NewZASFQueue(cfg)

	var target [32]byte
	copy(target[:], "expiring-target-peer-00000000000")

	p := newTestSphinxPacket()
	_ = q.Push(target, &p)

	if q.Len() != 1 {
		t.Fatalf("expected 1 packet, got %d", q.Len())
	}

	time.Sleep(75 * time.Millisecond)

	if q.Len() != 0 {
		t.Fatalf("expected packet to expire, got len %d", q.Len())
	}

	purged := q.PurgeExpired()
	if purged != 1 {
		t.Fatalf("expected 1 purged packet, got %d", purged)
	}
}

func BenchmarkZASFQueue_Push(b *testing.B) {
	cfg := DefaultZASFConfig()
	q := NewZASFQueue(cfg)

	var target [32]byte
	copy(target[:], "benchmark-peer-target-0000000000")

	// Pre-generate packets to benchmark Push only
	packets := make([]onion.RawPacket, 1024)
	for i := range packets {
		packets[i] = newTestSphinxPacket()
	}

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		p := &packets[i%1024]
		// Mutate nonce slightly to prevent Bloom duplicate detection
		p[37] = byte(i)
		p[38] = byte(i >> 8)
		p[39] = byte(i >> 16)
		_ = q.Push(target, p)
	}
}
