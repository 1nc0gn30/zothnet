package onion

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/1nc0gn30/zothnet/pkg/crypto"
)

// HopMode controls the onion circuit length and routing strategy.
type HopMode string

const (
	HopModeStandard3Hop HopMode = "standard-3hop"
	HopModeParanoid5Hop HopMode = "paranoid-5hop"
	HopModeLANDirect    HopMode = "lan-direct"
)

// SecurityShield mirrors and extends Tor Browser's security slider.
type SecurityShield string

const (
	ShieldStandard SecurityShield = "standard"
	ShieldSafer    SecurityShield = "safer"
	ShieldSafest   SecurityShield = "safest"
)

// TransportProfile selects the pluggable transport wire framing obfuscation.
type TransportProfile string

const (
	TransportChaChaOBFS4 TransportProfile = "chacha-obfs4"
	TransportTLS13Mimic  TransportProfile = "tls-1.3-mimic"
	TransportQUICNoise   TransportProfile = "quic-noise"
	TransportDirectUDP   TransportProfile = "direct-udp"
)

// ChaffLevel controls adaptive cover-traffic dummy 1,280B Sphinx cell cadence.
type ChaffLevel string

const (
	ChaffOff     ChaffLevel = "off"
	ChaffLow     ChaffLevel = "low"
	ChaffStealth ChaffLevel = "stealth"
	ChaffMax     ChaffLevel = "max"
)

// NormalizeHopMode validates and canonicalizes a hop mode string (accepting short aliases like "3hop", "5hop").
func NormalizeHopMode(raw string) (HopMode, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "standard-3hop", "3hop", "standard", "3":
		return HopModeStandard3Hop, nil
	case "paranoid-5hop", "5hop", "paranoid", "5":
		return HopModeParanoid5Hop, nil
	case "lan-direct", "direct", "1hop", "1":
		return HopModeLANDirect, nil
	default:
		return "", fmt.Errorf("invalid hop_mode %q (expected standard-3hop, paranoid-5hop, or lan-direct)", raw)
	}
}

// HopCount returns the number of onion relay hops for a HopMode.
func (m HopMode) HopCount() int {
	switch m {
	case HopModeParanoid5Hop:
		return 5
	case HopModeLANDirect:
		return 1
	default:
		return 3
	}
}

// NormalizeSecurityShield validates a security shield setting.
func NormalizeSecurityShield(raw string) (SecurityShield, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "standard":
		return ShieldStandard, nil
	case "safer":
		return ShieldSafer, nil
	case "safest", "safest-zero-js", "zero-js":
		return ShieldSafest, nil
	default:
		return "", fmt.Errorf("invalid security_shield %q (expected standard, safer, or safest)", raw)
	}
}

// NormalizeTransportProfile validates a pluggable transport profile.
func NormalizeTransportProfile(raw string) (TransportProfile, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "chacha-obfs4", "obfs4":
		return TransportChaChaOBFS4, nil
	case "tls-1.3-mimic", "tls13", "tls":
		return TransportTLS13Mimic, nil
	case "quic-noise", "quic":
		return TransportQUICNoise, nil
	case "direct-udp", "udp", "direct":
		return TransportDirectUDP, nil
	default:
		return "", fmt.Errorf("invalid transport %q (expected chacha-obfs4, tls-1.3-mimic, quic-noise, or direct-udp)", raw)
	}
}

// TransportDescription returns a concise human-readable technical summary for a transport profile.
func TransportDescription(p TransportProfile) string {
	switch p {
	case TransportChaChaOBFS4:
		return "Uniform random ChaCha20-Poly1305 AEAD framing (zero magic bytes on wire)"
	case TransportTLS13Mimic:
		return "RFC 8446 TLS 1.3 Application Data record framing (0x17 0x03 0x03)"
	case TransportQUICNoise:
		return "RFC 9000 QUIC v1 short-header UDP framing with 8B CID + AEAD payload"
	case TransportDirectUDP:
		return "Raw constant-size 1,280B Sphinx UDP cell framing (LAN/low-overhead)"
	default:
		return "Unknown transport"
	}
}

// NormalizeChaffLevel validates a cover-traffic chaff level.
func NormalizeChaffLevel(raw string) (ChaffLevel, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "off", "none", "disabled":
		return ChaffOff, nil
	case "low":
		return ChaffLow, nil
	case "", "stealth", "medium":
		return ChaffStealth, nil
	case "max", "constant", "high":
		return ChaffMax, nil
	default:
		return "", fmt.Errorf("invalid chaff_level %q (expected off, low, stealth, or max)", raw)
	}
}

// ChaffSpec describes the cadence parameters for a ChaffLevel.
type ChaffSpec struct {
	CadenceMode       string
	TargetCellsPerMin float64
	MeanInterval      time.Duration
	Poisson           bool
}

// ChaffSpecFor returns the timing and cadence policy for a ChaffLevel.
func ChaffSpecFor(level ChaffLevel) ChaffSpec {
	switch level {
	case ChaffOff:
		return ChaffSpec{CadenceMode: "disabled", TargetCellsPerMin: 0, MeanInterval: 0, Poisson: false}
	case ChaffLow:
		return ChaffSpec{CadenceMode: "low-poisson", TargetCellsPerMin: 6, MeanInterval: 10 * time.Second, Poisson: true}
	case ChaffMax:
		return ChaffSpec{CadenceMode: "max-constant", TargetCellsPerMin: 120, MeanInterval: 500 * time.Millisecond, Poisson: false}
	default:
		return ChaffSpec{CadenceMode: "stealth-poisson", TargetCellsPerMin: 30, MeanInterval: 2 * time.Second, Poisson: true}
	}
}

// =========================================================================
// PLUGGABLE TRANSPORT WIRE FRAMING (OBFS4 / TLS 1.3 / QUIC / DIRECT UDP)
// =========================================================================

