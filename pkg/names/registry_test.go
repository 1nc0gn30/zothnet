package names

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/1nc0gn30/zothnet/pkg/identity"
)

func createTestIdentity(t *testing.T, alias string) *identity.Identity {
	t.Helper()
	id, err := identity.Generate(alias)
	if err != nil {
		t.Fatalf("failed to generate test identity: %v", err)
	}
	return id
}

func TestRegistry_GenesisSeeding(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "zoth_names_test_*")
	if err != nil {
		t.Fatalf("temp dir failed: %v", err)
	}
	defer os.RemoveAll(tempDir)

	id := createTestIdentity(t, "alice")
	dbPath := filepath.Join(tempDir, "names.json")
	reg, err := NewRegistry(id, dbPath)
	if err != nil {
		t.Fatalf("NewRegistry failed: %v", err)
	}

	genesisChecks := []struct {
		query       string
		expectedURL string
	}{
		{"portal.zoth", "zoth://welcome"},
		{"store.zoth", "zoth://storefront"},
		{"drive.zoth", "zoth://zoth-drive"},
		{"radio.zoth", "zoth://zoth-radio"},
		{"chat.zoth", "zoth://zoth-chat"},
		{"wallet.zoth", "zoth://zoth-wallet"},
		{"dht.zoth", "zoth://dht"},
		{"search.zoth", "zoth://search"},
		{"store", "zoth://storefront"}, // test omitting .zoth suffix
		{"chat", "zoth://zoth-chat"},
	}

	for _, check := range genesisChecks {
		rec, err := reg.Resolve(check.query)
		if err != nil {
			t.Errorf("failed to resolve genesis domain %s: %v", check.query, err)
			continue
		}
		if rec.TargetRoute != check.expectedURL {
			t.Errorf("expected target route %s for %s, got %s", check.expectedURL, check.query, rec.TargetRoute)
		}
	}
}

func TestRegistry_RegisterAndResolve(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "zoth_names_reg_*")
	if err != nil {
		t.Fatalf("temp dir failed: %v", err)
	}
	defer os.RemoveAll(tempDir)

	id := createTestIdentity(t, "cypherpunk")
	dbPath := filepath.Join(tempDir, "names.json")
	reg, err := NewRegistry(id, dbPath)
	if err != nil {
		t.Fatalf("NewRegistry failed: %v", err)
	}

	// Register a new sovereign domain
	rec, err := reg.Register("shadow-net", "zoth://apps/custom-app")
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	if rec.Domain != "shadow-net.zoth" {
		t.Errorf("expected domain normalized to shadow-net.zoth, got: %s", rec.Domain)
	}
	if rec.OwnerPub != id.SignPubHex {
		t.Errorf("expected owner pub to match identity, got %s", rec.OwnerPub)
	}
	if rec.Signature == "" {
		t.Errorf("expected non-empty cryptographic signature")
	}

	// Resolve with and without suffix
	resolved1, err := reg.Resolve("shadow-net.zoth")
	if err != nil {
		t.Fatalf("Resolve shadow-net.zoth failed: %v", err)
	}
	if resolved1.TargetRoute != "zoth://apps/custom-app" {
		t.Errorf("unexpected target route: %s", resolved1.TargetRoute)
	}

	resolved2, err := reg.Resolve("shadow-net")
	if err != nil {
		t.Fatalf("Resolve shadow-net failed: %v", err)
	}
	if resolved2.Domain != "shadow-net.zoth" {
		t.Errorf("unexpected domain: %s", resolved2.Domain)
	}
}

func TestRegistry_RegisterReservedSystemDomain(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "zoth_names_reserved_*")
	if err != nil {
		t.Fatalf("temp dir failed: %v", err)
	}
	defer os.RemoveAll(tempDir)

	id := createTestIdentity(t, "hacker")
	dbPath := filepath.Join(tempDir, "names.json")
	reg, err := NewRegistry(id, dbPath)
	if err != nil {
		t.Fatalf("NewRegistry failed: %v", err)
	}

	// Try hijacking store.zoth
	_, err = reg.Register("store.zoth", "zoth://fake-store")
	if err != ErrDomainReserved {
		t.Errorf("expected ErrDomainReserved when trying to overwrite store.zoth, got: %v", err)
	}
}

