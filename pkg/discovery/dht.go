package discovery

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/1nc0gn30/zothnet/pkg/onion"
)

// DHT manages distributed hash table operations, peer lookup queries, and neighbor announcements
type DHT struct {
	Table   *RoutingTable
	SelfPub [32]byte
	Port    uint16
	Alias   string
}

// NewDHT creates a new DHT manager backed by the given routing table
func NewDHT(selfPub [32]byte, port uint16, alias string) *DHT {
	return &DHT{
		Table:   NewRoutingTable(selfPub),
		SelfPub: selfPub,
		Port:    port,
		Alias:   alias,
	}
}

// CreateQuery builds a TypeDHTQuery packet searching for targetPub
func (d *DHT) CreateQuery(targetPub [32]byte) (onion.RawPacket, error) {
	return onion.EncodeDHTQuery(d.SelfPub, d.Port, targetPub, d.Alias)
}

// HandleQuery processes an incoming FindNode request and returns a TypeDHTResponse packet
// containing up to maxNeighbors closest nodes
func (d *DHT) HandleQuery(q onion.DHTQueryPayload, remoteAddr *net.UDPAddr) (onion.RawPacket, error) {
	// 1. Record/refresh sender in our routing table
	if remoteAddr != nil {
		senderContact := Contact{
			BoxPub:     q.SenderPub,
			NodeID:     "zoth:" + hex.EncodeToString(q.SenderPub[:]),
			Alias:      q.Alias,
			RemoteAddr: remoteAddr,
			LastSeen:   time.Now(),
			Score:      50.0,
		}
		if q.Port > 0 {
			addrCopy := *remoteAddr
			addrCopy.Port = int(q.Port)
			senderContact.RemoteAddr = &addrCopy
		}
		d.Table.AddOrUpdate(senderContact)
	}

	// 2. Find closest neighbors to target
	closest := d.Table.Closest(q.TargetPub, 12)

	var neighbors []onion.DHTNeighbor
	for _, c := range closest {
		// Do not return the querier back to themselves
		if c.BoxPub == q.SenderPub || c.RemoteAddr == nil {
			continue
		}
		neighbors = append(neighbors, onion.DHTNeighbor{
			BoxPub: c.BoxPub,
			IP:     c.RemoteAddr.IP,
			Port:   uint16(c.RemoteAddr.Port),
			Alias:  c.Alias,
		})
	}

	return onion.EncodeDHTResponse(d.SelfPub, neighbors)
}

// HandleResponse ingests received neighbor records into the DHT routing table
func (d *DHT) HandleResponse(resp onion.DHTResponsePayload) []Contact {
	var newlyDiscovered []Contact
	now := time.Now()

	for _, n := range resp.Neighbors {
		if n.BoxPub == d.SelfPub || n.IP == nil || n.Port == 0 {
			continue
		}

		udpAddr := &net.UDPAddr{
			IP:   n.IP,
			Port: int(n.Port),
		}

		c := Contact{
			BoxPub:     n.BoxPub,
			NodeID:     "zoth:" + hex.EncodeToString(n.BoxPub[:]),
			Alias:      n.Alias,
			RemoteAddr: udpAddr,
			LastSeen:   now,
			Score:      50.0,
		}

		// Check if it's new
		_, exists := d.Table.Get(n.BoxPub)
		d.Table.AddOrUpdate(c)
		if !exists {
			newlyDiscovered = append(newlyDiscovered, c)
		}
	}

	return newlyDiscovered
}

// RandomKey generates a cryptographically random 32-byte key for DHT bucket exploration
func RandomKey() [32]byte {
	var key [32]byte
	_, _ = io.ReadFull(rand.Reader, key[:])
	return key
}

// String returns human readable DHT summary
func (d *DHT) String() string {
	return fmt.Sprintf("DHT[Self: %s | Nodes: %d]", hex.EncodeToString(d.SelfPub[:8]), d.Table.Size())
}
