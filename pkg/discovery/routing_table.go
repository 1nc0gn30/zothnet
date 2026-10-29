package discovery

import (
	"bytes"
	"encoding/hex"
	"math/bits"
	"net"
	"sort"
	"sync"
	"time"
)

// BucketSize is the Kademlia k-bucket capacity
const BucketSize = 20

// NumBuckets is the number of k-buckets for a 256-bit key space
const NumBuckets = 256

// Contact represents a known node in the DHT routing table
type Contact struct {
	BoxPub           [32]byte     `json:"box_pub"`
	NodeID           string       `json:"node_id"`
	Alias            string       `json:"alias"`
	RemoteAddr       *net.UDPAddr `json:"remote_addr"`
	LastSeen         time.Time    `json:"last_seen"`
	LatencyMs        int64        `json:"latency_ms"`
	Score            float64      `json:"score"`
	PingsSent        uint64       `json:"pings_sent"`
	PingsRecv        uint64       `json:"pings_recv"`
	ConsecutiveFails int          `json:"consecutive_fails"`
	IsAnchor         bool         `json:"is_anchor"`
}

// XORDistance returns the bitwise XOR distance between two 32-byte keys
func XORDistance(a, b [32]byte) [32]byte {
	var dist [32]byte
	for i := 0; i < 32; i++ {
		dist[i] = a[i] ^ b[i]
	}
	return dist
}

// CommonPrefixLen returns the number of leading zero bits in XOR(a, b) (0 to 256)
func CommonPrefixLen(a, b [32]byte) int {
	prefix := 0
	for i := 0; i < 32; i++ {
		x := a[i] ^ b[i]
		if x == 0 {
			prefix += 8
		} else {
			prefix += bits.LeadingZeros8(x)
			break
		}
	}
	return prefix
}

// CompareDistance compares distance from target to a vs distance to b.
// Returns -1 if a is closer, 1 if b is closer, 0 if equal.
func CompareDistance(target, a, b [32]byte) int {
	for i := 0; i < 32; i++ {
		da := a[i] ^ target[i]
		db := b[i] ^ target[i]
		if da < db {
			return -1
		} else if da > db {
			return 1
		}
	}
	return 0
}

// BucketIndex returns the k-bucket index for target relative to self (0 to 255).
// If target == self, returns -1.
func BucketIndex(self, target [32]byte) int {
	cpl := CommonPrefixLen(self, target)
	if cpl >= 256 {
		return -1
	}
	return cpl
}

// KBucket holds up to BucketSize contacts sharing a common prefix length
type KBucket struct {
	contacts []Contact
}

// RoutingTable manages distributed node routing information partitioned into 256 k-buckets
type RoutingTable struct {
	SelfPub [32]byte
	buckets [NumBuckets]*KBucket
	mu      sync.RWMutex
}

// NewRoutingTable creates an empty routing table for selfPub
func NewRoutingTable(selfPub [32]byte) *RoutingTable {
	rt := &RoutingTable{
		SelfPub: selfPub,
	}
	for i := 0; i < NumBuckets; i++ {
		rt.buckets[i] = &KBucket{contacts: make([]Contact, 0, BucketSize)}
	}
	return rt
}

