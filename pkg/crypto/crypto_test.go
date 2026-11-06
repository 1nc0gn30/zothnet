package crypto

import (
	"bytes"
	"crypto/rand"
	"testing"
)

func TestKeyExchange_SharedSecretAgreement(t *testing.T) {
	alicePub, alicePriv, err := GenerateEphemeralKeypair()
	if err != nil {
		t.Fatalf("Alice keypair generation failed: %v", err)
	}

	bobPub, bobPriv, err := GenerateEphemeralKeypair()
	if err != nil {
		t.Fatalf("Bob keypair generation failed: %v", err)
	}

	aliceSecret, err := ComputeSharedSecret(alicePriv, bobPub)
	if err != nil {
		t.Fatalf("Alice shared secret failed: %v", err)
	}

	bobSecret, err := ComputeSharedSecret(bobPriv, alicePub)
	if err != nil {
		t.Fatalf("Bob shared secret failed: %v", err)
	}

	if !bytes.Equal(aliceSecret[:], bobSecret[:]) {
		t.Fatalf("Key agreement mismatch: Alice and Bob computed different shared secrets")
	}
}

func TestDeriveSessionKeys_Mirror(t *testing.T) {
	var sharedSecret [32]byte
	_, _ = rand.Read(sharedSecret[:])

	salt := []byte("zothnet-v1-salt")
	info := []byte("zothnet-v1-session")

	aliceTx, aliceRx, err := DeriveSessionKeys(sharedSecret, salt, info, true)
	if err != nil {
		t.Fatalf("Alice key derivation failed: %v", err)
	}

	bobTx, bobRx, err := DeriveSessionKeys(sharedSecret, salt, info, false)
	if err != nil {
		t.Fatalf("Bob key derivation failed: %v", err)
	}

	// Alice's Tx key must equal Bob's Rx key
	if !bytes.Equal(aliceTx[:], bobRx[:]) {
		t.Fatalf("Alice Tx key does not match Bob Rx key")
	}

	// Alice's Rx key must equal Bob's Tx key
	if !bytes.Equal(aliceRx[:], bobTx[:]) {
		t.Fatalf("Alice Rx key does not match Bob Tx key")
	}

	// Tx and Rx must not be identical (bidirectional separation)
	if bytes.Equal(aliceTx[:], aliceRx[:]) {
		t.Fatalf("Tx and Rx keys must be distinct")
	}
}

func TestChaCha20Poly1305_EncryptDecrypt(t *testing.T) {
	var key [32]byte
	_, _ = rand.Read(key[:])

	nonce, err := GenerateRandomBytes(12)
	if err != nil {
		t.Fatalf("nonce generation failed: %v", err)
	}

	plaintext := []byte("ZothNet sovereign mesh payload 1280 constant MTU test")
	aad := []byte("zothnet-aad-header-v1")

	ciphertext, err := EncryptChaCha(key, nonce, plaintext, aad)
	if err != nil {
		t.Fatalf("encryption failed: %v", err)
	}

	decrypted, err := DecryptChaCha(key, nonce, ciphertext, aad)
	if err != nil {
		t.Fatalf("decryption failed: %v", err)
	}

	if !bytes.Equal(plaintext, decrypted) {
		t.Fatalf("decrypted plaintext does not match original: got %q, want %q", decrypted, plaintext)
	}
}

func TestChaCha20Poly1305_TamperRejection(t *testing.T) {
	var key [32]byte
	_, _ = rand.Read(key[:])

	nonce, _ := GenerateRandomBytes(12)
	plaintext := []byte("Untampered secret payload")
	aad := []byte("trusted-header")

	ciphertext, err := EncryptChaCha(key, nonce, plaintext, aad)
	if err != nil {
		t.Fatalf("encryption failed: %v", err)
	}

	// 1. Tamper with ciphertext byte
	tamperedCipher := append([]byte(nil), ciphertext...)
	tamperedCipher[0] ^= 0xFF

	_, err = DecryptChaCha(key, nonce, tamperedCipher, aad)
	if err == nil {
		t.Fatalf("expected decryption error on tampered ciphertext, got nil")
	}

	// 2. Tamper with AAD
	tamperedAAD := []byte("forged-header")
	_, err = DecryptChaCha(key, nonce, ciphertext, tamperedAAD)
	if err == nil {
		t.Fatalf("expected decryption error on tampered AAD, got nil")
	}

	// 3. Invalid nonce size
	_, err = DecryptChaCha(key, []byte("short"), ciphertext, aad)
	if err == nil {
		t.Fatalf("expected error on invalid nonce length, got nil")
	}
}

func TestGenerateRandomBytes(t *testing.T) {
	b, err := GenerateRandomBytes(64)
	if err != nil {
		t.Fatalf("GenerateRandomBytes failed: %v", err)
	}
	if len(b) != 64 {
		t.Fatalf("expected length 64, got %d", len(b))
	}

	allZeros := true
	for _, byteVal := range b {
		if byteVal != 0 {
			allZeros = false
			break
		}
	}
	if allZeros {
		t.Fatalf("random bytes produced all zeros")
	}
}

// Benchmarks
func BenchmarkKeyExchange(b *testing.B) {
	alicePub, alicePriv, _ := GenerateEphemeralKeypair()
	bobPub, bobPriv, _ := GenerateEphemeralKeypair()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = ComputeSharedSecret(alicePriv, bobPub)
		_, _ = ComputeSharedSecret(bobPriv, alicePub)
	}
}

func BenchmarkHKDFDerive(b *testing.B) {
	var secret [32]byte
	_, _ = rand.Read(secret[:])
	salt := []byte("bench-salt")
	info := []byte("bench-info")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _, _ = DeriveSessionKeys(secret, salt, info, true)
	}
}

func BenchmarkChaCha20Poly1305_1280B(b *testing.B) {
	var key [32]byte
	_, _ = rand.Read(key[:])
	nonce, _ := GenerateRandomBytes(12)
	payload := make([]byte, 1280)
	_, _ = rand.Read(payload)
	aad := []byte("bench-aad")

	b.SetBytes(1280)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ct, _ := EncryptChaCha(key, nonce, payload, aad)
		_, _ = DecryptChaCha(key, nonce, ct, aad)
	}
}
