package web

import (
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/1nc0gn30/zothnet/pkg/apps"
	"github.com/1nc0gn30/zothnet/pkg/auth"
	"github.com/1nc0gn30/zothnet/pkg/discovery"
	"github.com/1nc0gn30/zothnet/pkg/identity"
	"github.com/1nc0gn30/zothnet/pkg/mesh"
	"github.com/1nc0gn30/zothnet/pkg/onion"
	"github.com/1nc0gn30/zothnet/pkg/storage"
)

//go:embed dashboard.html
var htmlDashboard string

// maxJSONBodyBytes caps routine JSON API bodies (audit #166). Large-blob
// endpoints (block put, swarm fetch) use their own explicit LimitReaders.
const maxJSONBodyBytes = 1 << 20

// isLoopbackOrigin reports whether an Origin header is a loopback page that
// may drive this API. Anything else is never reflected and never trusted.
func isLoopbackOrigin(origin string) bool {
	for _, prefix := range []string{"http://127.0.0.1", "http://localhost", "http://[::1]"} {
		if origin == prefix {
			return true
		}
		if strings.HasPrefix(origin, prefix+":") || strings.HasPrefix(origin, prefix+"/") {
			return true
		}
	}
	return false
}

// decodeJSONBody reads at most maxBytes and decodes a JSON object. Errors are
// generic on purpose: decoder internals and mesh errors must not leak.
func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst interface{}, maxBytes int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return false
	}
	return true
}

// decodeJSONBodyNoFail is the capped variant for fire-and-forget decodes
// where defaults already apply (auth challenge filler, faucet amount).
// Oversized bodies truncate (decode fails, defaults stand); the server
// closes rather than reuses a connection with an undrained body.
func decodeJSONBodyNoFail(r *http.Request, dst interface{}) {
	_ = json.NewDecoder(io.LimitReader(r.Body, maxJSONBodyBytes)).Decode(dst)
}

// securityHeadersMiddleware applies the fleet baseline to every response.
// No X-Frame-Options: it would blank the :3000 studio iframe embed.
func securityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "frame-ancestors 'self' http://127.0.0.1:* http://localhost:*")
		next.ServeHTTP(w, r)
	})
}