// AddOrUpdate inserts a new contact or refreshes an existing one
func (rt *RoutingTable) AddOrUpdate(c Contact) bool {
	if bytes.Equal(c.BoxPub[:], rt.SelfPub[:]) {
		return false // Cannot add self
	}

	if c.NodeID == "" {
		c.NodeID = "zoth:" + hex.EncodeToString(c.BoxPub[:])
	}

	bIdx := BucketIndex(rt.SelfPub, c.BoxPub)
	if bIdx < 0 || bIdx >= NumBuckets {
		return false
	}

	rt.mu.Lock()
	defer rt.mu.Unlock()

	bucket := rt.buckets[bIdx]

	// Check if already in bucket
	for i, existing := range bucket.contacts {
		if bytes.Equal(existing.BoxPub[:], c.BoxPub[:]) {
			// Update existing contact and move to end (MRU)
			if c.RemoteAddr != nil {
				existing.RemoteAddr = c.RemoteAddr
			}
			if c.Alias != "" {
				existing.Alias = c.Alias
			}
			if !c.LastSeen.IsZero() {
				existing.LastSeen = c.LastSeen
			}
			if c.LatencyMs > 0 {
				existing.LatencyMs = c.LatencyMs
			}
			if c.Score > 0 {
				existing.Score = c.Score
			}
			if c.PingsSent > 0 {
				existing.PingsSent = c.PingsSent
			}
			if c.PingsRecv > 0 {
				existing.PingsRecv = c.PingsRecv
			}
			existing.ConsecutiveFails = c.ConsecutiveFails
			if c.IsAnchor {
				existing.IsAnchor = true
			}

			// Move to end of slice
			bucket.contacts = append(append(bucket.contacts[:i], bucket.contacts[i+1:]...), existing)
			return true
		}
	}

	// Not in bucket: add if space available
	if len(bucket.contacts) < BucketSize {
		bucket.contacts = append(bucket.contacts, c)
		return true
	}

	// Bucket is full: if oldest contact is stale or failing, replace it
	oldest := bucket.contacts[0]
	if oldest.ConsecutiveFails >= 3 || time.Since(oldest.LastSeen) > 3*time.Minute {
		bucket.contacts = append(bucket.contacts[1:], c)
		return true
	}

	return false
}

// Get retrieves a contact by BoxPub
func (rt *RoutingTable) Get(pub [32]byte) (*Contact, bool) {
	bIdx := BucketIndex(rt.SelfPub, pub)
	if bIdx < 0 || bIdx >= NumBuckets {
		return nil, false
	}

	rt.mu.RLock()
	defer rt.mu.RUnlock()

	bucket := rt.buckets[bIdx]
	for _, c := range bucket.contacts {
		if bytes.Equal(c.BoxPub[:], pub[:]) {
			copyC := c
			return &copyC, true
		}
	}
	return nil, false
}

// GetByHex retrieves a contact by hex string
func (rt *RoutingTable) GetByHex(hexKey string) (*Contact, bool) {
	pubBytes, err := hex.DecodeString(hexKey)
	if err != nil || len(pubBytes) != 32 {
		return nil, false
	}
	var pub [32]byte
	copy(pub[:], pubBytes)
	return rt.Get(pub)
}

// Remove deletes a contact by BoxPub
func (rt *RoutingTable) Remove(pub [32]byte) bool {
	bIdx := BucketIndex(rt.SelfPub, pub)
	if bIdx < 0 || bIdx >= NumBuckets {
		return false
	}

	rt.mu.Lock()
	defer rt.mu.Unlock()

	bucket := rt.buckets[bIdx]
	for i, c := range bucket.contacts {
		if bytes.Equal(c.BoxPub[:], pub[:]) {
			bucket.contacts = append(bucket.contacts[:i], bucket.contacts[i+1:]...)
			return true
		}
	}
	return false
}

// Closest finds up to `count` contacts closest to the target in XOR metric
func (rt *RoutingTable) Closest(target [32]byte, count int) []Contact {
	if count <= 0 {
		return nil
	}

	rt.mu.RLock()
	defer rt.mu.RUnlock()

	// Gather all candidates
	var candidates []Contact
	for _, b := range rt.buckets {
		candidates = append(candidates, b.contacts...)
	}

	// Sort candidates by XOR distance to target
	sort.Slice(candidates, func(i, j int) bool {
		cmp := CompareDistance(target, candidates[i].BoxPub, candidates[j].BoxPub)
		if cmp != 0 {
			return cmp < 0
		}
		// Tie-break with score
		return candidates[i].Score > candidates[j].Score
	})

	if len(candidates) > count {
		candidates = candidates[:count]
	}

	result := make([]Contact, len(candidates))
	copy(result, candidates)
	return result
}

