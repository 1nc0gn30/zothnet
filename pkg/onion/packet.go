package onion

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"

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
	TypeDHTQuery      byte = 0x07 // Distributed DHT peer discovery query (FindNode)
	TypeDHTResponse   byte = 0x08 // Distributed DHT peer discovery response (Neighbors)
	TypeTopicMessage  byte = 0x09 // Topic-Based GossipSub channel message
)

// Heartbeat subtypes
const (
	HeartbeatPing byte = 0x01 // NAT keepalive ping
	HeartbeatPong byte = 0x02 // NAT keepalive pong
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

		// Derive distinct domain-separated AEAD keys for header and payload
		// so the same (key, nonce) pair is never reused under ChaCha20-Poly1305.
		headerKey := deriveOnionSubkey("ZOTH_ONION_HDR_V1:", sharedSecret)
		payloadKey := deriveOnionSubkey("ZOTH_ONION_PAY_V1:", sharedSecret)

		// Routing instruction: 0x01 if final destination, 0x02 if relay to next hop
		isFinal := byte(0x02)
		var nextHopPub [32]byte
		if i == len(hops)-1 {
			isFinal = 0x01 // Final hop
		} else {
			nextHopPub = hops[i+1].HopPub
		}

		routingHeader := append([]byte{isFinal}, nextHopPub[:]...)
		encHeader, err := crypto.EncryptChaCha(headerKey, nonce, routingHeader, ephemPub[:])
		if err != nil {
			return RawPacket{}, err
		}

		encPayload, err := crypto.EncryptChaCha(payloadKey, nonce, currentPayload, ephemPub[:])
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

	// Compute shared secret and domain-separated header/payload AEAD subkeys
	sharedSecret, err := crypto.ComputeSharedSecret(ourBoxPriv, ephemPub)
	if err != nil {
		return nil, fmt.Errorf("onion ecdh failed: %w", err)
	}
	headerKey := deriveOnionSubkey("ZOTH_ONION_HDR_V1:", sharedSecret)
	payloadKey := deriveOnionSubkey("ZOTH_ONION_PAY_V1:", sharedSecret)

	// Decrypt routing header
	decHeader, err := crypto.DecryptChaCha(headerKey, nonce, encHeader, ephemPub[:])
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
	decPayload, err := crypto.DecryptChaCha(payloadKey, nonce, encPayload, ephemPub[:])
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

// deriveOnionSubkey derives an independent 32-byte ChaCha20-Poly1305 subkey
// with explicit domain separation so header and payload never reuse (key, nonce).
func deriveOnionSubkey(domain string, sharedSecret [32]byte) [32]byte {
	h := sha256.New()
	h.Write([]byte(domain))
	h.Write(sharedSecret[:])
	var out [32]byte
	copy(out[:], h.Sum(nil))
	return out
}

// HeartbeatPayload represents a keepalive/heartbeat ping or pong
type HeartbeatPayload struct {
	Subtype   byte     // HeartbeatPing (0x01) or HeartbeatPong (0x02)
	SenderPub [32]byte // Sender X25519 BoxPub
	Timestamp int64    // Unix timestamp in nanoseconds for RTT measurement
	Port      uint16   // Sender UDP listen port
	Alias     string   // Human-readable node nickname
}

// EncodeHeartbeat constructs a 1280-byte heartbeat packet
func EncodeHeartbeat(subtype byte, senderPub [32]byte, timestamp int64, port uint16, alias string) (RawPacket, error) {
	buf := new(bytes.Buffer)
	buf.Write(MagicBytes[:])
	buf.WriteByte(TypeHeartbeat)
	buf.WriteByte(subtype)
	buf.Write(senderPub[:])

	timeBytes := make([]byte, 8)
	binary.BigEndian.PutUint64(timeBytes, uint64(timestamp))
	buf.Write(timeBytes)

	portBytes := make([]byte, 2)
	binary.BigEndian.PutUint16(portBytes, port)
	buf.Write(portBytes)

	var aliasBytes [32]byte
	copy(aliasBytes[:], []byte(alias))
	buf.Write(aliasBytes[:])

	return PadPacket(buf.Bytes())
}

// ParseHeartbeat decodes a TypeHeartbeat packet
func ParseHeartbeat(p RawPacket) (HeartbeatPayload, error) {
	if !bytes.Equal(p[0:4], MagicBytes[:]) {
		return HeartbeatPayload{}, errors.New("invalid magic bytes")
	}
	if p[4] != TypeHeartbeat {
		return HeartbeatPayload{}, errors.New("not a heartbeat packet")
	}

	hb := HeartbeatPayload{
		Subtype:   p[5],
		Timestamp: int64(binary.BigEndian.Uint64(p[38:46])),
		Port:      binary.BigEndian.Uint16(p[46:48]),
	}
	copy(hb.SenderPub[:], p[6:38])

	aliasRaw := bytes.TrimRight(p[48:80], "\x00")
	hb.Alias = string(aliasRaw)

	return hb, nil
}

// DHTQueryPayload represents a FindNode lookup query
type DHTQueryPayload struct {
	SenderPub [32]byte // Querier BoxPub
	Port      uint16   // Querier UDP listen port
	TargetPub [32]byte // Target public key for nearest neighbor search
	Alias     string   // Querier alias
}

// DHTNeighbor represents a peer contact record returned in a DHT response
type DHTNeighbor struct {
	BoxPub [32]byte
	IP     net.IP // IPv4 (4-byte) or IPv6 (16-byte)
	Port   uint16
	Alias  string
}

// DHTResponsePayload represents a response containing closest neighbors
type DHTResponsePayload struct {
	ResponderPub [32]byte
	Neighbors    []DHTNeighbor
}

// EncodeDHTQuery creates a 1280-byte DHT FindNode query packet
func EncodeDHTQuery(senderPub [32]byte, port uint16, targetPub [32]byte, alias string) (RawPacket, error) {
	buf := new(bytes.Buffer)
	buf.Write(MagicBytes[:])
	buf.WriteByte(TypeDHTQuery)
	buf.Write(senderPub[:])

	portBytes := make([]byte, 2)
	binary.BigEndian.PutUint16(portBytes, port)
	buf.Write(portBytes)

	buf.Write(targetPub[:])

	var aliasBytes [32]byte
	copy(aliasBytes[:], []byte(alias))
	buf.Write(aliasBytes[:])

	return PadPacket(buf.Bytes())
}

// ParseDHTQuery parses a TypeDHTQuery packet
func ParseDHTQuery(p RawPacket) (DHTQueryPayload, error) {
	if !bytes.Equal(p[0:4], MagicBytes[:]) {
		return DHTQueryPayload{}, errors.New("invalid magic bytes")
	}
	if p[4] != TypeDHTQuery {
		return DHTQueryPayload{}, errors.New("not a dht query packet")
	}

	q := DHTQueryPayload{
		Port: binary.BigEndian.Uint16(p[37:39]),
	}
	copy(q.SenderPub[:], p[5:37])
	copy(q.TargetPub[:], p[39:71])

	aliasRaw := bytes.TrimRight(p[71:103], "\x00")
	q.Alias = string(aliasRaw)
	return q, nil
}

// EncodeDHTResponse encodes closest neighbors into a 1280-byte packet
func EncodeDHTResponse(responderPub [32]byte, neighbors []DHTNeighbor) (RawPacket, error) {
	buf := new(bytes.Buffer)
	buf.Write(MagicBytes[:])
	buf.WriteByte(TypeDHTResponse)
	buf.Write(responderPub[:])

	// Limit to max neighbors that fit (up to 16)
	count := len(neighbors)
	if count > 16 {
		count = 16
	}

	countBytes := make([]byte, 2)
	binary.BigEndian.PutUint16(countBytes, uint16(count))
	buf.Write(countBytes)

	for i := 0; i < count; i++ {
		n := neighbors[i]
		buf.Write(n.BoxPub[:])

		// IP representation: always 16 bytes (net.IP.To16())
		ip16 := n.IP.To16()
		if ip16 == nil {
			ip16 = net.IPv4zero.To16()
		}
		buf.Write(ip16)

		portBytes := make([]byte, 2)
		binary.BigEndian.PutUint16(portBytes, n.Port)
		buf.Write(portBytes)

		var aliasBytes [16]byte
		copy(aliasBytes[:], []byte(n.Alias))
		buf.Write(aliasBytes[:])
	}

	return PadPacket(buf.Bytes())
}

// ParseDHTResponse parses a TypeDHTResponse packet
func ParseDHTResponse(p RawPacket) (DHTResponsePayload, error) {
	if !bytes.Equal(p[0:4], MagicBytes[:]) {
		return DHTResponsePayload{}, errors.New("invalid magic bytes")
	}
	if p[4] != TypeDHTResponse {
		return DHTResponsePayload{}, errors.New("not a dht response packet")
	}

	resp := DHTResponsePayload{}
	copy(resp.ResponderPub[:], p[5:37])

	count := int(binary.BigEndian.Uint16(p[37:39]))
	offset := 39
	// Each neighbor record is 32 + 16 + 2 + 16 = 66 bytes
	const recordSize = 66
	for i := 0; i < count && offset+recordSize <= PacketSize; i++ {
		var n DHTNeighbor
		copy(n.BoxPub[:], p[offset:offset+32])
		offset += 32

		ipBytes := make([]byte, 16)
		copy(ipBytes, p[offset:offset+16])
		n.IP = net.IP(ipBytes)
		if ip4 := n.IP.To4(); ip4 != nil {
			n.IP = ip4
		}
		offset += 16

		n.Port = binary.BigEndian.Uint16(p[offset : offset+2])
		offset += 2

		aliasRaw := bytes.TrimRight(p[offset:offset+16], "\x00")
		n.Alias = string(aliasRaw)
		offset += 16

		resp.Neighbors = append(resp.Neighbors, n)
	}

	return resp, nil
}

// TopicMessagePayload represents a decoded TypeTopicMessage frame.
type TopicMessagePayload struct {
	MessageID [32]byte
	SignPub   [32]byte
	BoxPub    [32]byte
	Timestamp int64
	Signature [64]byte
	Alias     string
	Topic     string
	Payload   []byte
}

// ComputeTopicSignData constructs the canonical binary preimage for Ed25519 signature verification.
func ComputeTopicSignData(topic string, timestamp int64, boxPub [32]byte, payload []byte) []byte {
	buf := new(bytes.Buffer)
	buf.WriteString("ZOTH_TOPIC_SIG:")
	buf.WriteString(topic)
	buf.WriteByte(':')
	timeBytes := make([]byte, 8)
	binary.BigEndian.PutUint64(timeBytes, uint64(timestamp))
	buf.Write(timeBytes)
	buf.Write(boxPub[:])
	buf.Write(payload)
	return buf.Bytes()
}

// EncodeTopicMessage serializes a signed Topic GossipSub message into a 1280-byte constant frame.
func EncodeTopicMessage(signPriv ed25519.PrivateKey, boxPub [32]byte, alias string, topic string, timestamp int64, payload []byte) (RawPacket, error) {
	if len(topic) == 0 || len(topic) > 64 {
		return RawPacket{}, fmt.Errorf("invalid topic length: %d (must be 1-64)", len(topic))
	}
	if len(payload) > 900 {
		return RawPacket{}, fmt.Errorf("payload exceeds maximum topic packet size (%d > 900)", len(payload))
	}

	signPub := signPriv.Public().(ed25519.PublicKey)
	var signPub32 [32]byte
	copy(signPub32[:], signPub)

	signData := ComputeTopicSignData(topic, timestamp, boxPub, payload)
	sig := ed25519.Sign(signPriv, signData)
	var sig64 [64]byte
	copy(sig64[:], sig)

	msgID := sha256.Sum256(append(signData, sig...))

	buf := new(bytes.Buffer)
	buf.Write(MagicBytes[:])          // 4 bytes: ZOTH
	buf.WriteByte(TypeTopicMessage)    // 1 byte: 0x09
	buf.Write(msgID[:])               // 32 bytes
	buf.Write(signPub32[:])           // 32 bytes
	buf.Write(boxPub[:])              // 32 bytes

	timeBytes := make([]byte, 8)
	binary.BigEndian.PutUint64(timeBytes, uint64(timestamp))
	buf.Write(timeBytes)              // 8 bytes

	buf.Write(sig64[:])               // 64 bytes

	var aliasBytes [32]byte
	copy(aliasBytes[:], []byte(alias))
	buf.Write(aliasBytes[:])          // 32 bytes

	topicLenBytes := make([]byte, 2)
	binary.BigEndian.PutUint16(topicLenBytes, uint16(len(topic)))
	buf.Write(topicLenBytes)          // 2 bytes
	buf.WriteString(topic)            // len(topic) bytes

	payloadLenBytes := make([]byte, 2)
	binary.BigEndian.PutUint16(payloadLenBytes, uint16(len(payload)))
	buf.Write(payloadLenBytes)        // 2 bytes
	buf.Write(payload)                // len(payload) bytes

	return PadPacket(buf.Bytes())
}

// ParseTopicMessage parses and verifies a signed TypeTopicMessage frame.
func ParseTopicMessage(p RawPacket) (TopicMessagePayload, error) {
	if !bytes.Equal(p[0:4], MagicBytes[:]) {
		return TopicMessagePayload{}, errors.New("invalid magic bytes")
	}
	if p[4] != TypeTopicMessage {
		return TopicMessagePayload{}, errors.New("not a topic message packet")
	}

	var tmp TopicMessagePayload
	copy(tmp.MessageID[:], p[5:37])
	copy(tmp.SignPub[:], p[37:69])
	copy(tmp.BoxPub[:], p[69:101])
	tmp.Timestamp = int64(binary.BigEndian.Uint64(p[101:109]))
	copy(tmp.Signature[:], p[109:173])

	aliasRaw := bytes.TrimRight(p[173:205], "\x00")
	tmp.Alias = string(aliasRaw)

	offset := 205
	if offset+2 > PacketSize {
		return TopicMessagePayload{}, errors.New("corrupt packet: truncated topic length")
	}
	topicLen := int(binary.BigEndian.Uint16(p[offset : offset+2]))
	offset += 2

	if offset+topicLen+2 > PacketSize {
		return TopicMessagePayload{}, errors.New("corrupt packet: invalid topic length")
	}
	tmp.Topic = string(p[offset : offset+topicLen])
	offset += topicLen

	payloadLen := int(binary.BigEndian.Uint16(p[offset : offset+2]))
	offset += 2

	if offset+payloadLen > PacketSize {
		return TopicMessagePayload{}, errors.New("corrupt packet: invalid payload length")
	}
	tmp.Payload = make([]byte, payloadLen)
	copy(tmp.Payload, p[offset:offset+payloadLen])

	// Validate ambient Ed25519 signature
	signData := ComputeTopicSignData(tmp.Topic, tmp.Timestamp, tmp.BoxPub, tmp.Payload)
	if !ed25519.Verify(tmp.SignPub[:], signData, tmp.Signature[:]) {
		return TopicMessagePayload{}, errors.New("invalid ed25519 signature on topic message")
	}

	return tmp, nil
}
