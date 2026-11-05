package discovery

import (
	"encoding/binary"
	"net"
	"testing"
	"time"
)

func TestBuildSTUNBindingRequest(t *testing.T) {
	req, txID, err := BuildSTUNBindingRequest()
	if err != nil {
		t.Fatalf("BuildSTUNBindingRequest failed: %v", err)
	}

	if len(req) != 20 {
		t.Fatalf("expected 20-byte STUN header, got %d", len(req))
	}

	msgType := binary.BigEndian.Uint16(req[0:2])
	if msgType != STUNBindingRequest {
		t.Errorf("expected msgType 0x%04x, got 0x%04x", STUNBindingRequest, msgType)
	}

	attrLen := binary.BigEndian.Uint16(req[2:4])
	if attrLen != 0 {
		t.Errorf("expected attrLen 0, got %d", attrLen)
	}

	cookie := binary.BigEndian.Uint32(req[4:8])
	if cookie != STUNMagicCookie {
		t.Errorf("expected magic cookie 0x%08x, got 0x%08x", STUNMagicCookie, cookie)
	}

	for i := 0; i < 12; i++ {
		if req[8+i] != txID[i] {
			t.Errorf("byte %d of txID mismatch", i)
		}
	}
}

func TestParseSTUNBindingResponse_XORMappedIPv4(t *testing.T) {
	var txID [12]byte
	copy(txID[:], []byte("123456789012"))

	targetIP := net.ParseIP("203.0.113.42").To4()
	targetPort := 54321

	// Build synthetic STUN response
	// Header: 20 bytes
	// Attribute: XOR-MAPPED-ADDRESS: Type(2) + Len(2) + Zero(1) + Family(1) + X-Port(2) + X-IP(4) = 12 bytes
	resp := make([]byte, 32)
	binary.BigEndian.PutUint16(resp[0:2], STUNBindingResponse)
	binary.BigEndian.PutUint16(resp[2:4], 12) // attribute length
	binary.BigEndian.PutUint32(resp[4:8], STUNMagicCookie)
	copy(resp[8:20], txID[:])

	// Attribute Header
	binary.BigEndian.PutUint16(resp[20:22], STUNAttrXORMappedAddress)
	binary.BigEndian.PutUint16(resp[22:24], 8) // Value length
	resp[24] = 0x00                           // zero byte
	resp[25] = 0x01                           // IPv4 family

	// XOR Port: targetPort ^ (STUNMagicCookie >> 16)
	xPort := uint16(targetPort) ^ uint16(STUNMagicCookie>>16)
	binary.BigEndian.PutUint16(resp[26:28], xPort)

	// XOR IP: targetIP ^ STUNMagicCookie
	rawIP := binary.BigEndian.Uint32(targetIP)
	xIP := rawIP ^ STUNMagicCookie
	binary.BigEndian.PutUint32(resp[28:32], xIP)

	parsedIP, parsedPort, err := ParseSTUNBindingResponse(resp, txID)
	if err != nil {
		t.Fatalf("ParseSTUNBindingResponse failed: %v", err)
	}

	if !parsedIP.Equal(targetIP) {
		t.Errorf("expected IP %s, got %s", targetIP, parsedIP)
	}

	if parsedPort != targetPort {
		t.Errorf("expected port %d, got %d", targetPort, parsedPort)
	}
}

func TestParseSTUNBindingResponse_InvalidHeader(t *testing.T) {
	var txID [12]byte

	// Too short
	_, _, err := ParseSTUNBindingResponse([]byte{0x01}, txID)
	if err == nil {
		t.Error("expected error for short packet")
	}

	// Mismatched transaction ID
	req, reqTxID, _ := BuildSTUNBindingRequest()
	binary.BigEndian.PutUint16(req[0:2], STUNBindingResponse)
	var wrongTxID [12]byte
	wrongTxID[0] = reqTxID[0] ^ 0xFF
	_, _, err = ParseSTUNBindingResponse(req, wrongTxID)
	if err == nil {
		t.Error("expected error for mismatched transaction ID")
	}
}

func TestDiscoverReflexiveAddress_Integration(t *testing.T) {
	// Query external STUN server with 1.5s timeout.
	// If offline or firewall blocks outbound UDP 3478/19302, test gracefully skips.
	res, err := DiscoverReflexiveAddress(nil, []string{DefaultSTUNServer1, DefaultSTUNServer2}, 1500*time.Millisecond)
	if err != nil {
		t.Logf("Notice: Public STUN server query skipped or offline: %v", err)
		return
	}

	if res.PublicIP == nil || res.PublicPort <= 0 {
		t.Fatalf("invalid STUN result: %+v", res)
	}

	t.Logf("[+] Discovered reflexive public IP: %s:%d via %s (latency: %v)",
		res.PublicIP.String(), res.PublicPort, res.ServerUsed, res.Latency)
}
