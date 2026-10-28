package crypto

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"io"

	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/crypto/curve25519"
	"golang.org/x/crypto/hkdf"
)

// GenerateEphemeralKeypair generates a random ephemeral X25519 scalar & public point.
func GenerateEphemeralKeypair() (pub [32]byte, priv [32]byte, err error) {
	if _, err = io.ReadFull(rand.Reader, priv[:]); err != nil {
		return pub, priv, fmt.Errorf("failed to generate random bytes: %w", err)
	}
	// RFC 7748 clamping
	priv[0] &= 248
	priv[31] &= 127
	priv[31] |= 64

	curve25519.ScalarBaseMult(&pub, &priv)
	return pub, priv, nil
}

// ComputeSharedSecret derives an X25519 shared secret between our private key and peer's public key.
func ComputeSharedSecret(ourPriv [32]byte, peerPub [32]byte) ([32]byte, error) {
	shared, err := curve25519.X25519(ourPriv[:], peerPub[:])
	if err != nil {
		return [32]byte{}, fmt.Errorf("ecdh failed: %w", err)
	}
	var res [32]byte
	copy(res[:], shared)
	return res, nil
}

// DeriveSessionKeys uses HKDF-SHA256 to derive bidirectional transmission keys from a shared secret.
// initiator: true if this node initiated the handshake, false if responder.
func DeriveSessionKeys(sharedSecret [32]byte, salt []byte, info []byte, initiator bool) (txKey [32]byte, rxKey [32]byte, err error) {
	hk := hkdf.New(sha256.New, sharedSecret[:], salt, info)
	var keyMaterial [64]byte
	if _, err := io.ReadFull(hk, keyMaterial[:]); err != nil {
		return txKey, rxKey, fmt.Errorf("hkdf extraction failed: %w", err)
	}

	if initiator {
		copy(txKey[:], keyMaterial[0:32])
		copy(rxKey[:], keyMaterial[32:64])
	} else {
		copy(rxKey[:], keyMaterial[0:32])
		copy(txKey[:], keyMaterial[32:64])
	}
	return txKey, rxKey, nil
}

// EncryptChaCha encrypts plaintext using ChaCha20-Poly1305 AEAD with a 12-byte nonce.
func EncryptChaCha(key [32]byte, nonce []byte, plaintext []byte, aad []byte) ([]byte, error) {
	aead, err := chacha20poly1305.New(key[:])
	if err != nil {
		return nil, fmt.Errorf("chacha cipher init failed: %w", err)
	}
	if len(nonce) != aead.NonceSize() {
		return nil, fmt.Errorf("invalid nonce length: got %d, expected %d", len(nonce), aead.NonceSize())
	}
	return aead.Seal(nil, nonce, plaintext, aad), nil
}

// DecryptChaCha decrypts ciphertext using ChaCha20-Poly1305 AEAD.
func DecryptChaCha(key [32]byte, nonce []byte, ciphertext []byte, aad []byte) ([]byte, error) {
	aead, err := chacha20poly1305.New(key[:])
	if err != nil {
		return nil, fmt.Errorf("chacha cipher init failed: %w", err)
	}
	if len(nonce) != aead.NonceSize() {
		return nil, fmt.Errorf("invalid nonce length: got %d, expected %d", len(nonce), aead.NonceSize())
	}
	return aead.Open(nil, nonce, ciphertext, aad)
}

// GenerateRandomBytes returns n cryptographically secure random bytes.
func GenerateRandomBytes(n int) ([]byte, error) {
	b := make([]byte, n)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		return nil, err
	}
	return b, nil
}