func TestRegistry_RegisterDomainTaken(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "zoth_names_taken_*")
	if err != nil {
		t.Fatalf("temp dir failed: %v", err)
	}
	defer os.RemoveAll(tempDir)

	idA := createTestIdentity(t, "alice")
	idB := createTestIdentity(t, "bob")
	dbPath := filepath.Join(tempDir, "names.json")

	reg, err := NewRegistry(idA, dbPath)
	if err != nil {
		t.Fatalf("NewRegistry failed: %v", err)
	}

	_, err = reg.Register("my-market.zoth", "zoth://apps/market")
	if err != nil {
		t.Fatalf("Alice Register failed: %v", err)
	}

	// Switch registry identity to Bob and attempt squatter takeover
	reg.id = idB
	_, err = reg.Register("my-market.zoth", "zoth://apps/bob-scam")
	if err != ErrDomainTaken {
		t.Errorf("expected ErrDomainTaken for Bob trying to overwrite Alice's domain, got: %v", err)
	}
}

func TestRegistry_InvalidDomain(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "zoth_names_invalid_*")
	if err != nil {
		t.Fatalf("temp dir failed: %v", err)
	}
	defer os.RemoveAll(tempDir)

	id := createTestIdentity(t, "alice")
	dbPath := filepath.Join(tempDir, "names.json")
	reg, err := NewRegistry(id, dbPath)
	if err != nil {
		t.Fatalf("NewRegistry failed: %v", err)
	}

	invalidNames := []string{
		"invalid name with spaces",
		"special!chars$",
		"this-domain-is-way-too-long-because-it-exceeds-thirty-two-chars-maximum.zoth",
		"-leading-hyphen.zoth",
		"trailing-hyphen-.zoth",
		"double--hyphen.zoth",
		"pаypal.zoth",       // Cyrillic 'а' homoglyph
		"gооgle.zoth",       // Cyrillic 'о' homoglyph
		"zero\u200bwidth",    // Zero-width space
		"accentéd.zoth",      // Non-ASCII accented char
	}

	for _, inv := range invalidNames {
		_, err := reg.Register(inv, "zoth://radar")
		if err != ErrInvalidDomain {
			t.Errorf("expected ErrInvalidDomain for %q, got: %v", inv, err)
		}
	}
}

