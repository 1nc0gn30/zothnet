package mesh

import (
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/1nc0gn30/zothnet/pkg/onion"
)

// TopicMessage represents a received or published topic message in the decentralized mesh.
type TopicMessage struct {
	ID          string    `json:"id"`
	Topic       string    `json:"topic"`
	SenderID    string    `json:"sender_id"` // zoth:<hex-box-pub>
	SenderAlias string    `json:"sender_alias"`
	SignPubHex  string    `json:"sign_pub_hex"`
	BoxPubHex   string    `json:"box_pub_hex"`
	Timestamp   time.Time `json:"timestamp"`
	Payload     []byte    `json:"payload"`
	Content     string    `json:"content"`
	Signature   []byte    `json:"signature"`
}

// TopicEngine coordinates decentralized topic-based GossipSub channels with ambient Ed25519 signatures
// and constant 1,280-byte wire framing.
type TopicEngine struct {
	node     *Node
	mu       sync.RWMutex
	subs     map[string][]chan TopicMessage // topic -> list of subscriber channels
	seenMu   sync.Mutex
	seen     map[[32]byte]time.Time         // messageID -> seen timestamp
	maxCache int
}

// NewTopicEngine initializes a GossipSub engine attached to a mesh node.
func NewTopicEngine(node *Node) *TopicEngine {
	return &TopicEngine{
		node:     node,
		subs:     make(map[string][]chan TopicMessage),
		seen:     make(map[[32]byte]time.Time),
		maxCache: 4096,
	}
}

// NormalizeTopic validates and cleans topic names (e.g. "general", "dev", "trade").
func NormalizeTopic(topic string) (string, error) {
	clean := strings.ToLower(strings.TrimSpace(topic))
	if clean == "" {
		return "", errors.New("topic cannot be empty")
	}
	if len(clean) > 64 {
		return "", fmt.Errorf("topic name too long (%d > 64 chars)", len(clean))
	}
	return clean, nil
}

// Subscribe registers a channel to receive messages for a specific topic.
func (te *TopicEngine) Subscribe(topic string) (chan TopicMessage, error) {
	cleanTopic, err := NormalizeTopic(topic)
	if err != nil {
		return nil, err
	}

	te.mu.Lock()
	defer te.mu.Unlock()

	ch := make(chan TopicMessage, 128)
	te.subs[cleanTopic] = append(te.subs[cleanTopic], ch)
	log.Printf("[ZothNet GossipSub] Subscribed to topic: #%s", cleanTopic)
	return ch, nil
}

// Unsubscribe removes a channel subscription from a specific topic.
func (te *TopicEngine) Unsubscribe(topic string, ch chan TopicMessage) {
	cleanTopic, err := NormalizeTopic(topic)
	if err != nil {
		return
	}

	te.mu.Lock()
	defer te.mu.Unlock()

	channels, found := te.subs[cleanTopic]
	if !found {
		return
	}

	var updated []chan TopicMessage
	for _, c := range channels {
		if c != ch {
			updated = append(updated, c)
		}
	}

	if len(updated) == 0 {
		delete(te.subs, cleanTopic)
	} else {
		te.subs[cleanTopic] = updated
	}
	log.Printf("[ZothNet GossipSub] Unsubscribed from topic: #%s", cleanTopic)
}

// Publish broadcasts a signed topic message across the decentralized mesh.
func (te *TopicEngine) Publish(topic string, payload []byte) error {
	cleanTopic, err := NormalizeTopic(topic)
	if err != nil {
		return err
	}

	if te.node == nil || te.node.ID == nil {
		return errors.New("node identity not initialized")
	}

	nowNano := time.Now().UnixNano()
	alias := te.node.ID.GetAlias()
	frame, err := onion.EncodeTopicMessage(
		te.node.ID.SignPriv,
		te.node.ID.BoxPub,
		alias,
		cleanTopic,
		nowNano,
		payload,
	)
	if err != nil {
		return fmt.Errorf("failed to encode topic message: %w", err)
	}

	// Parse back own message to populate local struct and record in seen cache
	parsed, err := onion.ParseTopicMessage(frame)
	if err != nil {
		return fmt.Errorf("failed to parse self-encoded topic message: %w", err)
	}

	te.markSeen(parsed.MessageID)

	msg := TopicMessage{
		ID:          hex.EncodeToString(parsed.MessageID[:]),
		Topic:       cleanTopic,
		SenderID:    te.node.ID.NodeID(),
		SenderAlias: alias,
		SignPubHex:  te.node.ID.SignPubHex,
		BoxPubHex:   te.node.ID.BoxPubHex,
		Timestamp:   time.Unix(0, nowNano),
		Payload:     payload,
		Content:     string(payload),
		Signature:   parsed.Signature[:],
	}

	// Deliver to local subscribers
	te.dispatchLocal(msg)

	// Broadcast across all connected mesh peers
	te.broadcastFrame(frame, nil)

	log.Printf("[ZothNet GossipSub] Published message to #%s (ID: %s, %d bytes)",
		cleanTopic, msg.ID[:8]+"..", len(payload))
	return nil
}