// WrapTransportFrame encapsulates a 1,280-byte RawPacket using the selected pluggable transport.
// All obfuscated transports eliminate the plaintext "ZOTH" magic signature on the wire.
func WrapTransportFrame(profile TransportProfile, pkt RawPacket, key [32]byte) ([]byte, error) {
	switch profile {
	case TransportDirectUDP:
		out := make([]byte, PacketSize)
		copy(out, pkt[:])
		return out, nil

	case TransportChaChaOBFS4:
		// Wire format: [4B random-looking salt/tag][12B nonce][AEAD(pkt, aad=salt)]
		salt, err := crypto.GenerateRandomBytes(4)
		if err != nil {
			return nil, err
		}
		nonce, err := crypto.GenerateRandomBytes(12)
		if err != nil {
			return nil, err
		}
		ct, err := crypto.EncryptChaCha(key, nonce, pkt[:], salt)
		if err != nil {
			return nil, fmt.Errorf("obfs4 seal failed: %w", err)
		}
		buf := make([]byte, 0, 4+12+len(ct))
		buf = append(buf, salt...)
		buf = append(buf, nonce...)
		buf = append(buf, ct...)
		return buf, nil

	case TransportTLS13Mimic:
		// Wire format: TLS 1.3 Application Data Record
		// [0]=0x17 (Application Data), [1:3]=0x03 0x03 (TLS legacy version),
		// [3:5]=uint16(payloadLen), followed by [12B nonce][AEAD(pkt, aad=tlsHeader)]
		nonce, err := crypto.GenerateRandomBytes(12)
		if err != nil {
			return nil, err
		}
		recordPayloadLen := 12 + PacketSize + 16 // nonce + plaintext + Poly1305 tag
		hdr := []byte{0x17, 0x03, 0x03, byte(recordPayloadLen >> 8), byte(recordPayloadLen & 0xFF)}
		ct, err := crypto.EncryptChaCha(key, nonce, pkt[:], hdr)
		if err != nil {
			return nil, fmt.Errorf("tls-1.3-mimic seal failed: %w", err)
		}
		buf := make([]byte, 0, len(hdr)+len(nonce)+len(ct))
		buf = append(buf, hdr...)
		buf = append(buf, nonce...)
		buf = append(buf, ct...)
		return buf, nil

	case TransportQUICNoise:
		// Wire format: QUIC v1 Short Header lookalike
		// [0]=0x43 (header form=0, fixed bit=1, spin=0, key phase=0, pkt num len=4B)
		// [1:9]=8-byte Destination Connection ID
		// [9:13]=4-byte packet number
		// [13:25]=12-byte nonce
		// [25:]=AEAD(pkt, aad=quicHeader[0:13])
		cid, err := crypto.GenerateRandomBytes(8)
		if err != nil {
			return nil, err
		}
		pktNum, err := crypto.GenerateRandomBytes(4)
		if err != nil {
			return nil, err
		}
		nonce, err := crypto.GenerateRandomBytes(12)
		if err != nil {
			return nil, err
		}
		hdr := make([]byte, 0, 13)
		hdr = append(hdr, 0x43)
		hdr = append(hdr, cid...)
		hdr = append(hdr, pktNum...)
		ct, err := crypto.EncryptChaCha(key, nonce, pkt[:], hdr)
		if err != nil {
			return nil, fmt.Errorf("quic-noise seal failed: %w", err)
		}
		buf := make([]byte, 0, len(hdr)+len(nonce)+len(ct))
		buf = append(buf, hdr...)
		buf = append(buf, nonce...)
		buf = append(buf, ct...)
		return buf, nil

	default:
		return nil, fmt.Errorf("unsupported transport profile: %q", profile)
	}
}

// UnwrapTransportFrame reverses WrapTransportFrame and validates frame integrity & AEAD tag.
func UnwrapTransportFrame(profile TransportProfile, wire []byte, key [32]byte) (RawPacket, error) {
	var pkt RawPacket
	switch profile {
	case TransportDirectUDP:
		if len(wire) != PacketSize {
			return pkt, fmt.Errorf("direct-udp frame length mismatch: got %d, expected %d", len(wire), PacketSize)
		}
		copy(pkt[:], wire)
		return pkt, nil

	case TransportChaChaOBFS4:
		expected := 4 + 12 + PacketSize + 16
		if len(wire) != expected {
			return pkt, fmt.Errorf("chacha-obfs4 frame length mismatch: got %d, expected %d", len(wire), expected)
		}
		salt := wire[0:4]
		nonce := wire[4:16]
		ct := wire[16:]
		plain, err := crypto.DecryptChaCha(key, nonce, ct, salt)
		if err != nil {
			return pkt, fmt.Errorf("chacha-obfs4 unwrap failed: %w", err)
		}
		if len(plain) != PacketSize {
			return pkt, errors.New("chacha-obfs4 decrypted payload size mismatch")
		}
		copy(pkt[:], plain)
		return pkt, nil

	case TransportTLS13Mimic:
		expected := 5 + 12 + PacketSize + 16
		if len(wire) != expected {
			return pkt, fmt.Errorf("tls-1.3-mimic frame length mismatch: got %d, expected %d", len(wire), expected)
		}
		if wire[0] != 0x17 || wire[1] != 0x03 || wire[2] != 0x03 {
			return pkt, errors.New("invalid TLS 1.3 record header")
		}
		recLen := int(binary.BigEndian.Uint16(wire[3:5]))
		if recLen != len(wire)-5 {
			return pkt, fmt.Errorf("tls-1.3-mimic record length mismatch: header=%d actual=%d", recLen, len(wire)-5)
		}
		hdr := wire[0:5]
		nonce := wire[5:17]
		ct := wire[17:]
		plain, err := crypto.DecryptChaCha(key, nonce, ct, hdr)
		if err != nil {
			return pkt, fmt.Errorf("tls-1.3-mimic unwrap failed: %w", err)
		}
		if len(plain) != PacketSize {
			return pkt, errors.New("tls-1.3-mimic decrypted payload size mismatch")
		}
		copy(pkt[:], plain)
		return pkt, nil

	case TransportQUICNoise:
		expected := 13 + 12 + PacketSize + 16
		if len(wire) != expected {
			return pkt, fmt.Errorf("quic-noise frame length mismatch: got %d, expected %d", len(wire), expected)
		}
		if (wire[0] & 0xC0) != 0x40 {
			return pkt, errors.New("invalid QUIC v1 short header")
		}
		hdr := wire[0:13]
		nonce := wire[13:25]
		ct := wire[25:]
		plain, err := crypto.DecryptChaCha(key, nonce, ct, hdr)
		if err != nil {
			return pkt, fmt.Errorf("quic-noise unwrap failed: %w", err)
		}
		if len(plain) != PacketSize {
			return pkt, errors.New("quic-noise decrypted payload size mismatch")
		}
		copy(pkt[:], plain)
		return pkt, nil

	default:
		return pkt, fmt.Errorf("unsupported transport profile: %q", profile)
	}
}

// =========================================================================
// CIRCUIT POOL, GUARD PINNING, STREAM ISOLATION & COVER TRAFFIC ENGINE
// =========================================================================

