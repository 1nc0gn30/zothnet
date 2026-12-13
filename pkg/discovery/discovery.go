package discovery

import (
	"context"
	"net"
	"sync"
	"time"

	"github.com/1nc0gn30/zothnet/pkg/identity"
	"github.com/1nc0gn30/zothnet/pkg/onion"
)

// DefaultBeaconPort is the default UDP port for zero-config mesh discovery
const DefaultBeaconPort = 42069

// DiscoveredPeer represents a peer discovered over LAN broadcast
type DiscoveredPeer struct {
	NodeID     string
	BoxPub     [32]byte
	Alias      string
	RemoteAddr *net.UDPAddr
	LastSeen   time.Time
}

// Broadcaster sends periodic discovery beacons to LAN broadcast addresses
type Broadcaster struct {
	id     *identity.Identity
	port   int
	ctx    context.Context
	cancel context.CancelFunc
	mu     sync.Mutex
}

// NewBroadcaster creates a new LAN beacon broadcaster
func NewBroadcaster(id *identity.Identity, port int) *Broadcaster {
	if port <= 0 {
		port = DefaultBeaconPort
	}
	ctx, cancel := context.WithCancel(context.Background())
	return &Broadcaster{
		id:     id,
		port:   port,
		ctx:    ctx,
		cancel: cancel,
	}
}

// Start initiates outbound beacon broadcasting
func (b *Broadcaster) Start() {
	go b.loop()
}

// Stop terminates outbound beacon broadcasting
func (b *Broadcaster) Stop() {
	b.cancel()
}

func (b *Broadcaster) loop() {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()

	// Initial immediate broadcast
	b.broadcastOnce()

	for {
		select {
		case <-b.ctx.Done():
			return
		case <-ticker.C:
			b.broadcastOnce()
		}
	}
}

func (b *Broadcaster) broadcastOnce() {
	beaconPacket, err := onion.EncodeBeacon(b.id.BoxPub, uint16(b.port), b.id.GetAlias())
	if err != nil {
		return
	}

	// Ephemeral UDP socket to send broadcast
	conn, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return
	}
	defer conn.Close()

	targets := b.getBroadcastTargets()
	for _, target := range targets {
		_, _ = conn.WriteToUDP(beaconPacket[:], target)
	}
}

func (b *Broadcaster) getBroadcastTargets() []*net.UDPAddr {
	list := []*net.UDPAddr{
		{IP: net.IPv4bcast, Port: b.port},
	}

	ifaces, err := net.Interfaces()
	if err != nil {
		return list
	}

	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipnet, ok := a.(*net.IPNet)
			if !ok || ipnet.IP.To4() == nil {
				continue
			}
			ip := ipnet.IP.To4()
			mask := ipnet.Mask
			if len(mask) == 4 {
				bcast := net.IPv4(
					ip[0]|^mask[0],
					ip[1]|^mask[1],
					ip[2]|^mask[2],
					ip[3]|^mask[3],
				)
				list = append(list, &net.UDPAddr{IP: bcast, Port: b.port})
			}
		}
	}
	return list
}
