package mesh

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/1nc0gn30/zothnet/pkg/identity"
	"github.com/1nc0gn30/zothnet/pkg/onion"
)

const (
	// DefaultMailboxTTL is the maximum time an encrypted packet is retained for an offline peer (24 hours).
	DefaultMailboxTTL = 24 * time.Hour

	// DefaultMailboxQuota is the maximum number of queued packets retained per peer.
	DefaultMailboxQuota = 50

	// DefaultMaxTotalMailboxPackets is the global safety threshold across all offline peers on an anchor node.
	DefaultMaxTotalMailboxPackets = 5000
)

// MailboxConfig defines storage constraints for store-and-forward onion packets.
type MailboxConfig struct {
	MaxTTL       time.Duration `json:"max_ttl"`
	QuotaPerPeer int           `json:"quota_per_peer"`
	MaxTotal     int           `json:"max_total"`
}

// DefaultMailboxConfig returns production-ready storage parameters.
func DefaultMailboxConfig() MailboxConfig {
	return MailboxConfig{
		MaxTTL:       DefaultMailboxTTL,
		QuotaPerPeer: DefaultMailboxQuota,
		MaxTotal:     DefaultMaxTotalMailboxPackets,
	}
}

// StoredPacket represents an encrypted onion wire frame held for an offline peer.
type StoredPacket struct {
	ID        string          `json:"id"`
	DestHex   string          `json:"dest_hex"`
	Packet    onion.RawPacket `json:"-"`
	StoredAt  time.Time       `json:"stored_at"`
	ExpiresAt time.Time       `json:"expires_at"`
}

// MailboxStats provides observable metrics for the store-and-forward subsystem.
type MailboxStats struct {
	TotalStored     int            `json:"total_stored"`
	TotalPeers      int            `json:"total_peers"`
	TotalDispatched uint64         `json:"total_dispatched"`
	TotalExpired    uint64         `json:"total_expired"`
	PerPeerCount    map[string]int `json:"per_peer_count"`
}

// Mailbox implements an ephemeral store-and-forward buffer on ZothNet anchor nodes.
// When destination peers are sleeping or temporarily offline, intermediate relays store
// blinded onion packets. Once the peer reconnects and transmits a heartbeat ping,
// the anchor node drains the queue and dispatches all pending packets to the peer.
type Mailbox struct {
	mu              sync.RWMutex
	config          MailboxConfig
	queues          map[string][]*StoredPacket // destHex -> FIFO slice of packets
	totalDispatched uint64
	totalExpired    uint64
}

// NewMailbox initializes a store-and-forward mailbox with the specified configuration.
func NewMailbox(cfg MailboxConfig) *Mailbox {
	if cfg.MaxTTL <= 0 {
		cfg.MaxTTL = DefaultMailboxTTL
	}
	if cfg.QuotaPerPeer <= 0 {
		cfg.QuotaPerPeer = DefaultMailboxQuota
	}
	if cfg.MaxTotal <= 0 {
		cfg.MaxTotal = DefaultMaxTotalMailboxPackets
	}

	return &Mailbox{
		config: cfg,
		queues: make(map[string][]*StoredPacket),
	}
}