// originGateMiddleware blocks cross-origin writes (CSRF). Reads stay
// available; browsers simply get no ACAO echo for them.
func originGateMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			if origin := r.Header.Get("Origin"); origin != "" && !isLoopbackOrigin(origin) {
				http.Error(w, `{"ok":false,"error":"Cross-origin request blocked."}`, http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// Server provides the embedded mobile-friendly ZothNet dashboard & App runtime
type Server struct {
	node       *mesh.Node
	appManager *apps.Manager
	circuitMgr *onion.CircuitManager
	socks5     *onion.SOCKS5Proxy
	listenAddr string
	limiter    *IPRateLimiter
	httpServer *http.Server
}

// NewServer creates a new web dashboard server
func NewServer(node *mesh.Node, listenAddr string) *Server {
	if listenAddr == "" {
		listenAddr = "127.0.0.1:9900"
	}
	var appMgr *apps.Manager
	localNodeID := "zoth:local-sovereign-node"
	localAlias := "sovereign-node"
	guardStatePath := ""
	if node != nil && node.ID != nil {
		localNodeID = node.ID.NodeID()
		localAlias = node.ID.GetAlias()
		if node.ID.FilePath != "" {
			guardStatePath = filepath.Join(filepath.Dir(node.ID.FilePath), "pinned_guard.json")
		}
		var err error
		appMgr, err = apps.NewManager(node.ID, "")
		if err != nil {
			fmt.Printf("[ZothNet Apps] Warning: could not init apps manager: %v\n", err)
		}
	}

	var peerProvider func() []onion.PeerCandidate
	if node != nil {
		peerProvider = func() []onion.PeerCandidate {
			peers := node.GetPeers()
			out := make([]onion.PeerCandidate, 0, len(peers))
			for _, p := range peers {
				out = append(out, onion.PeerCandidate{
					NodeID:    p.NodeID,
					Alias:     p.Alias,
					Endpoint:  p.Endpoint,
					LatencyMs: p.LatencyMs,
					Score:     p.Score,
				})
			}
			return out
		}
	}

	circuitMgr := onion.NewCircuitManager(onion.CircuitManagerOptions{
		LocalNodeID:    localNodeID,
		LocalAlias:     localAlias,
		GuardStatePath: guardStatePath,
		PeerProvider:   peerProvider,
		StartChaffLoop: true,
	})

	return &Server{
		node:       node,
		appManager: appMgr,
		circuitMgr: circuitMgr,
		listenAddr: listenAddr,
		limiter:    NewIPRateLimiter(60.0, 120.0), // 60 req/s with 120 burst
	}
}

// CircuitManager returns the server's active Sphinx multi-circuit engine.
func (s *Server) CircuitManager() *onion.CircuitManager {
	return s.circuitMgr
}

// AttachSOCKS5 links a running local SOCKS5 onion proxy into circuit telemetry.
func (s *Server) AttachSOCKS5(proxy *onion.SOCKS5Proxy) {
	s.socks5 = proxy
	if s.circuitMgr != nil && proxy != nil {
		s.circuitMgr.SetSOCKS5Provider(proxy.Stats)
	}
}

// Handler builds the full security-wrapped HTTP handler for both live serving and tests.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/peers", s.handlePeers)
	mux.HandleFunc("/api/send", s.handleSend)
	mux.HandleFunc("/api/broadcast", s.handleBroadcast)
	mux.HandleFunc("/api/connect", s.handleConnect)
	mux.HandleFunc("/api/events", s.handleEvents)

	// App Management Endpoints
	mux.HandleFunc("/api/apps", s.handleListApps)
	mux.HandleFunc("/api/apps/save", s.handleSaveApp)
	mux.HandleFunc("/api/apps/delete", s.handleDeleteApp)
	mux.HandleFunc("/api/search", s.handleSearch)
	mux.HandleFunc("/api/topics", s.handleTopics)
	mux.HandleFunc("/api/dht", s.handleDHT)
	mux.HandleFunc("/api/names", s.handleNames)
	mux.HandleFunc("/api/resolve", s.handleResolve)
	mux.HandleFunc("/api/blocks/put", s.handleBlockPut)
	mux.HandleFunc("/api/blocks/get", s.handleBlockGet)
	mux.HandleFunc("/api/blocks/manifest", s.handleBlockManifest)
	mux.HandleFunc("/api/blocks/stats", s.handleBlockStats)
	mux.HandleFunc("/api/blocks/publish", s.handleBlockPublish)
	mux.HandleFunc("/api/blocks/swarm/fetch", s.handleBlockSwarmFetch)

	// Sphinx Multi-Circuit, Stream Isolation, Identity Rotation & Chaff API
	mux.HandleFunc("/api/circuit", s.handleCircuit)
	mux.HandleFunc("/api/circuits", s.handleCircuits)
	mux.HandleFunc("/api/circuits/new-identity", s.handleCircuitsNewIdentity)
	mux.HandleFunc("/api/circuits/config", s.handleCircuitsConfig)
	mux.HandleFunc("/api/circuits/isolate", s.handleCircuitsIsolate)

	if s.appManager != nil {
		mux.HandleFunc("/apps/", s.handleApps)
	}

	// Device Cryptographic Authentication (Sign-In with ZothNet)
	mux.HandleFunc("/api/auth/challenge", s.handleAuthChallenge)
	mux.HandleFunc("/api/auth/sign", s.handleAuthSign)
	mux.HandleFunc("/api/auth/verify", s.handleAuthVerify)

	// Sovereign OpSec & Stealth Identity Controls
	mux.HandleFunc("/api/identity/rotate", s.handleIdentityRotate)
	mux.HandleFunc("/api/identity/set-alias", s.handleIdentitySetAlias)
	mux.HandleFunc("/api/peer/pair", s.handlePeerPair)

	// Vaelor L1 Feeless Account-Lattice DAG Endpoints
	mux.HandleFunc("/api/ledger/account", s.handleLedgerAccount)
	mux.HandleFunc("/api/ledger/faucet", s.handleLedgerFaucet)
	mux.HandleFunc("/api/ledger/send", s.handleLedgerSend)
	mux.HandleFunc("/api/ledger/history", s.handleLedgerHistory)
	mux.HandleFunc("/api/ledger/dag", s.handleLedgerDAG)

	return corsMiddleware(RateLimitMiddleware(s.limiter,
		securityHeadersMiddleware(originGateMiddleware(mux))))
}

// Start launches the embedded HTTP server
func (s *Server) Start() error {
	s.httpServer = &http.Server{
		Addr:              s.listenAddr,
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fmt.Printf("[ZothNet Web] Server error: %v\n", err)
		}
	}()

	return nil
}

// Stop terminates the web server and background circuit chaff shaper
func (s *Server) Stop() error {
	if s.socks5 != nil {
		_ = s.socks5.Stop()
	}
	if s.circuitMgr != nil {
		s.circuitMgr.Close()
	}
	if s.httpServer != nil {
		return s.httpServer.Close()
	}
	return nil
}

