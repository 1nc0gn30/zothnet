package mesh

import (
	"crypto/rand"
	"testing"

	"github.com/1nc0gn30/zothnet/pkg/onion"
)

func BenchmarkDeriveFingerprint(b *testing.B) {
	var pkt onion.RawPacket
	_, _ = rand.Read(pkt[:])

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = DeriveFingerprint(&pkt)
	}
}

func BenchmarkEpochBloom_AddAndCheck(b *testing.B) {
	bf := NewEpochBloomFilter(1000000)
	var pkt onion.RawPacket
	_, _ = rand.Read(pkt[:])

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		pkt[5] = byte(i)
		pkt[6] = byte(i >> 8)
		h1, h2 := DeriveFingerprint(&pkt)
		_ = bf.AddAndCheck(h1, h2)
	}
}

func BenchmarkEpochBloom_Contains(b *testing.B) {
	bf := NewEpochBloomFilter(1000000)
	var pkt onion.RawPacket
	_, _ = rand.Read(pkt[:])
	h1, h2 := DeriveFingerprint(&pkt)
	_ = bf.AddAndCheck(h1, h2)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = bf.Contains(h1, h2)
	}
}

func BenchmarkEpochBloom_Pipeline(b *testing.B) {
	bf := NewEpochBloomFilter(10000)
	var pkt onion.RawPacket
	_, _ = rand.Read(pkt[:])

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		pkt[5] = byte(i)
		pkt[6] = byte(i >> 8)
		h1, h2 := DeriveFingerprint(&pkt)
		_ = bf.AddAndCheck(h1, h2)
	}
}
