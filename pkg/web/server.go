package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/1nc0gn30/zothnet/pkg/mesh"
)

// Server provides the embedded mobile-friendly ZothNet dashboard
type Server struct {
	node       *mesh.Node
	listenAddr string
	httpServer *http.Server
}

// NewServer creates a new web dashboard server
func NewServer(node *mesh.Node, listenAddr string) *Server {
	if listenAddr == "" {
		listenAddr = "0.0.0.0:8090"
	}
	return &Server{
		node:       node,
		listenAddr: listenAddr,
	}
}

// Start launches the embedded HTTP server
func (s *Server) Start() error {
	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	mux.HandleFunc("/api/status", s.handleStatus)
	mux.HandleFunc("/api/send", s.handleSend)
	mux.HandleFunc("/api/broadcast", s.handleBroadcast)
	mux.HandleFunc("/api/connect", s.handleConnect)
	mux.HandleFunc("/api/events", s.handleEvents)

	s.httpServer = &http.Server{
		Addr:    s.listenAddr,
		Handler: mux,
	}

	go func() {
		if err := s.httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fmt.Printf("[ZothNet Web] Server error: %v\n", err)
		}
	}()

	return nil
}

// Stop terminates the web server
func (s *Server) Stop() error {
	if s.httpServer != nil {
		return s.httpServer.Close()
	}
	return nil
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	peers := s.node.GetPeers()
	status := map[string]interface{}{
		"node_id":    s.node.ID.NodeID(),
		"short_id":   s.node.ID.ShortID(),
		"alias":      s.node.ID.Alias,
		"listen_udp": s.node.ListenUDP,
		"peer_count": len(peers),
		"peers":      peers,
		"stats":      s.node.Stats,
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
		Message string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	if strings.TrimSpace(req.Message) == "" {
		http.Error(w, "Message cannot be empty", http.StatusBadRequest)
		return
	}

	err := s.node.SendMessage(req.DestID, req.Message)
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok", "message": "Dispatched over ZothNet mesh"})
}

func (s *Server) handleBroadcast(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Message string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	sent := s.node.Broadcast(req.Message)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"status": "ok",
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
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	err := s.node.ConnectManual(req.Endpoint)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "probe_sent"})
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	msgChan := s.node.Subscribe()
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
			// Heartbeat keep-alive
			fmt.Fprintf(w, ": heartbeat\n\n")
			flusher.Flush()
		}
	}
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(htmlDashboard))
}