// handleApps serves sandboxed ZothApps with dynamic Security Shield CSP enforcement.
func (s *Server) handleApps(w http.ResponseWriter, r *http.Request) {
	shield := onion.ShieldStandard
	if s.circuitMgr != nil {
		shield = s.circuitMgr.Config().SecurityShield
	}
	switch shield {
	case onion.ShieldSafest:
		w.Header().Set("Content-Security-Policy",
			"default-src 'self' 'unsafe-inline' data:; script-src 'none'; object-src 'none'; media-src 'none'; frame-ancestors 'self' http://127.0.0.1:* http://localhost:*")
	case onion.ShieldSafer:
		w.Header().Set("Content-Security-Policy",
			"default-src 'self' 'unsafe-inline' data: blob:; script-src 'self' 'unsafe-inline'; object-src 'none'; frame-ancestors 'self' http://127.0.0.1:* http://localhost:*")
	default:
		w.Header().Set("Content-Security-Policy",
			"default-src 'self' 'unsafe-inline' 'unsafe-eval' data: blob:; frame-ancestors 'self' http://127.0.0.1:* http://localhost:*")
	}
	w.Header().Set("X-ZothNet-Security-Shield", string(shield))
	s.appManager.ServeHTTP(w, r)
}

func (s *Server) handlePeers(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if s.node == nil {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"peer_count": 0,
			"peers":      []mesh.PeerInfo{},
		})
		return
	}
	peers := s.node.GetPeers()
	if peers == nil {
		peers = []mesh.PeerInfo{}
	}
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"peer_count": len(peers),
		"peers":      peers,
	})
}

func (s *Server) handleListApps(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if s.appManager == nil {
		_ = json.NewEncoder(w).Encode([]apps.AppManifest{})
		return
	}
	list, err := s.appManager.List()
	if err != nil {
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}
	_ = json.NewEncoder(w).Encode(list)
}

func (s *Server) handleSaveApp(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Slug        string `json:"slug"`
		Name        string `json:"name"`
		Description string `json:"description"`
		HTMLContent string `json:"html_content"`
		HTML        string `json:"html"`
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 5<<20))
	if err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	if req.HTMLContent == "" && req.HTML != "" {
		req.HTMLContent = req.HTML
	}

	if s.appManager == nil {
		http.Error(w, "App manager unavailable", http.StatusInternalServerError)
		return
	}

	manifest, err := s.appManager.SaveApp(req.Slug, req.Name, req.Description, req.HTMLContent)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status":   "published",
		"manifest": manifest,
	})
}

func (s *Server) handleDeleteApp(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Slug string `json:"slug"`
	}
	if !decodeJSONBody(w, r, &req, maxJSONBodyBytes) {
		return
	}
	if s.appManager != nil {
		_ = s.appManager.DeleteApp(req.Slug)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "deleted"})
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	query := r.URL.Query().Get("q")
	start := time.Now()

	var results []apps.SearchResult
	if s.appManager != nil {
		var err error
		results, err = s.appManager.Search(query)
		if err != nil {
			http.Error(w, "Internal error", http.StatusInternalServerError)
			return
		}
	}

	// Check if active peers match query
	qLower := strings.ToLower(strings.TrimSpace(query))
	if qLower != "" && s.node != nil {
		for _, p := range s.node.GetPeers() {
			if strings.Contains(strings.ToLower(p.Alias), qLower) || strings.Contains(strings.ToLower(p.NodeID), qLower) {
				results = append(results, apps.SearchResult{
					Type:       "node",
					Title:      p.Alias + " (Relay Node)",
					Slug:       p.NodeID,
					URL:        "zoth://radar",
					Snippet:    fmt.Sprintf("Direct mesh peer at %s • Public key: %s", p.Endpoint, p.NodeID),
					Author:     p.Alias,
					Icon:       "📡",
					MatchScore: 80,
				})
			}
		}
	}

	// Check decentralized .zoth Sovereign Names
	if s.node != nil && s.node.Names() != nil {
		for _, rec := range s.node.Names().List() {
			if qLower == "" || strings.Contains(strings.ToLower(rec.Domain), qLower) || strings.Contains(strings.ToLower(rec.TargetRoute), qLower) {
				ownerSnippet := "Genesis Anchor"
				if len(rec.OwnerPub) >= 12 {
					ownerSnippet = "Owner: " + rec.OwnerPub[:12] + ".."
				}
				results = append(results, apps.SearchResult{
					Type:       "domain",
					Title:      rec.Domain,
					Slug:       rec.Domain,
					URL:        rec.Domain,
					Snippet:    fmt.Sprintf("Sovereign .zoth Domain → Resolves to %s • %s", rec.TargetRoute, ownerSnippet),
					Author:     "ZNS Registry",
					Icon:       "🌐",
					MatchScore: 90,
				})
			}
		}
	}

	// Check CAS Merkle Swarm Files & Manifests
	if s.node != nil && s.node.Storage() != nil {
		for _, mf := range s.node.Storage().ListManifests() {
			if qLower == "" || strings.Contains(strings.ToLower(mf.FileName), qLower) || strings.Contains(strings.ToLower(mf.RootCID), qLower) || strings.Contains(strings.ToLower(mf.MimeType), qLower) {
				results = append(results, apps.SearchResult{
					Type:       "file",
					Title:      mf.FileName,
					Slug:       mf.RootCID,
					URL:        "zoth://zoth-drive?cid=" + mf.RootCID,
					Snippet:    fmt.Sprintf("CAS Swarm Merkle Root %s • %d block(s) • %d bytes • %s", mf.RootCID, mf.TotalBlocks, mf.FileSize, mf.MimeType),
					Author:     "CAS Swarm",
					Icon:       "📦",
					MatchScore: 85,
				})
			}
		}
	}

	tookMs := time.Since(start).Milliseconds()
	resp := map[string]interface{}{
		"query":   query,
		"results": results,
		"count":   len(results),
		"took_ms": tookMs,
	}

	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) handleAuthChallenge(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		AppSlug string `json:"app_slug"`
		Domain  string `json:"domain"`
	}
	decodeJSONBodyNoFail(r, &req)
	if req.AppSlug == "" {
		req.AppSlug = "generic-app"
	}

	challenge, err := auth.GenerateChallenge(req.AppSlug, req.Domain)
	if err != nil {
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(challenge)
}

