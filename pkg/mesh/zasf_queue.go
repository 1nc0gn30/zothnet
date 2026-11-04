package mesh

import (
	"bytes"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/1nc0gn30/zothnet/pkg/onion"
)

const (
	// RingBufferCapacity must strictly be a power of two for bitwise mask indexing.
	RingBufferCapacity = 1024
	RingBufferMask     = RingBufferCapacity - 1
)

var (
	ErrQueueFull     = errors.New("zasf: ring buffer capacity reached")
	ErrDuplicatePkt  = errors.New("zasf: packet rejected as duplicate by bloom filter")
	ErrInvalidPacket = errors.New("zasf: invalid packet magic or frame structure")
)

// SlotState tracks the lifecycle of an individual ring buffer slot.
type SlotState uint32

const (
	SlotEmpty SlotState = iota
	SlotCommitted
)

// SlotMetadata stores indexing, destination, and lifecycle attributes in contiguous memory.
type SlotMetadata struct {
	DestPub      [32]byte // Destination X25519 public key
	EnqueuedNano int64    // Unix timestamp in nanoseconds
	ExpiresNano  int64    // Absolute expiration timestamp in nanoseconds
	Fingerprint  uint64   // 64-bit quick-check packet hash
	State        uint32   // SlotState atomic flag
	Padding      [12]byte // Cache alignment padding
}

// ZASFConfig controls memory, TTL, and baseband pacing limits for mobile store-and-forward.
type ZASFConfig struct {
	MaxTTL      time.Duration `json:"max_ttl"`
	BurstSize   int           `json:"burst_size"`
	PacingDelay time.Duration `json:"pacing_delay"`
}

// DefaultZASFConfig returns production defaults for mobile store-and-forward.
func DefaultZASFConfig() ZASFConfig {
	return ZASFConfig{
		MaxTTL:      24 * time.Hour,
		BurstSize:   16,
		PacingDelay: 8 * time.Millisecond,
	}
}

// ZASFStats provides observable metrics for the zero-allocation store-and-forward subsystem.
type ZASFStats struct {
	Enqueued uint64 `json:"enqueued"`
	Dropped  uint64 `json:"dropped"`
	Drained  uint64 `json:"drained"`
	Filtered uint64 `json:"filtered"`
	Current  int    `json:"current"`
}

// ZASFQueue manages fixed-ring packet buffering for offline or sleeping mobile peers.
// Guaranteed 0 B/op and 0 allocs/op during steady-state enqueuing, overwriting, and draining.
type ZASFQueue struct {
	cfg    ZASFConfig
	filter *EpochBloomFilter
	mu     sync.RWMutex

	// Fixed Contiguous Memory Blocks (Zero-Allocation Core)
	head     uint64
	tail     uint64
	metadata [RingBufferCapacity]SlotMetadata
	packets  [RingBufferCapacity]onion.RawPacket

	// Metrics counters
	stats struct {
		enqueued uint64
		dropped  uint64
		drained  uint64
		filtered uint64
	}
}

// NewZASFQueue allocates a sovereign 1.34 MB store-and-forward buffer.
func NewZASFQueue(cfg ZASFConfig) *ZASFQueue {
	if cfg.MaxTTL <= 0 {
		cfg.MaxTTL = 24 * time.Hour
	}
	if cfg.BurstSize <= 0 {
		cfg.BurstSize = 16
	}
	if cfg.PacingDelay <= 0 {
		cfg.PacingDelay = 8 * time.Millisecond
	}

	return &ZASFQueue{
		cfg:    cfg,
		filter: NewEpochBloomFilter(RingBufferCapacity),
	}
}

