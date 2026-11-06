package names

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/1nc0gn30/zothnet/pkg/identity"
)

var (
	ErrInvalidDomain    = errors.New("domain must be 1-32 chars alphanumeric (a-z, 0-9, -), e.g. store.zoth")
	ErrDomainReserved   = errors.New("domain is reserved by the sovereign network genesis")
	ErrDomainTaken      = errors.New("domain already claimed by another cryptographic identity")
	ErrInvalidSignature = errors.New("cryptographic signature verification failed")
	ErrNotFound         = errors.New("domain not found in registry")
)

var domainPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9\-]{0,30}[a-z0-9])?$`)

// ValidateDomainName verifies that a raw domain label satisfies strict RFC-ZOTH-0102 formatting:
// 1 to 32 characters, lowercase ASCII [a-z0-9], hyphens allowed internally (not leading or trailing),
// no consecutive hyphens, and zero Unicode homoglyphs or invisible characters.
func ValidateDomainName(rawName string) error {
	if len(rawName) < 1 || len(rawName) > 32 {
		return ErrInvalidDomain
	}
	if strings.HasPrefix(rawName, "-") || strings.HasSuffix(rawName, "-") {
		return ErrInvalidDomain
	}
	if strings.Contains(rawName, "--") {
		return ErrInvalidDomain
	}
	for i := 0; i < len(rawName); i++ {
		c := rawName[i]
		if !(c >= 'a' && c <= 'z') && !(c >= '0' && c <= '9') && c != '-' {
			return ErrInvalidDomain
		}
	}
	return nil
}

// NameRecord represents a decentralized sovereign domain registration
type NameRecord struct {
	Domain      string `json:"domain"`       // Normalized e.g. "portal.zoth"
	OwnerPub    string `json:"owner_pub"`     // Hex Ed25519 public key
	NodeID      string `json:"node_id"`       // Full zoth:hex address
	TargetRoute string `json:"target_route"`  // e.g. "zoth://storefront" or "zoth://apps/custom"
	Timestamp   int64  `json:"timestamp"`     // Unix timestamp in seconds
	Signature   string `json:"signature"`     // Hex Ed25519 signature
	IsSystem    bool   `json:"is_system"`     // Immutable system genesis domain
}

// Registry manages local and mesh-gossiped .zoth domain records
type Registry struct {
	mu       sync.RWMutex
	records  map[string]NameRecord // domain -> NameRecord
	filePath string
	id       *identity.Identity
}

// NormalizeDomain cleans up and standardizes a domain name to lowercase '<name>.zoth'
func NormalizeDomain(input string) string {
	d := strings.ToLower(strings.TrimSpace(input))
	d = strings.TrimPrefix(d, "zoth://")
	d = strings.TrimSuffix(d, "/")
	if !strings.HasSuffix(d, ".zoth") {
		d = d + ".zoth"
	}
	return d
}

// NewRegistry initializes the sovereign name registry, seeds genesis domains, and loads stored records
func NewRegistry(id *identity.Identity, customPath string) (*Registry, error) {
	if customPath == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			home = "."
		}
		dir := filepath.Join(home, ".zothnet")
		_ = os.MkdirAll(dir, 0755)
		customPath = filepath.Join(dir, "names.json")
	}

	reg := &Registry{
		records:  make(map[string]NameRecord),
		filePath: customPath,
		id:       id,
	}

	// 1. Seed Genesis System Records
	reg.seedGenesisRecords()

	// 2. Load stored records from disk
	_ = reg.loadFromDisk()

	return reg, nil
}

func (r *Registry) seedGenesisRecords() {
	genesis := []struct {
		domain string
		route  string
	}{
		{"portal.zoth", "zoth://welcome"},
		{"store.zoth", "zoth://storefront"},
		{"drive.zoth", "zoth://zoth-drive"},
		{"radio.zoth", "zoth://zoth-radio"},
		{"chat.zoth", "zoth://zoth-chat"},
		{"wallet.zoth", "zoth://zoth-wallet"},
		{"board.zoth", "zoth://apps/mesh-board"},
		{"notes.zoth", "zoth://apps/ghost-notes"},
		{"academy.zoth", "zoth://academy"},
		{"dht.zoth", "zoth://dht"},
		{"search.zoth", "zoth://search"},
		{"studio.zoth", "zoth://studio"},
		{"keys.zoth", "zoth://keys"},
		{"names.zoth", "zoth://names"},
	}

	for _, g := range genesis {
		r.records[g.domain] = NameRecord{
			Domain:      g.domain,
			OwnerPub:    "genesis:system",
			NodeID:      "zoth:system",
			TargetRoute: g.route,
			Timestamp:   0,
			Signature:   "genesis",
			IsSystem:    true,
		}
	}

	// Seed node's own alias as a sovereign domain if available
	if r.id != nil && r.id.Alias != "" {
		aliasClean := strings.ToLower(strings.TrimSpace(r.id.Alias))
		if domainPattern.MatchString(aliasClean) {
			aliasDomain := NormalizeDomain(aliasClean)
			if _, exists := r.records[aliasDomain]; !exists {
				r.records[aliasDomain] = NameRecord{
					Domain:      aliasDomain,
					OwnerPub:    r.id.SignPubHex,
					NodeID:      r.id.NodeID(),
					TargetRoute: "zoth://radar",
					Timestamp:   time.Now().Unix(),
					Signature:   "local",
					IsSystem:    false,
				}
			}
		}
	}
}

// Register claims or updates a .zoth domain for this local node
func (r *Registry) Register(domain, targetRoute string) (*NameRecord, error) {
	norm := NormalizeDomain(domain)
	rawName := strings.TrimSuffix(norm, ".zoth")

	if err := ValidateDomainName(rawName); err != nil {
		return nil, err
	}

	if targetRoute == "" {
		targetRoute = "zoth://radar"
	}
	if !strings.HasPrefix(targetRoute, "zoth://") {
		targetRoute = "zoth://" + targetRoute
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	existing, exists := r.records[norm]
	if exists {
		if existing.IsSystem {
			return nil, ErrDomainReserved
		}
		if r.id != nil && existing.OwnerPub != r.id.SignPubHex && existing.OwnerPub != "local" {
			return nil, ErrDomainTaken
		}
	}

	now := time.Now().Unix()
	record := NameRecord{
		Domain:      norm,
		OwnerPub:    "",
		NodeID:      "",
		TargetRoute: targetRoute,
		Timestamp:   now,
		IsSystem:    false,
	}

	if r.id != nil {
		record.OwnerPub = r.id.SignPubHex
		record.NodeID = r.id.NodeID()
		msg := signMessage(norm, targetRoute, now)
		sig := ed25519.Sign(r.id.SignPriv, msg)
		record.Signature = hex.EncodeToString(sig)
	}

	r.records[norm] = record
	_ = r.saveToDisk()

	return &record, nil
}

// Resolve looks up a .zoth domain or alias query and returns the matching NameRecord
func (r *Registry) Resolve(query string) (*NameRecord, error) {
	q := strings.ToLower(strings.TrimSpace(query))
	q = strings.TrimPrefix(q, "zoth://")
	q = strings.TrimSuffix(q, "/")

	r.mu.RLock()
	defer r.mu.RUnlock()

	// Direct match (e.g. "store.zoth")
	if rec, ok := r.records[q]; ok {
		return &rec, nil
	}

	// Try with .zoth suffix if not present
	if !strings.HasSuffix(q, ".zoth") {
		if rec, ok := r.records[q+".zoth"]; ok {
			return &rec, nil
		}
	}

	return nil, ErrNotFound
}

// List returns all registered sovereign domain records, sorted by domain name
func (r *Registry) List() []NameRecord {
	r.mu.RLock()
	defer r.mu.RUnlock()

	var list []NameRecord
	for _, rec := range r.records {
		list = append(list, rec)
	}

	sort.Slice(list, func(i, j int) bool {
		if list[i].IsSystem && !list[j].IsSystem {
			return true
		}
		if !list[i].IsSystem && list[j].IsSystem {
			return false
		}
		return list[i].Domain < list[j].Domain
	})

	return list
}

// IngestGossip verifies and records an incoming domain announcement received over GossipSub (#names)
func (r *Registry) IngestGossip(payload []byte) (*NameRecord, error) {
	var rec NameRecord
	if err := json.Unmarshal(payload, &rec); err != nil {
		return nil, fmt.Errorf("invalid json payload: %w", err)
	}

	norm := NormalizeDomain(rec.Domain)
	rec.Domain = norm
	rawName := strings.TrimSuffix(norm, ".zoth")

	if err := ValidateDomainName(rawName); err != nil {
		return nil, err
	}

	if rec.IsSystem {
		return nil, ErrDomainReserved
	}

	// Verify cryptographic Ed25519 signature
	ownerPubBytes, err := hex.DecodeString(rec.OwnerPub)
	if err != nil || len(ownerPubBytes) != ed25519.PublicKeySize {
		return nil, errors.New("invalid owner public key")
	}

	sigBytes, err := hex.DecodeString(rec.Signature)
	if err != nil || len(sigBytes) != ed25519.SignatureSize {
		return nil, errors.New("invalid signature encoding")
	}

	msg := signMessage(norm, rec.TargetRoute, rec.Timestamp)
	if !ed25519.Verify(ownerPubBytes, msg, sigBytes) {
		return nil, ErrInvalidSignature
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	existing, exists := r.records[norm]
	if exists {
		if existing.IsSystem {
			return nil, ErrDomainReserved
		}
		if existing.OwnerPub != rec.OwnerPub {
			// First-claim wins unless existing record is significantly older
			if existing.Timestamp > 0 && rec.Timestamp >= existing.Timestamp {
				return nil, ErrDomainTaken
			}
		} else {
			// Same owner updating route: only accept newer timestamp
			if rec.Timestamp <= existing.Timestamp {
				return nil, errors.New("update timestamp must be newer")
			}
		}
	}

	r.records[norm] = rec
	_ = r.saveToDisk()

	return &rec, nil
}

func signMessage(domain, route string, timestamp int64) []byte {
	return []byte(domain + ":" + route + ":" + strconv.FormatInt(timestamp, 10))
}

func (r *Registry) saveToDisk() error {
	if r.filePath == "" {
		return nil
	}
	var nonSystem []NameRecord
	for _, rec := range r.records {
		if !rec.IsSystem {
			nonSystem = append(nonSystem, rec)
		}
	}
	data, err := json.MarshalIndent(nonSystem, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(r.filePath, data, 0644)
}

func (r *Registry) loadFromDisk() error {
	if r.filePath == "" {
		return nil
	}
	data, err := os.ReadFile(r.filePath)
	if err != nil {
		return err
	}
	var loaded []NameRecord
	if err := json.Unmarshal(data, &loaded); err != nil {
		return err
	}
	for _, rec := range loaded {
		if !rec.IsSystem {
			r.records[rec.Domain] = rec
		}
	}
	return nil
}