func (s *Server) handleAuthSign(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var c auth.Challenge
	if !decodeJSONBody(w, r, &c, maxJSONBodyBytes) {
		return
	}

	signature, err := auth.SignChallenge(s.node.ID, &c)
	if err != nil {
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"device_pub": s.node.ID.SignPubHex,
		"node_id":    s.node.ID.NodeID(),
		"alias":      s.node.ID.Alias,
		"signature":  signature,
		"challenge":  c,
	})
}

func (s *Server) handleAuthVerify(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		DevicePub string         `json:"device_pub"`
		Challenge auth.Challenge `json:"challenge"`
		Signature string         `json:"signature"`
	}
	if !decodeJSONBody(w, r, &req, maxJSONBodyBytes) {
		return
	}

	valid, err := auth.VerifyChallenge(req.DevicePub, &req.Challenge, req.Signature)
	if err != nil || !valid {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"valid": false, "error": "signature verification failed"})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"valid":      true,
		"device_pub": req.DevicePub,
		"status":     "authenticated",
	})
}

func (s *Server) handleIdentityRotate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	newAlias, err := s.node.RotateAlias()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Internal error"})
		return
	}

	if s.circuitMgr != nil && s.node != nil && s.node.ID != nil {
		s.circuitMgr.UpdateLocalIdentity(s.node.ID.NodeID(), newAlias)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status":    "rotated",
		"new_alias": newAlias,
		"message":   "Stealth pseudonym randomized and broadcast to peers",
	})
}

func (s *Server) handleIdentitySetAlias(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Alias string `json:"alias"`
	}
	if !decodeJSONBody(w, r, &req, maxJSONBodyBytes) {
		return
	}

	trimmed := strings.TrimSpace(req.Alias)
	if trimmed == "" {
		http.Error(w, "Alias cannot be empty", http.StatusBadRequest)
		return
	}

	if identity.IsHardwareLeakingAlias(trimmed) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{
			"error": "Hardware fingerprint detected in alias. Use a sovereign pseudonym to preserve Sphinx mixnet anonymity.",
		})
		return
	}

	if err := s.node.SetAlias(trimmed); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Internal error"})
		return
	}

	if s.circuitMgr != nil && s.node != nil && s.node.ID != nil {
		s.circuitMgr.UpdateLocalIdentity(s.node.ID.NodeID(), s.node.ID.Alias)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status":  "updated",
		"alias":   s.node.ID.Alias,
		"message": "Sovereign alias updated and broadcast to peers",
	})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if s.node == nil || s.node.ID == nil {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"status":     "degraded",
			"peer_count": 0,
			"peers":      []mesh.PeerInfo{},
		})
		return
	}
	peers := s.node.GetPeers()
	alias := s.node.ID.GetAlias()
	status := map[string]interface{}{
		"node_id":         s.node.ID.NodeID(),
		"short_id":        s.node.ID.ShortID(),
		"alias":           alias,
		"sign_pub_hex":    s.node.ID.SignPubHex,
		"box_pub_hex":     s.node.ID.BoxPubHex,
		"listen_udp":      s.node.ListenUDP,
		"public_endpoint": s.node.GetPublicEndpoint(),
		"pair_uri":        s.node.PairURI(),
		"peer_count":      len(peers),
		"peers":           peers,
		"topics":          s.node.GetSubscribedTopics(),
		"stats":           s.node.GetStats(),
		"opsec": map[string]interface{}{
			"hardware_cloaked": true,
			"stealth_alias":    alias,
			"mixnet_routing":   "Sphinx 1280B Fixed-MTU",
			"zero_metadata":    true,
		},
	}
	_ = json.NewEncoder(w).Encode(status)
}