// PeerCandidate represents a live mesh peer provided by the node layer.
type PeerCandidate struct {
	NodeID    string
	Alias     string
	Endpoint  string
	LatencyMs int64
	Score     float64
	BoxPub    [32]byte
	HasBoxPub bool
}

// CircuitHop describes a single hop inside an active Sphinx onion circuit.
type CircuitHop struct {
	Index       int     `json:"index"`
	Role        string  `json:"role"`
	Alias       string  `json:"alias"`
	NodeID      string  `json:"node_id"`
	Fingerprint string  `json:"fingerprint"`
	Endpoint    string  `json:"endpoint"`
	Region      string  `json:"region"`
	LatencyMs   int64   `json:"latency_ms"`
	Score       float64 `json:"score"`
	Pinned      bool    `json:"pinned"`
	LivePeer    bool    `json:"live_peer"`
	Active      bool    `json:"active"`
}

// PinnedGuardInfo captures the persistent entry guard node pinned to defeat guard-discovery/Sybil attacks.
type PinnedGuardInfo struct {
	NodeID          string    `json:"node_id"`
	Alias           string    `json:"alias"`
	Fingerprint     string    `json:"fingerprint"`
	Endpoint        string    `json:"endpoint"`
	Region          string    `json:"region"`
	LatencyMs       int64     `json:"latency_ms"`
	Score           float64   `json:"score"`
	PinnedAt        time.Time `json:"pinned_at"`
	PinDurationDays int       `json:"pin_duration_days"`
	BoxPubHex       string    `json:"box_pub_hex"`
	boxPub          [32]byte
	boxPriv         [32]byte
	hasLocalPriv    bool
}

// Circuit represents a live multi-hop Sphinx onion circuit.
type Circuit struct {
	ID             string           `json:"id"`
	Domain         string           `json:"domain"`
	Purpose        string           `json:"purpose"`
	HopMode        HopMode          `json:"hop_mode"`
	Hops           []CircuitHop     `json:"hops"`
	TotalLatencyMs int64            `json:"total_latency_ms"`
	SphinxWrapUs   int64            `json:"sphinx_wrap_us"`
	SphinxPeelUs   int64            `json:"sphinx_peel_us"`
	EphemeralPub   string           `json:"ephemeral_pub"`
	Transport      TransportProfile `json:"transport"`
	WireFrameSize  int              `json:"wire_frame_size"`
	StreamsCount   int              `json:"streams_count"`
	CreatedAt      time.Time        `json:"created_at"`
	Active         bool             `json:"active"`
}

// DomainIsolationEntry summarizes a domain's bound isolated circuit.
type DomainIsolationEntry struct {
	Domain       string    `json:"domain"`
	CircuitID    string    `json:"circuit_id"`
	ExitAlias    string    `json:"exit_alias"`
	ExitRegion   string    `json:"exit_region"`
	HopCount     int       `json:"hop_count"`
	LatencyMs    int64     `json:"latency_ms"`
	SphinxWrapUs int64     `json:"sphinx_wrap_us"`
	StreamsCount int       `json:"streams_count"`
	CreatedAt    time.Time `json:"created_at"`
}

// CircuitConfig holds user-configurable anonymity, shield, transport, and chaff settings.
type CircuitConfig struct {
	HopMode        HopMode          `json:"hop_mode"`
	HopCount       int              `json:"hop_count"`
	SecurityShield SecurityShield   `json:"security_shield"`
	Transport      TransportProfile `json:"transport"`
	TransportDesc  string           `json:"transport_desc"`
	ChaffLevel     ChaffLevel       `json:"chaff_level"`
	ChaffCadence   string           `json:"chaff_cadence_mode"`
	ChaffRateMin   float64          `json:"chaff_rate_per_min"`
}

// ChaffTelemetry exposes adaptive cover-traffic cell counters.
type ChaffTelemetry struct {
	Level             ChaffLevel `json:"level"`
	CadenceMode       string     `json:"cadence_mode"`
	TargetCellsPerMin float64    `json:"target_cells_per_min"`
	DummyCellsSent    uint64     `json:"dummy_cells_sent"`
	DummyBytesSent    uint64     `json:"dummy_bytes_sent"`
	LastCellAt        *time.Time `json:"last_cell_at,omitempty"`
}

// SOCKS5Status summarizes the local SOCKS5 onion proxy state.
type SOCKS5Status struct {
	Enabled          bool   `json:"enabled"`
	ListenAddr       string `json:"listen_addr"`
	ActiveStreams    int64  `json:"active_streams"`
	TotalStreams     uint64 `json:"total_streams"`
	IsolatedCircuits int    `json:"isolated_circuits"`
	BlockedDNSLeaks  uint64 `json:"blocked_dns_leaks"`
	ZothResolved     uint64 `json:"zoth_resolved"`
	BytesRelayed     uint64 `json:"bytes_relayed"`
}

// CircuitSnapshot is the complete telemetry payload returned by GET /api/circuits.
type CircuitSnapshot struct {
	LocalNodeID         string                 `json:"local_node_id"`
	LocalAlias          string                 `json:"local_alias"`
	EphemeralSessionPub string                 `json:"ephemeral_session_pub"`
	IdentityEpoch       uint64                 `json:"identity_epoch"`
	LastRotatedAt       time.Time              `json:"last_rotated_at"`
	Config              CircuitConfig          `json:"config"`
	PinnedGuard         PinnedGuardInfo        `json:"pinned_guard"`
	PrimaryCircuit      *Circuit               `json:"primary_circuit"`
	Circuits            []*Circuit             `json:"circuits"`
	IsolatedDomains     []DomainIsolationEntry `json:"isolated_domains"`
	IsolatedCount       int                    `json:"isolated_count"`
	Chaff               ChaffTelemetry         `json:"chaff"`
	SOCKS5              SOCKS5Status           `json:"socks5"`
	WireFrameSize       int                    `json:"wire_frame_size"`
	Cipher              string                 `json:"cipher"`
	Timestamp           int64                  `json:"timestamp"`
}

// RotateIdentityResult reports the outcome of an atomic New Identity operation.
type RotateIdentityResult struct {
	ScrubbedSessions    int              `json:"scrubbed_sessions"`
	IdentityEpoch       uint64           `json:"identity_epoch"`
	EphemeralSessionPub string           `json:"ephemeral_session_pub"`
	GuardPreserved      bool             `json:"guard_preserved"`
	GuardFingerprint    string           `json:"guard_fingerprint"`
	PrimaryCircuit      *Circuit         `json:"primary_circuit"`
	Snapshot            *CircuitSnapshot `json:"snapshot"`
}

