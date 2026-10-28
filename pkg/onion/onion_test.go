package onion

import (
	"bytes"
	"testing"

	"github.com/1nc0gn30/zothnet/pkg/identity"
)

func TestOnionMultiHopRelay(t *testing.T) {
	// Node A (Origin)
	nodeA, err := identity.Generate("Origin")
	if err != nil {
		t.Fatal(err)
	}

	// Node B (Relay)
	nodeB, err := identity.Generate("RelayHop")
	if err != nil {
		t.Fatal(err)
	}

	// Node C (Destination)
	nodeC, err := identity.Generate("Destination")
	if err != nil {
		t.Fatal(err)
	}

	hops := []OnionRouteHop{
		{HopPub: nodeB.BoxPub},
		{HopPub: nodeC.BoxPub},
	}

	secretMessage := []byte("Greetings from ZothNet sovereign mesh!")
	packet, err := BuildOnionPacket(hops, SubtypeChat, secretMessage)
	if err != nil {
		t.Fatalf("Failed to build onion packet: %v", err)
	}

	if len(packet) != PacketSize {
		t.Fatalf("Packet size must be %d, got %d", PacketSize, len(packet))
	}

	// 1. Packet arrives at Node B (Relay)
	// Node A sends to Node B. Node B peels outer layer.
	resultB, err := PeelOnionLayer(packet, nodeB.BoxPriv)
	if err != nil {
		t.Fatalf("Node B failed to peel layer: %v", err)
	}

	if resultB.IsFinal {
		t.Fatalf("Node B should be relay hop, not final destination")
	}

	if resultB.NextHopHex != nodeC.BoxPubHex {
		t.Fatalf("Expected next hop to be Node C (%s), got %s", nodeC.BoxPubHex, resultB.NextHopHex)
	}

	// 2. Node B forwards resultB.NextHopFrame to Node C
	resultC, err := PeelOnionLayer(resultB.NextHopFrame, nodeC.BoxPriv)
	if err != nil {
		t.Fatalf("Node C failed to peel layer: %v", err)
	}

	if !resultC.IsFinal {
		t.Fatalf("Node C must be final destination")
	}

	if resultC.Subtype != SubtypeChat {
		t.Fatalf("Expected subtype %d, got %d", SubtypeChat, resultC.Subtype)
	}

	if !bytes.Equal(resultC.Payload, secretMessage) {
		t.Fatalf("Decrypted payload mismatch. Expected %s, got %s", string(secretMessage), string(resultC.Payload))
	}

	_ = nodeA
}