func (s *Server) handleSend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		DestID  string `json:"dest_id"`
		To      string `json:"to"`
		Message string `json:"message"`
		Payload string `json:"payload"`
	}
	if !decodeJSONBody(w, r, &req, maxJSONBodyBytes) {
		return
	}
	if req.DestID == "" {
		req.DestID = req.To
	}
	if req.Message == "" {
		req.Message = req.Payload
	}

	if strings.TrimSpace(req.Message) == "" {
		http.Error(w, "Message cannot be empty", http.StatusBadRequest)
		return
	}
	if s.node == nil {
		http.Error(w, "Node unavailable", http.StatusServiceUnavailable)
		return
	}

	var err error
	if strings.HasPrefix(req.DestID, "#") {
		topic := strings.TrimPrefix(req.DestID, "#")
		err = s.node.PublishTopic(topic, []byte(req.Message))
	} else {
		err = s.node.SendMessage(req.DestID, req.Message)
	}

	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "Internal error"})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "message": "Dispatched over ZothNet mesh"})
}

func (s *Server) handleTopics(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method == http.MethodGet {
		topics := s.node.GetSubscribedTopics()
		if len(topics) == 0 {
			topics = []string{"general", "dev", "trade"}
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"topics": topics,
		})
		return
	}

	if r.Method == http.MethodPost {
		var req struct {
			Topic   string `json:"topic"`
			Message string `json:"message"`
		}
		if !decodeJSONBody(w, r, &req, maxJSONBodyBytes) {
		return
	}
		topic := strings.TrimPrefix(strings.TrimSpace(req.Topic), "#")
		if topic == "" {
			http.Error(w, "Topic cannot be empty", http.StatusBadRequest)
			return
		}
		if strings.TrimSpace(req.Message) == "" {
			http.Error(w, "Message cannot be empty", http.StatusBadRequest)
			return
		}

		if err := s.node.PublishTopic(topic, []byte(req.Message)); err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": "Internal error"})
			return
		}

		_ = json.NewEncoder(w).Encode(map[string]string{
			"status":  "published",
			"topic":   "#" + topic,
			"message": req.Message,
		})
		return
	}

	http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
}

func (s *Server) handleBroadcast(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Message string `json:"message"`
	}
	if !decodeJSONBody(w, r, &req, maxJSONBodyBytes) {
		return
	}

	sent := s.node.Broadcast(req.Message)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status":        "ok",
		"peers_reached": sent,
	})
}

func (s *Server) handleConnect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Endpoint string `json:"endpoint"`
	}
	if !decodeJSONBody(w, r, &req, maxJSONBodyBytes) {
		return
	}

	err := s.node.ConnectManual(req.Endpoint)
	if err != nil {
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "probe_sent"})
}

func (s *Server) handleDHT(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if s.node == nil {
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"error": "node unavailable"})
		return
	}

	var contacts []discovery.Contact
	var bucketStats map[int]int
	totalSize := 0

	dht := s.node.DHT()
	if dht != nil && dht.Table != nil {
		contacts = dht.Table.AllContacts()
		bucketStats = dht.Table.BucketStats()
		totalSize = dht.Table.Size()
	}

	var mailboxStats interface{}
	mb := s.node.Mailbox()
	if mb != nil {
		mailboxStats = mb.GetStats()
	}

	var casStats interface{}
	if s.node.Storage() != nil {
		casStats = s.node.Storage().Stats()
	}

	resp := map[string]interface{}{
		"node_id":       s.node.ID.NodeID(),
		"short_id":      s.node.ID.ShortID(),
		"alias":         s.node.ID.GetAlias(),
		"listen_udp":    s.node.ListenUDP,
		"total_nodes":   totalSize,
		"contacts":      contacts,
		"bucket_stats":  bucketStats,
		"mailbox_stats": mailboxStats,
		"cas_stats":     casStats,
		"topics":        s.node.GetSubscribedTopics(),
		"stats":         s.node.GetStats(),
	}
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) handleCircuit(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if s.circuitMgr != nil {
		snap := s.circuitMgr.Snapshot()
		var hops []onion.CircuitHop
		if snap.PrimaryCircuit != nil {
			hops = snap.PrimaryCircuit.Hops
		}
		resp := map[string]interface{}{
			"local_node_id":   snap.LocalNodeID,
			"local_alias":     snap.LocalAlias,
			"hops":            hops,
			"wire_frame_size": snap.WireFrameSize,
			"cipher":          snap.Cipher,
			"config":          snap.Config,
			"pinned_guard":    snap.PinnedGuard,
			"chaff":           snap.Chaff,
			"socks5":          snap.SOCKS5,
			"timestamp":       snap.Timestamp,
		}
		_ = json.NewEncoder(w).Encode(resp)
		return
	}

	var hops []map[string]interface{}
	var localNodeID string
	var localAlias string

	if s.node != nil {
		localNodeID = s.node.ID.NodeID()
		localAlias = s.node.ID.Alias
		peers := s.node.GetPeers()
		sort.Slice(peers, func(i, j int) bool {
			return peers[i].Score > peers[j].Score
		})
		roles := []string{"Guard Relay", "Mixnet Hop 2", "Exit / Dest Hop 3"}
		for i := 0; i < len(peers) && i < 3; i++ {
			p := peers[i]
			hops = append(hops, map[string]interface{}{
				"role":       roles[i],
				"alias":      p.Alias,
				"node_id":    p.NodeID,
				"endpoint":   p.Endpoint,
				"latency_ms": p.LatencyMs,
				"score":      p.Score,
				"active":     true,
			})
		}
	}

	resp := map[string]interface{}{
		"local_node_id":   localNodeID,
		"local_alias":     localAlias,
		"hops":            hops,
		"wire_frame_size": onion.PacketSize,
		"cipher":          "ChaCha20-Poly1305 + X25519 DH",
		"timestamp":       time.Now().Unix(),
	}
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) handleCircuits(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if s.circuitMgr == nil {
		http.Error(w, `{"error":"circuit manager unavailable"}`, http.StatusServiceUnavailable)
		return
	}
	_ = json.NewEncoder(w).Encode(s.circuitMgr.Snapshot())
}