type relayDescriptor struct {
	NodeID       string
	Alias        string
	Fingerprint  string
	Endpoint     string
	Region       string
	LatencyMs    int64
	Score        float64
	BoxPub       [32]byte
	BoxPriv      [32]byte
	HasLocalPriv bool
	IsLivePeer   bool
}

// CircuitManagerOptions configures a CircuitManager instance.
type CircuitManagerOptions struct {
	LocalNodeID    string
	LocalAlias     string
	GuardStatePath string // Optional path to persist pinned entry guard; empty = in-memory only
	PeerProvider   func() []PeerCandidate
	ChaffSink      func(frame []byte) // Optional callback invoked whenever a chaff cell is emitted
	StartChaffLoop bool               // Whether to start background adaptive cover-traffic shaper
}

// CircuitManager orchestrates multi-hop Sphinx circuits, entry guard pinning,
// per-domain stream isolation, identity rotation, and adaptive cover-traffic shaping.
type CircuitManager struct {
	mu              sync.RWMutex
	localNodeID     string
	localAlias      string
	guardStatePath  string
	peerProvider    func() []PeerCandidate
	chaffSink       func(frame []byte)
	socks5Provider  func() SOCKS5Status
	config          CircuitConfig
	pinnedGuard     PinnedGuardInfo
	syntheticPool   []relayDescriptor
	ephemSessionPub [32]byte
	ephemSessionKey [32]byte
	identityEpoch   uint64
	lastRotatedAt   time.Time

	primaryCircuitID string
	circuits         map[string]*Circuit
	domainCircuits   map[string]string // normalized domain -> circuit ID
	rotationCounter  uint64

	// Cover traffic counters (atomic for lock-free reads/increments)
	dummyCellsSent atomic.Uint64
	dummyBytesSent atomic.Uint64
	lastChaffUnix  atomic.Int64
	isolatedCount  atomic.Int32

	chaffNotify chan struct{}
	stopCh      chan struct{}
	stopOnce    sync.Once
}

// NewCircuitManager creates and initializes a multi-circuit onion manager with a pinned entry guard.
func NewCircuitManager(opts CircuitManagerOptions) *CircuitManager {
	if opts.LocalNodeID == "" {
		opts.LocalNodeID = "zoth:local-sovereign-node"
	}
	if opts.LocalAlias == "" {
		opts.LocalAlias = "sovereign-node"
	}

	cm := &CircuitManager{
		localNodeID:    opts.LocalNodeID,
		localAlias:     opts.LocalAlias,
		guardStatePath: opts.GuardStatePath,
		peerProvider:   opts.PeerProvider,
		chaffSink:      opts.ChaffSink,
		config: CircuitConfig{
			HopMode:        HopModeStandard3Hop,
			HopCount:       HopModeStandard3Hop.HopCount(),
			SecurityShield: ShieldStandard,
			Transport:      TransportChaChaOBFS4,
			TransportDesc:  TransportDescription(TransportChaChaOBFS4),
			ChaffLevel:     ChaffStealth,
			ChaffCadence:   ChaffSpecFor(ChaffStealth).CadenceMode,
			ChaffRateMin:   ChaffSpecFor(ChaffStealth).TargetCellsPerMin,
		},
		identityEpoch:  1,
		lastRotatedAt:  time.Now().UTC(),
		circuits:       make(map[string]*Circuit),
		domainCircuits: make(map[string]string),
		chaffNotify:    make(chan struct{}, 1),
		stopCh:         make(chan struct{}),
	}

	cm.syntheticPool = generateRelayPool()
	cm.rotateEphemeralKeysLocked()
	cm.initPinnedGuardLocked()

	// Build initial primary circuit with real Sphinx 1,280B wrap/peel timing
	primary := cm.buildCircuitLocked("default", "primary-mesh")
	cm.circuits[primary.ID] = primary
	cm.primaryCircuitID = primary.ID

	if opts.StartChaffLoop {
		go cm.chaffLoop()
	}

	return cm
}

// Close stops background cover-traffic shaping cleanly.
func (cm *CircuitManager) Close() {
	cm.stopOnce.Do(func() {
		close(cm.stopCh)
	})
}

// SetSOCKS5Provider registers a status callback for an attached local SOCKS5 proxy.
func (cm *CircuitManager) SetSOCKS5Provider(fn func() SOCKS5Status) {
	cm.mu.Lock()
	defer cm.mu.Unlock()
	cm.socks5Provider = fn
}

// UpdateLocalIdentity refreshes the reported local alias/nodeID (e.g. after alias rotation).
func (cm *CircuitManager) UpdateLocalIdentity(nodeID, alias string) {
	cm.mu.Lock()
	defer cm.mu.Unlock()
	if nodeID != "" {
		cm.localNodeID = nodeID
	}
	if alias != "" {
		cm.localAlias = alias
	}
}

// IsolatedCount returns the current number of per-domain isolated circuits (lock-free).
func (cm *CircuitManager) IsolatedCount() int {
	return int(cm.isolatedCount.Load())
}

// Config returns a copy of the current CircuitConfig.
func (cm *CircuitManager) Config() CircuitConfig {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	return cm.config
}

// PinnedGuard returns the persistent entry guard info.
func (cm *CircuitManager) PinnedGuard() PinnedGuardInfo {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	return cm.pinnedGuard
}

// NormalizeTargetDomain extracts a canonical lowercase hostname from URLs, zoth:// routes, or host:port strings.
func NormalizeTargetDomain(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return ""
	}
	if strings.Contains(s, "://") {
		if u, err := url.Parse(s); err == nil && u.Hostname() != "" {
			s = u.Hostname()
		} else {
			s = strings.TrimPrefix(s, "zoth://")
			s = strings.TrimPrefix(s, "http://")
			s = strings.TrimPrefix(s, "https://")
		}
	}
	if idx := strings.IndexByte(s, '/'); idx >= 0 {
		s = s[:idx]
	}
	if idx := strings.IndexByte(s, '?'); idx >= 0 {
		s = s[:idx]
	}
	// Strip :port if present (and not bare IPv6)
	if strings.Count(s, ":") == 1 {
		if idx := strings.LastIndexByte(s, ':'); idx > 0 {
			s = s[:idx]
		}
	}
	return strings.Trim(s, "[] \t\r\n.")
}

