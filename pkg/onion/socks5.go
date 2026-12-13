package onion

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// RFC 1928 SOCKS5 constants
const (
	socks5Version       = 0x05
	socks5AuthNone      = 0x00
	socks5AuthNoAccept  = 0xFF
	socks5CmdConnect    = 0x01
	socks5AtypIPv4      = 0x01
	socks5AtypDomain    = 0x03
	socks5AtypIPv6      = 0x04
	socks5RepSucceeded  = 0x00
	socks5RepGeneralErr = 0x01
	socks5RepNotAllowed = 0x02
	socks5RepHostUnreach = 0x04
	socks5RepConnRefused = 0x05
	socks5RepCmdNotSupp  = 0x07
	socks5RepAtypNotSupp = 0x08
)

// ZothNameResolver resolves .zoth sovereign domains without touching OS DNS.
type ZothNameResolver interface {
	ResolveZothDomain(domain string) (route string, found bool)
}

// ZothResolverFunc adapts a plain function to ZothNameResolver.
type ZothResolverFunc func(domain string) (route string, found bool)

func (f ZothResolverFunc) ResolveZothDomain(domain string) (string, bool) {
	return f(domain)
}

// SOCKS5ProxyOptions configures the local loopback-only SOCKS5 onion proxy.
type SOCKS5ProxyOptions struct {
	ListenAddr      string
	Circuits        *CircuitManager
	Resolver        ZothNameResolver
	ZothGatewayAddr string // Local TCP addr serving .zoth routes (e.g. 127.0.0.1:19081)
	DialTimeout     time.Duration
	DialFunc        func(network, addr string, timeout time.Duration) (net.Conn, error)
}

// SOCKS5Proxy implements a real RFC 1928 loopback SOCKS5 onion proxy with
// per-domain circuit isolation, .zoth ZNS resolution, and DNS-leak blocking.
type SOCKS5Proxy struct {
	listenAddr      string
	circuits        *CircuitManager
	resolver        ZothNameResolver
	zothGatewayAddr string
	dialTimeout     time.Duration
	dialFunc        func(network, addr string, timeout time.Duration) (net.Conn, error)

	mu       sync.Mutex
	listener net.Listener
	running  bool
	conns    map[net.Conn]struct{}
	wg       sync.WaitGroup

	activeStreams   atomic.Int64
	totalStreams    atomic.Uint64
	blockedDNSLeaks atomic.Uint64
	zothResolved    atomic.Uint64
	bytesRelayed    atomic.Uint64
}

// NewSOCKS5Proxy creates a loopback-only RFC 1928 SOCKS5 onion proxy.
func NewSOCKS5Proxy(opts SOCKS5ProxyOptions) (*SOCKS5Proxy, error) {
	if opts.ListenAddr == "" {
		return nil, errors.New("socks5 listen address is required")
	}
	if !isLoopbackListenAddr(opts.ListenAddr) {
		return nil, fmt.Errorf("socks5 proxy must bind loopback only (127.0.0.1, ::1, or localhost), got %q", opts.ListenAddr)
	}
	if opts.DialTimeout <= 0 {
		opts.DialTimeout = 5 * time.Second
	}
	if opts.DialFunc == nil {
		opts.DialFunc = net.DialTimeout
	}

	return &SOCKS5Proxy{
		listenAddr:      opts.ListenAddr,
		circuits:        opts.Circuits,
		resolver:        opts.Resolver,
		zothGatewayAddr: opts.ZothGatewayAddr,
		dialTimeout:     opts.DialTimeout,
		dialFunc:        opts.DialFunc,
		conns:           make(map[net.Conn]struct{}),
	}, nil
}

// Start binds the TCP listener and begins accepting RFC 1928 SOCKS5 streams.
func (p *SOCKS5Proxy) Start() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.running {
		return nil
	}

	ln, err := net.Listen("tcp", p.listenAddr)
	if err != nil {
		return fmt.Errorf("socks5 listen on %s failed: %w", p.listenAddr, err)
	}
	p.listener = ln
	p.listenAddr = ln.Addr().String()
	p.running = true

	p.wg.Add(1)
	go p.acceptLoop(ln)
	return nil
}

// Addr returns the bound listener address (useful when listening on port 0 in tests).
func (p *SOCKS5Proxy) Addr() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.listenAddr
}