// Push buffers an inbound 1,280B Sphinx frame for an offline peer.
// Operates with 0 heap allocations in steady-state.
func (q *ZASFQueue) Push(destPub [32]byte, pkt *onion.RawPacket) error {
	if pkt == nil || !bytes.Equal(pkt[0:4], onion.MagicBytes[:]) {
		return ErrInvalidPacket
	}

	// 1. Deduplication check via Kirsch-Mitzenmacher Bloom Filter
	h1, h2 := DeriveFingerprint(pkt)
	if q.filter.AddAndCheck(h1, h2) {
		atomic.AddUint64(&q.stats.filtered, 1)
		return ErrDuplicatePkt
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	now := time.Now().UnixNano()
	slotIdx := q.head & RingBufferMask

	// 2. Overwrite check if buffer is wrapped (FIFO eviction of oldest slot)
	if (q.head - q.tail) >= RingBufferCapacity {
		atomic.AddUint64(&q.stats.dropped, 1)
		q.tail++
	}

	// 3. Direct memory copy into contiguous slot (Zero heap allocation)
	copy(q.packets[slotIdx][:], pkt[:])

	// 4. Update metadata in contiguous array
	meta := &q.metadata[slotIdx]
	meta.DestPub = destPub
	meta.EnqueuedNano = now
	meta.ExpiresNano = now + q.cfg.MaxTTL.Nanoseconds()
	meta.Fingerprint = h1
	meta.State = uint32(SlotCommitted)

	q.head++
	atomic.AddUint64(&q.stats.enqueued, 1)

	return nil
}

// DrainToSocket evacuates pending packets for a reconnected peer directly
// into a UDP socket, enforcing baseband pacing without allocating intermediate slices.
func (q *ZASFQueue) DrainToSocket(destPub [32]byte, conn *net.UDPConn, remoteAddr *net.UDPAddr) int {
	if conn == nil || remoteAddr == nil {
		return 0
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	now := time.Now().UnixNano()
	dispatched := 0
	burstCounter := 0

	for i := q.tail; i < q.head; i++ {
		slotIdx := i & RingBufferMask
		meta := &q.metadata[slotIdx]

		// Skip if empty or already drained
		if meta.State != uint32(SlotCommitted) {
			continue
		}

		// Check if packet belongs to this peer
		if !bytes.Equal(meta.DestPub[:], destPub[:]) {
			continue
		}

		// Check TTL expiration
		if now > meta.ExpiresNano {
			meta.State = uint32(SlotEmpty)
			continue
		}

		// Direct zero-copy dispatch to socket
		_, err := conn.WriteToUDP(q.packets[slotIdx][:], remoteAddr)
		if err == nil {
			dispatched++
			burstCounter++
			meta.State = uint32(SlotEmpty)
		}

		// Baseband pacing: yield CPU and throttle transmission to protect mobile receiver
		if burstCounter >= q.cfg.BurstSize {
			burstCounter = 0
			q.mu.Unlock()
			time.Sleep(q.cfg.PacingDelay)
			q.mu.Lock()
			now = time.Now().UnixNano()
		}
	}

	// Advance tail past any consecutive drained slots at the front of queue
	for q.tail < q.head {
		slotIdx := q.tail & RingBufferMask
		if q.metadata[slotIdx].State != uint32(SlotEmpty) {
			break
		}
		q.tail++
	}

	atomic.AddUint64(&q.stats.drained, uint64(dispatched))
	return dispatched
}

// DrainPackets extracts all unexpired packets for destPub into the provided slice buffer.
// Returns the number of packets extracted. Zero allocation if cap(out) >= needed.
func (q *ZASFQueue) DrainPackets(destPub [32]byte, out []onion.RawPacket) ([]onion.RawPacket, int) {
	q.mu.Lock()
	defer q.mu.Unlock()

	now := time.Now().UnixNano()
	count := 0

	for i := q.tail; i < q.head; i++ {
		slotIdx := i & RingBufferMask
		meta := &q.metadata[slotIdx]

		if meta.State != uint32(SlotCommitted) {
			continue
		}
		if !bytes.Equal(meta.DestPub[:], destPub[:]) {
			continue
		}
		if now > meta.ExpiresNano {
			meta.State = uint32(SlotEmpty)
			continue
		}

		out = append(out, q.packets[slotIdx])
		meta.State = uint32(SlotEmpty)
		count++
	}

	// Advance tail past any empty slots at the front
	for q.tail < q.head {
		slotIdx := q.tail & RingBufferMask
		if q.metadata[slotIdx].State != uint32(SlotEmpty) {
			break
		}
		q.tail++
	}

	atomic.AddUint64(&q.stats.drained, uint64(count))
	return out, count
}

// PurgeExpired clears expired slots and advances the tail pointer.
func (q *ZASFQueue) PurgeExpired() int {
	q.mu.Lock()
	defer q.mu.Unlock()

	now := time.Now().UnixNano()
	purged := 0

	for i := q.tail; i < q.head; i++ {
		slotIdx := i & RingBufferMask
		meta := &q.metadata[slotIdx]

		if meta.State == uint32(SlotCommitted) && now > meta.ExpiresNano {
			meta.State = uint32(SlotEmpty)
			purged++
		}
	}

	for q.tail < q.head {
		slotIdx := q.tail & RingBufferMask
		if q.metadata[slotIdx].State != uint32(SlotEmpty) {
			break
		}
		q.tail++
	}

	return purged
}

// EvictOldestForDest removes the oldest committed slot for destPub (to satisfy per-peer quotas).
func (q *ZASFQueue) EvictOldestForDest(destPub [32]byte) bool {
	q.mu.Lock()
	defer q.mu.Unlock()

	for i := q.tail; i < q.head; i++ {
		slotIdx := i & RingBufferMask
		meta := &q.metadata[slotIdx]
		if meta.State == uint32(SlotCommitted) && bytes.Equal(meta.DestPub[:], destPub[:]) {
			meta.State = uint32(SlotEmpty)
			atomic.AddUint64(&q.stats.dropped, 1)

			// Advance tail if possible
			for q.tail < q.head {
				idx := q.tail & RingBufferMask
				if q.metadata[idx].State != uint32(SlotEmpty) {
					break
				}
				q.tail++
			}
			return true
		}
	}
	return false
}

// PeerCount returns the count of distinct peers that currently have pending packets in the queue.
func (q *ZASFQueue) PeerCount() int {
	q.mu.RLock()
	defer q.mu.RUnlock()

	now := time.Now().UnixNano()
	seen := make(map[[32]byte]struct{})
	for i := q.tail; i < q.head; i++ {
		slotIdx := i & RingBufferMask
		meta := &q.metadata[slotIdx]
		if meta.State == uint32(SlotCommitted) && now <= meta.ExpiresNano {
			seen[meta.DestPub] = struct{}{}
		}
	}
	return len(seen)
}

// Clear flushes all ring buffer slots and resets head/tail.
func (q *ZASFQueue) Clear() {
	q.mu.Lock()
	defer q.mu.Unlock()

	for i := range q.metadata {
		q.metadata[i].State = uint32(SlotEmpty)
	}
	q.tail = 0
	q.head = 0
}

// Len returns the current count of committed, unexpired packets across all destinations.
func (q *ZASFQueue) Len() int {
	q.mu.RLock()
	defer q.mu.RUnlock()

	count := 0
	now := time.Now().UnixNano()

	for i := q.tail; i < q.head; i++ {
		slotIdx := i & RingBufferMask
		if q.metadata[slotIdx].State == uint32(SlotCommitted) && now <= q.metadata[slotIdx].ExpiresNano {
			count++
		}
	}
	return count
}

// LenForDest returns the count of committed, unexpired packets for a specific destination.
func (q *ZASFQueue) LenForDest(destPub [32]byte) int {
	q.mu.RLock()
	defer q.mu.RUnlock()

	count := 0
	now := time.Now().UnixNano()

	for i := q.tail; i < q.head; i++ {
		slotIdx := i & RingBufferMask
		meta := &q.metadata[slotIdx]
		if meta.State == uint32(SlotCommitted) &&
			bytes.Equal(meta.DestPub[:], destPub[:]) &&
			now <= meta.ExpiresNano {
			count++
		}
	}
	return count
}

// Stats returns a snapshot of store-and-forward telemetry.
func (q *ZASFQueue) Stats() ZASFStats {
	return ZASFStats{
		Enqueued: atomic.LoadUint64(&q.stats.enqueued),
		Dropped:  atomic.LoadUint64(&q.stats.dropped),
		Drained:  atomic.LoadUint64(&q.stats.drained),
		Filtered: atomic.LoadUint64(&q.stats.filtered),
		Current:  q.Len(),
	}
}