// IsolateDomain returns the isolated onion circuit dedicated to the given domain/host.
// If no circuit exists yet for that domain, a fresh circuit with distinct mix/exit hops
// and an independent ephemeral Curve25519 key is constructed.
func (cm *CircuitManager) IsolateDomain(target string) (*Circuit, bool, error) {
	domain := NormalizeTargetDomain(target)
	if domain == "" {
		return nil, false, errors.New("domain or hostname is required")
	}

	cm.mu.Lock()
	defer cm.mu.Unlock()

	if cid, ok := cm.domainCircuits[domain]; ok {
		if existing, exists := cm.circuits[cid]; exists && existing.Active {
			existing.StreamsCount++
			cp := cloneCircuit(existing)
			return cp, true, nil
		}
	}

	ckt := cm.buildCircuitLocked(domain, "stream-isolated")
	ckt.StreamsCount = 1
	cm.circuits[ckt.ID] = ckt
	cm.domainCircuits[domain] = ckt.ID
	cm.isolatedCount.Store(int32(len(cm.domainCircuits)))
	return cloneCircuit(ckt), false, nil
}

// RotateIdentity performs a Tor-surpassing atomic "New Identity":
// tears down all active circuits, scrubs all per-domain stream-isolation mappings,
// rotates ephemeral Curve25519 session keys, preserves the pinned Entry Guard
// (defending against guard-discovery/Sybil correlation), and constructs a fresh
// Guard -> Mix -> Exit circuit with newly measured Sphinx 1,280B wrap/peel latency.
func (cm *CircuitManager) RotateIdentity() *RotateIdentityResult {
	cm.mu.Lock()
	scrubbed := len(cm.domainCircuits)
	// Explicitly zero old circuits and isolation maps
	for id, c := range cm.circuits {
		c.Active = false
		delete(cm.circuits, id)
	}
	cm.domainCircuits = make(map[string]string)
	cm.isolatedCount.Store(0)

	// Rotate ephemeral Curve25519 session keys and bump identity epoch
	cm.rotateEphemeralKeysLocked()
	cm.identityEpoch++
	cm.lastRotatedAt = time.Now().UTC()

	// Rebuild fresh primary circuit using pinned guard + fresh Mix/Exit hops
	primary := cm.buildCircuitLocked("default", "primary-mesh")
	cm.circuits[primary.ID] = primary
	cm.primaryCircuitID = primary.ID

	res := &RotateIdentityResult{
		ScrubbedSessions:    scrubbed,
		IdentityEpoch:       cm.identityEpoch,
		EphemeralSessionPub: hex.EncodeToString(cm.ephemSessionPub[:]),
		GuardPreserved:      true,
		GuardFingerprint:    cm.pinnedGuard.Fingerprint,
		PrimaryCircuit:      cloneCircuit(primary),
	}
	snap := cm.snapshotLocked()
	cm.mu.Unlock()

	res.Snapshot = snap
	return res
}

// UpdateConfigRequest represents partial or full updates to CircuitConfig.
type UpdateConfigRequest struct {
	HopMode        string `json:"hop_mode,omitempty"`
	SecurityShield string `json:"security_shield,omitempty"`
	Transport      string `json:"transport,omitempty"`
	ChaffLevel     string `json:"chaff_level,omitempty"`
}

// UpdateConfig validates and applies anonymity, transport, hop-mode, and chaff updates.
func (cm *CircuitManager) UpdateConfig(req UpdateConfigRequest) (*CircuitSnapshot, error) {
	cm.mu.Lock()
	next := cm.config
	hopModeChanged := false
	chaffChanged := false

	if strings.TrimSpace(req.HopMode) != "" {
		hm, err := NormalizeHopMode(req.HopMode)
		if err != nil {
			cm.mu.Unlock()
			return nil, err
		}
		if hm != next.HopMode {
			hopModeChanged = true
		}
		next.HopMode = hm
		next.HopCount = hm.HopCount()
	}
	if strings.TrimSpace(req.SecurityShield) != "" {
		sh, err := NormalizeSecurityShield(req.SecurityShield)
		if err != nil {
			cm.mu.Unlock()
			return nil, err
		}
		next.SecurityShield = sh
	}
	if strings.TrimSpace(req.Transport) != "" {
		tp, err := NormalizeTransportProfile(req.Transport)
		if err != nil {
			cm.mu.Unlock()
			return nil, err
		}
		next.Transport = tp
		next.TransportDesc = TransportDescription(tp)
	}
	if strings.TrimSpace(req.ChaffLevel) != "" {
		cl, err := NormalizeChaffLevel(req.ChaffLevel)
		if err != nil {
			cm.mu.Unlock()
			return nil, err
		}
		if cl != next.ChaffLevel {
			chaffChanged = true
		}
		next.ChaffLevel = cl
		spec := ChaffSpecFor(cl)
		next.ChaffCadence = spec.CadenceMode
		next.ChaffRateMin = spec.TargetCellsPerMin
	}

	cm.config = next

	// Update active transport tag on existing circuits; if hop count changed, rebuild circuits cleanly
	if hopModeChanged {
		oldDomains := make([]string, 0, len(cm.domainCircuits))
		for dom := range cm.domainCircuits {
			oldDomains = append(oldDomains, dom)
		}
		sort.Strings(oldDomains)
		cm.circuits = make(map[string]*Circuit)
		cm.domainCircuits = make(map[string]string)
	cm.isolatedCount.Store(0)

		primary := cm.buildCircuitLocked("default", "primary-mesh")
		cm.circuits[primary.ID] = primary
		cm.primaryCircuitID = primary.ID

		for _, dom := range oldDomains {
			c := cm.buildCircuitLocked(dom, "stream-isolated")
			c.StreamsCount = 1
			cm.circuits[c.ID] = c
			cm.domainCircuits[dom] = c.ID
		}
		cm.isolatedCount.Store(int32(len(cm.domainCircuits)))
	} else {
		for _, c := range cm.circuits {
			c.Transport = next.Transport
		}
	}

	snap := cm.snapshotLocked()
	cm.mu.Unlock()

	if chaffChanged {
		select {
		case cm.chaffNotify <- struct{}{}:
		default:
		}
	}

	return snap, nil
}

