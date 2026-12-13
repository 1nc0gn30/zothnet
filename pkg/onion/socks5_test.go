package onion

import (
	"encoding/binary"
	"io"
	"net"
	"testing"
	"time"
)

func TestSOCKS5RejectsNonLoopbackBind(t *testing.T) {
	if _, err := NewSOCKS5Proxy(SOCKS5ProxyOptions{ListenAddr: "0.0.0.0:19281"}); err == nil {
		t.Fatalf("expected error when binding SOCKS5 on non-loopback 0.0.0.0")
	}
	if _, err := NewSOCKS5Proxy(SOCKS5ProxyOptions{ListenAddr: "192.168.1.10:19281"}); err == nil {
		t.Fatalf("expected error when binding SOCKS5 on LAN IP")
	}
}

func TestSOCKS5ZothResolutionIsolationAndDNSLeakGuard(t *testing.T) {
	// 1. Start a local TCP echo gateway simulating the ZothNet service gateway
	gwLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to start mock gateway: %v", err)
	}
	defer gwLn.Close()

	go func() {
		for {
			c, err := gwLn.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				_, _ = io.Copy(conn, conn)
			}(c)
		}
	}()

	// 2. Wire CircuitManager + mock ZNS resolver + SOCKS5Proxy
	cm := NewCircuitManager(CircuitManagerOptions{
		LocalNodeID: "zoth:socks5-test",
		LocalAlias:  "Socks-Node",
	})
	defer cm.Close()

	knownDomains := map[string]string{
		"vault.zoth": "zoth://zoth-vault",
		"radio.zoth": "zoth://zoth-radio",
	}
	proxy, err := NewSOCKS5Proxy(SOCKS5ProxyOptions{
		ListenAddr:      "127.0.0.1:0",
		Circuits:        cm,
		ZothGatewayAddr: gwLn.Addr().String(),
		Resolver: ZothResolverFunc(func(domain string) (string, bool) {
			r, ok := knownDomains[domain]
			return r, ok
		}),
	})
	if err != nil {
		t.Fatalf("NewSOCKS5Proxy failed: %v", err)
	}
	if err := proxy.Start(); err != nil {
		t.Fatalf("proxy.Start failed: %v", err)
	}
	defer proxy.Stop()
	// Wire bidirectional telemetry provider to guarantee zero recursion/deadlock
	cm.SetSOCKS5Provider(proxy.Stats)
	if snap := cm.Snapshot(); !snap.SOCKS5.Enabled {
		t.Fatalf("expected CircuitManager snapshot to reflect SOCKS5 enabled")
	}

	// Helper to perform RFC 1928 CONNECT for a domain + port
	connectDomain := func(domain string, port uint16) (net.Conn, byte) {
		t.Helper()
		conn, err := net.DialTimeout("tcp", proxy.Addr(), 2*time.Second)
		if err != nil {
			t.Fatalf("dial socks5 failed: %v", err)
		}
		// Greeting: VER=5, NMETHODS=1, NOAUTH=0
		if _, err := conn.Write([]byte{0x05, 0x01, 0x00}); err != nil {
			t.Fatalf("greeting write failed: %v", err)
		}
		greetResp := make([]byte, 2)
		if _, err := io.ReadFull(conn, greetResp); err != nil {
			t.Fatalf("greeting read failed: %v", err)
		}
		if greetResp[0] != 0x05 || greetResp[1] != 0x00 {
			t.Fatalf("unexpected greeting response: %x", greetResp)
		}

		// Request: VER=5, CMD=1(CONNECT), RSV=0, ATYP=3(DOMAIN), LEN, DOMAIN, PORT
		req := make([]byte, 0, 7+len(domain))
		req = append(req, 0x05, 0x01, 0x00, 0x03, byte(len(domain)))
		req = append(req, []byte(domain)...)
		var portBytes [2]byte
		binary.BigEndian.PutUint16(portBytes[:], port)
		req = append(req, portBytes[:]...)
		if _, err := conn.Write(req); err != nil {
			t.Fatalf("request write failed: %v", err)
		}

		rep := make([]byte, 10)
		if _, err := io.ReadFull(conn, rep); err != nil {
			t.Fatalf("reply read failed: %v", err)
		}
		return conn, rep[1]
	}

	// Test A: Tunnel to known vault.zoth succeeds and echoes payload
	connVault, repCode := connectDomain("vault.zoth", 80)
	if repCode != socks5RepSucceeded {
		t.Fatalf("expected vault.zoth CONNECT 0x00, got 0x%02x", repCode)
	}
	payload := []byte("SPHINX-TUNNEL-ECHO-TEST")
	if _, err := connVault.Write(payload); err != nil {
		t.Fatalf("write through socks5 failed: %v", err)
	}
	echoBuf := make([]byte, len(payload))
	if _, err := io.ReadFull(connVault, echoBuf); err != nil {
		t.Fatalf("read echo through socks5 failed: %v", err)
	}
	if string(echoBuf) != string(payload) {
		t.Fatalf("echo mismatch: got %q want %q", string(echoBuf), string(payload))
	}
	connVault.Close()

	// Test B: Tunnel to radio.zoth gets its own isolated circuit
	connRadio, repCode2 := connectDomain("radio.zoth", 80)
	if repCode2 != socks5RepSucceeded {
		t.Fatalf("expected radio.zoth CONNECT 0x00, got 0x%02x", repCode2)
	}
	connRadio.Close()

	// Test C: DNS leak attempt on port 53 is blocked with 0x02
	connDNS, repDNS := connectDomain("dns.google", 53)
	connDNS.Close()
	if repDNS != socks5RepNotAllowed {
		t.Fatalf("expected port 53 DNS leak to be blocked (0x02), got 0x%02x", repDNS)
	}

	// Test D: Unknown .zoth domain returns 0x04 without OS DNS lookup
	connUnk, repUnk := connectDomain("nonexistent-darknet.zoth", 80)
	connUnk.Close()
	if repUnk != socks5RepHostUnreach {
		t.Fatalf("expected unknown .zoth to return 0x04, got 0x%02x", repUnk)
	}

	// Allow active goroutines to settle and inspect stats
	time.Sleep(50 * time.Millisecond)
	stats := proxy.Stats()
	if !stats.Enabled {
		t.Fatalf("expected proxy stats Enabled=true")
	}
	if stats.TotalStreams != 2 {
		t.Fatalf("expected 2 total streams, got %d", stats.TotalStreams)
	}
	if stats.ZothResolved != 2 {
		t.Fatalf("expected 2 .zoth resolutions, got %d", stats.ZothResolved)
	}
	if stats.BlockedDNSLeaks != 2 {
		t.Fatalf("expected 2 blocked DNS leaks (port 53 + unknown .zoth), got %d", stats.BlockedDNSLeaks)
	}
	if stats.IsolatedCircuits < 2 {
		t.Fatalf("expected at least 2 isolated circuits, got %d", stats.IsolatedCircuits)
	}
	if stats.BytesRelayed < uint64(len(payload)*2) {
		t.Fatalf("expected at least %d relayed bytes, got %d", len(payload)*2, stats.BytesRelayed)
	}
}

