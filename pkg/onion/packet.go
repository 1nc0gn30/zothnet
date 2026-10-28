package onion

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"

	"github.com/1nc0gn30/zothnet/pkg/crypto"
)

// PacketSize is fixed to exactly 1280 bytes (IPv6 minimum MTU).
// This guarantees zero packet fragmentation and zero packet-length metadata leakage.
const PacketSize = 1280

// Packet types
const (
	TypeBeacon        byte = 0x01 // Local broadcast discovery
	TypeHandshakeInit byte = 0x02 // Ephemeral handshake initiation
	TypeHandshakeResp byte = 0x03 // Ephemeral handshake response
	TypeDirectData    byte = 0x04 // 1-hop encrypted payload
	TypeOnionRoute    byte = 0x05 // Multi-hop onion routed frame
	TypeHeartbeat     byte = 0x06 // Mesh keep-alive ping/pong
)

// Sub-types for DirectData and Onion payloads
const (
	SubtypeChat byte = 0x10 // Encrypted text message
	SubtypePing byte = 0x11 // Ping latency check
	SubtypePong byte = 0x12 // Pong response
	SubtypeFile byte = 0x13 // P2P File stream chunk
	SubtypeMesh byte = 0x14 // Routing / Peer announcement
)

// Magic header prefix for ZothNet packets: 0x5A, 0x4F, 0x54, 0x48 ('Z', 'O', 'T', 'H')
var MagicBytes = [4]byte{'Z', 'O', 'T', 'H'}

// RawPacket represents a fixed-size 1280-byte wire frame.
type RawPacket [PacketSize]byte

// PadPacket pads any buffer with cryptographically secure random bytes to exactly PacketSize.
func PadPacket(data []byte) (RawPacket, error) {
	var packet RawPacket
	if len(data) > PacketSize {
		return packet, fmt.Errorf("data exceeds maximum packet size (%d > %d)", len(data), PacketSize)
	}

	copy(packet[:], data)
	// Pad the rest with random noise to prevent traffic pattern analysis
	if len(data) < PacketSize {
		if _, err := io.ReadFull(rand.Reader, packet[len(data):]); err != nil {
			return packet, err
		}
	}
	return packet, nil
}

// BeaconPayload represents the unencrypted broadcast discovery beacon payload.
type BeaconPayload struct {
	Magic     [4]byte
	Type      byte
	NodeID    [32]byte // X25519 BoxPub
	ListenPort uint16
	Alias     [32]byte
	Timestamp int64
}

// EncodeBeacon serializes a local discovery beacon.
func EncodeBeacon(boxPub [32]byte, listenPort uint16, alias string) (RawPacket, error) {
	buf := new(bytes.Buffer)
	buf.Write(MagicBytes[:])
	buf.WriteByte(TypeBeacon)
	buf.Write(boxPub[:])

	portBytes := make([]byte, 2)
	binary.BigEndian.PutUint16(portBytes, listenPort)
	buf.Write(portBytes)

	var aliasBytes [32]byte
	copy(aliasBytes[:], []byte(alias))
	buf.Write(aliasBytes[:])

	timeBytes := make([]byte, 8)
	binary.BigEndian.PutUint64(timeBytes, uint64(binary.BigEndian.Uint64(make([]byte, 8)))) // placeholder/timestamp
	buf.Write(timeBytes)

	return PadPacket(buf.Bytes())
}

// ParseBeacon extracts beacon info from a raw packet.
func ParseBeacon(p RawPacket) (pub [32]byte, port uint16, alias string, err error) {
	if !bytes.Equal(p[0:4], MagicBytes[:]) {
		return pub, port, alias, errors.New("invalid magic bytes")
	}
	if p[4] != TypeBeacon {
		return pub, port, alias, errors.New("not a beacon packet")
	}
	copy(pub[:], p[5:37])
	port = binary.BigEndian.Uint16(p[37:39])

	aliasRaw := bytes.TrimRight(p[39:71], "\x00")
	alias = string(aliasRaw)
	return pub, port, alias, nil
}

