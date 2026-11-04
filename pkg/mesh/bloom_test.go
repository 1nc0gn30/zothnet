package mesh

import (
	"crypto/rand"
	"testing"

	"github.com/1nc0gn30/zothnet/pkg/onion"
)

func TestEpochBloomFilter_Deduplication(t *testing.T) {
	bf := NewEpochBloomFilter(1024)

	var p1 onion.RawPacket
	copy(p1[0:4], onion.MagicBytes[:])
	_, _ = rand.Read(p1[5:37])
	_, _ = rand.Read(p1[37:49])

	h1, h2 := DeriveFingerprint(&p1)

	// First insertion must be novel
	if bf.AddAndCheck(h1, h2) {
		t.Fatalf("first AddAndCheck should return false (novel), got true")
	}

	// Immediate second insertion must be identified as duplicate
	if !bf.AddAndCheck(h1, h2) {
		t.Fatalf("second AddAndCheck should return true (duplicate), got false")
	}

	if !bf.Contains(h1, h2) {
		t.Fatalf("Contains should return true for inserted fingerprint")
	}
}

func TestEpochBloomFilter_FalsePositiveRate(t *testing.T) {
	bf := NewEpochBloomFilter(2048)
	inserted := make(map[uint64]bool)

	// Insert 1000 items
	for i := 0; i < 1000; i++ {
		var p onion.RawPacket
		_, _ = rand.Read(p[5:49])
		h1, h2 := DeriveFingerprint(&p)
		inserted[h1] = true
		bf.AddAndCheck(h1, h2)
	}

	// Test 10000 distinct items not inserted
	falsePositives := 0
	trials := 10000
	for i := 0; i < trials; i++ {
		var p onion.RawPacket
		_, _ = rand.Read(p[5:49])
		h1, h2 := DeriveFingerprint(&p)
		if inserted[h1] {
			continue
		}
		if bf.Contains(h1, h2) {
			falsePositives++
		}
	}

	fpRate := float64(falsePositives) / float64(trials)
	t.Logf("Observed false positive rate: %.4f (%d / %d)", fpRate, falsePositives, trials)
	if fpRate > 0.02 { // Must be under 2%
		t.Fatalf("false positive rate too high: %.4f", fpRate)
	}
}

func BenchmarkEpochBloomFilter_AddAndCheck(b *testing.B) {
	bf := NewEpochBloomFilter(10000)
	var p onion.RawPacket
	_, _ = rand.Read(p[5:49])
	h1, h2 := DeriveFingerprint(&p)

	b.ResetTimer()
	b.ReportAllocs()

	for i := 0; i < b.N; i++ {
		_ = bf.AddAndCheck(h1+uint64(i), h2)
	}
}
