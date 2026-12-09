package onion

import (
	"bytes"
	"path/filepath"
	"testing"
	"time"

	"github.com/1nc0gn30/zothnet/pkg/crypto"
)

func TestPluggableTransportWrapUnwrap(t *testing.T) {
	_, key, err := crypto.GenerateEphemeralKeypair()
	if err != nil {
		t.Fatalf("failed to generate key: %v", err)
	}

	// Build a realistic 1,280B ZOTH beacon packet containing the MagicBytes header
	pub, _, _ := crypto.GenerateEphemeralKeypair()
	pkt, err := EncodeBeacon(pub, 42069, "stealth-node")
	if err != nil {
		t.Fatalf("EncodeBeacon failed: %v", err)
	}

	profiles := []TransportProfile{
		TransportChaChaOBFS4,
		TransportTLS13Mimic,
		TransportQUICNoise,
		TransportDirectUDP,
	}

	for _, prof := range profiles {
		t.Run(string(prof), func(t *testing.T) {
			wire, err := WrapTransportFrame(prof, pkt, key)
			if err != nil {
				t.Fatalf("WrapTransportFrame(%s) failed: %v", prof, err)
			}

			// Obfuscated profiles must NEVER leak plaintext "ZOTH" magic bytes
			if prof != TransportDirectUDP && !VerifyNoMagicLeak(wire) {
				t.Fatalf("transport %s leaked plaintext ZOTH magic bytes on the wire", prof)
			}

			// Verify protocol-mimic headers
			if prof == TransportTLS13Mimic {
				if wire[0] != 0x17 || wire[1] != 0x03 || wire[2] != 0x03 {
					t.Fatalf("tls-1.3-mimic missing RFC 8446 Application Data header: got %x", wire[:3])
				}
			}
			if prof == TransportQUICNoise {
				if (wire[0] & 0xC0) != 0x40 {
					t.Fatalf("quic-noise missing QUIC v1 short header fixed bit: got 0x%02x", wire[0])
				}
			}

			unwrapped, err := UnwrapTransportFrame(prof, wire, key)
			if err != nil {
				t.Fatalf("UnwrapTransportFrame(%s) failed: %v", prof, err)
			}
			if !bytes.Equal(unwrapped[:], pkt[:]) {
				t.Fatalf("transport %s roundtrip payload mismatch", prof)
			}

			// Tampering must fail AEAD verification on obfuscated profiles
			if prof != TransportDirectUDP {
				tampered := make([]byte, len(wire))
				copy(tampered, wire)
				tampered[len(tampered)-1] ^= 0xFF
				if _, err := UnwrapTransportFrame(prof, tampered, key); err == nil {
					t.Fatalf("transport %s accepted tampered ciphertext", prof)
				}
			}
		})
	}
}