// DirectDataPayload wraps an end-to-end encrypted message between two directly connected nodes.
// Frame layout:
// [0:4]   Magic ('ZOTH')
// [4]     TypeDirectData (0x04)
// [5:37]  Sender X25519 BoxPub
// [37:49] Nonce (12 bytes)
// [49:51] Payload length (uint16)
// [51:51+len] Encrypted ciphertext (Subtype + Content + AEAD tag)
// [51+len:1280] Random padding
func EncodeDirectData(senderPub [32]byte, sessionKey [32]byte, subtype byte, content []byte) (RawPacket, error) {
	nonce, err := crypto.GenerateRandomBytes(12)
	if err != nil {
		return RawPacket{}, err
	}

	inner := append([]byte{subtype}, content...)
	ciphertext, err := crypto.EncryptChaCha(sessionKey, nonce, inner, senderPub[:])
	if err != nil {
		return RawPacket{}, fmt.Errorf("failed to encrypt direct data: %w", err)
	}

	totalLen := len(ciphertext)
	if 51+totalLen > PacketSize {
		return RawPacket{}, fmt.Errorf("payload too large (%d > %d)", totalLen, PacketSize-51)
	}

	buf := new(bytes.Buffer)
	buf.Write(MagicBytes[:])
	buf.WriteByte(TypeDirectData)
	buf.Write(senderPub[:])
	buf.Write(nonce)

	lenBytes := make([]byte, 2)
	binary.BigEndian.PutUint16(lenBytes, uint16(totalLen))
	buf.Write(lenBytes)
	buf.Write(ciphertext)

	return PadPacket(buf.Bytes())
}

// DecodeDirectData decodes and decrypts a TypeDirectData packet.
func DecodeDirectData(p RawPacket, sessionKey [32]byte) (senderPub [32]byte, subtype byte, content []byte, err error) {
	if !bytes.Equal(p[0:4], MagicBytes[:]) {
		return senderPub, 0, nil, errors.New("invalid magic bytes")
	}
	if p[4] != TypeDirectData {
		return senderPub, 0, nil, errors.New("not a direct data packet")
	}

	copy(senderPub[:], p[5:37])
	nonce := p[37:49]
	cipherLen := binary.BigEndian.Uint16(p[49:51])

	if 51+int(cipherLen) > PacketSize {
		return senderPub, 0, nil, errors.New("corrupt payload length")
	}

	ciphertext := p[51 : 51+cipherLen]
	plaintext, err := crypto.DecryptChaCha(sessionKey, nonce, ciphertext, senderPub[:])
	if err != nil {
		return senderPub, 0, nil, fmt.Errorf("direct data decryption failed: %w", err)
	}

	if len(plaintext) < 1 {
		return senderPub, 0, nil, errors.New("empty decrypted payload")
	}

	subtype = plaintext[0]
	content = plaintext[1:]
	return senderPub, subtype, content, nil
}

// OnionRouteHop contains routing metadata for a single onion hop
type OnionRouteHop struct {
	HopPub [32]byte // Public key of intermediate or destination node
}

// BuildOnionPacket constructs a 2 or 3 hop Sphinx-like wrapped onion packet.
// For example: Origin -> Hop 1 (Relay) -> Hop 2 (Destination).
// Hop 1 only sees that the packet came from Origin and should go to Hop 2.
// Hop 2 opens the inner payload and sees the message.
func BuildOnionPacket(hops []OnionRouteHop, subtype byte, payload []byte) (RawPacket, error) {
	if len(hops) == 0 {
		return RawPacket{}, errors.New("onion route requires at least 1 hop")
	}

	// Current layered payload starts with inner plaintext: Subtype + payload
	currentPayload := append([]byte{subtype}, payload...)

	// Peel layers from inside out (destination to first relay)
	for i := len(hops) - 1; i >= 0; i-- {
		hop := hops[i]
		ephemPub, ephemPriv, err := crypto.GenerateEphemeralKeypair()
		if err != nil {
			return RawPacket{}, err
		}

		sharedSecret, err := crypto.ComputeSharedSecret(ephemPriv, hop.HopPub)
		if err != nil {
			return RawPacket{}, err
		}

		nonce, err := crypto.GenerateRandomBytes(12)
		if err != nil {
			return RawPacket{}, err
		}

		// Routing instruction: 0x01 if final destination, 0x02 if relay to next hop
		isFinal := byte(0x02)
		var nextHopPub [32]byte
		if i == len(hops)-1 {
			isFinal = 0x01 // Final hop
		} else {
			nextHopPub = hops[i+1].HopPub
		}

		routingHeader := append([]byte{isFinal}, nextHopPub[:]...)
		encHeader, err := crypto.EncryptChaCha(sharedSecret, nonce, routingHeader, ephemPub[:])
		if err != nil {
			return RawPacket{}, err
		}

		encPayload, err := crypto.EncryptChaCha(sharedSecret, nonce, currentPayload, ephemPub[:])
		if err != nil {
			return RawPacket{}, err
		}

		// Layer buffer
		buf := new(bytes.Buffer)
		buf.Write(MagicBytes[:])
		buf.WriteByte(TypeOnionRoute)
		buf.Write(ephemPub[:])
		buf.Write(nonce)

		hLen := make([]byte, 2)
		binary.BigEndian.PutUint16(hLen, uint16(len(encHeader)))
		buf.Write(hLen)
		buf.Write(encHeader)

		pLen := make([]byte, 2)
		binary.BigEndian.PutUint16(pLen, uint16(len(encPayload)))
		buf.Write(pLen)
		buf.Write(encPayload)

		if i == 0 {
			// Outermost layer - pad to PacketSize
			return PadPacket(buf.Bytes())
		}

		currentPayload = buf.Bytes()
	}

	return RawPacket{}, errors.New("failed to construct onion packet")
}