// AllContacts returns a flat slice of all known contacts
func (rt *RoutingTable) AllContacts() []Contact {
	rt.mu.RLock()
	defer rt.mu.RUnlock()

	var all []Contact
	for _, b := range rt.buckets {
		all = append(all, b.contacts...)
	}
	return all
}

// Size returns total number of contacts stored across all buckets
func (rt *RoutingTable) Size() int {
	rt.mu.RLock()
	defer rt.mu.RUnlock()

	total := 0
	for _, b := range rt.buckets {
		total += len(b.contacts)
	}
	return total
}

// BucketStats returns the number of contacts per bucket index (0..255)
func (rt *RoutingTable) BucketStats() map[int]int {
	rt.mu.RLock()
	defer rt.mu.RUnlock()

	stats := make(map[int]int)
	for i, b := range rt.buckets {
		if len(b.contacts) > 0 {
			stats[i] = len(b.contacts)
		}
	}
	return stats
}

// GetBestPeers returns the highest-scoring peers with low latency for onion mixnet routing
func (rt *RoutingTable) GetBestPeers(count int) []Contact {
	all := rt.AllContacts()
	if len(all) == 0 {
		return nil
	}

	// Filter out peers without endpoints or dead peers
	var valid []Contact
	for _, c := range all {
		if c.RemoteAddr != nil && c.ConsecutiveFails < 3 {
			valid = append(valid, c)
		}
	}

	// Sort by Score DESC, LatencyMs ASC
	sort.Slice(valid, func(i, j int) bool {
		if valid[i].Score != valid[j].Score {
			return valid[i].Score > valid[j].Score
		}
		return valid[i].LatencyMs < valid[j].LatencyMs
	})

	if len(valid) > count {
		valid = valid[:count]
	}
	return valid
}

// CalculateScore computes a normalized 0-100 peer quality score based on latency,
// responsiveness/success rate, recency, and failure count.
func CalculateScore(latencyMs int64, lastSeen time.Time, pingsSent uint64, pingsRecv uint64, fails int) float64 {
	if pingsSent == 0 && pingsRecv == 0 {
		return 50.0 // Baseline initial score
	}
	if pingsSent < pingsRecv {
		pingsSent = pingsRecv
	}

	var score float64 = 0.0

	// 1. Latency Component (Max 40 pts)
	if latencyMs <= 0 {
		latencyMs = 1
	}
	if latencyMs <= 25 {
		score += 40.0
	} else if latencyMs <= 50 {
		score += 35.0
	} else if latencyMs <= 100 {
		score += 28.0
	} else if latencyMs <= 200 {
		score += 20.0
	} else if latencyMs <= 350 {
		score += 10.0
	} else {
		rem := 40.0 - float64(latencyMs)/15.0
		if rem > 0 {
			score += rem
		}
	}

	// 2. Reliability / Packet Success Rate (Max 40 pts)
	if pingsSent > 0 {
		ratio := float64(pingsRecv) / float64(pingsSent)
		if ratio > 1.0 {
			ratio = 1.0
		}
		score += 40.0 * ratio
	}

	// 3. Freshness / Recency Component (Max 20 pts)
	elapsed := time.Since(lastSeen)
	if elapsed <= 20*time.Second {
		score += 20.0
	} else if elapsed <= 45*time.Second {
		score += 15.0
	} else if elapsed <= 90*time.Second {
		score += 8.0
	} else if elapsed <= 180*time.Second {
		score += 3.0
	}

	// 4. Penalty for Consecutive Failures
	if fails > 0 {
		penalty := float64(fails) * 15.0
		score -= penalty
	}

	if score < 0 {
		score = 0
	}
	if score > 100 {
		score = 100
	}

	return score
}
