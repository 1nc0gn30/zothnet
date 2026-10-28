package identity

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/curve25519"
)

// Identity represents the sovereign cryptographic identity of a ZothNet node.
type Identity struct {
	Alias      string    `json:"alias"`
	SignPubHex string    `json:"sign_pub_hex"`  // Ed25519 public key (hex)
	SignPrivHex string   `json:"sign_priv_hex"` // Ed25519 private key (hex)
	BoxPubHex  string    `json:"box_pub_hex"`   // X25519 encryption public key (hex)
	BoxPrivHex string    `json:"box_priv_hex"`  // X25519 encryption private key (hex)
	CreatedAt  time.Time `json:"created_at"`

	// In-memory key instances
	SignPub  ed25519.PublicKey  `json:"-"`
	SignPriv ed25519.PrivateKey `json:"-"`
	BoxPub   [32]byte           `json:"-"`
	BoxPriv  [32]byte           `json:"-"`
}

// Generate creates a brand-new sovereign Ed25519 + X25519 keypair.
func Generate(alias string) (*Identity, error) {
	if alias == "" {
		hostname, _ := os.Hostname()
		if hostname == "" {
			hostname = "zoth-node"
		}
		alias = hostname
	}

	// 1. Generate Ed25519 signing keypair
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("failed to generate ed25519 key: %w", err)
	}

	// 2. Generate X25519 key exchange keypair
	var boxPriv [32]byte
	if _, err := io.ReadFull(rand.Reader, boxPriv[:]); err != nil {
		return nil, fmt.Errorf("failed to generate x25519 scalar: %w", err)
	}
	// Clamp X25519 scalar per RFC 7748
	boxPriv[0] &= 248
	boxPriv[31] &= 127
	boxPriv[31] |= 64

	var boxPub [32]byte
	curve25519.ScalarBaseMult(&boxPub, &boxPriv)

	id := &Identity{
		Alias:       alias,
		SignPubHex:  hex.EncodeToString(pub),
		SignPrivHex: hex.EncodeToString(priv),
		BoxPubHex:   hex.EncodeToString(boxPub[:]),
		BoxPrivHex:  hex.EncodeToString(boxPriv[:]),
		CreatedAt:   time.Now().UTC(),
		SignPub:     pub,
		SignPriv:    priv,
		BoxPub:      boxPub,
		BoxPriv:     boxPriv,
	}

	return id, nil
}

// NodeID returns the canonical self-authenticating address: zoth:<hex-box-pub>
func (id *Identity) NodeID() string {
	return "zoth:" + id.BoxPubHex
}

// ShortID returns a truncated readable address for logs & UI
func (id *Identity) ShortID() string {
	if len(id.BoxPubHex) >= 12 {
		return "zoth:" + id.BoxPubHex[:6] + ".." + id.BoxPubHex[len(id.BoxPubHex)-4:]
	}
	return id.NodeID()
}

// Fingerprint returns SHA-256 fingerprint of the public key
func (id *Identity) Fingerprint() string {
	sum := sha256.Sum256([]byte(id.BoxPubHex))
	return hex.EncodeToString(sum[:8])
}

// LoadOrGenerate loads the identity from ~/.zothnet/identity.json, or creates one if absent.
func LoadOrGenerate(customPath string, alias string) (*Identity, error) {
	targetPath := customPath
	if targetPath == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			home = "."
		}
		targetPath = filepath.Join(home, ".zothnet", "identity.json")
	}

	if _, err := os.Stat(targetPath); err == nil {
		// File exists, load it
		data, err := os.ReadFile(targetPath)
		if err != nil {
			return nil, fmt.Errorf("failed to read identity file: %w", err)
		}
		var id Identity
		if err := json.Unmarshal(data, &id); err != nil {
			return nil, fmt.Errorf("invalid identity json: %w", err)
		}

		// Restore raw byte slices
		signPub, err := hex.DecodeString(id.SignPubHex)
		if err != nil {
			return nil, fmt.Errorf("invalid sign_pub_hex: %w", err)
		}
		signPriv, err := hex.DecodeString(id.SignPrivHex)
		if err != nil {
			return nil, fmt.Errorf("invalid sign_priv_hex: %w", err)
		}
		boxPubSlice, err := hex.DecodeString(id.BoxPubHex)
		if err != nil || len(boxPubSlice) != 32 {
			return nil, fmt.Errorf("invalid box_pub_hex: %w", err)
		}
		boxPrivSlice, err := hex.DecodeString(id.BoxPrivHex)
		if err != nil || len(boxPrivSlice) != 32 {
			return nil, fmt.Errorf("invalid box_priv_hex: %w", err)
		}

		id.SignPub = ed25519.PublicKey(signPub)
		id.SignPriv = ed25519.PrivateKey(signPriv)
		copy(id.BoxPub[:], boxPubSlice)
		copy(id.BoxPriv[:], boxPrivSlice)

		return &id, nil
	}

	// Generate fresh identity
	id, err := Generate(alias)
	if err != nil {
		return nil, err
	}

	// Ensure parent directory exists
	dir := filepath.Dir(targetPath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("failed to create directory %s: %w", dir, err)
	}

	// Serialize with 0600 permissions (private key protection)
	data, err := json.MarshalIndent(id, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("failed to serialize identity: %w", err)
	}

	if err := os.WriteFile(targetPath, data, 0600); err != nil {
		return nil, fmt.Errorf("failed to save identity file: %w", err)
	}

	return id, nil
}

// CleanNodeID strips any "zoth:" prefix and returns clean hex
func CleanNodeID(raw string) string {
	raw = strings.TrimSpace(raw)
	raw = strings.TrimPrefix(raw, "zoth:")
	return strings.ToLower(raw)
}