// OnionProcessResult represents the outcome of peeling an onion packet
type OnionProcessResult struct {
	IsFinal     bool
	NextHopHex  string
	Subtype     byte
	Payload     []byte
	NextHopFrame RawPacket
}

// PeelOnionLayer attempts to decrypt the outer layer using our private key.
func PeelOnionLayer(p RawPacket, ourBoxPriv [32]byte) (*OnionProcessResult, error) {
	if !bytes.Equal(p[0:4], MagicBytes[:]) {
		return nil, errors.New("invalid magic bytes")
	}
	if p[4] != TypeOnionRoute {
		return nil, errors.New("not an onion route packet")
	}

	var ephemPub [32]byte
	copy(ephemPub[:], p[5:37])
	nonce := p[37:49]

	headerLen := binary.BigEndian.Uint16(p[49:51])
	offset := 51
	if offset+int(headerLen)+2 > PacketSize {
		return nil, errors.New("invalid header length")
	}
	encHeader := p[offset : offset+int(headerLen)]
	offset += int(headerLen)

	payloadLen := binary.BigEndian.Uint16(p[offset : offset+2])
	offset += 2
	if offset+int(payloadLen) > PacketSize {
		return nil, errors.New("invalid payload length")
	}
	encPayload := p[offset : offset+int(payloadLen)]

	// Compute shared secret
	sharedSecret, err := crypto.ComputeSharedSecret(ourBoxPriv, ephemPub)
	if err != nil {
		return nil, fmt.Errorf("onion ecdh failed: %w", err)
	}

	// Decrypt routing header
	decHeader, err := crypto.DecryptChaCha(sharedSecret, nonce, encHeader, ephemPub[:])
	if err != nil {
		return nil, fmt.Errorf("onion header decrypt failed: %w", err)
	}
	if len(decHeader) < 33 {
		return nil, errors.New("malformed routing header")
	}

	isFinalByte := decHeader[0]
	var nextHopPub [32]byte
	copy(nextHopPub[:], decHeader[1:33])

	// Decrypt payload
	decPayload, err := crypto.DecryptChaCha(sharedSecret, nonce, encPayload, ephemPub[:])
	if err != nil {
		return nil, fmt.Errorf("onion payload decrypt failed: %w", err)
	}

	if isFinalByte == 0x01 {
		// We are the final destination!
		if len(decPayload) < 1 {
			return nil, errors.New("empty inner payload")
		}
		return &OnionProcessResult{
			IsFinal: true,
			Subtype: decPayload[0],
			Payload: decPayload[1:],
		}, nil
	}

	// We are an intermediate relay hop!
	// NextHopFrame must be padded back to PacketSize
	nextFrame, err := PadPacket(decPayload)
	if err != nil {
		return nil, fmt.Errorf("failed to re-pad forwarded onion frame: %w", err)
	}

	return &OnionProcessResult{
		IsFinal:      false,
		NextHopHex:   hex.EncodeToString(nextHopPub[:]),
		NextHopFrame: nextFrame,
	}, nil
}