func (s *Server) handleCircuitsNewIdentity(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if s.circuitMgr == nil {
		http.Error(w, `{"error":"circuit manager unavailable"}`, http.StatusServiceUnavailable)
		return
	}
	res := s.circuitMgr.RotateIdentity()
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status":                "rotated",
		"scrubbed_sessions":     res.ScrubbedSessions,
		"identity_epoch":        res.IdentityEpoch,
		"ephemeral_session_pub": res.EphemeralSessionPub,
		"guard_preserved":       res.GuardPreserved,
		"guard_fingerprint":     res.GuardFingerprint,
		"primary_circuit":       res.PrimaryCircuit,
		"snapshot":              res.Snapshot,
	})
}

func (s *Server) handleCircuitsConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.circuitMgr == nil {
		http.Error(w, `{"error":"circuit manager unavailable"}`, http.StatusServiceUnavailable)
		return
	}
	var req onion.UpdateConfigRequest
	if !decodeJSONBody(w, r, &req, maxJSONBodyBytes) {
		return
	}
	snap, err := s.circuitMgr.UpdateConfig(req)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status":   "updated",
		"config":   snap.Config,
		"snapshot": snap,
	})
}

func (s *Server) handleCircuitsIsolate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.circuitMgr == nil {
		http.Error(w, `{"error":"circuit manager unavailable"}`, http.StatusServiceUnavailable)
		return
	}
	var req struct {
		Domain string `json:"domain"`
		Host   string `json:"host"`
	}
	if !decodeJSONBody(w, r, &req, maxJSONBodyBytes) {
		return
	}
	target := strings.TrimSpace(req.Domain)
	if target == "" {
		target = strings.TrimSpace(req.Host)
	}
	ckt, reused, err := s.circuitMgr.IsolateDomain(target)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status":   "isolated",
		"domain":   ckt.Domain,
		"reused":   reused,
		"circuit":  ckt,
		"snapshot": s.circuitMgr.Snapshot(),
	})
}

func (s *Server) handleNames(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	namesReg := s.node.Names()
	if namesReg == nil {
		http.Error(w, `{"error":"names registry not initialized"}`, http.StatusInternalServerError)
		return
	}

	if r.Method == http.MethodGet {
		list := namesReg.List()
		_ = json.NewEncoder(w).Encode(list)
		return
	}

	if r.Method == http.MethodPost {
		var req struct {
			Domain      string `json:"domain"`
			TargetRoute string `json:"target_route"`
		}
		if !decodeJSONBody(w, r, &req, maxJSONBodyBytes) {
			return
		}

		rec, err := s.node.RegisterDomain(req.Domain, req.TargetRoute)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}

		_ = json.NewEncoder(w).Encode(rec)
		return
	}

	http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
}

func (s *Server) handleResolve(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	namesReg := s.node.Names()
	if namesReg == nil {
		http.Error(w, `{"error":"names registry not initialized"}`, http.StatusInternalServerError)
		return
	}

	query := r.URL.Query().Get("name")
	if query == "" {
		query = r.URL.Query().Get("domain")
	}
	if query == "" {
		query = r.URL.Query().Get("q")
	}
	if query == "" {
		http.Error(w, `{"error":"name query parameter required"}`, http.StatusBadRequest)
		return
	}

	rec, err := namesReg.Resolve(query)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	_ = json.NewEncoder(w).Encode(rec)
}

