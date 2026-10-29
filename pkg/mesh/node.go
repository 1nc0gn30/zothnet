package mesh

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/1nc0gn30/zothnet/pkg/crypto"
	"github.com/1nc0gn30/zothnet/pkg/discovery"
	"github.com/1nc0gn30/zothnet/pkg/identity"
	"github.com/1nc0gn30/zothnet/pkg/onion"
)

// MessageEvent represents an incoming decrypted mesh message
type MessageEvent struct {
	ID        string    `json:"id"`
	FromID    string    `json:"from_id"`
	FromAlias string    `json:"from_alias"`
	Content   string    `json:"content"`
	IsOnion   bool      `json:"is_onion"`
	Timestamp time.Time `json:"timestamp"`
}

// PeerInfo represents a live peer in the mesh
type PeerInfo struct {
	NodeID    string    `json:"node_id"`
	ShortID   string    `json:"short_id"`
	Alias     string    `json:"alias"`
	Endpoint  string    `json:"endpoint"`
	LatencyMs int64     `json:"latency_ms"`
	LastSeen  time.Time `json:"last_seen"`
}

// Node represents the autonomous ZothNet mesh node
type Node struct {
	ID        *identity.Identity
	ListenUDP int
	conn      *net.UDPConn
	beacon    *discovery.Broadcaster
	guard     *onion.Guard

	// Peer sessions (keyed by clean hex BoxPub)
	peersMu sync.RWMutex
	peers   map[string]*PeerSession

	// Message subscribers
	subMu sync.RWMutex
	subs  []chan MessageEvent

	// Packet stats
	Stats struct {
		PacketsSent     uint64 `json:"packets_sent"`
		PacketsReceived uint64 `json:"packets_received"`
		PacketsRelayed  uint64 `json:"packets_relayed"`
		BytesSent       uint64 `json:"bytes_sent"`
		BytesReceived   uint64 `json:"bytes_received"`
	}

	ctx    context.Context
	cancel context.CancelFunc
}

// PeerSession holds ephemeral keys and network address for a connected node
type PeerSession struct {
	NodeID     string
	BoxPub     [32]byte
	Alias      string
	RemoteAddr *net.UDPAddr
	SharedKey  [32]byte
	LastSeen   time.Time
	LatencyMs  int64
}

// NewNode initializes a sovereign ZothNet mesh node
func NewNode(id *identity.Identity, port int) (*Node, error) {
	if port <= 0 {
		port = discovery.DefaultBeaconPort
	}

	ctx, cancel := context.WithCancel(context.Background())
	beacon := discovery.NewBroadcaster(id, port)

	node := &Node{
		ID:        id,
		ListenUDP: port,
		beacon:    beacon,
		guard:     onion.NewGuard(),
		peers:     make(map[string]*PeerSession),
		ctx:       ctx,
		cancel:    cancel,
	}

	return node, nil
}

// Start boots the mesh node, binds UDP listeners, and connects to peers
func (n *Node) Start() error {
	addr := &net.UDPAddr{
		Port: n.ListenUDP,
		IP:   net.IPv4zero,
	}

	conn, err := net.ListenUDP("udp4", addr)
	if err != nil {
		return fmt.Errorf("failed to bind ZothNet UDP socket on port %d: %w", n.ListenUDP, err)
	}
	n.conn = conn

	// Start background beacon broadcasting
	n.beacon.Start()

	// Inbound packet routing loop
	go n.readPacketLoop()

	log.Printf("[ZothNet] Sovereign node online | Address: %s (%s) | Listening on UDP :%d", n.ID.NodeID(), n.ID.Alias, n.ListenUDP)
	return nil
}

// Stop shuts down the node cleanly
func (n *Node) Stop() {
	n.cancel()
	if n.beacon != nil {
		n.beacon.Stop()
	}
	if n.conn != nil {
		_ = n.conn.Close()
	}
}

// Subscribe returns a channel receiving decrypted incoming messages
func (n *Node) Subscribe() chan MessageEvent {
	n.subMu.Lock()
	defer n.subMu.Unlock()
	ch := make(chan MessageEvent, 64)
	n.subs = append(n.subs, ch)
	return ch
}

func (n *Node) broadcastMessageEvent(evt MessageEvent) {
	n.subMu.RLock()
	defer n.subMu.RUnlock()
	for _, ch := range n.subs {
		select {
		case ch <- evt:
		default:
		}
	}
}

// ConnectManual allows connecting to a remote peer by IP:Port
func (n *Node) ConnectManual(endpoint string) error {
	udpAddr, err := net.ResolveUDPAddr("udp4", endpoint)
	if err != nil {
		return fmt.Errorf("invalid endpoint: %w", err)
	}

	// Send an immediate beacon probe
	beaconPacket, err := onion.EncodeBeacon(n.ID.BoxPub, uint16(n.ListenUDP), n.ID.Alias)
	if err != nil {
		return err
	}
	_, err = n.conn.WriteToUDP(beaconPacket[:], udpAddr)
	return err
}

