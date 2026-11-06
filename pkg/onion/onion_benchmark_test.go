package onion

import (
	"testing"

	"github.com/1nc0gn30/zothnet/pkg/identity"
)

func BenchmarkBuildOnionPacket_3Hops(b *testing.B) {
	node1, _ := identity.Generate("Relay1")
	node2, _ := identity.Generate("Relay2")
	node3, _ := identity.Generate("Dest")

	hops := []OnionRouteHop{
		{HopPub: node1.BoxPub},
		{HopPub: node2.BoxPub},
		{HopPub: node3.BoxPub},
	}
	msg := []byte("Benchmark Sphinx multi-hop onion message payload")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := BuildOnionPacket(hops, SubtypeChat, msg)
		if err != nil {
			b.Fatalf("BuildOnionPacket failed: %v", err)
		}
	}
}

func BenchmarkPeelOnionLayer_Relay(b *testing.B) {
	node1, _ := identity.Generate("Relay1")
	node2, _ := identity.Generate("Dest")

	hops := []OnionRouteHop{
		{HopPub: node1.BoxPub},
		{HopPub: node2.BoxPub},
	}
	msg := []byte("Relay peel benchmark")
	pkt, _ := BuildOnionPacket(hops, SubtypeChat, msg)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := PeelOnionLayer(pkt, node1.BoxPriv)
		if err != nil {
			b.Fatalf("PeelOnionLayer failed: %v", err)
		}
	}
}

func BenchmarkPeelOnionLayer_Final(b *testing.B) {
	node1, _ := identity.Generate("Relay1")
	node2, _ := identity.Generate("Dest")

	hops := []OnionRouteHop{
		{HopPub: node1.BoxPub},
		{HopPub: node2.BoxPub},
	}
	msg := []byte("Final peel benchmark")
	pkt, _ := BuildOnionPacket(hops, SubtypeChat, msg)
	res1, _ := PeelOnionLayer(pkt, node1.BoxPriv)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := PeelOnionLayer(res1.NextHopFrame, node2.BoxPriv)
		if err != nil {
			b.Fatalf("PeelOnionLayer failed: %v", err)
		}
	}
}

func BenchmarkSphinx3HopPipeline(b *testing.B) {
	node1, _ := identity.Generate("R1")
	node2, _ := identity.Generate("R2")
	node3, _ := identity.Generate("Dest")

	hops := []OnionRouteHop{
		{HopPub: node1.BoxPub},
		{HopPub: node2.BoxPub},
		{HopPub: node3.BoxPub},
	}
	msg := []byte("Full 3-hop pipeline benchmark payload")

	b.SetBytes(int64(PacketSize))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// 1. Build
		pkt, _ := BuildOnionPacket(hops, SubtypeChat, msg)
		// 2. Hop 1
		res1, _ := PeelOnionLayer(pkt, node1.BoxPriv)
		// 3. Hop 2
		res2, _ := PeelOnionLayer(res1.NextHopFrame, node2.BoxPriv)
		// 4. Destination
		_, _ = PeelOnionLayer(res2.NextHopFrame, node3.BoxPriv)
	}
}
