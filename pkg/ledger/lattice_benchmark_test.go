package ledger

import (
	"crypto/ed25519"
	"fmt"
	"math"
	"os"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/1nc0gn30/zothnet/pkg/identity"
)

func TestLattice_ConcurrentDoubleSpendRejection(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "lattice_race_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	alice, _ := identity.Generate("AliceRace")
	bob, _ := identity.Generate("BobRace")

	lat, err := NewLattice(alice, tempDir)
	if err != nil {
		t.Fatalf("NewLattice failed: %v", err)
	}

	initialBalance := lat.Balance()
	transferAmount := 50.0
	// Calculate max allowed successful transfers without overdraw
	maxAllowedSuccess := int(math.Floor(initialBalance / transferAmount))

	var wg sync.WaitGroup
	var successCount int64
	var failCount int64

	concurrency := 20
	wg.Add(concurrency)

	for i := 0; i < concurrency; i++ {
		go func(idx int) {
			defer wg.Done()
			memo := fmt.Sprintf("Concurrent transfer attempt #%d", idx)
			_, err := lat.Send("vlr_"+bob.BoxPubHex, transferAmount, memo)
			if err == nil {
				atomic.AddInt64(&successCount, 1)
			} else {
				atomic.AddInt64(&failCount, 1)
			}
		}(i)
	}

	wg.Wait()

	if int(successCount) != maxAllowedSuccess {
		t.Fatalf("Expected exactly %d successful transfers, got %d (failed: %d)", maxAllowedSuccess, successCount, failCount)
	}

	expectedRemainingBalance := initialBalance - (float64(successCount) * transferAmount)
	actualBalance := lat.Balance()

	if math.Abs(actualBalance-expectedRemainingBalance) > 0.001 {
		t.Fatalf("Lattice balance invariant breached! Expected %.2f, got %.2f", expectedRemainingBalance, actualBalance)
	}

	if actualBalance < 0 {
		t.Fatalf("Critical: Lattice balance became negative (%.2f)!", actualBalance)
	}
}

func BenchmarkLattice_Send(b *testing.B) {
	tempDir, _ := os.MkdirTemp("", "bench_send_*")
	defer os.RemoveAll(tempDir)

	alice, _ := identity.Generate("AliceBench")
	bob, _ := identity.Generate("BobBench")

	lat, _ := NewLattice(alice, tempDir)
	_, _ = lat.Faucet(100000000.0) // Give plenty of funds for benchmark iterations

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, err := lat.Send("vlr_"+bob.BoxPubHex, 1.0, "bench transfer")
		if err != nil {
			b.Fatalf("Send failed at iteration %d: %v", i, err)
		}
	}
}

func BenchmarkLattice_VerifyBlock(b *testing.B) {
	tempDir, _ := os.MkdirTemp("", "bench_verify_*")
	defer os.RemoveAll(tempDir)

	alice, _ := identity.Generate("AliceVerify")
	lat, _ := NewLattice(alice, tempDir)
	blk, _ := lat.Send("vlr_destination", 5.0, "verify bench")

	pubKey := alice.SignPriv.Public().(ed25519.PublicKey)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := blk.Verify(pubKey); err != nil {
			b.Fatalf("Verify failed: %v", err)
		}
	}
}