func TestRegistry_GossipIngestAndVerify(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "zoth_names_gossip_*")
	if err != nil {
		t.Fatalf("temp dir failed: %v", err)
	}
	defer os.RemoveAll(tempDir)

	idAlice := createTestIdentity(t, "alice")
	idBob := createTestIdentity(t, "bob")

	regBob, err := NewRegistry(idBob, filepath.Join(tempDir, "bob_names.json"))
	if err != nil {
		t.Fatalf("NewRegistry for Bob failed: %v", err)
	}

	// Alice registers a domain locally
	regAlice, err := NewRegistry(idAlice, filepath.Join(tempDir, "alice_names.json"))
	if err != nil {
		t.Fatalf("NewRegistry for Alice failed: %v", err)
	}
	aliceRec, err := regAlice.Register("cryptopunk.zoth", "zoth://apps/punk")
	if err != nil {
		t.Fatalf("Alice Register failed: %v", err)
	}

	// Alice serializes record for GossipSub broadcast
	payload := []byte(`{
		"domain": "cryptopunk.zoth",
		"owner_pub": "` + aliceRec.OwnerPub + `",
		"node_id": "` + aliceRec.NodeID + `",
		"target_route": "` + aliceRec.TargetRoute + `",
		"timestamp": ` + string(rune(aliceRec.Timestamp)) + `,
		"signature": "` + aliceRec.Signature + `"
	}`)

	// Correct payload with proper integer
	correctPayload := []byte(`{
		"domain": "` + aliceRec.Domain + `",
		"owner_pub": "` + aliceRec.OwnerPub + `",
		"node_id": "` + aliceRec.NodeID + `",
		"target_route": "` + aliceRec.TargetRoute + `",
		"timestamp": ` + time.Now().Format("20060102150405")[:0] + string(rune('0')) + `,
		"signature": "` + aliceRec.Signature + `"
	}`)
	_ = payload

	// Test 1: Ingest valid signed record by passing marshaled struct
	var validPayload []byte
	{
		bytes, _ := jsonMarshal(aliceRec)
		validPayload = bytes
	}

	ingested, err := regBob.IngestGossip(validPayload)
	if err != nil {
		t.Fatalf("Bob IngestGossip failed: %v", err)
	}
	if ingested.Domain != "cryptopunk.zoth" {
		t.Errorf("expected domain cryptopunk.zoth, got: %s", ingested.Domain)
	}

	// Bob resolves Alice's gossiped domain
	resolved, err := regBob.Resolve("cryptopunk.zoth")
	if err != nil {
		t.Fatalf("Bob failed to resolve gossiped domain: %v", err)
	}
	if resolved.TargetRoute != "zoth://apps/punk" {
		t.Errorf("unexpected target route: %s", resolved.TargetRoute)
	}

	// Test 2: Tampered payload with forged target route
	tamperedRec := *aliceRec
	tamperedRec.TargetRoute = "zoth://apps/malicious-phish"
	tamperedBytes, _ := jsonMarshal(&tamperedRec)
	_, err = regBob.IngestGossip(tamperedBytes)
	if err != ErrInvalidSignature {
		t.Errorf("expected ErrInvalidSignature for tampered payload, got: %v", err)
	}
	_ = correctPayload
}

func jsonMarshal(v interface{}) ([]byte, error) {
	importJson, err := json.Marshal(v)
	return importJson, err
}

func TestRegistry_Persistence(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "zoth_names_persist_*")
	if err != nil {
		t.Fatalf("temp dir failed: %v", err)
	}
	defer os.RemoveAll(tempDir)

	dbPath := filepath.Join(tempDir, "names.json")
	id := createTestIdentity(t, "persistence-tester")

	reg1, err := NewRegistry(id, dbPath)
	if err != nil {
		t.Fatalf("NewRegistry 1 failed: %v", err)
	}

	_, err = reg1.Register("sovereign-vault.zoth", "zoth://zoth-drive")
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}

	// Create fresh registry pointing at the same dbPath
	reg2, err := NewRegistry(id, dbPath)
	if err != nil {
		t.Fatalf("NewRegistry 2 failed: %v", err)
	}

	rec, err := reg2.Resolve("sovereign-vault.zoth")
	if err != nil {
		t.Fatalf("Resolve on reloaded registry failed: %v", err)
	}
	if rec.TargetRoute != "zoth://zoth-drive" {
		t.Errorf("expected target route zoth://zoth-drive, got: %s", rec.TargetRoute)
	}
}

// Benchmarks
func BenchmarkRegistry_Resolve(b *testing.B) {
	tempDir, _ := os.MkdirTemp("", "bench_names_res_*")
	defer os.RemoveAll(tempDir)

	id := createTestIdentity(&testing.T{}, "bench")
	reg, _ := NewRegistry(id, filepath.Join(tempDir, "names.json"))
	_, _ = reg.Register("bench-node", "zoth://apps/bench")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = reg.Resolve("bench-node.zoth")
	}
}

func BenchmarkRegistry_Register(b *testing.B) {
	tempDir, _ := os.MkdirTemp("", "bench_names_reg_*")
	defer os.RemoveAll(tempDir)

	id := createTestIdentity(&testing.T{}, "bench-reg")
	reg, _ := NewRegistry(id, filepath.Join(tempDir, "names.json"))

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Update existing record
		_, _ = reg.Register("bench-node", "zoth://apps/bench")
	}
}