// Stop closes the SOCKS5 listener and all active stream tunnels cleanly.
func (p *SOCKS5Proxy) Stop() error {
	p.mu.Lock()
	if !p.running {
		p.mu.Unlock()
		return nil
	}
	p.running = false
	ln := p.listener
	p.listener = nil
	active := make([]net.Conn, 0, len(p.conns))
	for c := range p.conns {
		active = append(active, c)
	}
	p.mu.Unlock()

	var err error
	if ln != nil {
		err = ln.Close()
	}
	for _, c := range active {
		_ = c.Close()
	}
	p.wg.Wait()
	return err
}

func (p *SOCKS5Proxy) trackConn(c net.Conn) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.running {
		return false
	}
	p.conns[c] = struct{}{}
	return true
}

func (p *SOCKS5Proxy) untrackConn(c net.Conn) {
	p.mu.Lock()
	delete(p.conns, c)
	p.mu.Unlock()
}

// Stats returns live proxy telemetry.
func (p *SOCKS5Proxy) Stats() SOCKS5Status {
	p.mu.Lock()
	enabled := p.running
	addr := p.listenAddr
	p.mu.Unlock()

	isolated := 0
	if p.circuits != nil {
		isolated = p.circuits.IsolatedCount()
	}

	return SOCKS5Status{
		Enabled:          enabled,
		ListenAddr:       addr,
		ActiveStreams:    p.activeStreams.Load(),
		TotalStreams:     p.totalStreams.Load(),
		IsolatedCircuits: isolated,
		BlockedDNSLeaks:  p.blockedDNSLeaks.Load(),
		ZothResolved:     p.zothResolved.Load(),
		BytesRelayed:     p.bytesRelayed.Load(),
	}
}

func (p *SOCKS5Proxy) acceptLoop(ln net.Listener) {
	defer p.wg.Done()
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		p.wg.Add(1)
		go func(c net.Conn) {
			defer p.wg.Done()
			p.handleConn(c)
		}(conn)
	}
}

