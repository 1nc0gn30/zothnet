package auth

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/1nc0gn30/zothnet/pkg/identity"
)

// Challenge represents an authentication request for a decentralized ZothApp
type Challenge struct {
	Nonce     string `json:"nonce"`
	AppSlug   string `json:"app_slug"`
	Timestamp int64  `json:"timestamp"`
	Domain    string `json:"domain"`
}

// AuthSession represents a successfully verified device session
type AuthSession struct {
	DevicePub   string    `json:"device_pub"`
	Alias       string    `json:"alias"`
	AppSlug     string    `json:"app_slug"`
	Signature   string    `json:"signature"`
	VerifiedAt  time.Time `json:"verified_at"`
	ValidUntil  time.Time `json:"valid_until"`
}

// GenerateChallenge creates a cryptographically random challenge
func GenerateChallenge(appSlug, domain string) (*Challenge, error) {
	nonceBytes := make([]byte, 16)
	if _, err := rand.Read(nonceBytes); err != nil {
		return nil, err
	}

	return &Challenge{
		Nonce:     hex.EncodeToString(nonceBytes),
		AppSlug:   appSlug,
		Timestamp: time.Now().UTC().Unix(),
		Domain:    domain,
	}, nil
}

// FormatPayload formats the challenge string to be signed
func (c *Challenge) FormatPayload() []byte {
	raw := fmt.Sprintf("ZOTHNET_AUTH_V1:%s:%s:%d:%s", c.Nonce, c.AppSlug, c.Timestamp, c.Domain)
	sum := sha256.Sum256([]byte(raw))
	return sum[:]
}

// SignChallenge signs the formatted challenge with this device's Ed25519 key
func SignChallenge(id *identity.Identity, c *Challenge) (string, error) {
	if id.SignPriv == nil {
		return "", errors.New("signing private key not available")
	}
	payload := c.FormatPayload()
	sig := ed25519.Sign(id.SignPriv, payload)
	return hex.EncodeToString(sig), nil
}

// VerifyChallenge verifies the Ed25519 signature against the device's public key
func VerifyChallenge(deviceSignPubHex string, c *Challenge, sigHex string) (bool, error) {
	// 1. Check timestamp expiration (valid for 5 minutes)
	now := time.Now().UTC().Unix()
	if now-c.Timestamp > 300 || c.Timestamp-now > 60 {
		return false, errors.New("challenge expired or clock skewed")
	}

	// 2. Decode public key
	pubBytes, err := hex.DecodeString(deviceSignPubHex)
	if err != nil || len(pubBytes) != ed25519.PublicKeySize {
		return false, errors.New("invalid device public key")
	}

	// 3. Decode signature
	sigBytes, err := hex.DecodeString(sigHex)
	if err != nil || len(sigBytes) != ed25519.SignatureSize {
		return false, errors.New("invalid signature length")
	}

	// 4. Verify Ed25519 signature
	payload := c.FormatPayload()
	valid := ed25519.Verify(ed25519.PublicKey(pubBytes), payload, sigBytes)
	return valid, nil
}
