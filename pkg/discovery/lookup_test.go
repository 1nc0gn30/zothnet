package discovery

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"sync"
	"testing"
	"time"
)

// mockNetwork simulates a collection of DHT nodes in memory
type mockNetwork struct {
	mu    sync.RWMutex
	nodes map[[32]byte]*DHT
}

func newMockNetwork() *mockNetwork {
	return &mockNetwork{
		nodes: make(map[[32]byte]*DHT),
	}
}

func (m *mockNetwork) addNode(d *DHT) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.nodes[d.SelfPub] = d
}

func (m *mockNetwork) queryNode(target [32]byte) QueryFunc {
	return func(ctx context.Context, peer Contact, searchTarget [32]byte) ([]Contact, error) {
		m.mu.RLock()
		queriedDHT, exists := m.nodes[peer.BoxPub]
		m.mu.RUnlock()

		if !exists {
			return nil, errors.New("node offline")
		}

		// Return top 6 closest neighbors known to this peer
		closest := queriedDHT.Table.Closest(searchTarget, 6)
		return closest, nil
	}
}

func TestDHT_IterativeLookup_Convergence(t *testing.T) {
	netSim := newMockNetwork()

	// 1. Create 30 nodes in a simulated network
	var nodes []*DHT
	for i := 0; i < 30; i++ {
		var key [32]byte
		rand.Read(key[:])
		d := NewDHT(key, uint16(40000+i), "Node-"+hex.EncodeToString(key[:4]))
		nodes = append(nodes, d)
		netSim.addNode(d)
	}

	// 2. Interconnect nodes into a ring/mesh topology
	for i, node := range nodes {
		// Each node knows its 4 neighbors
		for offset := 1; offset <= 4; offset++ {
			neighbor := nodes[(i+offset)%len(nodes)]
			node.Table.AddOrUpdate(Contact{
				BoxPub: neighbor.SelfPub,
				NodeID: "zoth:" + hex.EncodeToString(neighbor.SelfPub[:]),
				Alias:  neighbor.Alias,
				RemoteAddr: &net.UDPAddr{
					IP:   net.ParseIP("127.0.0.1"),
					Port: int(neighbor.Port),
				},
				LastSeen: time.Now(),
				Score:    80.0,
			})
		}
	}

	// 3. Target to search for
	originNode := nodes[0]
	targetNode := nodes[15] // Opposite side of ring

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	results := originNode.IterativeLookup(ctx, targetNode.SelfPub, netSim.queryNode(targetNode.SelfPub))

	if len(results) == 0 {
		t.Fatalf("Expected non-empty lookup results")
	}

	// The target node itself or extremely close node must be discovered
	foundTarget := false
	for _, c := range results {
		if c.BoxPub == targetNode.SelfPub {
			foundTarget = true
			break
		}
	}

	if !foundTarget {
		t.Errorf("Iterative lookup failed to discover target node across multi-hop ring topology")
	}

	// Check that results are strictly sorted by XOR distance to target
	for i := 1; i < len(results); i++ {
		cmp := CompareDistance(targetNode.SelfPub, results[i-1].BoxPub, results[i].BoxPub)
		if cmp > 0 {
			t.Errorf("Results not sorted by XOR distance at index %d", i)
		}
	}
}

func TestDHT_IterativeLookup_OfflinePeersTolerance(t *testing.T) {
	var selfKey [32]byte
	rand.Read(selfKey[:])
	d := NewDHT(selfKey, 41000, "Origin")

	var targetKey [32]byte
	rand.Read(targetKey[:])

	// Populate routing table with 3 offline nodes and 1 responsive node
	for i := 0; i < 3; i++ {
		var deadKey [32]byte
		rand.Read(deadKey[:])
		d.Table.AddOrUpdate(Contact{
			BoxPub: deadKey,
			NodeID: "zoth:" + hex.EncodeToString(deadKey[:]),
			Alias:  "DeadNode",
			RemoteAddr: &net.UDPAddr{
				IP:   net.ParseIP("127.0.0.1"),
				Port: 50000 + i,
			},
			LastSeen: time.Now(),
			Score:    20.0,
		})
	}

	var liveKey [32]byte
	rand.Read(liveKey[:])
	d.Table.AddOrUpdate(Contact{
		BoxPub: liveKey,
		NodeID: "zoth:" + hex.EncodeToString(liveKey[:]),
		Alias:  "LiveNode",
		RemoteAddr: &net.UDPAddr{
			IP:   net.ParseIP("127.0.0.1"),
			Port: 59999,
		},
		LastSeen: time.Now(),
		Score:    90.0,
	})

	queryFunc := func(ctx context.Context, peer Contact, target [32]byte) ([]Contact, error) {
		if peer.BoxPub == liveKey {
			return []Contact{
				{
					BoxPub:   targetKey,
					NodeID:   "zoth:" + hex.EncodeToString(targetKey[:]),
					Alias:    "DiscoveredTarget",
					LastSeen: time.Now(),
					Score:    100.0,
				},
			}, nil
		}
		return nil, errors.New("timeout unreachable")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()

	results := d.IterativeLookup(ctx, targetKey, queryFunc)
	if len(results) == 0 {
		t.Fatalf("Expected results despite dead peers")
	}

	// Verify target was reached
	foundTarget := false
	for _, c := range results {
		if c.BoxPub == targetKey {
			foundTarget = true
			break
		}
	}

	if !foundTarget {
		t.Errorf("Expected iterative lookup to bypass offline peers and discover target via live peer")
	}
}

func TestDHT_IterativeLookup_ContextCancel(t *testing.T) {
	var selfKey [32]byte
	rand.Read(selfKey[:])
	d := NewDHT(selfKey, 42000, "Origin")

	var targetKey [32]byte
	rand.Read(targetKey[:])

	var peerKey [32]byte
	rand.Read(peerKey[:])
	d.Table.AddOrUpdate(Contact{
		BoxPub: peerKey,
		NodeID: "zoth:" + hex.EncodeToString(peerKey[:]),
		Alias:  "HangingNode",
		RemoteAddr: &net.UDPAddr{
			IP:   net.ParseIP("127.0.0.1"),
			Port: 51234,
		},
	})

	queryFunc := func(ctx context.Context, peer Contact, target [32]byte) ([]Contact, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	start := time.Now()
	results := d.IterativeLookup(ctx, targetKey, queryFunc)
	elapsed := time.Since(start)

	if elapsed > 1500*time.Millisecond {
		t.Errorf("Lookup took too long to abort on cancelled context: %v", elapsed)
	}

	if len(results) == 0 {
		t.Errorf("Expected at least initial candidate in results on cancellation")
	}
}