const htmlDashboard = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0">
  <title>ZothNet • Sovereign Darknet Mesh</title>
  <style>
    :root {
      --bg: #090a0f;
      --card-bg: rgba(18, 20, 29, 0.75);
      --card-border: rgba(255, 255, 255, 0.08);
      --accent: #10b981;
      --accent-glow: rgba(16, 185, 129, 0.25);
      --gold: #f59e0b;
      --text: #f3f4f6;
      --text-muted: #9ca3af;
      --font-mono: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, "Liberation Mono", "Courier New", monospace;
      --font-sans: system-ui, -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, Oxygen, Ubuntu, Cantarell, sans-serif;
    }
    * { box-sizing: border-box; margin: 0; padding: 0; }
    body {
      background: radial-gradient(circle at 50% 0%, #151928 0%, var(--bg) 75%);
      color: var(--text);
      font-family: var(--font-sans);
      min-height: 100vh;
      display: flex;
      flex-direction: column;
      padding: 1rem;
    }
    header {
      max-width: 1000px;
      margin: 0 auto 1.5rem auto;
      width: 100%;
      display: flex;
      justify-content: space-between;
      align-items: center;
      padding-bottom: 1rem;
      border-bottom: 1px solid var(--card-border);
    }
    .brand {
      display: flex;
      align-items: center;
      gap: 0.75rem;
    }
    .logo-badge {
      background: linear-gradient(135deg, #059669, #10b981);
      color: #000;
      font-weight: 900;
      font-size: 0.9rem;
      padding: 0.35rem 0.65rem;
      border-radius: 6px;
      letter-spacing: 0.05em;
    }
    .title h1 { font-size: 1.25rem; font-weight: 700; letter-spacing: -0.02em; }
    .title p { font-size: 0.75rem; color: var(--text-muted); }
    .status-badge {
      display: inline-flex;
      align-items: center;
      gap: 0.4rem;
      padding: 0.35rem 0.75rem;
      border-radius: 9999px;
      font-size: 0.75rem;
      font-family: var(--font-mono);
      background: rgba(16, 185, 129, 0.12);
      color: var(--accent);
      border: 1px solid rgba(16, 185, 129, 0.3);
    }
    .pulse-dot {
      width: 8px;
      height: 8px;
      background: var(--accent);
      border-radius: 50%;
      box-shadow: 0 0 10px var(--accent);
      animation: pulse 2s infinite;
    }
    @keyframes pulse {
      0% { transform: scale(0.95); opacity: 0.8; }
      50% { transform: scale(1.2); opacity: 1; }
      100% { transform: scale(0.95); opacity: 0.8; }
    }
    main {
      max-width: 1000px;
      margin: 0 auto;
      width: 100%;
      display: grid;
      grid-template-columns: 1fr;
      gap: 1.25rem;
      flex: 1;
    }
    @media (min-width: 768px) {
      main { grid-template-columns: 340px 1fr; }
    }
    .card {
      background: var(--card-bg);
      border: 1px solid var(--card-border);
      border-radius: 12px;
      padding: 1.25rem;
      backdrop-filter: blur(16px);
      display: flex;
      flex-direction: column;
      gap: 1rem;
    }
    .card-title {
      font-size: 0.85rem;
      text-transform: uppercase;
      letter-spacing: 0.08em;
      color: var(--text-muted);
      font-weight: 700;
      display: flex;
      justify-content: space-between;
      align-items: center;
    }
    .id-box {
      background: #000;
      border: 1px solid rgba(255, 255, 255, 0.1);
      border-radius: 8px;
      padding: 0.75rem;
      font-family: var(--font-mono);
      font-size: 0.75rem;
      word-break: break-all;
      color: #34d399;
      cursor: pointer;
      position: relative;
    }
    .id-box:hover { border-color: var(--accent); }
    .peers-list {
      display: flex;
      flex-direction: column;
      gap: 0.5rem;
      max-height: 250px;
      overflow-y: auto;
    }
    .peer-card {
      background: rgba(255, 255, 255, 0.03);
      border: 1px solid rgba(255, 255, 255, 0.05);
      border-radius: 8px;
      padding: 0.65rem 0.75rem;
      display: flex;
      justify-content: space-between;
      align-items: center;
      font-size: 0.8rem;
    }
    .peer-info { display: flex; flex-direction: column; gap: 0.2rem; }
    .peer-alias { font-weight: 600; color: #fff; }
    .peer-ep { font-family: var(--font-mono); font-size: 0.7rem; color: var(--text-muted); }
    .chat-container {
      display: flex;
      flex-direction: column;
      height: 480px;
    }
    .chat-messages {
      flex: 1;
      overflow-y: auto;
      display: flex;
      flex-direction: column;
      gap: 0.75rem;
      padding-right: 0.5rem;
      margin-bottom: 1rem;
    }
    .chat-bubble {
      padding: 0.75rem 1rem;
      border-radius: 10px;
      font-size: 0.85rem;
      max-width: 85%;
      word-break: break-word;
      line-height: 1.4;
    }
    .bubble-in {
      background: rgba(255, 255, 255, 0.06);
      border: 1px solid rgba(255, 255, 255, 0.08);
      align-self: flex-start;
    }
    .bubble-out {
      background: rgba(16, 185, 129, 0.15);
      border: 1px solid rgba(16, 185, 129, 0.3);
      color: #6ee7b7;
      align-self: flex-end;
    }
    .bubble-onion {
      background: rgba(245, 158, 11, 0.12);
      border: 1px solid rgba(245, 158, 11, 0.3);
      color: #fde68a;
      align-self: flex-start;
    }
    .bubble-meta {
      font-size: 0.65rem;
      opacity: 0.7;
      margin-top: 0.35rem;
      font-family: var(--font-mono);
      display: flex;
      gap: 0.5rem;
    }
    .chat-input-bar {
      display: flex;
      gap: 0.5rem;
    }
    input, select, button {
      background: #141724;
      border: 1px solid var(--card-border);
      color: #fff;
      padding: 0.65rem 0.85rem;
      border-radius: 8px;
      font-family: inherit;
      font-size: 0.85rem;
      outline: none;
    }
    input:focus, select:focus {
      border-color: var(--accent);
      box-shadow: 0 0 0 2px var(--accent-glow);
    }
    button {
      background: #10b981;
      color: #000;
      font-weight: 700;
      cursor: pointer;
      border: none;
      transition: all 0.15s ease;
      white-space: nowrap;
    }
    button:hover { background: #059669; }
    .stats-grid {
      display: grid;
      grid-template-columns: 1fr 1fr;
      gap: 0.5rem;
    }
    .stat-item {
      background: rgba(255, 255, 255, 0.02);
      padding: 0.5rem;
      border-radius: 6px;
      font-size: 0.7rem;
      color: var(--text-muted);
    }
    .stat-val { font-size: 1.1rem; font-weight: 700; color: #fff; margin-top: 0.2rem; font-family: var(--font-mono); }
    footer {
      max-width: 1000px;
      margin: 1.5rem auto 0 auto;
      width: 100%;
      text-align: center;
      font-size: 0.75rem;
      color: var(--text-muted);
      display: flex;
      flex-direction: column;
      gap: 0.5rem;
      align-items: center;
    }
    footer a { color: var(--accent); text-decoration: none; }
    footer a:hover { text-decoration: underline; }
    .coffee-btn {
      display: inline-flex;
      align-items: center;
      gap: 0.35rem;
      background: rgba(245, 158, 11, 0.12);
      border: 1px solid rgba(245, 158, 11, 0.3);
      color: #fbbf24;
      padding: 0.3rem 0.75rem;
      border-radius: 9999px;
      font-size: 0.75rem;
    }
  </style>
</head>
<body>
  <header>
    <div class="brand">
      <div class="logo-badge">ZOTHNET</div>
      <div class="title">
        <h1>Sovereign Darknet Mesh</h1>
        <p>Noise Protocol • Sphinx Mixnet • Zero-DNS P2P</p>
      </div>
    </div>
    <div class="status-badge">
      <span class="pulse-dot"></span>
      <span id="node-alias">Connecting...</span>
    </div>
  </header>

  <main>
    <div class="sidebar" style="display:flex; flex-direction:column; gap:1.25rem;">
      <div class="card">
        <div class="card-title">
          <span>This Node's ID</span>
          <span style="font-size:0.7rem; color:var(--accent);">Click to Copy</span>
        </div>
        <div class="id-box" id="node-id" onclick="copyId()">Loading...</div>
        <div class="stats-grid">
          <div class="stat-item">
            <span>PACKETS SENT</span>
            <div class="stat-val" id="stat-sent">0</div>
          </div>
          <div class="stat-item">
            <span>PACKETS RCVD</span>
            <div class="stat-val" id="stat-rcvd">0</div>
          </div>
          <div class="stat-item">
            <span>RELAYED HOPS</span>
            <div class="stat-val" id="stat-relayed">0</div>
          </div>
          <div class="stat-item">
            <span>ACTIVE PEERS</span>
            <div class="stat-val" id="stat-peers">0</div>
          </div>
        </div>
      </div>

      <div class="card">
        <div class="card-title">
          <span>Connected Mesh Peers</span>
          <span id="peer-count-badge" style="font-size:0.7rem;">0 found</span>
        </div>
        <div class="peers-list" id="peers-container">
          <div style="font-size:0.75rem; color:var(--text-muted); text-align:center; padding:1rem;">
            Beaconing on UDP:42069...<br>No peers in range yet.
          </div>
        </div>
        <div style="display:flex; gap:0.5rem; margin-top:0.5rem;">
          <input type="text" id="manual-ip" placeholder="Manual IP:Port (e.g. 192.168.1.50:42069)" style="flex:1; font-size:0.75rem;">
          <button onclick="connectManual()" style="font-size:0.75rem; padding:0.5rem 0.75rem;">Link</button>
        </div>
      </div>
    </div>

    <div class="card chat-container">
      <div class="card-title">
        <span>Zero-Knowledge Encrypted Mesh Terminal</span>
        <span style="font-size:0.7rem; color:var(--text-muted);" id="route-mode">Direct or Multi-Hop Onion</span>
      </div>
      <div class="chat-messages" id="chat-stream">
        <div class="chat-bubble bubble-in">
          <div><strong>ZothNet Core:</strong> Sovereign overlay mesh initialized. All messages dispatched over ChaCha20-Poly1305 encrypted, 1,280-byte padded Sphinx frames.</div>
          <div class="bubble-meta"><span>SYSTEM</span><span>NOW</span></div>
        </div>
      </div>
      <div class="chat-input-bar">
        <select id="peer-target" style="max-width:140px;">
          <option value="broadcast">Broadcast (Mesh)</option>
        </select>
        <input type="text" id="chat-input" placeholder="Type encrypted message across darknet..." style="flex:1;" onkeydown="if(event.key==='Enter')sendMessage()">
        <button onclick="sendMessage()">Send Frame</button>
      </div>
    </div>
  </main>

  <footer>
    <div>Engineered by <strong>Neal Frazier Tech</strong> (<a href="https://github.com/1nc0gn30" target="_blank">@1nc0gn30</a>) • NullAI Platform</div>
    <div>
      <a href="https://buy.stripe.com/3cIfZg27PdKo2D64Ocfw40X" target="_blank" class="coffee-btn">☕ Buy Us a Coffee</a>
    </div>
  </footer>

  <script>
    let myNodeID = '';
    const chatStream = document.getElementById('chat-stream');

    async function fetchStatus() {
      try {
        const res = await fetch('/api/status');
        const data = await res.json();
        myNodeID = data.node_id;
        document.getElementById('node-alias').textContent = data.alias + ' (:' + data.listen_udp + ')';
        document.getElementById('node-id').textContent = data.node_id;
        document.getElementById('stat-sent').textContent = data.stats.packets_sent || 0;
        document.getElementById('stat-rcvd').textContent = data.stats.packets_received || 0;
        document.getElementById('stat-relayed').textContent = data.stats.packets_relayed || 0;
        document.getElementById('stat-peers').textContent = data.peer_count;
        document.getElementById('peer-count-badge').textContent = data.peer_count + ' active';

        updatePeersList(data.peers);
      } catch (e) {
        console.error(e);
      }
    }

    function updatePeersList(peers) {
      const container = document.getElementById('peers-container');
      const select = document.getElementById('peer-target');
      const currentSelected = select.value;

      if (!peers || peers.length === 0) {
        container.innerHTML = '<div style="font-size:0.75rem; color:var(--text-muted); text-align:center; padding:1rem;">Beaconing on UDP:42069...<br>No peers in range yet.</div>';
        select.innerHTML = '<option value="broadcast">Broadcast (Mesh)</option>';
        return;
      }

      container.innerHTML = '';
      select.innerHTML = '<option value="broadcast">Broadcast (Mesh)</option>';

      peers.forEach(p => {
        const card = document.createElement('div');
        card.className = 'peer-card';
        card.innerHTML = '<div class="peer-info"><div class="peer-alias">' + escapeHtml(p.alias) + '</div><div class="peer-ep">' + p.short_id + ' • ' + p.endpoint + '</div></div><button style="padding:0.25rem 0.5rem; font-size:0.7rem;" onclick="selectPeer(\'' + p.node_id + '\')">Chat</button>';
        container.appendChild(card);

        const opt = document.createElement('option');
        opt.value = p.node_id;
        opt.textContent = p.alias + ' (' + p.short_id + ')';
        select.appendChild(opt);
      });

      select.value = currentSelected;
    }

    function selectPeer(id) {
      document.getElementById('peer-target').value = id;
      document.getElementById('chat-input').focus();
    }

    async function sendMessage() {
      const input = document.getElementById('chat-input');
      const text = input.value.trim();
      if (!text) return;
      const target = document.getElementById('peer-target').value;

      appendBubble(text, 'out', 'You -> ' + (target === 'broadcast' ? 'Broadcast' : target.substring(0, 10) + '..'));
      input.value = '';

      if (target === 'broadcast') {
        await fetch('/api/broadcast', {
          method: 'POST',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({message: text})
        });
      } else {
        await fetch('/api/send', {
          method: 'POST',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({dest_id: target, message: text})
        });
      }
      fetchStatus();
    }

    async function connectManual() {
      const ep = document.getElementById('manual-ip').value.trim();
      if (!ep) return;
      await fetch('/api/connect', {
        method: 'POST',
        headers: {'Content-Type': 'application/json'},
        body: JSON.stringify({endpoint: ep})
      });
      document.getElementById('manual-ip').value = '';
      setTimeout(fetchStatus, 500);
    }

    function appendBubble(content, type, meta) {
      const b = document.createElement('div');
      b.className = 'chat-bubble ' + (type === 'out' ? 'bubble-out' : (type === 'onion' ? 'bubble-onion' : 'bubble-in'));
      b.innerHTML = '<div>' + escapeHtml(content) + '</div><div class="bubble-meta"><span>' + escapeHtml(meta) + '</span><span>' + new Date().toLocaleTimeString() + '</span></div>';
      chatStream.appendChild(b);
      chatStream.scrollTop = chatStream.scrollHeight;
    }

    function copyId() {
      if (!myNodeID) return;
      navigator.clipboard.writeText(myNodeID).then(() => {
        alert('Copied Sovereign Node ID to clipboard: ' + myNodeID);
      });
    }

    function escapeHtml(str) {
      return (str || '').replace(/[&<>'"]/g, tag => ({'&':'&amp;','<':'&lt;','>':'&gt;',"'":'&#39;','"':'&quot;'}[tag] || tag));
    }

    // SSE Realtime Event Stream
    function initSSE() {
      const evtSource = new EventSource('/api/events');
      evtSource.addEventListener('message', e => {
        try {
          const msg = JSON.parse(e.data);
          const type = msg.is_onion ? 'onion' : 'in';
          const meta = (msg.is_onion ? '🛡️ SHIELDED ONION' : msg.from_alias) + ' (' + msg.from_id.substring(0, 10) + '..)';
          appendBubble(msg.content, type, meta);
          fetchStatus();
        } catch (err) {
          console.error(err);
        }
      });
      evtSource.onerror = () => {
        setTimeout(initSSE, 5000);
      };
    }

    fetchStatus();
    setInterval(fetchStatus, 3000);
    initSSE();
  </script>
</body>
</html>
`