// EmitChaffCell builds a genuine constant-size 1,280-byte Sphinx dummy cell,
// wraps it using the active Pluggable Transport profile, updates telemetry counters,
// and forwards it to the optional ChaffSink.
func (cm *CircuitManager) EmitChaffCell() ([]byte, error) {
	cm.mu.RLock()
	transport := cm.config.Transport
	key := cm.ephemSessionKey
	sink := cm.chaffSink
	cm.mu.RUnlock()

	// Construct a real 1,280-byte padded dummy cell (indistinguishable from real Sphinx frames)
	dummyHeader := make([]byte, 16)
	_, _ = io.ReadFull(rand.Reader, dummyHeader)
	rawPkt, err := PadPacket(dummyHeader)
	if err != nil {
		return nil, err
	}

	wire, err := WrapTransportFrame(transport, rawPkt, key)
	if err != nil {
		return nil, err
	}

	cm.dummyCellsSent.Add(1)
	cm.dummyBytesSent.Add(uint64(len(wire)))
	cm.lastChaffUnix.Store(time.Now().UTC().UnixNano())

	if sink != nil {
		sink(wire)
	}
	return wire, nil
}

// Snapshot returns a thread-safe deep snapshot of the entire circuit & anonymity state.
func (cm *CircuitManager) Snapshot() *CircuitSnapshot {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	return cm.snapshotLocked()
}

func (cm *CircuitManager) snapshotLocked() *CircuitSnapshot {
	circuits := make([]*Circuit, 0, len(cm.circuits))
	for _, c := range cm.circuits {
		circuits = append(circuits, cloneCircuit(c))
	}
	sort.Slice(circuits, func(i, j int) bool {
		if circuits[i].ID == cm.primaryCircuitID {
			return true
		}
		if circuits[j].ID == cm.primaryCircuitID {
			return false
		}
		return circuits[i].Domain < circuits[j].Domain
	})

	isolated := make([]DomainIsolationEntry, 0, len(cm.domainCircuits))
	for dom, cid := range cm.domainCircuits {
		c, ok := cm.circuits[cid]
		if !ok {
			continue
		}
		exitAlias := "direct"
		exitRegion := "LOCAL"
		if len(c.Hops) > 0 {
			last := c.Hops[len(c.Hops)-1]
			exitAlias = last.Alias
			exitRegion = last.Region
		}
		isolated = append(isolated, DomainIsolationEntry{
			Domain:       dom,
			CircuitID:    c.ID,
			ExitAlias:    exitAlias,
			ExitRegion:   exitRegion,
			HopCount:     len(c.Hops),
			LatencyMs:    c.TotalLatencyMs,
			SphinxWrapUs: c.SphinxWrapUs,
			StreamsCount: c.StreamsCount,
			CreatedAt:    c.CreatedAt,
		})
	}
	sort.Slice(isolated, func(i, j int) bool {
		return isolated[i].Domain < isolated[j].Domain
	})

	var primary *Circuit
	if p, ok := cm.circuits[cm.primaryCircuitID]; ok {
		primary = cloneCircuit(p)
	}

	spec := ChaffSpecFor(cm.config.ChaffLevel)
	chaff := ChaffTelemetry{
		Level:             cm.config.ChaffLevel,
		CadenceMode:       spec.CadenceMode,
		TargetCellsPerMin: spec.TargetCellsPerMin,
		DummyCellsSent:    cm.dummyCellsSent.Load(),
		DummyBytesSent:    cm.dummyBytesSent.Load(),
	}
	if lastNano := cm.lastChaffUnix.Load(); lastNano > 0 {
		t := time.Unix(0, lastNano).UTC()
		chaff.LastCellAt = &t
	}

	socksStatus := SOCKS5Status{
		Enabled:          false,
		IsolatedCircuits: len(cm.domainCircuits),
	}
	if cm.socks5Provider != nil {
		socksStatus = cm.socks5Provider()
		socksStatus.IsolatedCircuits = len(cm.domainCircuits)
	}

	return &CircuitSnapshot{
		LocalNodeID:         cm.localNodeID,
		LocalAlias:          cm.localAlias,
		EphemeralSessionPub: hex.EncodeToString(cm.ephemSessionPub[:]),
		IdentityEpoch:       cm.identityEpoch,
		LastRotatedAt:       cm.lastRotatedAt,
		Config:              cm.config,
		PinnedGuard:         cm.pinnedGuard,
		PrimaryCircuit:      primary,
		Circuits:            circuits,
		IsolatedDomains:     isolated,
		IsolatedCount:       len(isolated),
		Chaff:               chaff,
		SOCKS5:              socksStatus,
		WireFrameSize:       PacketSize,
		Cipher:              "Sphinx-1280B · X25519 + ChaCha20-Poly1305",
		Timestamp:           time.Now().Unix(),
	}
}

func (cm *CircuitManager) chaffLoop() {
	for {
		cm.mu.RLock()
		level := cm.config.ChaffLevel
		cm.mu.RUnlock()

		spec := ChaffSpecFor(level)
		if spec.MeanInterval <= 0 {
			select {
			case <-cm.stopCh:
				return
			case <-cm.chaffNotify:
				continue
			}
		}

		delay := spec.MeanInterval
		if spec.Poisson {
			delay = samplePoissonDelay(spec.MeanInterval)
		}

		timer := time.NewTimer(delay)
		select {
		case <-cm.stopCh:
			timer.Stop()
			return
		case <-cm.chaffNotify:
			timer.Stop()
			continue
		case <-timer.C:
			_, _ = cm.EmitChaffCell()
		}
	}
}

func samplePoissonDelay(mean time.Duration) time.Duration {
	var b [8]byte
	if _, err := io.ReadFull(rand.Reader, b[:]); err != nil {
		return mean
	}
	// Uniform float in (0, 1]
	u := (float64(binary.BigEndian.Uint64(b[:])>>11) + 1.0) / float64(uint64(1)<<53)
	factor := -math.Log(u)
	if factor < 0.25 {
		factor = 0.25
	}
	if factor > 3.0 {
		factor = 3.0
	}
	return time.Duration(float64(mean) * factor)
}

func (cm *CircuitManager) rotateEphemeralKeysLocked() {
	pub, priv, err := crypto.GenerateEphemeralKeypair()
	if err == nil {
		cm.ephemSessionPub = pub
		cm.ephemSessionKey = priv
	}
}