// HandleInboundPacket processes and forwards an incoming TypeTopicMessage wire frame.
func (te *TopicEngine) HandleInboundPacket(frame onion.RawPacket, fromAddr *net.UDPAddr) error {
	parsed, err := onion.ParseTopicMessage(frame)
	if err != nil {
		return fmt.Errorf("invalid topic frame: %w", err)
	}

	// Check deduplication / anti-loop
	if te.isSeen(parsed.MessageID) {
		return nil // Already processed, suppress duplicate gossip
	}
	te.markSeen(parsed.MessageID)

	boxHex := hex.EncodeToString(parsed.BoxPub[:])
	msg := TopicMessage{
		ID:          hex.EncodeToString(parsed.MessageID[:]),
		Topic:       parsed.Topic,
		SenderID:    "zoth:" + boxHex,
		SenderAlias: parsed.Alias,
		SignPubHex:  hex.EncodeToString(parsed.SignPub[:]),
		BoxPubHex:   boxHex,
		Timestamp:   time.Unix(0, parsed.Timestamp),
		Payload:     parsed.Payload,
		Content:     string(parsed.Payload),
		Signature:   parsed.Signature[:],
	}

	// 1. Deliver locally to subscribers of this topic
	te.dispatchLocal(msg)

	// 2. Relay / Gossip forward to all connected peers except sender
	te.broadcastFrame(frame, fromAddr)

	return nil
}

// dispatchLocal delivers a message to all active subscribers of topic (and wildcard "*").
func (te *TopicEngine) dispatchLocal(msg TopicMessage) {
	te.mu.RLock()
	defer te.mu.RUnlock()

	deliver := func(channels []chan TopicMessage) {
		for _, ch := range channels {
			select {
			case ch <- msg:
			default:
				// Buffer full; drop to prevent blocking gossip engine
			}
		}
	}

	if chans, ok := te.subs[msg.Topic]; ok {
		deliver(chans)
	}
	if chans, ok := te.subs["*"]; ok {
		deliver(chans)
	}

	// Also surface to general node message subscribers for UI omnibar visibility
	if te.node != nil {
		evt := MessageEvent{
			ID:        msg.ID,
			FromID:    msg.SenderID,
			FromAlias: msg.SenderAlias,
			Content:   fmt.Sprintf("[#%s] %s", msg.Topic, msg.Content),
			IsOnion:   false,
			Timestamp: msg.Timestamp,
		}
		te.node.broadcastMessageEvent(evt)
	}
}

const (
	// DefaultGossipSubDegree is the target number of forwarding peers per topic (D = 6)
	DefaultGossipSubDegree = 6
	// MaxGossipSubDegree is the upper bound on forwarding peers (D_high = 12)
	MaxGossipSubDegree = 12
)

// broadcastFrame sends the wire packet to a bounded GossipSub degree of peers (D <= 6),
// preventing exponential broadcast storms across large networks.
func (te *TopicEngine) broadcastFrame(frame onion.RawPacket, excludeAddr *net.UDPAddr) int {
	if te.node == nil || te.node.conn == nil {
		return 0
	}

	te.node.peersMu.RLock()
	defer te.node.peersMu.RUnlock()

	var eligible []*PeerSession
	for _, peer := range te.node.peers {
		if peer.RemoteAddr == nil {
			continue
		}
		if excludeAddr != nil && peer.RemoteAddr.String() == excludeAddr.String() {
			continue // Do not echo back to sender
		}
		eligible = append(eligible, peer)
	}

	if len(eligible) == 0 {
		return 0
	}

	// Sort eligible peers by score descending to prioritize healthy/responsive relays
	sort.Slice(eligible, func(i, j int) bool {
		return eligible[i].Score > eligible[j].Score
	})

	// Bound forwarding to target degree D = 6 to prevent O(N) message explosion
	if len(eligible) > DefaultGossipSubDegree {
		eligible = eligible[:DefaultGossipSubDegree]
	}

	sentCount := 0
	for _, peer := range eligible {
		_, err := te.node.conn.WriteToUDP(frame[:], peer.RemoteAddr)
		if err == nil {
			sentCount++
			atomic.AddUint64(&te.node.Stats.PacketsSent, 1)
			atomic.AddUint64(&te.node.Stats.BytesSent, onion.PacketSize)
			if excludeAddr != nil {
				atomic.AddUint64(&te.node.Stats.PacketsRelayed, 1)
			}
		}
	}
	return sentCount
}

func (te *TopicEngine) isSeen(id [32]byte) bool {
	te.seenMu.Lock()
	defer te.seenMu.Unlock()
	_, found := te.seen[id]
	return found
}

func (te *TopicEngine) markSeen(id [32]byte) {
	te.seenMu.Lock()
	defer te.seenMu.Unlock()

	te.seen[id] = time.Now()
	if len(te.seen) > te.maxCache {
		te.pruneSeenLocked()
	}
}

func (te *TopicEngine) pruneSeenLocked() {
	cutoff := time.Now().Add(-10 * time.Minute)
	for k, t := range te.seen {
		if t.Before(cutoff) {
			delete(te.seen, k)
		}
	}
	// If still too large, prune oldest entries
	if len(te.seen) > te.maxCache {
		count := 0
		for k := range te.seen {
			delete(te.seen, k)
			count++
			if count > te.maxCache/2 {
				break
			}
		}
	}
}

// GetSubscribedTopics returns a sorted list of topics with active local subscribers.
func (te *TopicEngine) GetSubscribedTopics() []string {
	te.mu.RLock()
	defer te.mu.RUnlock()

	topics := make([]string, 0, len(te.subs))
	for t := range te.subs {
		topics = append(topics, t)
	}
	sort.Strings(topics)
	return topics
}

// HasSubscribers returns true if the specified topic currently has local listeners.
func (te *TopicEngine) HasSubscribers(topic string) bool {
	clean, err := NormalizeTopic(topic)
	if err != nil {
		return false
	}

	te.mu.RLock()
	defer te.mu.RUnlock()
	return len(te.subs[clean]) > 0
}
