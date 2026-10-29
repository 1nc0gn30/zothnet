package discovery

import (
	"bytes"
	"net"
	"testing"
	"time"

	"github.com/1nc0gn30/zothnet/pkg/identity"
	"github.com/1nc0gn30/zothnet/pkg/onion"
)

func TestXORDistanceAndPrefix(t *testing.T) {
	var a, b [32]byte
	a[0] = 0b11000000
	b[0] = 0b11100000

	dist := XORDistance(a, b)
	if dist[0] != 0b00100000 {
		t.Fatalf("Expected XOR distance byte 0 to be 0b00100000, got %b", dist[0])
	}

	cpl := CommonPrefixLen(a, b)
	if cpl != 2 {
		t.Fatalf("Expected common prefix length 2, got %d", cpl)
	}

	// Identical keys
	if CommonPrefixLen(a, a) != 256 {
		t.Fatalf("Expected CPL 256 for identical keys, got %d", CommonPrefixLen(a, a))
	}
	if BucketIndex(a, a) != -1 {
		t.Fatalf("Expected BucketIndex -1 for self, got %d", BucketIndex(a, a))
	}
}

func TestRoutingTableAddGetClosest(t *testing.T) {
	self, err := identity.Generate("SelfNode")
	if err != nil {
		t.Fatal(err)
	}

	rt := NewRoutingTable(self.BoxPub)

	// Create 10 mock contacts
	var contacts []Contact
	for i := 0; i < 10; i++ {
		id, err := identity.Generate("Peer")
		if err != nil {
			t.Fatal(err)
		}
		c := Contact{
			BoxPub:     id.BoxPub,
			NodeID:     id.NodeID(),
			Alias:      id.Alias,
			RemoteAddr: &net.UDPAddr{IP: net.ParseIP("192.168.1.10"), Port: 42000 + i},
			LastSeen:   time.Now(),
			LatencyMs:  int64(10 + i*5),
			Score:      80.0,
		}
		contacts = append(contacts, c)
		added := rt.AddOrUpdate(c)
		if !added {
			t.Fatalf("Failed to add contact %d", i)
		}
	}

	if rt.Size() != 10 {
		t.Fatalf("Expected 10 contacts in routing table, got %d", rt.Size())
	}

	// Verify Get
	target := contacts[3]
	got, found := rt.Get(target.BoxPub)
	if !found {
		t.Fatalf("Expected to find contact %s", target.NodeID)
	}
	if got.RemoteAddr.Port != target.RemoteAddr.Port {
		t.Fatalf("Port mismatch: expected %d, got %d", target.RemoteAddr.Port, got.RemoteAddr.Port)
	}

	// Verify Closest
	closest := rt.Closest(target.BoxPub, 3)
	if len(closest) != 3 {
		t.Fatalf("Expected 3 closest contacts, got %d", len(closest))
	}
	// The closest contact to target must be target itself (distance 0)
	if !bytes.Equal(closest[0].BoxPub[:], target.BoxPub[:]) {
		t.Fatalf("Closest contact should be target itself")
	}

	// Verify Remove
	rt.Remove(target.BoxPub)
	if rt.Size() != 9 {
		t.Fatalf("Expected 9 contacts after removal, got %d", rt.Size())
	}
	_, foundAfter := rt.Get(target.BoxPub)
	if foundAfter {
		t.Fatalf("Contact should be removed")
	}
}

func TestPeerScoreCalculation(t *testing.T) {
	now := time.Now()

	// 1. Excellent Peer: 15ms latency, 100% success rate, seen 2s ago, 0 fails
	scoreHigh := CalculateScore(15, now.Add(-2*time.Second), 50, 50, 0)
	if scoreHigh < 90.0 {
		t.Fatalf("Expected score > 90 for excellent peer, got %.2f", scoreHigh)
	}

	// 2. High latency Peer: 300ms latency, 80% success rate
	scoreMed := CalculateScore(300, now.Add(-30*time.Second), 50, 40, 0)
	if scoreMed >= scoreHigh {
		t.Fatalf("Expected scoreMed < scoreHigh, got med=%.2f, high=%.2f", scoreMed, scoreHigh)
	}

	// 3. Degraded Peer with consecutive failures
	scoreFailing := CalculateScore(300, now.Add(-100*time.Second), 50, 10, 3)
	if scoreFailing > 30.0 {
		t.Fatalf("Expected low score for failing peer, got %.2f", scoreFailing)
	}
}

func TestDHTQueryAndResponse(t *testing.T) {
	nodeA, _ := identity.Generate("NodeA")
	nodeB, _ := identity.Generate("NodeB")
	nodeC, _ := identity.Generate("NodeC")

	dhtB := NewDHT(nodeB.BoxPub, 42069, nodeB.Alias)

	// Add NodeC to NodeB's routing table
	dhtB.Table.AddOrUpdate(Contact{
		BoxPub:     nodeC.BoxPub,
		NodeID:     nodeC.NodeID(),
		Alias:      nodeC.Alias,
		RemoteAddr: &net.UDPAddr{IP: net.ParseIP("10.0.0.99"), Port: 42069},
		LastSeen:   time.Now(),
		Score:      75.0,
	})

	// NodeA queries NodeB for target
	targetPub := nodeC.BoxPub
	qPayload := onion.DHTQueryPayload{
		SenderPub: nodeA.BoxPub,
		Port:      42069,
		TargetPub: targetPub,
		Alias:     nodeA.Alias,
	}

	respPacket, err := dhtB.HandleQuery(qPayload, &net.UDPAddr{IP: net.ParseIP("10.0.0.1"), Port: 42069})
	if err != nil {
		t.Fatalf("HandleQuery failed: %v", err)
	}

	parsedResp, err := onion.ParseDHTResponse(respPacket)
	if err != nil {
		t.Fatalf("ParseDHTResponse failed: %v", err)
	}

	// NodeA ingests response into its own DHT
	dhtA := NewDHT(nodeA.BoxPub, 42069, nodeA.Alias)
	discovered := dhtA.HandleResponse(parsedResp)

	if len(discovered) != 1 {
		t.Fatalf("Expected 1 newly discovered contact, got %d", len(discovered))
	}
	if !bytes.Equal(discovered[0].BoxPub[:], nodeC.BoxPub[:]) {
		t.Fatalf("Discovered node public key mismatch")
	}
	if discovered[0].RemoteAddr.Port != 42069 {
		t.Fatalf("Discovered node port mismatch")
	}
}