func TestCircuitManagerHopModesAndSphinxMeasurement(t *testing.T) {
	cm := NewCircuitManager(CircuitManagerOptions{
		LocalNodeID: "zoth:test-node-01",
		LocalAlias:  "Shadow-Falcon",
	})
	defer cm.Close()

	// Default is standard-3hop
	snap := cm.Snapshot()
	if snap.Config.HopMode != HopModeStandard3Hop || snap.Config.HopCount != 3 {
		t.Fatalf("expected standard-3hop default, got %s (%d)", snap.Config.HopMode, snap.Config.HopCount)
	}
	if snap.PrimaryCircuit == nil || len(snap.PrimaryCircuit.Hops) != 3 {
		t.Fatalf("expected 3 hops in primary circuit, got %v", snap.PrimaryCircuit)
	}
	if !snap.PrimaryCircuit.Hops[0].Pinned {
		t.Fatalf("hop 0 must be marked as Pinned Guard")
	}
	if snap.PrimaryCircuit.SphinxWrapUs <= 0 || snap.PrimaryCircuit.SphinxPeelUs <= 0 {
		t.Fatalf("expected real Sphinx wrap/peel latency > 0, got wrap=%dus peel=%dus",
			snap.PrimaryCircuit.SphinxWrapUs, snap.PrimaryCircuit.SphinxPeelUs)
	}
	if snap.PrimaryCircuit.WireFrameSize != PacketSize {
		t.Fatalf("expected 1280B wire frame size, got %d", snap.PrimaryCircuit.WireFrameSize)
	}

	// Switch to paranoid-5hop via alias "5hop"
	snap5, err := cm.UpdateConfig(UpdateConfigRequest{
		HopMode:        "5hop",
		SecurityShield: "safest",
		Transport:      "tls-1.3-mimic",
		ChaffLevel:     "max",
	})
	if err != nil {
		t.Fatalf("UpdateConfig failed: %v", err)
	}
	if snap5.Config.HopMode != HopModeParanoid5Hop || len(snap5.PrimaryCircuit.Hops) != 5 {
		t.Fatalf("expected 5-hop paranoid circuit, got mode=%s hops=%d", snap5.Config.HopMode, len(snap5.PrimaryCircuit.Hops))
	}
	if snap5.Config.SecurityShield != ShieldSafest || snap5.Config.Transport != TransportTLS13Mimic || snap5.Config.ChaffLevel != ChaffMax {
		t.Fatalf("unexpected updated config: %+v", snap5.Config)
	}
	if snap5.PrimaryCircuit.SphinxWrapUs <= 0 || snap5.PrimaryCircuit.SphinxPeelUs <= 0 {
		t.Fatalf("5-hop Sphinx wrap/peel failed measurement")
	}

	// Switch to lan-direct (1 hop)
	snap1, err := cm.UpdateConfig(UpdateConfigRequest{HopMode: "lan-direct"})
	if err != nil {
		t.Fatalf("UpdateConfig lan-direct failed: %v", err)
	}
	if len(snap1.PrimaryCircuit.Hops) != 1 {
		t.Fatalf("expected 1 hop in lan-direct, got %d", len(snap1.PrimaryCircuit.Hops))
	}
}

func TestStreamIsolationAndRotateIdentity(t *testing.T) {
	cm := NewCircuitManager(CircuitManagerOptions{
		LocalNodeID: "zoth:test-node-02",
		LocalAlias:  "Cipher-Lynx",
	})
	defer cm.Close()

	initialSnap := cm.Snapshot()
	guardFP := initialSnap.PinnedGuard.Fingerprint
	initialPub := initialSnap.EphemeralSessionPub
	initialPrimaryID := initialSnap.PrimaryCircuit.ID

	// Isolate two different domains
	cVault, reusedVault, err := cm.IsolateDomain("zoth://vault.zoth/")
	if err != nil {
		t.Fatalf("IsolateDomain vault.zoth failed: %v", err)
	}
	if reusedVault || cVault.Domain != "vault.zoth" {
		t.Fatalf("expected fresh vault.zoth circuit, got reused=%v domain=%s", reusedVault, cVault.Domain)
	}

	cRadio, reusedRadio, err := cm.IsolateDomain("radio.zoth")
	if err != nil {
		t.Fatalf("IsolateDomain radio.zoth failed: %v", err)
	}
	if reusedRadio || cRadio.ID == cVault.ID {
		t.Fatalf("expected distinct isolated circuit for radio.zoth vs vault.zoth")
	}
	if cVault.EphemeralPub == cRadio.EphemeralPub {
		t.Fatalf("isolated circuits must use independent ephemeral keys")
	}

	// Both isolated circuits must pin the exact same Entry Guard
	if cVault.Hops[0].Fingerprint != guardFP || cRadio.Hops[0].Fingerprint != guardFP {
		t.Fatalf("isolated circuits must preserve pinned guard %s", guardFP)
	}

	// Repeating vault.zoth must reuse its dedicated circuit and bump stream count
	cVault2, reused2, err := cm.IsolateDomain("VAULT.ZOTH")
	if err != nil || !reused2 || cVault2.ID != cVault.ID || cVault2.StreamsCount != 2 {
		t.Fatalf("expected reuse of vault.zoth circuit with streams=2, got reused=%v id=%s streams=%d err=%v",
			reused2, cVault2.ID, cVault2.StreamsCount, err)
	}

	// Trigger New Identity (RotateIdentity)
	rot := cm.RotateIdentity()
	if rot.ScrubbedSessions != 2 {
		t.Fatalf("expected 2 scrubbed domain sessions, got %d", rot.ScrubbedSessions)
	}
	if rot.IdentityEpoch != 2 {
		t.Fatalf("expected identity_epoch=2, got %d", rot.IdentityEpoch)
	}
	if rot.EphemeralSessionPub == initialPub {
		t.Fatalf("ephemeral session pubkey must rotate on New Identity")
	}
	if rot.PrimaryCircuit.ID == initialPrimaryID {
		t.Fatalf("primary circuit ID must rotate on New Identity")
	}
	if rot.GuardFingerprint != guardFP || !rot.GuardPreserved {
		t.Fatalf("pinned entry guard must remain preserved across New Identity (Sybil protection)")
	}
	if len(rot.Snapshot.IsolatedDomains) != 0 {
		t.Fatalf("all isolated domain mappings must be scrubbed after New Identity, got %d", len(rot.Snapshot.IsolatedDomains))
	}
}