func (cm *CircuitManager) initPinnedGuardLocked() {
	// Try loading persisted guard if path is configured and still within pin window
	if cm.guardStatePath != "" {
		if data, err := os.ReadFile(cm.guardStatePath); err == nil {
			var persisted PinnedGuardInfo
			if err := json.Unmarshal(data, &persisted); err == nil && persisted.Fingerprint != "" && persisted.BoxPubHex != "" {
				pinDays := persisted.PinDurationDays
				if pinDays <= 0 {
					pinDays = 60
				}
				notExpired := persisted.PinnedAt.IsZero() || time.Since(persisted.PinnedAt) < time.Duration(pinDays)*24*time.Hour
				if notExpired {
					if rawPub, err := hex.DecodeString(persisted.BoxPubHex); err == nil && len(rawPub) == 32 {
						copy(persisted.boxPub[:], rawPub)
						// Match local priv if from synthetic pool
						for _, r := range cm.syntheticPool {
							if r.Fingerprint == persisted.Fingerprint {
								persisted.boxPriv = r.BoxPriv
								persisted.hasLocalPriv = r.HasLocalPriv
								break
							}
						}
						cm.pinnedGuard = persisted
						return
					}
				}
			}
		}
	}

	// Select highest-reputation guard from synthetic pool or live peers
	guard := cm.syntheticPool[0]
	if cm.peerProvider != nil {
		peers := cm.peerProvider()
		sort.Slice(peers, func(i, j int) bool { return peers[i].Score > peers[j].Score })
		if len(peers) > 0 {
			p := peers[0]
			pub := decodePeerPub(p)
			guard = relayDescriptor{
				NodeID:      p.NodeID,
				Alias:       p.Alias,
				Fingerprint: computeFingerprint(pub[:]),
				Endpoint:    p.Endpoint,
				Region:      "MESH-LIVE",
				LatencyMs:   clampLatency(p.LatencyMs, 11),
				Score:       p.Score,
				BoxPub:      pub,
				IsLivePeer:  true,
			}
		}
	}

	cm.pinnedGuard = PinnedGuardInfo{
		NodeID:          guard.NodeID,
		Alias:           guard.Alias,
		Fingerprint:     guard.Fingerprint,
		Endpoint:        guard.Endpoint,
		Region:          guard.Region,
		LatencyMs:       guard.LatencyMs,
		Score:           guard.Score,
		PinnedAt:        time.Now().UTC(),
		PinDurationDays: 60,
		BoxPubHex:       hex.EncodeToString(guard.BoxPub[:]),
		boxPub:          guard.BoxPub,
		boxPriv:         guard.BoxPriv,
		hasLocalPriv:    guard.HasLocalPriv,
	}

	if cm.guardStatePath != "" {
		_ = os.MkdirAll(filepath.Dir(cm.guardStatePath), 0755)
		if data, err := json.MarshalIndent(cm.pinnedGuard, "", "  "); err == nil {
			_ = os.WriteFile(cm.guardStatePath, data, 0600)
		}
	}
}

func (cm *CircuitManager) buildCircuitLocked(domain, purpose string) *Circuit {
	cm.rotationCounter++
	hopCount := cm.config.HopMode.HopCount()

	// Collect candidate relays: live peers first, then synthetic pool
	var pool []relayDescriptor
	seenIDs := make(map[string]bool)

	if cm.peerProvider != nil {
		peers := cm.peerProvider()
		sort.Slice(peers, func(i, j int) bool { return peers[i].Score > peers[j].Score })
		for _, p := range peers {
			if p.NodeID == "" || seenIDs[p.NodeID] {
				continue
			}
			pub := decodePeerPub(p)
			seenIDs[p.NodeID] = true
			pool = append(pool, relayDescriptor{
				NodeID:      p.NodeID,
				Alias:       p.Alias,
				Fingerprint: computeFingerprint(pub[:]),
				Endpoint:    p.Endpoint,
				Region:      "MESH-LIVE",
				LatencyMs:   clampLatency(p.LatencyMs, 14),
				Score:       p.Score,
				BoxPub:      pub,
				IsLivePeer:  true,
			})
		}
	}
	for _, r := range cm.syntheticPool {
		if !seenIDs[r.NodeID] {
			seenIDs[r.NodeID] = true
			pool = append(pool, r)
		}
	}

	selected := make([]relayDescriptor, 0, hopCount)
	usedFP := make(map[string]bool)

	// Hop 0: Pinned Entry Guard (for 3-hop and 5-hop modes)
	if cm.config.HopMode != HopModeLANDirect {
		guardDesc := relayDescriptor{
			NodeID:       cm.pinnedGuard.NodeID,
			Alias:        cm.pinnedGuard.Alias,
			Fingerprint:  cm.pinnedGuard.Fingerprint,
			Endpoint:     cm.pinnedGuard.Endpoint,
			Region:       cm.pinnedGuard.Region,
			LatencyMs:    cm.pinnedGuard.LatencyMs,
			Score:        cm.pinnedGuard.Score,
			BoxPub:       cm.pinnedGuard.boxPub,
			BoxPriv:      cm.pinnedGuard.boxPriv,
			HasLocalPriv: cm.pinnedGuard.hasLocalPriv,
		}
		selected = append(selected, guardDesc)
		usedFP[guardDesc.Fingerprint] = true
	}

	// Select remaining Mix & Exit hops deterministically diversified by epoch + rotation + domain
	seedHash := sha256.Sum256([]byte(fmt.Sprintf("%s:%d:%d", domain, cm.identityEpoch, cm.rotationCounter)))
	startIdx := int(binary.BigEndian.Uint32(seedHash[0:4])) % len(pool)
	// Pick a stride coprime with len(pool) so every relay in the pool is visited
	stride := 1
	for _, s := range []int{5, 3, 2, 1} {
		if gcd(s, len(pool)) == 1 {
			stride = s
			break
		}
	}

	for step := 0; len(selected) < hopCount && step < len(pool); step++ {
		cand := pool[(startIdx+step*stride)%len(pool)]
		if usedFP[cand.Fingerprint] {
			continue
		}
		usedFP[cand.Fingerprint] = true
		selected = append(selected, cand)
	}

	// Execute REAL Sphinx 1,280B onion wrap (and peel verification for local-key hops)
	onionHops := make([]OnionRouteHop, len(selected))
	for i, r := range selected {
		onionHops[i] = OnionRouteHop{HopPub: r.BoxPub}
	}
	probePayload := []byte("zoth-circuit-probe:" + domain)
	wrapStart := time.Now()
	pkt, wrapErr := BuildOnionPacket(onionHops, SubtypePing, probePayload)
	wrapUs := time.Since(wrapStart).Microseconds()
	if wrapUs <= 0 {
		wrapUs = 1
	}

	var peelUs int64
	if wrapErr == nil && len(pkt) == PacketSize {
		allLocal := true
		for _, r := range selected {
			if !r.HasLocalPriv {
				allLocal = false
				break
			}
		}
		if allLocal {
			peelStart := time.Now()
			cur := pkt
			for i, r := range selected {
				res, err := PeelOnionLayer(cur, r.BoxPriv)
				if err != nil {
					break
				}
				if i < len(selected)-1 && !res.IsFinal {
					cur = res.NextHopFrame
				}
			}
			peelUs = time.Since(peelStart).Microseconds()
			if peelUs <= 0 {
				peelUs = 1
			}
		} else if len(cm.syntheticPool) >= len(selected) {
			// When a hop is a remote peer or persisted guard without a local private key,
			// measure real N-hop peel timing against local-key verification relays.
			benchHops := make([]OnionRouteHop, len(selected))
			for i := range selected {
				benchHops[i] = OnionRouteHop{HopPub: cm.syntheticPool[i].BoxPub}
			}
			if benchPkt, err := BuildOnionPacket(benchHops, SubtypePing, probePayload); err == nil {
				peelStart := time.Now()
				cur := benchPkt
				for i := range selected {
					res, err := PeelOnionLayer(cur, cm.syntheticPool[i].BoxPriv)
					if err != nil {
						break
					}
					if i < len(selected)-1 && !res.IsFinal {
						cur = res.NextHopFrame
					}
				}
				peelUs = time.Since(peelStart).Microseconds()
				if peelUs <= 0 {
					peelUs = 1
				}
			}
		}
	}

	// Per-circuit ephemeral Curve25519 key
	cktPub, _, _ := crypto.GenerateEphemeralKeypair()

	roles := rolesForHopCount(hopCount)
	hops := make([]CircuitHop, len(selected))
	var totalLatency int64
	for i, r := range selected {
		lat := r.LatencyMs
		if lat <= 0 {
			lat = 10 + int64(i*7)
		}
		totalLatency += lat
		hops[i] = CircuitHop{
			Index:       i + 1,
			Role:        roles[i],
			Alias:       r.Alias,
			NodeID:      r.NodeID,
			Fingerprint: r.Fingerprint,
			Endpoint:    r.Endpoint,
			Region:      r.Region,
			LatencyMs:   lat,
			Score:       r.Score,
			Pinned:      i == 0 && cm.config.HopMode != HopModeLANDirect,
			LivePeer:    r.IsLivePeer,
			Active:      true,
		}
	}

	idBytes := make([]byte, 6)
	_, _ = io.ReadFull(rand.Reader, idBytes)
	cktID := "ckt-" + hex.EncodeToString(idBytes)

	return &Circuit{
		ID:             cktID,
		Domain:         domain,
		Purpose:        purpose,
		HopMode:        cm.config.HopMode,
		Hops:           hops,
		TotalLatencyMs: totalLatency,
		SphinxWrapUs:   wrapUs,
		SphinxPeelUs:   peelUs,
		EphemeralPub:   hex.EncodeToString(cktPub[:]),
		Transport:      cm.config.Transport,
		WireFrameSize:  PacketSize,
		StreamsCount:   0,
		CreatedAt:      time.Now().UTC(),
		Active:         true,
	}
}