func (s *Server) handleBlockPut(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, storage.MaxBlockSize+100))
	if err != nil {
		http.Error(w, `{"error":"failed to read request body"}`, http.StatusBadRequest)
		return
	}

	var rawBytes []byte
	if strings.HasPrefix(strings.TrimSpace(string(body)), "{") {
		var req struct {
			Data   string `json:"data"` // base64
			Hex    string `json:"hex"`
			String string `json:"string"`
		}
		if err := json.Unmarshal(body, &req); err == nil {
			if req.Data != "" {
				rawBytes, _ = base64.StdEncoding.DecodeString(req.Data)
			} else if req.Hex != "" {
				rawBytes, _ = hex.DecodeString(req.Hex)
			} else if req.String != "" {
				rawBytes = []byte(req.String)
			}
		}
	}
	if len(rawBytes) == 0 {
		rawBytes = body
	}

	blk, err := s.node.StoreBlock(rawBytes)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	_ = json.NewEncoder(w).Encode(blk)
}

func (s *Server) handleBlockGet(w http.ResponseWriter, r *http.Request) {
	bs := s.node.Storage()
	if bs == nil {
		http.Error(w, "storage not initialized", http.StatusInternalServerError)
		return
	}

	cid := r.URL.Query().Get("cid")
	if cid == "" {
		http.Error(w, "missing cid query param", http.StatusBadRequest)
		return
	}

	data, blk, err := bs.GetBlock(cid)
	if err != nil && s.node != nil {
		remoteData, fetchErr := s.node.FetchBlock(cid, 2*time.Second)
		if fetchErr == nil {
			data = remoteData
			blk = &storage.Block{
				CID:       cid,
				Size:      len(data),
				CreatedAt: time.Now(),
			}
			err = nil
		}
	}
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("X-Block-CID", blk.CID)
	w.Header().Set("X-Content-Length", strconv.Itoa(blk.Size))
	_, _ = w.Write(data)
}

func (s *Server) handleBlockManifest(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	bs := s.node.Storage()
	if bs == nil {
		http.Error(w, `{"error":"storage not initialized"}`, http.StatusInternalServerError)
		return
	}

	if r.Method == http.MethodGet {
		root := r.URL.Query().Get("root")
		if root == "" {
			list := bs.ListManifests()
			_ = json.NewEncoder(w).Encode(list)
			return
		}
		mf, err := bs.GetManifest(root)
		if err != nil {
			w.WriteHeader(http.StatusNotFound)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(mf)
		return
	}

	if r.Method == http.MethodPost {
		var mf storage.FileManifest
		if !decodeJSONBody(w, r, &mf, maxJSONBodyBytes) {
			return
		}

		saved, err := bs.PutManifest(mf)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
			return
		}
		_ = json.NewEncoder(w).Encode(saved)
		return
	}

	http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
}

func (s *Server) handleBlockStats(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	bs := s.node.Storage()
	if bs == nil {
		http.Error(w, `{"error":"storage not initialized"}`, http.StatusInternalServerError)
		return
	}
	_ = json.NewEncoder(w).Encode(bs.Stats())
}

func (s *Server) handleBlockPublish(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	bs := s.node.Storage()
	if bs == nil {
		http.Error(w, `{"error":"storage not initialized"}`, http.StatusInternalServerError)
		return
	}

	fileName := r.URL.Query().Get("name")
	if fileName == "" {
		fileName = "file_" + strconv.FormatInt(time.Now().Unix(), 16) + ".bin"
	}
	mimeType := r.URL.Query().Get("mime")
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 50*1024*1024)) // 50MB max upload
	if err != nil {
		http.Error(w, `{"error":"failed to read upload payload"}`, http.StatusBadRequest)
		return
	}

	mf, err := bs.StoreAndPublishFile(body, fileName, mimeType)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "failed to store file in CAS"})
		return
	}

	_ = json.NewEncoder(w).Encode(mf)
}

func sanitizeDispositionFilename(name string) string {
	clean := filepath.Base(strings.TrimSpace(name))
	var b strings.Builder
	for _, r := range clean {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "._")
	if out == "" {
		return "download.bin"
	}
	return out
}