// Store queues an encrypted onion packet for an offline destination peer.
// Enforces max TTL and per-peer storage quotas (dropping the oldest packet if quota is reached).
func (m *Mailbox) Store(destID string, packet onion.RawPacket) error {
	cleanDest := identity.CleanNodeID(destID)
	destBytes, err := hex.DecodeString(cleanDest)
	if err != nil || len(destBytes) != 32 {
		return fmt.Errorf("invalid destination public key for mailbox: %s", destID)
	}

	if !bytes.Equal(packet[0:4], onion.MagicBytes[:]) {
		return errors.New("invalid packet magic bytes; cannot store in mailbox")
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()

	// 1. Purge expired packets for this peer first
	m.purgePeerExpiredLocked(cleanDest, now)

	// 2. Check global quota
	if m.totalStoredLocked() >= m.config.MaxTotal {
		m.purgeAllExpiredLocked(now)
		if m.totalStoredLocked() >= m.config.MaxTotal {
			return errors.New("mailbox global storage capacity reached")
		}
	}

	// 3. Enforce per-peer quota: if queue full, evict oldest (FIFO)
	q := m.queues[cleanDest]
	if len(q) >= m.config.QuotaPerPeer {
		// Evict oldest
		q = q[1:]
		m.queues[cleanDest] = q
	}

	// 4. Create record
	stored := &StoredPacket{
		ID:        fmt.Sprintf("mbx-%d", now.UnixNano()),
		DestHex:   cleanDest,
		Packet:    packet,
		StoredAt:  now,
		ExpiresAt: now.Add(m.config.MaxTTL),
	}

	m.queues[cleanDest] = append(m.queues[cleanDest], stored)
	log.Printf("[ZothNet Mailbox] Queued encrypted onion packet for offline peer %s (queue: %d/%d, expires: %s)",
		cleanDest[:8]+"..", len(m.queues[cleanDest]), m.config.QuotaPerPeer, stored.ExpiresAt.Format("15:04:05"))

	return nil
}

// Drain removes and returns all unexpired packets queued for the specified peer upon reconnection.
func (m *Mailbox) Drain(destID string) []onion.RawPacket {
	cleanDest := identity.CleanNodeID(destID)

	m.mu.Lock()
	defer m.mu.Unlock()

	q, found := m.queues[cleanDest]
	if !found || len(q) == 0 {
		return nil
	}

	now := time.Now()
	var validPackets []onion.RawPacket

	for _, sp := range q {
		if now.After(sp.ExpiresAt) {
			m.totalExpired++
		} else {
			validPackets = append(validPackets, sp.Packet)
		}
	}

	delete(m.queues, cleanDest)
	m.totalDispatched += uint64(len(validPackets))

	log.Printf("[ZothNet Mailbox] Drained %d pending packets for peer %s", len(validPackets), cleanDest[:8]+"..")
	return validPackets
}

// Peek returns the count of active, unexpired packets queued for the peer.
func (m *Mailbox) Peek(destID string) int {
	cleanDest := identity.CleanNodeID(destID)

	m.mu.Lock()
	defer m.mu.Unlock()

	m.purgePeerExpiredLocked(cleanDest, time.Now())
	return len(m.queues[cleanDest])
}

// TotalCount returns the current count of stored packets across all peers.
func (m *Mailbox) TotalCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.totalStoredLocked()
}

// PeerCount returns the count of distinct peers with pending packets.
func (m *Mailbox) PeerCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.queues)
}

// PurgeExpired purges all packets past their TTL and returns the count of deleted packets.
func (m *Mailbox) PurgeExpired() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.purgeAllExpiredLocked(time.Now())
}

// GetStats returns an observability snapshot.
func (m *Mailbox) GetStats() MailboxStats {
	m.mu.RLock()
	defer m.mu.RUnlock()

	peerCounts := make(map[string]int, len(m.queues))
	for peer, q := range m.queues {
		peerCounts[peer] = len(q)
	}

	return MailboxStats{
		TotalStored:     m.totalStoredLocked(),
		TotalPeers:      len(m.queues),
		TotalDispatched: m.totalDispatched,
		TotalExpired:    m.totalExpired,
		PerPeerCount:    peerCounts,
	}
}

// Clear flushes all queues.
func (m *Mailbox) Clear() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.queues = make(map[string][]*StoredPacket)
}

func (m *Mailbox) totalStoredLocked() int {
	total := 0
	for _, q := range m.queues {
		total += len(q)
	}
	return total
}

func (m *Mailbox) purgePeerExpiredLocked(destHex string, now time.Time) int {
	q, found := m.queues[destHex]
	if !found {
		return 0
	}

	var active []*StoredPacket
	purged := 0
	for _, sp := range q {
		if now.After(sp.ExpiresAt) {
			purged++
			m.totalExpired++
		} else {
			active = append(active, sp)
		}
	}

	if len(active) == 0 {
		delete(m.queues, destHex)
	} else {
		m.queues[destHex] = active
	}
	return purged
}

func (m *Mailbox) purgeAllExpiredLocked(now time.Time) int {
	totalPurged := 0
	for dest := range m.queues {
		totalPurged += m.purgePeerExpiredLocked(dest, now)
	}
	return totalPurged
}
