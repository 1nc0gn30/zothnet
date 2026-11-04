package mesh

import (
	"sync"

	"github.com/1nc0gn30/zothnet/pkg/onion"
)

const (
	// BloomWords represents 32,768 bits (4,096 bytes) using 512 uint64 words.
	// Delivers < 0.02% false positive rate at 1,024 items with zero allocation.
	BloomWords = 512
	BloomBits  = BloomWords * 64
	BloomMask  = BloomBits - 1
	BloomK     = 4
)

// DeriveFingerprint extracts two high-entropy 64-bit seeds from the Sphinx wire frame.
// Samples EphemPub/Nonce header segments and mixes wide offsets to prevent accidental collisions.
// Zero heap allocations.
func DeriveFingerprint(p *onion.RawPacket) (uint64, uint64) {
	// Little-endian load from raw packet slice (inlined by Go compiler)
	h1 := uint64(p[5]) | uint64(p[6])<<8 | uint64(p[7])<<16 | uint64(p[8])<<24 |
		uint64(p[9])<<32 | uint64(p[10])<<40 | uint64(p[11])<<48 | uint64(p[12])<<56
	h1_b := uint64(p[13]) | uint64(p[14])<<8 | uint64(p[15])<<16 | uint64(p[16])<<24 |
		uint64(p[17])<<32 | uint64(p[18])<<40 | uint64(p[19])<<48 | uint64(p[20])<<56
	h1 ^= h1_b

	h2 := uint64(p[37]) | uint64(p[38])<<8 | uint64(p[39])<<16 | uint64(p[40])<<24 |
		uint64(p[41])<<32 | uint64(p[42])<<40 | uint64(p[43])<<48 | uint64(p[44])<<56
	h2_b := uint64(p[45]) | uint64(p[46])<<8 | uint64(p[47])<<16 | uint64(p[48])<<24 |
		uint64(p[49])<<32 | uint64(p[50])<<40 | uint64(p[51])<<48 | uint64(p[52])<<56
	h2 ^= h2_b

	// SplitMix64 fast avalanche mixer to ensure uniform bit distribution
	h1 ^= h1 >> 30
	h1 *= 0xbf58476d1ce4e5b9
	h1 ^= h1 >> 27
	h1 *= 0x94d049bb133111eb
	h1 ^= h1 >> 31

	h2 ^= h2 >> 30
	h2 *= 0xbf58476d1ce4e5b9
	h2 ^= h2 >> 27
	h2 *= 0x94d049bb133111eb
	h2 ^= h2 >> 31

	// Ensure h2 is odd so it is coprime with power-of-two M
	h2 |= 1

	return h1, h2
}

// EpochBloomFilter implements a zero-allocation, dual-epoch rotational bitset.
// Eliminates the Bloom filter deletion problem without dynamic resizing or counting arrays.
type EpochBloomFilter struct {
	mu          sync.RWMutex
	active      [BloomWords]uint64
	aging       [BloomWords]uint64
	insertCount uint32
	epochLimit  uint32
}

// NewEpochBloomFilter initializes a filter with a per-epoch rotation limit.
func NewEpochBloomFilter(epochLimit uint32) *EpochBloomFilter {
	if epochLimit == 0 {
		epochLimit = 1024
	}
	return &EpochBloomFilter{
		epochLimit: epochLimit,
	}
}

// AddAndCheck returns true if the fingerprint was ALREADY present (duplicate),
// or false if it was novel and has now been added to the active epoch.
func (bf *EpochBloomFilter) AddAndCheck(h1, h2 uint64) bool {
	bf.mu.Lock()
	defer bf.mu.Unlock()

	// Check if present in either active or aging filter
	alreadyInActive := true
	alreadyInAging := true

	for i := uint64(0); i < BloomK; i++ {
		bitIdx := (h1 + i*h2) & BloomMask
		wordIdx := bitIdx >> 6
		mask := uint64(1) << (bitIdx & 63)

		if (bf.active[wordIdx] & mask) == 0 {
			alreadyInActive = false
		}
		if (bf.aging[wordIdx] & mask) == 0 {
			alreadyInAging = false
		}
	}

	if alreadyInActive || alreadyInAging {
		return true // Duplicate detected
	}

	// Insert into active filter
	for i := uint64(0); i < BloomK; i++ {
		bitIdx := (h1 + i*h2) & BloomMask
		wordIdx := bitIdx >> 6
		mask := uint64(1) << (bitIdx & 63)
		bf.active[wordIdx] |= mask
	}

	bf.insertCount++
	if bf.insertCount >= bf.epochLimit {
		// Rotate epochs: aging becomes previous active, active is wiped
		bf.aging = bf.active
		for j := range bf.active {
			bf.active[j] = 0
		}
		bf.insertCount = 0
	}

	return false
}

// Contains returns whether a fingerprint exists in the filter without inserting it.
func (bf *EpochBloomFilter) Contains(h1, h2 uint64) bool {
	bf.mu.RLock()
	defer bf.mu.RUnlock()

	inActive := true
	inAging := true

	for i := uint64(0); i < BloomK; i++ {
		bitIdx := (h1 + i*h2) & BloomMask
		wordIdx := bitIdx >> 6
		mask := uint64(1) << (bitIdx & 63)

		if (bf.active[wordIdx] & mask) == 0 {
			inActive = false
		}
		if (bf.aging[wordIdx] & mask) == 0 {
			inAging = false
		}
	}

	return inActive || inAging
}

// Reset clears both active and aging filters.
func (bf *EpochBloomFilter) Reset() {
	bf.mu.Lock()
	defer bf.mu.Unlock()
	for i := range bf.active {
		bf.active[i] = 0
		bf.aging[i] = 0
	}
	bf.insertCount = 0
}