func TestPinnedGuardPersistenceAcrossRestarts(t *testing.T) {
	guardPath := filepath.Join(t.TempDir(), "pinned_guard.json")

	cm1 := NewCircuitManager(CircuitManagerOptions{
		LocalNodeID:    "zoth:persist-node",
		LocalAlias:     "Node-One",
		GuardStatePath: guardPath,
	})
	fp1 := cm1.PinnedGuard().Fingerprint
	cm1.Close()

	cm2 := NewCircuitManager(CircuitManagerOptions{
		LocalNodeID:    "zoth:persist-node",
		LocalAlias:     "Node-One",
		GuardStatePath: guardPath,
	})
	defer cm2.Close()
	fp2 := cm2.PinnedGuard().Fingerprint

	if fp1 == "" || fp1 != fp2 {
		t.Fatalf("pinned guard fingerprint did not persist across restart: %s vs %s", fp1, fp2)
	}
}

func TestAdaptiveCoverTrafficChaffShaper(t *testing.T) {
	var emitted [][]byte
	cm := NewCircuitManager(CircuitManagerOptions{
		LocalNodeID: "zoth:chaff-node",
		LocalAlias:  "Chaff-Test",
		ChaffSink: func(frame []byte) {
			emitted = append(emitted, frame)
		},
	})
	defer cm.Close()

	wire, err := cm.EmitChaffCell()
	if err != nil {
		t.Fatalf("EmitChaffCell failed: %v", err)
	}
	if len(wire) <= PacketSize {
		t.Fatalf("expected obfs4-wrapped chaff cell > %d bytes, got %d", PacketSize, len(wire))
	}
	if !VerifyNoMagicLeak(wire) {
		t.Fatalf("chaff cell leaked plaintext magic bytes")
	}

	snap := cm.Snapshot()
	if snap.Chaff.DummyCellsSent != 1 || snap.Chaff.DummyBytesSent != uint64(len(wire)) {
		t.Fatalf("unexpected chaff telemetry: %+v", snap.Chaff)
	}
	if len(emitted) != 1 {
		t.Fatalf("expected ChaffSink to receive 1 frame, got %d", len(emitted))
	}

	// Verify background chaff shaper ticks in "max" mode (500ms) and stops cleanly
	cmBg := NewCircuitManager(CircuitManagerOptions{
		LocalNodeID:    "zoth:chaff-bg",
		LocalAlias:     "Chaff-BG",
		StartChaffLoop: true,
	})
	defer cmBg.Close()

	if _, err := cmBg.UpdateConfig(UpdateConfigRequest{ChaffLevel: "max"}); err != nil {
		t.Fatalf("UpdateConfig max failed: %v", err)
	}

	deadline := time.Now().Add(1800 * time.Millisecond)
	for time.Now().Before(deadline) {
		if cmBg.Snapshot().Chaff.DummyCellsSent >= 1 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("background chaff shaper did not emit a dummy cell within timeout in max mode")
}