func TestSOCKS5TrailingDotDoTAndCleanStop(t *testing.T) {
	gwLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to start mock gateway: %v", err)
	}
	defer gwLn.Close()

	// Hold gateway connections open so Stop() must actively tear down live tunnels
	go func() {
		for {
			c, err := gwLn.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				_, _ = io.Copy(io.Discard, conn)
			}(c)
		}
	}()

	cm := NewCircuitManager(CircuitManagerOptions{
		LocalNodeID: "zoth:socks5-sec",
		LocalAlias:  "Socks-Sec",
	})
	defer cm.Close()

	proxy, err := NewSOCKS5Proxy(SOCKS5ProxyOptions{
		ListenAddr:      "127.0.0.1:0",
		Circuits:        cm,
		ZothGatewayAddr: gwLn.Addr().String(),
		Resolver: ZothResolverFunc(func(domain string) (string, bool) {
			if domain == "vault.zoth" {
				return "zoth://zoth-vault", true
			}
			return "", false
		}),
	})
	if err != nil {
		t.Fatalf("NewSOCKS5Proxy failed: %v", err)
	}
	if err := proxy.Start(); err != nil {
		t.Fatalf("proxy.Start failed: %v", err)
	}

	dialDomain := func(domain string, port uint16) (net.Conn, byte) {
		t.Helper()
		c, err := net.DialTimeout("tcp", proxy.Addr(), 2*time.Second)
		if err != nil {
			t.Fatalf("dial socks5 failed: %v", err)
		}
		_, _ = c.Write([]byte{0x05, 0x01, 0x00})
		g := make([]byte, 2)
		if _, err := io.ReadFull(c, g); err != nil {
			t.Fatalf("greeting read failed: %v", err)
		}
		req := make([]byte, 0, 7+len(domain))
		req = append(req, 0x05, 0x01, 0x00, 0x03, byte(len(domain)))
		req = append(req, []byte(domain)...)
		var pb [2]byte
		binary.BigEndian.PutUint16(pb[:], port)
		req = append(req, pb[:]...)
		_, _ = c.Write(req)
		rep := make([]byte, 10)
		if _, err := io.ReadFull(c, rep); err != nil {
			t.Fatalf("reply read failed: %v", err)
		}
		return c, rep[1]
	}

	// Trailing-dot .local. and DoT port 853 must be blocked
	c1, r1 := dialDomain("printer.local.", 80)
	c1.Close()
	if r1 != socks5RepNotAllowed {
		t.Fatalf("expected trailing-dot .local. blocked (0x02), got 0x%02x", r1)
	}
	c2, r2 := dialDomain("router.lan", 80)
	c2.Close()
	if r2 != socks5RepNotAllowed {
		t.Fatalf("expected .lan blocked (0x02), got 0x%02x", r2)
	}
	c3, r3 := dialDomain("dns.quad9.net", 853)
	c3.Close()
	if r3 != socks5RepNotAllowed {
		t.Fatalf("expected DoT port 853 blocked (0x02), got 0x%02x", r3)
	}

	// Trailing-dot vault.zoth. must resolve via ZNS (not leak to OS DNS)
	liveConn, r4 := dialDomain("vault.zoth.", 80)
	if r4 != socks5RepSucceeded {
		liveConn.Close()
		t.Fatalf("expected trailing-dot vault.zoth. to succeed via ZNS, got 0x%02x", r4)
	}
	defer liveConn.Close()

	// Stop() must terminate active tunnels cleanly without hanging
	done := make(chan error, 1)
	go func() { done <- proxy.Stop() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("proxy.Stop returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("proxy.Stop hung while an active stream was open")
	}
}
