package mesh

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net"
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

// Mailbox implements a zero-allocation store-and-forward buffer on ZothNet anchor nodes.
// When destination peers are sleeping or temporarily offline, intermediate relays store
// blinded onion packets in a preallocated ring buffer (ZASF). Once the peer reconnects
// and transmits a heartbeat ping, the anchor node drains the queue and dispatches all
// pending packets directly into the peer's UDP socket with baseband pacing.
type Mailbox struct {
	mu              sync.RWMutex
	config          MailboxConfig
	zasf            *ZASFQueue
	totalDispatched uint64
	totalExpired    uint64
}

// NewMailbox initializes a store-and-forward mailbox backed by the ZASF engine.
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
		zasf: NewZASFQueue(ZASFConfig{
			MaxTTL:      cfg.MaxTTL,
			BurstSize:   16,
			PacingDelay: 8 * time.Millisecond,
		}),
	}
}

// ZASF returns the underlying zero-allocation ring buffer.
func (m *Mailbox) ZASF() *ZASFQueue {
	return m.zasf
}

// Store queues an encrypted onion packet for an offline destination peer.
// Enforces max TTL, global quota, and per-peer storage quotas (dropping the oldest packet if quota is reached).
func (m *Mailbox) Store(destID string, packet onion.RawPacket) error {
	cleanDest := identity.CleanNodeID(destID)
	destBytes, err := hex.DecodeString(cleanDest)
	if err != nil || len(destBytes) != 32 {
		return fmt.Errorf("invalid destination public key for mailbox: %s", destID)
	}

	if !bytes.Equal(packet[0:4], onion.MagicBytes[:]) {
		return errors.New("invalid packet magic bytes; cannot store in mailbox")
	}

	var destPub [32]byte
	copy(destPub[:], destBytes)

	// 1. Purge expired packets
	purged := m.zasf.PurgeExpired()
	if purged > 0 {
		m.mu.Lock()
		m.totalExpired += uint64(purged)
		m.mu.Unlock()
	}

	// 2. Check global quota
	if m.zasf.Len() >= m.config.MaxTotal {
		return errors.New("mailbox global storage capacity reached")
	}

	// 3. Enforce per-peer quota: evict oldest packet for this peer if reached
	if m.zasf.LenForDest(destPub) >= m.config.QuotaPerPeer {
		m.zasf.EvictOldestForDest(destPub)
	}

	// 4. Push into zero-allocation ring buffer with Kirsch-Mitzenmacher Bloom deduplication
	if err := m.zasf.Push(destPub, &packet); err != nil {
		return err
	}

	log.Printf("[ZothNet Mailbox] Queued encrypted onion packet for offline peer %s (queue: %d/%d, total: %d)",
		cleanDest[:8]+"..", m.zasf.LenForDest(destPub), m.config.QuotaPerPeer, m.zasf.Len())

	return nil
}

// Drain removes and returns all unexpired packets queued for the specified peer upon reconnection.
func (m *Mailbox) Drain(destID string) []onion.RawPacket {
	cleanDest := identity.CleanNodeID(destID)
	destBytes, err := hex.DecodeString(cleanDest)
	if err != nil || len(destBytes) != 32 {
		return nil
	}

	var destPub [32]byte
	copy(destPub[:], destBytes)

	packets, count := m.zasf.DrainPackets(destPub, nil)
	if count > 0 {
		m.mu.Lock()
		m.totalDispatched += uint64(count)
		m.mu.Unlock()
		log.Printf("[ZothNet Mailbox] Drained %d pending packets for peer %s", count, cleanDest[:8]+"..")
	}

	return packets
}

// DrainToSocket evacuates pending packets for a reconnected peer directly into the UDP socket
// with baseband pacing and zero heap allocation.
func (m *Mailbox) DrainToSocket(destID string, conn *net.UDPConn, remoteAddr *net.UDPAddr) int {
	cleanDest := identity.CleanNodeID(destID)
	destBytes, err := hex.DecodeString(cleanDest)
	if err != nil || len(destBytes) != 32 {
		return 0
	}

	var destPub [32]byte
	copy(destPub[:], destBytes)

	dispatched := m.zasf.DrainToSocket(destPub, conn, remoteAddr)
	if dispatched > 0 {
		m.mu.Lock()
		m.totalDispatched += uint64(dispatched)
		m.mu.Unlock()
		log.Printf("[ZothNet Mailbox] Drained %d packets to socket for peer %s @ %s",
			dispatched, cleanDest[:8]+"..", remoteAddr.String())
	}

	return dispatched
}

// Peek returns the count of active, unexpired packets queued for the peer.
func (m *Mailbox) Peek(destID string) int {
	cleanDest := identity.CleanNodeID(destID)
	destBytes, err := hex.DecodeString(cleanDest)
	if err != nil || len(destBytes) != 32 {
		return 0
	}

	var destPub [32]byte
	copy(destPub[:], destBytes)

	// Purge expired slots first
	purged := m.zasf.PurgeExpired()
	if purged > 0 {
		m.mu.Lock()
		m.totalExpired += uint64(purged)
		m.mu.Unlock()
	}

	return m.zasf.LenForDest(destPub)
}

// TotalCount returns the current count of stored packets across all peers.
func (m *Mailbox) TotalCount() int {
	return m.zasf.Len()
}

// PeerCount returns the count of distinct peers with pending packets.
func (m *Mailbox) PeerCount() int {
	return m.zasf.PeerCount()
}

// PurgeExpired purges all packets past their TTL and returns the count of deleted packets.
func (m *Mailbox) PurgeExpired() int {
	purged := m.zasf.PurgeExpired()
	if purged > 0 {
		m.mu.Lock()
		m.totalExpired += uint64(purged)
		m.mu.Unlock()
	}
	return purged
}

// GetStats returns an observability snapshot.
func (m *Mailbox) GetStats() MailboxStats {
	m.mu.RLock()
	defer m.mu.RUnlock()

	zs := m.zasf.Stats()

	return MailboxStats{
		TotalStored:     zs.Current,
		TotalPeers:      m.zasf.PeerCount(),
		TotalDispatched: m.totalDispatched + zs.Drained,
		TotalExpired:    m.totalExpired + zs.Dropped,
		PerPeerCount:    make(map[string]int),
	}
}

// Clear flushes all queues.
func (m *Mailbox) Clear() {
	m.zasf.Clear()
}
