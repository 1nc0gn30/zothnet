package discovery

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"time"
)

const (
	// STUNMagicCookie is the fixed 32-bit magic cookie per RFC 5389
	STUNMagicCookie = 0x2112A442

	// STUN message types
	STUNBindingRequest  = 0x0001
	STUNBindingResponse = 0x0101

	// STUN attribute types
	STUNAttrMappedAddress    = 0x0001
	STUNAttrXORMappedAddress = 0x0020

	// Default public STUN servers (zero-cost, distributed globally)
	DefaultSTUNServer1 = "stun.cloudflare.com:3478"
	DefaultSTUNServer2 = "stun.l.google.com:19302"
	DefaultSTUNServer3 = "stun1.l.google.com:19302"
)

// STUNResult holds the reflexive public address discovered via RFC 5389
type STUNResult struct {
	PublicIP   net.IP
	PublicPort int
	ServerUsed string
	Latency    time.Duration
}

// BuildSTUNBindingRequest generates a 20-byte RFC 5389 STUN Binding Request packet
func BuildSTUNBindingRequest() ([]byte, [12]byte, error) {
	pkt := make([]byte, 20)
	binary.BigEndian.PutUint16(pkt[0:2], STUNBindingRequest)
	binary.BigEndian.PutUint16(pkt[2:4], 0) // Attribute length = 0
	binary.BigEndian.PutUint32(pkt[4:8], STUNMagicCookie)

	var txID [12]byte
	if _, err := rand.Read(txID[:]); err != nil {
		return nil, txID, fmt.Errorf("failed to generate STUN transaction ID: %w", err)
	}
	copy(pkt[8:20], txID[:])

	return pkt, txID, nil
}

// ParseSTUNBindingResponse parses an RFC 5389 Binding Response and extracts the reflexive address
func ParseSTUNBindingResponse(resp []byte, expectedTxID [12]byte) (net.IP, int, error) {
	if len(resp) < 20 {
		return nil, 0, errors.New("STUN packet too short (<20 bytes)")
	}

	msgType := binary.BigEndian.Uint16(resp[0:2])
	if msgType != STUNBindingResponse {
		return nil, 0, fmt.Errorf("unexpected STUN message type: 0x%04x", msgType)
	}

	cookie := binary.BigEndian.Uint32(resp[4:8])
	if cookie != STUNMagicCookie {
		return nil, 0, errors.New("invalid STUN magic cookie")
	}

	// Verify Transaction ID
	for i := 0; i < 12; i++ {
		if resp[8+i] != expectedTxID[i] {
			return nil, 0, errors.New("STUN transaction ID mismatch")
		}
	}

	msgLen := int(binary.BigEndian.Uint16(resp[2:4]))
	if len(resp) < 20+msgLen {
		return nil, 0, errors.New("truncated STUN attributes")
	}

	// Parse Attributes
	offset := 20
	end := 20 + msgLen
	for offset+4 <= end {
		attrType := binary.BigEndian.Uint16(resp[offset : offset+2])
		attrLen := int(binary.BigEndian.Uint16(resp[offset+2 : offset+4]))
		offset += 4

		if offset+attrLen > end {
			break
		}

		attrVal := resp[offset : offset+attrLen]

		if attrType == STUNAttrXORMappedAddress && len(attrVal) >= 8 {
			family := attrVal[1]
			rawPort := binary.BigEndian.Uint16(attrVal[2:4])
			publicPort := int(rawPort ^ uint16(STUNMagicCookie>>16))

			if family == 0x01 && len(attrVal) >= 8 { // IPv4
				rawIP := binary.BigEndian.Uint32(attrVal[4:8])
				xorIP := rawIP ^ STUNMagicCookie
				ipBytes := make([]byte, 4)
				binary.BigEndian.PutUint32(ipBytes, xorIP)
				return net.IP(ipBytes), publicPort, nil
			} else if family == 0x02 && len(attrVal) >= 20 { // IPv6
				xorBytes := make([]byte, 16)
				copy(xorBytes[0:4], resp[4:8])  // Magic cookie
				copy(xorBytes[4:16], resp[8:20]) // Transaction ID
				ipBytes := make([]byte, 16)
				for i := 0; i < 16; i++ {
					ipBytes[i] = attrVal[4+i] ^ xorBytes[i]
				}
				return net.IP(ipBytes), publicPort, nil
			}
		} else if attrType == STUNAttrMappedAddress && len(attrVal) >= 8 {
			family := attrVal[1]
			publicPort := int(binary.BigEndian.Uint16(attrVal[2:4]))
			if family == 0x01 && len(attrVal) >= 8 {
				return net.IP(attrVal[4:8]), publicPort, nil
			} else if family == 0x02 && len(attrVal) >= 20 {
				return net.IP(attrVal[4:20]), publicPort, nil
			}
		}

		// STUN attributes are padded to 4-byte boundaries
		offset += (attrLen + 3) &^ 3
	}

	return nil, 0, errors.New("no MAPPED-ADDRESS or XOR-MAPPED-ADDRESS found in STUN response")
}

// DiscoverReflexiveAddress queries STUN servers using a local UDP connection to determine
// the node's external public IP and mapped NAT port.
func DiscoverReflexiveAddress(localConn *net.UDPConn, stunServers []string, timeout time.Duration) (*STUNResult, error) {
	if len(stunServers) == 0 {
		stunServers = []string{DefaultSTUNServer1, DefaultSTUNServer2, DefaultSTUNServer3}
	}
	if timeout <= 0 {
		timeout = 2 * time.Second
	}

	for _, srv := range stunServers {
		rAddr, err := net.ResolveUDPAddr("udp4", srv)
		if err != nil {
			continue
		}

		reqBytes, txID, err := BuildSTUNBindingRequest()
		if err != nil {
			continue
		}

		t0 := time.Now()
		var respBuf [1024]byte

		if localConn != nil {
			// Query through existing mesh socket so the mapping matches the mesh listener!
			if _, err := localConn.WriteToUDP(reqBytes, rAddr); err != nil {
				continue
			}

			_ = localConn.SetReadDeadline(time.Now().Add(timeout))
			n, _, err := localConn.ReadFromUDP(respBuf[:])
			_ = localConn.SetReadDeadline(time.Time{}) // Clear deadline

			if err == nil && n >= 20 {
				pubIP, pubPort, err := ParseSTUNBindingResponse(respBuf[:n], txID)
				if err == nil && pubIP != nil && pubPort > 0 {
					return &STUNResult{
						PublicIP:   pubIP,
						PublicPort: pubPort,
						ServerUsed: srv,
						Latency:    time.Since(t0),
					}, nil
				}
			}
		} else {
			// Ephemeral socket fallback
			conn, err := net.DialUDP("udp4", nil, rAddr)
			if err != nil {
				continue
			}
			_ = conn.SetDeadline(time.Now().Add(timeout))
			_, err = conn.Write(reqBytes)
			if err == nil {
				n, err := conn.Read(respBuf[:])
				_ = conn.Close()
				if err == nil && n >= 20 {
					pubIP, pubPort, err := ParseSTUNBindingResponse(respBuf[:n], txID)
					if err == nil && pubIP != nil && pubPort > 0 {
						return &STUNResult{
							PublicIP:   pubIP,
							PublicPort: pubPort,
							ServerUsed: srv,
							Latency:    time.Since(t0),
						}, nil
					}
				}
			} else {
				_ = conn.Close()
			}
		}
	}

	return nil, errors.New("STUN discovery timed out across all candidate servers")
}
