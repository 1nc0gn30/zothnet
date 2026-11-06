package auth

import (
	"encoding/hex"
	"testing"
	"time"

	"github.com/1nc0gn30/zothnet/pkg/identity"
)

func createTestIdentity(t *testing.T, alias string) *identity.Identity {
	t.Helper()
	id, err := identity.Generate(alias)
	if err != nil {
		t.Fatalf("identity.Generate failed: %v", err)
	}
	return id
}

func TestGenerateChallenge(t *testing.T) {
	c, err := GenerateChallenge("zoth-chat", "chat.zoth")
	if err != nil {
		t.Fatalf("GenerateChallenge failed: %v", err)
	}

	if len(c.Nonce) != 32 { // 16 bytes hex = 32 chars
		t.Fatalf("expected 32 hex chars nonce, got %d", len(c.Nonce))
	}
	if c.AppSlug != "zoth-chat" {
		t.Fatalf("expected app_slug 'zoth-chat', got %s", c.AppSlug)
	}
	if c.Domain != "chat.zoth" {
		t.Fatalf("expected domain 'chat.zoth', got %s", c.Domain)
	}
	if time.Now().UTC().Unix()-c.Timestamp > 2 {
		t.Fatalf("timestamp too stale: %d", c.Timestamp)
	}
}

func TestSignAndVerifyChallenge_Success(t *testing.T) {
	id := createTestIdentity(t, "Alice")
	challenge, err := GenerateChallenge("ghost-notes", "notes.zoth")
	if err != nil {
		t.Fatalf("GenerateChallenge failed: %v", err)
	}

	sigHex, err := SignChallenge(id, challenge)
	if err != nil {
		t.Fatalf("SignChallenge failed: %v", err)
	}

	valid, err := VerifyChallenge(id.SignPubHex, challenge, sigHex)
	if err != nil {
		t.Fatalf("VerifyChallenge returned error: %v", err)
	}
	if !valid {
		t.Fatalf("VerifyChallenge returned valid=false for genuine signature")
	}
}

func TestVerifyChallenge_TamperedSignature(t *testing.T) {
	id := createTestIdentity(t, "Bob")
	challenge, err := GenerateChallenge("welcome", "portal.zoth")
	if err != nil {
		t.Fatalf("GenerateChallenge failed: %v", err)
	}

	sigHex, err := SignChallenge(id, challenge)
	if err != nil {
		t.Fatalf("SignChallenge failed: %v", err)
	}

	// Tamper signature
	sigBytes, _ := hex.DecodeString(sigHex)
	sigBytes[0] ^= 0xFF
	tamperedSig := hex.EncodeToString(sigBytes)

	valid, err := VerifyChallenge(id.SignPubHex, challenge, tamperedSig)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if valid {
		t.Fatalf("expected valid=false for tampered signature, got true")
	}
}

func TestVerifyChallenge_TamperedPayload(t *testing.T) {
	id := createTestIdentity(t, "Charlie")
	challenge, _ := GenerateChallenge("storefront", "store.zoth")
	sigHex, _ := SignChallenge(id, challenge)

	// Tamper domain
	challenge.Domain = "attacker.zoth"

	valid, err := VerifyChallenge(id.SignPubHex, challenge, sigHex)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if valid {
		t.Fatalf("expected valid=false for tampered challenge payload, got true")
	}
}

func TestVerifyChallenge_ExpiredTimestamp(t *testing.T) {
	id := createTestIdentity(t, "Dave")
	challenge, _ := GenerateChallenge("zoth-drive", "drive.zoth")
	// Make challenge 10 minutes old (limit is 5 min)
	challenge.Timestamp = time.Now().UTC().Unix() - 600

	sigHex, _ := SignChallenge(id, challenge)

	valid, err := VerifyChallenge(id.SignPubHex, challenge, sigHex)
	if err == nil {
		t.Fatalf("expected error for expired timestamp, got nil (valid=%v)", valid)
	}
}

func TestVerifyChallenge_FutureClockSkew(t *testing.T) {
	id := createTestIdentity(t, "Eve")
	challenge, _ := GenerateChallenge("zoth-wallet", "wallet.zoth")
	// Clock skewed 2 minutes into future (limit is 60s)
	challenge.Timestamp = time.Now().UTC().Unix() + 120

	sigHex, _ := SignChallenge(id, challenge)

	valid, err := VerifyChallenge(id.SignPubHex, challenge, sigHex)
	if err == nil {
		t.Fatalf("expected error for future timestamp beyond allowable skew, got nil (valid=%v)", valid)
	}
}

func TestVerifyChallenge_InvalidKeyFormat(t *testing.T) {
	challenge, _ := GenerateChallenge("test", "test.zoth")
	_, err := VerifyChallenge("invalid-hex", challenge, "1234")
	if err == nil {
		t.Fatalf("expected error on invalid public key hex, got nil")
	}

	shortPub := hex.EncodeToString(make([]byte, 16)) // Ed25519 is 32 bytes
	_, err = VerifyChallenge(shortPub, challenge, "1234")
	if err == nil {
		t.Fatalf("expected error on short public key, got nil")
	}
}

// Benchmarks
func BenchmarkSignChallenge(b *testing.B) {
	id, _ := identity.Generate("Bench")
	challenge, _ := GenerateChallenge("bench", "bench.zoth")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = SignChallenge(id, challenge)
	}
}

func BenchmarkVerifyChallenge(b *testing.B) {
	id, _ := identity.Generate("Bench")
	challenge, _ := GenerateChallenge("bench", "bench.zoth")
	sigHex, _ := SignChallenge(id, challenge)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = VerifyChallenge(id.SignPubHex, challenge, sigHex)
	}
}