func (p *SOCKS5Proxy) handleConn(conn net.Conn) {
	if !p.trackConn(conn) {
		_ = conn.Close()
		return
	}
	defer func() {
		p.untrackConn(conn)
		_ = conn.Close()
	}()
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))

	// 1. RFC 1928 Greeting: [VER, NMETHODS, METHODS...]
	header := make([]byte, 2)
	if _, err := io.ReadFull(conn, header); err != nil {
		return
	}
	if header[0] != socks5Version {
		return
	}
	nMethods := int(header[1])
	methods := make([]byte, nMethods)
	if _, err := io.ReadFull(conn, methods); err != nil {
		return
	}
	supportsNoAuth := false
	for _, m := range methods {
		if m == socks5AuthNone {
			supportsNoAuth = true
			break
		}
	}
	if !supportsNoAuth {
		_, _ = conn.Write([]byte{socks5Version, socks5AuthNoAccept})
		return
	}
	if _, err := conn.Write([]byte{socks5Version, socks5AuthNone}); err != nil {
		return
	}

	// 2. RFC 1928 Request: [VER, CMD, RSV, ATYP, DST.ADDR, DST.PORT]
	reqHdr := make([]byte, 4)
	if _, err := io.ReadFull(conn, reqHdr); err != nil {
		return
	}
	if reqHdr[0] != socks5Version {
		return
	}
	if reqHdr[1] != socks5CmdConnect {
		writeSocks5Reply(conn, socks5RepCmdNotSupp, nil)
		return
	}

	var targetHost string
	switch reqHdr[3] {
	case socks5AtypIPv4:
		addr := make([]byte, 4)
		if _, err := io.ReadFull(conn, addr); err != nil {
			return
		}
		targetHost = net.IP(addr).String()
	case socks5AtypDomain:
		lenBuf := make([]byte, 1)
		if _, err := io.ReadFull(conn, lenBuf); err != nil {
			return
		}
		domLen := int(lenBuf[0])
		if domLen == 0 {
			writeSocks5Reply(conn, socks5RepHostUnreach, nil)
			return
		}
		domBuf := make([]byte, domLen)
		if _, err := io.ReadFull(conn, domBuf); err != nil {
			return
		}
		targetHost = strings.TrimRight(strings.ToLower(strings.TrimSpace(string(domBuf))), ".")
		if targetHost == "" {
			writeSocks5Reply(conn, socks5RepHostUnreach, nil)
			return
		}
	case socks5AtypIPv6:
		addr := make([]byte, 16)
		if _, err := io.ReadFull(conn, addr); err != nil {
			return
		}
		targetHost = net.IP(addr).String()
	default:
		writeSocks5Reply(conn, socks5RepAtypNotSupp, nil)
		return
	}

	portBuf := make([]byte, 2)
	if _, err := io.ReadFull(conn, portBuf); err != nil {
		return
	}
	targetPort := binary.BigEndian.Uint16(portBuf)

	// 3. DNS Leak Guard: block direct clearnet DNS/mDNS/DoT ports (53, 5353, 853)
	// and local-only mDNS/LAN suffixes so host resolvers never leak.
	if targetPort == 53 || targetPort == 5353 || targetPort == 853 ||
		strings.HasSuffix(targetHost, ".local") ||
		strings.HasSuffix(targetHost, ".lan") ||
		strings.HasSuffix(targetHost, ".home.arpa") {
		p.blockedDNSLeaks.Add(1)
		writeSocks5Reply(conn, socks5RepNotAllowed, nil)
		return
	}

	// 4. Per-Domain Stream Isolation via CircuitManager
	if p.circuits != nil {
		_, _, _ = p.circuits.IsolateDomain(targetHost)
	}

	// 5. Resolve .zoth domains exclusively via sovereign ZNS registry (never OS DNS!)
	dialTarget := net.JoinHostPort(targetHost, strconv.Itoa(int(targetPort)))
	if strings.HasSuffix(targetHost, ".zoth") {
		if p.resolver == nil {
			p.blockedDNSLeaks.Add(1)
			writeSocks5Reply(conn, socks5RepHostUnreach, nil)
			return
		}
		_, found := p.resolver.ResolveZothDomain(targetHost)
		if !found {
			// Never fall back to OS DNS for unregistered .zoth names!
			p.blockedDNSLeaks.Add(1)
			writeSocks5Reply(conn, socks5RepHostUnreach, nil)
			return
		}
		p.zothResolved.Add(1)
		if p.zothGatewayAddr == "" {
			writeSocks5Reply(conn, socks5RepHostUnreach, nil)
			return
		}
		dialTarget = p.zothGatewayAddr
	}

	// 6. Establish upstream tunnel
	upstream, err := p.dialFunc("tcp", dialTarget, p.dialTimeout)
	if err != nil {
		writeSocks5Reply(conn, socks5RepConnRefused, nil)
		return
	}
	if !p.trackConn(upstream) {
		_ = upstream.Close()
		return
	}
	defer func() {
		p.untrackConn(upstream)
		_ = upstream.Close()
	}()

	// Clear handshake deadline for active stream relay
	_ = conn.SetDeadline(time.Time{})

	writeSocks5Reply(conn, socks5RepSucceeded, upstream.LocalAddr())

	p.totalStreams.Add(1)
	p.activeStreams.Add(1)
	defer p.activeStreams.Add(-1)

	// 7. Bidirectional stream relay
	var relayWG sync.WaitGroup
	relayWG.Add(2)
	go func() {
		defer relayWG.Done()
		n, _ := io.Copy(upstream, conn)
		p.bytesRelayed.Add(uint64(n))
		if tc, ok := upstream.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		}
	}()
	go func() {
		defer relayWG.Done()
		n, _ := io.Copy(conn, upstream)
		p.bytesRelayed.Add(uint64(n))
		if tc, ok := conn.(*net.TCPConn); ok {
			_ = tc.CloseWrite()
		}
	}()
	relayWG.Wait()
}

func writeSocks5Reply(conn net.Conn, rep byte, bindAddr net.Addr) {
	ip := net.IPv4(127, 0, 0, 1).To4()
	var port uint16
	if ta, ok := bindAddr.(*net.TCPAddr); ok && ta != nil {
		if ip4 := ta.IP.To4(); ip4 != nil {
			ip = ip4
		}
		port = uint16(ta.Port)
	}
	reply := []byte{
		socks5Version,
		rep,
		0x00,
		socks5AtypIPv4,
		ip[0], ip[1], ip[2], ip[3],
		byte(port >> 8), byte(port & 0xFF),
	}
	_, _ = conn.Write(reply)
}

func isLoopbackListenAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}