// readPacketLoop ingests fixed 1280-byte wire frames and dispatches them
func (n *Node) readPacketLoop() {
	buf := make([]byte, onion.PacketSize*2)
	for {
		select {
		case <-n.ctx.Done():
			return
		default:
		}

		bytesRead, remoteAddr, err := n.conn.ReadFromUDP(buf)
		if err != nil {
			if n.ctx.Err() != nil {
				return
			}
			time.Sleep(10 * time.Millisecond)
			continue
		}

		if bytesRead < onion.PacketSize {
			continue // Drop undersized/malformed packets
		}

		n.Stats.PacketsReceived++
		n.Stats.BytesReceived += uint64(bytesRead)

		var frame onion.RawPacket
		copy(frame[:], buf[:onion.PacketSize])

		// Protocol Guard: Anti-Replay, Token-Bucket Rate Limiter & IP Ban check
		if !n.guard.ValidateInbound(remoteAddr, frame) {
			continue // Drop replayed, flooded, or banned packets
		}

		// Inspect packet type
		packetType := frame[4]
		switch packetType {
		case onion.TypeBeacon:
			pub, port, alias, err := onion.ParseBeacon(frame)
			if err == nil && !bytes.Equal(pub[:], n.ID.BoxPub[:]) {
				addrCopy := *remoteAddr
				if port > 0 {
					addrCopy.Port = int(port)
				}
				hexKey := hex.EncodeToString(pub[:])
				n.peersMu.Lock()
				existing, found := n.peers[hexKey]
				now := time.Now()
				if !found {
					shared, _ := crypto.ComputeSharedSecret(n.ID.BoxPriv, pub)
					n.peers[hexKey] = &PeerSession{
						NodeID:     "zoth:" + hexKey,
						BoxPub:     pub,
						Alias:      alias,
						RemoteAddr: &addrCopy,
						SharedKey:  shared,
						LastSeen:   now,
					}
					log.Printf("[ZothNet Discovery] Peered with %s (%s) @ %s", hexKey[:10]+"..", alias, addrCopy.String())
				} else {
					existing.RemoteAddr = &addrCopy
					existing.LastSeen = now
					if alias != "" {
						existing.Alias = alias
					}
				}
				n.peersMu.Unlock()
			}

		case onion.TypeDirectData:
			n.handleDirectData(frame, remoteAddr)

		case onion.TypeOnionRoute:
			n.handleOnionRoute(frame)
		}
	}
}

func (n *Node) handleDirectData(frame onion.RawPacket, remoteAddr *net.UDPAddr) {
	var senderPub [32]byte
	copy(senderPub[:], frame[5:37])
	hexKey := hex.EncodeToString(senderPub[:])

	n.peersMu.RLock()
	session, exists := n.peers[hexKey]
	n.peersMu.RUnlock()

	var sharedKey [32]byte
	var alias string
	if exists {
		sharedKey = session.SharedKey
		alias = session.Alias
		session.LastSeen = time.Now()
	} else {
		computed, err := crypto.ComputeSharedSecret(n.ID.BoxPriv, senderPub)
		if err != nil {
			return
		}
		sharedKey = computed
		alias = "Peer-" + hexKey[:6]
	}

	_, subtype, content, err := onion.DecodeDirectData(frame, sharedKey)
	if err != nil {
		return
	}

	if subtype == onion.SubtypeChat {
		evt := MessageEvent{
			ID:        fmt.Sprintf("msg-%d", time.Now().UnixNano()),
			FromID:    "zoth:" + hexKey,
			FromAlias: alias,
			Content:   string(content),
			IsOnion:   false,
			Timestamp: time.Now(),
		}
		log.Printf("[ZothNet Message] From %s (%s): %s", evt.FromAlias, evt.FromID[:10]+"..", evt.Content)
		n.broadcastMessageEvent(evt)
	}
}

