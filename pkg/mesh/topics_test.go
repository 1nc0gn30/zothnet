package mesh

import (
	"fmt"
	"testing"
	"time"

	"github.com/1nc0gn30/zothnet/pkg/identity"
	"github.com/1nc0gn30/zothnet/pkg/onion"
)

func TestTopicPublishAndSubscribe(t *testing.T) {
	portA := getFreePort(t)
	portB := getFreePort(t)

	idA, _ := identity.Generate("Alice-Publisher")
	idB, _ := identity.Generate("Bob-Subscriber")

	nodeA, err := NewNode(idA, portA)
	if err != nil {
		t.Fatal(err)
	}
	nodeA.SetGuard(onion.NewGuardWithRate(2000))
	if err := nodeA.Start(); err != nil {
		t.Fatal(err)
	}
	defer nodeA.Stop()

	nodeB, err := NewNode(idB, portB)
	if err != nil {
		t.Fatal(err)
	}
	nodeB.SetGuard(onion.NewGuardWithRate(2000))
	if err := nodeB.Start(); err != nil {
		t.Fatal(err)
	}
	defer nodeB.Stop()

	// Link Node B to Node A
	if err := nodeB.ConnectManual(fmt.Sprintf("127.0.0.1:%d", portA)); err != nil {
		t.Fatal(err)
	}

	// Wait for peering handshake
	time.Sleep(100 * time.Millisecond)

	// Bob subscribes to topic "dev"
	devChan, err := nodeB.SubscribeTopic("dev")
	if err != nil {
		t.Fatalf("SubscribeTopic failed: %v", err)
	}

	// Also verify subscribed topics list
	subs := nodeB.GetSubscribedTopics()
	if len(subs) != 1 || subs[0] != "dev" {
		t.Fatalf("Expected subscribed topics ['dev'], got: %v", subs)
	}

	// Alice publishes to topic "dev"
	content := "ZothNet master roadmap Phase 3 GossipSub deployment"
	if err := nodeA.PublishTopic("dev", []byte(content)); err != nil {
		t.Fatalf("PublishTopic failed: %v", err)
	}

	// Bob should receive the message
	select {
	case msg := <-devChan:
		if msg.Topic != "dev" {
			t.Errorf("Expected topic 'dev', got '%s'", msg.Topic)
		}
		if msg.Content != content {
			t.Errorf("Expected content '%s', got '%s'", content, msg.Content)
		}
		if msg.SenderID != idA.NodeID() {
			t.Errorf("Expected sender ID '%s', got '%s'", idA.NodeID(), msg.SenderID)
		}
		if msg.SenderAlias != idA.Alias {
			t.Errorf("Expected sender alias '%s', got '%s'", idA.Alias, msg.SenderAlias)
		}
		if len(msg.Signature) != 64 {
			t.Errorf("Expected 64-byte Ed25519 signature, got %d bytes", len(msg.Signature))
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Timeout waiting for topic message on Bob's subscriber channel")
	}
}

func TestTopicMultiSubscriberAndUnsubscribe(t *testing.T) {
	portA := getFreePort(t)
	portB := getFreePort(t)
	portC := getFreePort(t)

	idA, _ := identity.Generate("Alice-Origin")
	idB, _ := identity.Generate("Bob-Relay")
	idC, _ := identity.Generate("Charlie-Edge")

	nodeA, _ := NewNode(idA, portA)
	nodeA.SetGuard(onion.NewGuardWithRate(2000))
	_ = nodeA.Start()
	defer nodeA.Stop()

	nodeB, _ := NewNode(idB, portB)
	nodeB.SetGuard(onion.NewGuardWithRate(2000))
	_ = nodeB.Start()
	defer nodeB.Stop()

	nodeC, _ := NewNode(idC, portC)
	nodeC.SetGuard(onion.NewGuardWithRate(2000))
	_ = nodeC.Start()
	defer nodeC.Stop()

	// Link topology: Node A <-> Node B <-> Node C (Linear mesh)
	_ = nodeB.ConnectManual(fmt.Sprintf("127.0.0.1:%d", portA))
	_ = nodeC.ConnectManual(fmt.Sprintf("127.0.0.1:%d", portB))
	time.Sleep(150 * time.Millisecond)

	// Both Bob and Charlie subscribe to "trade"
	chanB, err := nodeB.SubscribeTopic("trade")
	if err != nil {
		t.Fatal(err)
	}
	chanC, err := nodeC.SubscribeTopic("trade")
	if err != nil {
		t.Fatal(err)
	}

	// Alice publishes message 1 to "trade"
	msg1 := "Offering 10 SOL for 500GB storage on ZothDrive"
	if err := nodeA.PublishTopic("trade", []byte(msg1)); err != nil {
		t.Fatal(err)
	}

	// Verify both Bob and Charlie receive message 1
	select {
	case mB := <-chanB:
		if mB.Content != msg1 {
			t.Errorf("Bob received wrong content: %s", mB.Content)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Timeout waiting for message 1 on Bob")
	}

	select {
	case mC := <-chanC:
		if mC.Content != msg1 {
			t.Errorf("Charlie received wrong content: %s", mC.Content)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Timeout waiting for message 1 on Charlie via GossipSub forwarding")
	}

	// Bob unsubscribes from "trade"
	nodeB.UnsubscribeTopic("trade", chanB)

	// Verify Bob has no subscribed topics
	if len(nodeB.GetSubscribedTopics()) != 0 {
		t.Fatalf("Bob should have 0 subscribed topics after unsubscribe")
	}

	// Alice publishes message 2 to "trade"
	msg2 := "Trade completed successfully"
	if err := nodeA.PublishTopic("trade", []byte(msg2)); err != nil {
		t.Fatal(err)
	}

	// Charlie MUST still receive message 2 (Bob relays the GossipSub frame even if not subscribed!)
	select {
	case mC := <-chanC:
		if mC.Content != msg2 {
			t.Errorf("Charlie received wrong content for msg2: %s", mC.Content)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Timeout waiting for message 2 on Charlie")
	}

	// Verify Bob's channel receives nothing
	select {
	case unexpected := <-chanB:
		t.Fatalf("Bob should not receive messages after unsubscribing, got: %v", unexpected)
	default:
		// Expected: no message
	}
}

func TestTopicDeduplicationAndAntiLoop(t *testing.T) {
	port := getFreePort(t)
	id, _ := identity.Generate("TestNode")

	node, _ := NewNode(id, port)
	node.SetGuard(onion.NewGuardWithRate(2000))
	_ = node.Start()
	defer node.Stop()

	ch, err := node.SubscribeTopic("general")
	if err != nil {
		t.Fatal(err)
	}

	sender, _ := identity.Generate("ExternalSender")
	now := time.Now().UnixNano()
	pkt, err := onion.EncodeTopicMessage(sender.SignPriv, sender.BoxPub, sender.Alias, "general", now, []byte("Unique Message"))
	if err != nil {
		t.Fatal(err)
	}

	// Inbound packet handling 1st time
	if err := node.Topics().HandleInboundPacket(pkt, nil); err != nil {
		t.Fatal(err)
	}

	select {
	case msg := <-ch:
		if msg.Content != "Unique Message" {
			t.Fatalf("Content mismatch: %s", msg.Content)
		}
	case <-time.After(1 * time.Second):
		t.Fatal("Timeout waiting for first inbound packet")
	}

	// Inject the exact same packet 2nd and 3rd time (duplicate gossip loops)
	if err := node.Topics().HandleInboundPacket(pkt, nil); err != nil {
		t.Fatal(err)
	}
	if err := node.Topics().HandleInboundPacket(pkt, nil); err != nil {
		t.Fatal(err)
	}

	// Channel should have NO new messages
	select {
	case dup := <-ch:
		t.Fatalf("Deduplication failed! Received duplicate message: %v", dup)
	case <-time.After(100 * time.Millisecond):
		// Expected: duplicate was suppressed
	}
}

func TestTopicInvalidSignatureTamperRejection(t *testing.T) {
	port := getFreePort(t)
	id, _ := identity.Generate("VerifierNode")

	node, _ := NewNode(id, port)
	node.SetGuard(onion.NewGuardWithRate(2000))
	_ = node.Start()
	defer node.Stop()

	ch, _ := node.SubscribeTopic("security")

	sender, _ := identity.Generate("Sender")
	now := time.Now().UnixNano()
	pkt, _ := onion.EncodeTopicMessage(sender.SignPriv, sender.BoxPub, sender.Alias, "security", now, []byte("Original authentic content"))

	// Tamper with payload byte
	tampered := pkt
	tampered[220] ^= 0xAA

	err := node.Topics().HandleInboundPacket(tampered, nil)
	if err == nil {
		t.Fatalf("HandleInboundPacket should have rejected tampered packet with invalid signature")
	}

	select {
	case msg := <-ch:
		t.Fatalf("Tampered packet was delivered to subscriber! %v", msg)
	case <-time.After(100 * time.Millisecond):
		// Expected: dropped
	}
}
