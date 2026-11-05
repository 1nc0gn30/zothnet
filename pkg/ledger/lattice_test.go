package ledger

import (
	"os"
	"testing"

	"github.com/1nc0gn30/zothnet/pkg/identity"
)

func createTestIdentity(t *testing.T, alias string) *identity.Identity {
	t.Helper()
	id, err := identity.Generate(alias)
	if err != nil {
		t.Fatalf("failed to generate identity: %v", err)
	}
	return id
}

func TestLattice_GenesisAndBalance(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "zothnet_ledger_test_*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tempDir)

	id := createTestIdentity(t, "Alice")
	lat, err := NewLattice(id, tempDir)
	if err != nil {
		t.Fatalf("NewLattice failed: %v", err)
	}

	if lat.Balance() != DefaultInitialFaucetBalance {
		t.Errorf("expected initial balance %.2f, got %.2f", DefaultInitialFaucetBalance, lat.Balance())
	}
	if lat.Nonce() != 1 {
		t.Errorf("expected nonce 1, got %d", lat.Nonce())
	}

	frontier := lat.Frontier()
	if frontier == nil || frontier.Type != BlockTypeGenesis {
		t.Fatalf("expected genesis frontier block, got %+v", frontier)
	}

	if err := frontier.Verify(id.SignPub[:]); err != nil {
		t.Errorf("frontier signature verification failed: %v", err)
	}
}

func TestLattice_SendAndReceive_ConservationLaw(t *testing.T) {
	tempDirA, _ := os.MkdirTemp("", "zothnet_ledger_alice_*")
	tempDirB, _ := os.MkdirTemp("", "zothnet_ledger_bob_*")
	defer os.RemoveAll(tempDirA)
	defer os.RemoveAll(tempDirB)

	idA := createTestIdentity(t, "Alice")
	idB := createTestIdentity(t, "Bob")

	latA, err := NewLattice(idA, tempDirA)
	if err != nil {
		t.Fatal(err)
	}
	latB, err := NewLattice(idB, tempDirB)
	if err != nil {
		t.Fatal(err)
	}

	balA0 := latA.Balance()
	balB0 := latB.Balance()
	transferAmt := 45.00

	// Alice sends 45.00 VLR to Bob
	sendBlk, err := latA.Send(latB.Account(), transferAmt, "Payment for mesh bandwidth")
	if err != nil {
		t.Fatalf("Send failed: %v", err)
	}

	if err := sendBlk.Verify(idA.SignPub[:]); err != nil {
		t.Fatalf("send block signature invalid: %v", err)
	}

	if latA.Balance() != balA0-transferAmt {
		t.Errorf("expected Alice balance %.2f, got %.2f", balA0-transferAmt, latA.Balance())
	}

	// Bob receives the transfer
	recvBlk, err := latB.Receive(sendBlk)
	if err != nil {
		t.Fatalf("Receive failed: %v", err)
	}

	if err := recvBlk.Verify(idB.SignPub[:]); err != nil {
		t.Fatalf("receive block signature invalid: %v", err)
	}

	if latB.Balance() != balB0+transferAmt {
		t.Errorf("expected Bob balance %.2f, got %.2f", balB0+transferAmt, latB.Balance())
	}

	// Verify Conservation Law: Delta A + Delta B == 0
	deltaA := latA.Balance() - balA0
	deltaB := latB.Balance() - balB0
	if deltaA+deltaB != 0 {
		t.Errorf("Conservation law violated! deltaA=%.4f, deltaB=%.4f, sum=%.4f", deltaA, deltaB, deltaA+deltaB)
	}

	// Replay protection: Bob cannot receive the same send block again
	_, err = latB.Receive(sendBlk)
	if err == nil {
		t.Error("expected error settling duplicate send block, got nil")
	}
}

func TestLattice_InsufficientFunds(t *testing.T) {
	tempDir, _ := os.MkdirTemp("", "zothnet_ledger_insufficient_*")
	defer os.RemoveAll(tempDir)

	id := createTestIdentity(t, "Alice")
	lat, _ := NewLattice(id, tempDir)

	excessiveAmount := lat.Balance() + 1000.00
	_, err := lat.Send("vlr_target_bob", excessiveAmount, "Overdraft attempt")
	if err == nil {
		t.Error("expected insufficient funds error, got nil")
	}
}

func TestLattice_FaucetDispensation(t *testing.T) {
	tempDir, _ := os.MkdirTemp("", "zothnet_ledger_faucet_*")
	defer os.RemoveAll(tempDir)

	id := createTestIdentity(t, "Alice")
	lat, _ := NewLattice(id, tempDir)

	balBefore := lat.Balance()
	faucetAmt := 50.00
	faucetBlk, err := lat.Faucet(faucetAmt)
	if err != nil {
		t.Fatalf("Faucet failed: %v", err)
	}

	if lat.Balance() != balBefore+faucetAmt {
		t.Errorf("expected balance %.2f, got %.2f", balBefore+faucetAmt, lat.Balance())
	}

	if err := faucetBlk.Verify(id.SignPub[:]); err != nil {
		t.Errorf("faucet block verification failed: %v", err)
	}
}

func TestLattice_DAGGraphSerialization(t *testing.T) {
	tempDir, _ := os.MkdirTemp("", "zothnet_ledger_dag_*")
	defer os.RemoveAll(tempDir)

	id := createTestIdentity(t, "Alice")
	lat, _ := NewLattice(id, tempDir)

	_, _ = lat.Faucet(10.00)
	_, _ = lat.Send("vlr_bob", 5.00, "test")

	graph, err := lat.DAGGraph()
	if err != nil {
		t.Fatalf("DAGGraph failed: %v", err)
	}

	if len(graph.Vertices) != 3 { // genesis, faucet, send
		t.Errorf("expected 3 vertices, got %d", len(graph.Vertices))
	}

	if len(graph.Edges) != 2 {
		t.Errorf("expected 2 edges, got %d", len(graph.Edges))
	}
}

func TestLattice_Persistence(t *testing.T) {
	tempDir, _ := os.MkdirTemp("", "zothnet_ledger_persist_*")
	defer os.RemoveAll(tempDir)

	id := createTestIdentity(t, "Alice")
	lat1, err := NewLattice(id, tempDir)
	if err != nil {
		t.Fatal(err)
	}

	_, _ = lat1.Faucet(75.00)
	bal1 := lat1.Balance()
	nonce1 := lat1.Nonce()

	// Re-open lattice from same directory
	lat2, err := NewLattice(id, tempDir)
	if err != nil {
		t.Fatalf("re-opening lattice failed: %v", err)
	}

	if lat2.Balance() != bal1 {
		t.Errorf("expected loaded balance %.2f, got %.2f", bal1, lat2.Balance())
	}
	if lat2.Nonce() != nonce1 {
		t.Errorf("expected loaded nonce %d, got %d", nonce1, lat2.Nonce())
	}
}