func rolesForHopCount(n int) []string {
	switch n {
	case 1:
		return []string{"Direct Peer"}
	case 5:
		return []string{"Pinned Guard", "Mix Hop 1", "Mix Hop 2", "Mix Hop 3", "Exit Relay"}
	default:
		return []string{"Pinned Guard", "Mix Relay", "Exit Relay"}
	}
}

func computeFingerprint(pub []byte) string {
	sum := sha256.Sum256(pub)
	h := strings.ToUpper(hex.EncodeToString(sum[:8]))
	return fmt.Sprintf("%s-%s-%s-%s", h[0:4], h[4:8], h[8:12], h[12:16])
}

func decodePeerPub(p PeerCandidate) [32]byte {
	if p.HasBoxPub {
		return p.BoxPub
	}
	clean := strings.TrimPrefix(p.NodeID, "zoth:")
	if raw, err := hex.DecodeString(clean); err == nil && len(raw) == 32 {
		var out [32]byte
		copy(out[:], raw)
		return out
	}
	// Derive deterministic X25519-usable public point from NodeID hash
	sum := sha256.Sum256([]byte(p.NodeID))
	return sum
}

func clampLatency(lat int64, fallback int64) int64 {
	if lat <= 0 {
		return fallback
	}
	return lat
}

func cloneCircuit(c *Circuit) *Circuit {
	if c == nil {
		return nil
	}
	cp := *c
	cp.Hops = make([]CircuitHop, len(c.Hops))
	copy(cp.Hops, c.Hops)
	return &cp
}

func generateRelayPool() []relayDescriptor {
	specs := []struct {
		alias    string
		region   string
		endpoint string
		latency  int64
		score    float64
	}{
		{"Vanguard-Guard-CH", "CH-ZRH", "10.90.1.11:42069", 11, 99.4},
		{"Sphinx-Mix-IS", "IS-REK", "10.90.2.22:42069", 17, 97.8},
		{"Aegis-Mix-NL", "NL-AMS", "10.90.3.33:42069", 15, 97.1},
		{"Helios-Mix-SE", "SE-STO", "10.90.4.44:42069", 19, 96.5},
		{"Obsidian-Exit-DE", "DE-FRA", "10.90.5.55:42069", 22, 96.2},
		{"Kestrel-Exit-FI", "FI-HEL", "10.90.6.66:42069", 24, 95.8},
		{"Citadel-Exit-RO", "RO-BUH", "10.90.7.77:42069", 26, 95.1},
		{"Borealis-Mix-NO", "NO-OSL", "10.90.8.88:42069", 18, 96.9},
		{"Zephyr-Exit-JP", "JP-TYO", "10.90.9.99:42069", 34, 94.6},
	}

	pool := make([]relayDescriptor, 0, len(specs))
	for _, s := range specs {
		pub, priv, err := crypto.GenerateEphemeralKeypair()
		if err != nil {
			continue
		}
		pubHex := hex.EncodeToString(pub[:])
		pool = append(pool, relayDescriptor{
			NodeID:       "zoth:" + pubHex,
			Alias:        s.alias,
			Fingerprint:  computeFingerprint(pub[:]),
			Endpoint:     s.endpoint,
			Region:       s.region,
			LatencyMs:    s.latency,
			Score:        s.score,
			BoxPub:       pub,
			BoxPriv:      priv,
			HasLocalPriv: true,
			IsLivePeer:   false,
		})
	}
	return pool
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// VerifyNoMagicLeak returns true if the plaintext "ZOTH" magic header is absent from wire.
func VerifyNoMagicLeak(wire []byte) bool {
	return !bytes.Contains(wire, MagicBytes[:])
}
