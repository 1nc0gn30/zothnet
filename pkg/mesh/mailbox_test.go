package mesh

import (
	"bytes"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/1nc0gn30/zothnet/pkg/identity"
	"github.com/1nc0gn30/zothnet/pkg/onion"
)

func TestMailboxStorePeekDrain(t *testing.T) {
	mbx := NewMailbox(DefaultMailboxConfig())

	peerA, _ := identity.Generate("PeerA")
	peerB, _ := identity.Generate("PeerB")

	// Create test raw packet
	now := time.Now().UnixNano()
	pkt1, err := onion.EncodeHeartbeat(onion.HeartbeatPing, peerA.BoxPub, now, 42069, peerA.Alias)
	if err != nil {
		t.Fatal(err)
	}

	pkt2, err := onion.EncodeHeartbeat(onion.HeartbeatPong, peerA.BoxPub, now+1000, 42069, peerA.Alias)
	if err != nil {
		t.Fatal(err)
	}

	// Store 2 packets for PeerA
	if err := mbx.Store(peerA.BoxPubHex, pkt1); err != nil {
		t.Fatalf("Store pkt1 failed: %v", err)
	}
	if err := mbx.Store(peerA.BoxPubHex, pkt2); err != nil {
		t.Fatalf("Store pkt2 failed: %v", err)
	}

	// Verify peek
	if count := mbx.Peek(peerA.BoxPubHex); count != 2 {
		t.Fatalf("Expected 2 queued packets for PeerA, got %d", count)
	}
	if mbx.TotalCount() != 2 {
		t.Fatalf("Expected TotalCount 2, got %d", mbx.TotalCount())
	}
	if mbx.PeerCount() != 1 {
		t.Fatalf("Expected PeerCount 1, got %d", mbx.PeerCount())
	}

	// PeerB should have 0
	if count := mbx.Peek(peerB.BoxPubHex); count != 0 {
		t.Fatalf("Expected 0 queued packets for PeerB, got %d", count)
	}

	// Drain PeerA
	drained := mbx.Drain(peerA.BoxPubHex)
	if len(drained) != 2 {
		t.Fatalf("Expected 2 drained packets, got %d", len(drained))
	}

	if !bytes.Equal(drained[0][:], pkt1[:]) {
		t.Fatalf("Drained packet 0 content mismatch")
	}
	if !bytes.Equal(drained[1][:], pkt2[:]) {
		t.Fatalf("Drained packet 1 content mismatch")
	}

	// Queue should now be empty
	if count := mbx.Peek(peerA.BoxPubHex); count != 0 {
		t.Fatalf("Expected 0 packets after drain, got %d", count)
	}
	if mbx.TotalCount() != 0 {
		t.Fatalf("Expected total 0, got %d", mbx.TotalCount())
	}
}

func TestMailboxQuotaEnforcement(t *testing.T) {
	// Set quota to 5 packets
	cfg := MailboxConfig{
		MaxTTL:       24 * time.Hour,
		QuotaPerPeer: 5,
		MaxTotal:     100,
	}
	mbx := NewMailbox(cfg)

	peer, _ := identity.Generate("QuotaPeer")

	// Store 8 packets with distinct timestamps
	for i := 0; i < 8; i++ {
		pkt, _ := onion.EncodeHeartbeat(onion.HeartbeatPing, peer.BoxPub, int64(1000+i), 42069, peer.Alias)
		if err := mbx.Store(peer.BoxPubHex, pkt); err != nil {
			t.Fatalf("Store failed on packet %d: %v", i, err)
		}
	}

	// Quota should cap queue at 5
	if count := mbx.Peek(peer.BoxPubHex); count != 5 {
		t.Fatalf("Expected capped queue size 5, got %d", count)
	}

	drained := mbx.Drain(peer.BoxPubHex)
	if len(drained) != 5 {
		t.Fatalf("Expected 5 drained packets, got %d", len(drained))
	}

	// First drained packet should be packet index 3 (earliest 0, 1, 2 were evicted FIFO)
	hb0, err := onion.ParseHeartbeat(drained[0])
	if err != nil {
		t.Fatal(err)
	}
	if hb0.Timestamp != 1003 {
		t.Fatalf("Expected oldest retained packet timestamp 1003, got %d", hb0.Timestamp)
	}

	// Last drained packet should be packet index 7
	hbLast, err := onion.ParseHeartbeat(drained[4])
	if err != nil {
		t.Fatal(err)
	}
	if hbLast.Timestamp != 1007 {
		t.Fatalf("Expected newest retained packet timestamp 1007, got %d", hbLast.Timestamp)
	}
}