// handleOnionRoute peels one layer of the Sphinx packet
func (n *Node) handleOnionRoute(frame onion.RawPacket) {
	result, err := onion.PeelOnionLayer(frame, n.ID.BoxPriv)
	if err != nil {
		return // Silently drop invalid onion packets
	}

	if result.IsFinal {
		evt := MessageEvent{
			ID:        fmt.Sprintf("onion-%d", time.Now().UnixNano()),
			FromID:    "zoth:onion-shielded",
			FromAlias: "Shielded Onion Peer",
			Content:   string(result.Payload),
			IsOnion:   true,
			Timestamp: time.Now(),
		}
		log.Printf("[ZothNet Onion Route] Received shielded packet: %s", evt.Content)
		n.broadcastMessageEvent(evt)
		return
	}

	// Intermediate relay hop
	n.Stats.PacketsRelayed++
	nextHex := result.NextHopHex

	n.peersMu.RLock()
	nextPeer, found := n.peers[nextHex]
	n.peersMu.RUnlock()

	if found && nextPeer.RemoteAddr != nil {
		_, _ = n.conn.WriteToUDP(result.NextHopFrame[:], nextPeer.RemoteAddr)
		n.Stats.PacketsSent++
		n.Stats.BytesSent += onion.PacketSize
		log.Printf("[ZothNet Relay] Relayed Sphinx frame to hop: %s", nextHex[:10]+"..")
	}
}

// SendMessage sends an encrypted message to a destination peer.
func (n *Node) SendMessage(destID string, message string) error {
	cleanDest := identity.CleanNodeID(destID)
	destBytes, err := hex.DecodeString(cleanDest)
	if err != nil || len(destBytes) != 32 {
		return errors.New("invalid destination public key (expected 64 hex chars)")
	}

	var destPub [32]byte
	copy(destPub[:], destBytes)

	n.peersMu.RLock()
	var relays []*PeerSession
	for hexKey, session := range n.peers {
		if !strings.EqualFold(hexKey, cleanDest) && session.RemoteAddr != nil {
			relays = append(relays, session)
		}
	}
	directSession, directFound := n.peers[cleanDest]
	n.peersMu.RUnlock()

	// If intermediate relays exist, wrap in multi-hop Sphinx onion packet
	if len(relays) > 0 {
		relay := relays[0]
		hops := []onion.OnionRouteHop{
			{HopPub: relay.BoxPub},
			{HopPub: destPub},
		}

		onionPacket, err := onion.BuildOnionPacket(hops, onion.SubtypeChat, []byte(message))
		if err != nil {
			return fmt.Errorf("failed to build onion packet: %w", err)
		}

		_, err = n.conn.WriteToUDP(onionPacket[:], relay.RemoteAddr)
		if err != nil {
			return fmt.Errorf("failed to send onion packet to relay: %w", err)
		}

		n.Stats.PacketsSent++
		n.Stats.BytesSent += onion.PacketSize
		log.Printf("[ZothNet] Dispatched 2-hop Sphinx onion message via relay %s -> dest %s", relay.Alias, cleanDest[:8]+"..")
		return nil
	}

	// Fallback to direct 1-hop encrypted transmission
	if directFound && directSession.RemoteAddr != nil {
		packet, err := onion.EncodeDirectData(n.ID.BoxPub, directSession.SharedKey, onion.SubtypeChat, []byte(message))
		if err != nil {
			return err
		}
		_, err = n.conn.WriteToUDP(packet[:], directSession.RemoteAddr)
		if err != nil {
			return err
		}
		n.Stats.PacketsSent++
		n.Stats.BytesSent += onion.PacketSize
		log.Printf("[ZothNet] Sent direct encrypted message to %s (%s)", directSession.Alias, cleanDest[:8]+"..")
		return nil
	}

	return fmt.Errorf("peer %s is not reachable (no direct link or mesh relay found)", cleanDest[:8]+"..")
}

// Broadcast sends a message to all currently connected peers
func (n *Node) Broadcast(message string) int {
	n.peersMu.RLock()
	defer n.peersMu.RUnlock()

	sentCount := 0
	for _, peer := range n.peers {
		if peer.RemoteAddr != nil {
			packet, err := onion.EncodeDirectData(n.ID.BoxPub, peer.SharedKey, onion.SubtypeChat, []byte(message))
			if err == nil {
				_, err = n.conn.WriteToUDP(packet[:], peer.RemoteAddr)
				if err == nil {
					sentCount++
					n.Stats.PacketsSent++
					n.Stats.BytesSent += onion.PacketSize
				}
			}
		}
	}
	return sentCount
}

// GetPeers returns a list of active peers
func (n *Node) GetPeers() []PeerInfo {
	n.peersMu.RLock()
	defer n.peersMu.RUnlock()

	var list []PeerInfo
	for _, p := range n.peers {
		endpoint := "unknown"
		if p.RemoteAddr != nil {
			endpoint = p.RemoteAddr.String()
		}
		list = append(list, PeerInfo{
			NodeID:    p.NodeID,
			ShortID:   p.NodeID[:12] + ".." + p.NodeID[len(p.NodeID)-4:],
			Alias:     p.Alias,
			Endpoint:  endpoint,
			LatencyMs: p.LatencyMs,
			LastSeen:  p.LastSeen,
		})
	}
	return list
}