func (s *Server) handleBlockSwarmFetch(w http.ResponseWriter, r *http.Request) {
	if s.node == nil || s.node.Storage() == nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "storage not initialized"})
		return
	}
	bs := s.node.Storage()

	rootCID := r.URL.Query().Get("root")
	if rootCID == "" {
		rootCID = r.URL.Query().Get("cid")
	}
	if rootCID == "" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "missing root query parameter"})
		return
	}

	manifest, err := bs.GetManifest(rootCID)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "manifest not found"})
		return
	}

	fileBytes, err := s.node.FetchManifestSwarm(r.Context(), manifest, nil)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusGatewayTimeout)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": "swarm fetch timed out"})
		return
	}

	contentType := manifest.MimeType
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, sanitizeDispositionFilename(manifest.FileName)))
	w.Header().Set("X-Root-CID", manifest.RootCID)
	w.Header().Set("X-Total-Blocks", strconv.Itoa(manifest.TotalBlocks))
	w.Header().Set("Content-Length", strconv.FormatInt(manifest.FileSize, 10))
	_, _ = w.Write(fileBytes)
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	if s.node == nil {
		http.Error(w, "Node unavailable", http.StatusServiceUnavailable)
		return
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	if origin := r.Header.Get("Origin"); isLoopbackOrigin(origin) {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Vary", "Origin")
	}

	msgChan := s.node.Subscribe()
	defer s.node.Unsubscribe(msgChan)
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case msg := <-msgChan:
			data, _ := json.Marshal(msg)
			fmt.Fprintf(w, "event: message\ndata: %s\n\n", data)
			flusher.Flush()
		case <-ticker.C:
			fmt.Fprintf(w, ": heartbeat\n\n")
			flusher.Flush()
		}
	}
}

func (s *Server) handlePeerPair(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if s.node == nil {
		http.Error(w, "Node unavailable", http.StatusServiceUnavailable)
		return
	}

	pairURI := s.node.PairURI()
	resp := map[string]interface{}{
		"pair_uri":        pairURI,
		"alias":           s.node.ID.GetAlias(),
		"node_id":         s.node.ID.NodeID(),
		"short_id":        s.node.ID.ShortID(),
		"box_pub_hex":     s.node.ID.BoxPubHex,
		"sign_pub_hex":    s.node.ID.SignPubHex,
		"public_endpoint": s.node.GetPublicEndpoint(),
		"listen_udp":      s.node.ListenUDP,
	}
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) handleLedgerAccount(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if s.node == nil || s.node.Ledger() == nil {
		http.Error(w, "Ledger unavailable", http.StatusServiceUnavailable)
		return
	}

	lat := s.node.Ledger()
	resp := map[string]interface{}{
		"account":  lat.Account(),
		"balance":  lat.Balance(),
		"nonce":    lat.Nonce(),
		"frontier": lat.Frontier(),
		"blocks":   len(lat.History()),
	}
	_ = json.NewEncoder(w).Encode(resp)
}

func (s *Server) handleLedgerFaucet(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.node == nil || s.node.Ledger() == nil {
		http.Error(w, "Ledger unavailable", http.StatusServiceUnavailable)
		return
	}

	var req struct {
		Amount float64 `json:"amount"`
	}
	decodeJSONBodyNoFail(r, &req)
	if req.Amount <= 0 {
		req.Amount = 50.00
	}

	blk, err := s.node.FaucetVaelor(req.Amount)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status":  "ok",
		"block":   blk,
		"balance": s.node.Ledger().Balance(),
	})
}

func (s *Server) handleLedgerSend(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if s.node == nil || s.node.Ledger() == nil {
		http.Error(w, "Ledger unavailable", http.StatusServiceUnavailable)
		return
	}

	var req struct {
		Recipient string  `json:"recipient"`
		To        string  `json:"to"`
		Amount    float64 `json:"amount"`
		Memo      string  `json:"memo"`
	}
	if !decodeJSONBody(w, r, &req, maxJSONBodyBytes) {
		return
	}
	if req.Recipient == "" {
		req.Recipient = req.To
	}

	blk, err := s.node.SendVaelor(req.Recipient, req.Amount, req.Memo)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status":  "ok",
		"block":   blk,
		"balance": s.node.Ledger().Balance(),
	})
}

func (s *Server) handleLedgerHistory(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if s.node == nil || s.node.Ledger() == nil {
		http.Error(w, "Ledger unavailable", http.StatusServiceUnavailable)
		return
	}

	history := s.node.Ledger().History()
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"account": s.node.Ledger().Account(),
		"balance": s.node.Ledger().Balance(),
		"blocks":  history,
	})
}

func (s *Server) handleLedgerDAG(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	if s.node == nil || s.node.Ledger() == nil {
		http.Error(w, "Ledger unavailable", http.StatusServiceUnavailable)
		return
	}

	graph, err := s.node.Ledger().DAGGraph()
	if err != nil {
		http.Error(w, "Internal error", http.StatusInternalServerError)
		return
	}

	_ = json.NewEncoder(w).Encode(graph)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(htmlDashboard))
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Loopback-only reflection (never `*`). The origin gate already
		// refused cross-origin writes; this only decides the echo.
		if origin := r.Header.Get("Origin"); isLoopbackOrigin(origin) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}