func TestMailboxTTLExpiration(t *testing.T) {
	// Short TTL of 50ms
	cfg := MailboxConfig{
		MaxTTL:       50 * time.Millisecond,
		QuotaPerPeer: 50,
		MaxTotal:     100,
	}
	mbx := NewMailbox(cfg)

	peer, _ := identity.Generate("SleepingPeer")
	pkt, _ := onion.EncodeHeartbeat(onion.HeartbeatPing, peer.BoxPub, time.Now().UnixNano(), 42069, peer.Alias)

	_ = mbx.Store(peer.BoxPubHex, pkt)
	if count := mbx.Peek(peer.BoxPubHex); count != 1 {
		t.Fatalf("Expected 1 packet initially, got %d", count)
	}

	// Sleep past TTL
	time.Sleep(80 * time.Millisecond)

	// Peek should report 0 (expired)
	if count := mbx.Peek(peer.BoxPubHex); count != 0 {
		t.Fatalf("Expected 0 active packets after TTL expired, got %d", count)
	}

	// Drain should return 0 packets
	drained := mbx.Drain(peer.BoxPubHex)
	if len(drained) != 0 {
		t.Fatalf("Expected 0 drained packets after expiration, got %d", len(drained))
	}

	// Check stats
	stats := mbx.GetStats()
	if stats.TotalExpired < 1 {
		t.Fatalf("Expected at least 1 expired packet recorded in stats, got %d", stats.TotalExpired)
	}
}

func TestAnchorNodeStoreAndForwardOfflinePeer(t *testing.T) {
	portA := getFreePort(t)
	portAnchor := getFreePort(t)
	portC := getFreePort(t)

	idA, _ := identity.Generate("NodeA-Sender")
	idAnchor, _ := identity.Generate("AnchorNode-Relay")
	idC, _ := identity.Generate("NodeC-OfflineRecipient")

	// 1. Boot Node A and Anchor Node
	nodeA, err := NewNode(idA, portA)
	if err != nil {
		t.Fatal(err)
	}
	nodeA.SetGuard(onion.NewGuardWithRate(2000))
	if err := nodeA.Start(); err != nil {
		t.Fatal(err)
	}
	defer nodeA.Stop()

	anchor, err := NewNode(idAnchor, portAnchor)
	if err != nil {
		t.Fatal(err)
	}
	anchor.SetGuard(onion.NewGuardWithRate(2000))
	if err := anchor.Start(); err != nil {
		t.Fatal(err)
	}
	defer anchor.Stop()

	// Connect Node A to Anchor
	if err := nodeA.ConnectManual(fmt.Sprintf("127.0.0.1:%d", portAnchor)); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)

	// NOTE: Node C is NOT STARTED YET! Node C is asleep / offline.

	// 2. Node A constructs a 2-hop Sphinx onion packet:
	// Hop 1: Anchor Node
	// Hop 2: Node C (Destination)
	hops := []onion.OnionRouteHop{
		{HopPub: idAnchor.BoxPub},
		{HopPub: idC.BoxPub},
	}

	secretMessage := []byte("Sphinx encrypted payload delivered via Anchor store-and-forward mailbox!")
	onionPacket, err := onion.BuildOnionPacket(hops, onion.SubtypeChat, secretMessage)
	if err != nil {
		t.Fatalf("BuildOnionPacket failed: %v", err)
	}

	// Node A sends the onion packet directly to Anchor
	anchorAddr, _ := nodeA.conn.LocalAddr().(*net.UDPAddr)
	_ = anchorAddr
	anchorUDP, _ := net.ResolveUDPAddr("udp4", fmt.Sprintf("127.0.0.1:%d", portAnchor))
	_, err = nodeA.conn.WriteToUDP(onionPacket[:], anchorUDP)
	if err != nil {
		t.Fatalf("Failed to write onion packet to anchor: %v", err)
	}

	// 3. Anchor peels hop 1, discovers next hop is Node C.
	// Since Node C is offline, Anchor automatically queues it into Mailbox!
	deadline := time.Now().Add(2 * time.Second)
	stored := false
	for time.Now().Before(deadline) {
		if anchor.Mailbox().Peek(idC.BoxPubHex) == 1 {
			stored = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	if !stored {
		t.Fatalf("Anchor node did not store onion frame in Mailbox for offline Node C (peek: %d)",
			anchor.Mailbox().Peek(idC.BoxPubHex))
	}

	// 4. Node C comes online!
	nodeC, err := NewNode(idC, portC)
	if err != nil {
		t.Fatal(err)
	}
	nodeC.SetGuard(onion.NewGuardWithRate(2000))
	if err := nodeC.Start(); err != nil {
		t.Fatal(err)
	}
	defer nodeC.Stop()

	// Subscribe to incoming messages on Node C
	msgChan := nodeC.Subscribe()

	// 5. Node C transmits a HeartbeatPing to Anchor node
	if err := nodeC.ConnectManual(fmt.Sprintf("127.0.0.1:%d", portAnchor)); err != nil {
		t.Fatal(err)
	}

	// 6. Anchor receives the HeartbeatPing from Node C, detects stored packets,
	// drains the mailbox, and dispatches the pending onion frame to Node C!
	select {
	case msg := <-msgChan:
		if !msg.IsOnion {
			t.Errorf("Expected IsOnion == true")
		}
		if msg.Content != string(secretMessage) {
			t.Errorf("Expected decrypted content '%s', got '%s'", string(secretMessage), msg.Content)
		}
	case <-time.After(3 * time.Second):
		t.Fatalf("Timeout waiting for Node C to receive store-and-forward onion message upon reconnection")
	}

	// Verify Anchor mailbox is now drained
	if count := anchor.Mailbox().Peek(idC.BoxPubHex); count != 0 {
		t.Fatalf("Expected Anchor mailbox to be empty after drain, got %d", count)
	}
}
