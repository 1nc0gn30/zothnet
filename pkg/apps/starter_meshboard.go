package apps

// starterAppMeshBoard defines the Mesh Board v2 sovereign app
const starterAppMeshBoard = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <title>Mesh Board v2 // Sovereign Discussion Network</title>
  <style>
    :root {
      --bg: #FAF8F3;
      --surface: #FFFFFF;
      --surface-2: #FAF8F3;
      --border: #1E1B18;
      --border-bright: #3D3730;
      --neon-emerald: #1E7B49;
      --neon-cyan: #B8860B;
      --neon-amber: #B8860B;
      --text: #111111;
      --text-muted: #555047;
      --text-dim: #7A7265;
      --font-mono: 'JetBrains Mono', ui-monospace, monospace;
      --font-sans: 'Space Grotesk', system-ui, sans-serif;
    }
    * { box-sizing: border-box; margin: 0; padding: 0; }
    body {
      background: var(--bg);
      background-image: radial-gradient(rgba(184, 134, 11, 0.08) 1px, transparent 1px);
      background-size: 12px 12px;
      color: var(--text);
      font-family: var(--font-sans);
      font-size: 13px;
      line-height: 1.5;
      padding: 1.25rem;
      min-height: 100vh;
    }
    .container {
      max-width: 820px;
      margin: 0 auto;
      display: flex;
      flex-direction: column;
      gap: 1rem;
    }
    .header-card {
      background: var(--surface);
      border: 2px solid var(--border);
      border-radius: 10px;
      padding: 1rem 1.25rem;
      display: flex;
      justify-content: space-between;
      align-items: center;
      flex-wrap: wrap;
      gap: 0.75rem;
      box-shadow: 4px 4px 0px var(--border);
    }
    .header-title {
      display: flex;
      align-items: center;
      gap: 0.6rem;
    }
    .header-title h1 {
      font-size: 1.15rem;
      font-weight: 800;
      color: var(--text);
      letter-spacing: 0.04em;
    }
    .badge {
      font-family: var(--font-mono);
      font-size: 10px;
      font-weight: 700;
      padding: 0.2rem 0.5rem;
      border-radius: 4px;
    }
    .badge-gossip {
      background: rgba(184, 134, 11, 0.12);
      border: 1px solid var(--neon-cyan);
      color: var(--neon-cyan);
    }
    .auth-pill {
      font-family: var(--font-mono);
      font-size: 11px;
      color: var(--neon-cyan);
      background: #FFFFFF;
      border: 2px solid var(--border);
      padding: 0.35rem 0.65rem;
      border-radius: 6px;
      box-shadow: 2px 2px 0px var(--border);
    }

    /* Channel Tabs */
    .channel-strip {
      display: flex;
      gap: 0.4rem;
      overflow-x: auto;
      padding-bottom: 2px;
    }
    .channel-tab {
      background: var(--surface);
      border: 2px solid var(--border);
      border-radius: 6px;
      padding: 0.45rem 0.85rem;
      font-family: var(--font-mono);
      font-size: 11.5px;
      font-weight: 700;
      color: var(--text-muted);
      cursor: pointer;
      display: inline-flex;
      align-items: center;
      gap: 0.4rem;
      transition: all 0.15s ease;
      white-space: nowrap;
      box-shadow: 2px 2px 0px var(--border);
    }
    .channel-tab:hover {
      background: var(--surface-2);
      border-color: var(--border-bright);
      color: var(--text);
    }
    .channel-tab.active {
      background: #FFFFFF;
      border-color: var(--border);
      color: var(--neon-cyan);
      box-shadow: 3px 3px 0px var(--border);
    }
    .count-tag {
      font-size: 9.5px;
      background: rgba(184, 134, 11, 0.12);
      color: var(--neon-cyan);
      padding: 1px 5px;
      border-radius: 10px;
    }

    /* Post Composer */
    .composer-card {
      background: var(--surface);
      border: 2px solid var(--border);
      border-radius: 10px;
      padding: 1rem 1.25rem;
      display: flex;
      flex-direction: column;
      gap: 0.75rem;
      box-shadow: 4px 4px 0px var(--border);
    }
    .composer-row {
      display: flex;
      gap: 0.5rem;
    }
    input[type="text"] {
      flex: 1;
      background: #FFFFFF;
      border: 2px solid var(--border);
      border-radius: 6px;
      padding: 0.65rem 0.85rem;
      color: var(--text);
      font-family: var(--font-mono);
      font-size: 12.5px;
      outline: none;
      box-shadow: 2px 2px 0px var(--border);
      transition: border-color 0.15s ease;
    }
    input[type="text"]:focus {
      border-color: var(--neon-cyan);
    }
    button.btn-publish {
      background: var(--neon-amber);
      color: #FFFFFF;
      border: 2px solid var(--border);
      border-radius: 6px;
      padding: 0.65rem 1.25rem;
      font-family: var(--font-mono);
      font-weight: 800;
      font-size: 12px;
      cursor: pointer;
      display: inline-flex;
      align-items: center;
      gap: 0.35rem;
      transition: all 0.15s ease;
      white-space: nowrap;
      box-shadow: 2px 2px 0px var(--border);
    }
      color: #04080F;
      border: none;
      border-radius: 6px;
      padding: 0.65rem 1.25rem;
      font-family: var(--font-mono);
      font-weight: 800;
      font-size: 12px;
      cursor: pointer;
      display: inline-flex;
      align-items: center;
      gap: 0.35rem;
      transition: all 0.15s ease;
      white-space: nowrap;
    }
    button.btn-publish:hover {
      filter: brightness(1.15);
      box-shadow: 0 0 14px rgba(0, 255, 163, 0.4);
    }
    button.btn-publish:active {
      transform: translateY(1px);
    }

    /* Feed Stream */
    .feed-container {
      display: flex;
      flex-direction: column;
      gap: 0.75rem;
    }
    .post-card {
      background: var(--surface);
      border: 2px solid var(--border);
      border-radius: 8px;
      padding: 0.95rem 1.15rem;
      display: flex;
      flex-direction: column;
      gap: 0.45rem;
      box-shadow: 3px 3px 0px var(--border);
    }
    .post-card:hover {
      border-color: var(--neon-cyan);
    }
    .post-meta {
      display: flex;
      justify-content: space-between;
      align-items: center;
      font-family: var(--font-mono);
      font-size: 10.5px;
      color: var(--text-dim);
      border-bottom: 1px solid rgba(30, 27, 24, 0.1);
      padding-bottom: 0.35rem;
    }
    .post-author {
      color: var(--neon-cyan);
      font-weight: 700;
    }
    .post-channel-tag {
      font-family: var(--font-mono);
      font-size: 9.5px;
      font-weight: 800;
      padding: 0.15rem 0.4rem;
      border-radius: 4px;
      text-transform: uppercase;
    }
    .tag-general { background: rgba(184, 134, 11, 0.12); color: var(--neon-cyan); border: 1px solid var(--neon-cyan); }
    .tag-emergency { background: rgba(229, 62, 62, 0.15); color: #E53E3E; border: 1.5px solid #E53E3E; font-weight: 800; animation: pulseSOS 1.8s infinite; }
    .tag-trade { background: rgba(30, 123, 73, 0.15); color: var(--neon-emerald); border: 1px solid var(--neon-emerald); }
    .tag-offgrid { background: rgba(30, 123, 73, 0.12); color: var(--neon-emerald); border: 1px solid var(--neon-emerald); }
    .tag-dev { background: rgba(124, 58, 237, 0.12); color: #7C3AED; border: 1px solid #7C3AED; }
    .tag-broadcast { background: rgba(154, 111, 11, 0.12); color: #9A6F0B; border: 1px solid #9A6F0B; }

    /* Quick Signal Toolbar */
    .signal-toolbar {
      display: flex;
      align-items: center;
      gap: 0.35rem;
      flex-wrap: wrap;
      background: #FAF8F3;
      border: 1.5px solid var(--border);
      border-radius: 6px;
      padding: 0.45rem 0.65rem;
    }
    .tool-chip {
      background: #FFFFFF;
      border: 1.5px solid var(--border);
      border-radius: 4px;
      font-family: var(--font-mono);
      font-size: 10px;
      font-weight: 700;
      padding: 0.22rem 0.5rem;
      cursor: pointer;
      display: inline-flex;
      align-items: center;
      gap: 0.25rem;
      transition: all 0.15s ease;
      box-shadow: 1px 1px 0 #1E1B18;
    }
    .tool-chip:hover {
      background: #FAF8F3;
      border-color: var(--neon-cyan);
      transform: translateY(-1px);
    }
    .tool-chip.chip-sos {
      border-color: #E53E3E;
      color: #E53E3E;
      background: #FFF5F5;
      font-weight: 800;
    }

    /* Card Special Types */
    .post-card.card-sos {
      background: #FFF5F5;
      border: 2px solid #E53E3E;
      box-shadow: 0 0 10px rgba(229, 62, 62, 0.2);
    }
    .post-card.card-pay {
      background: #FFFAF0;
      border: 2px solid var(--neon-cyan);
      box-shadow: 0 0 8px rgba(184, 134, 11, 0.2);
    }
    .post-card.card-trade {
      background: #F0FFF4;
      border: 2px solid var(--neon-emerald);
      box-shadow: 0 0 8px rgba(30, 123, 73, 0.15);
    }
    .post-card.card-pin {
      background: #F0F9FF;
      border: 2px solid #0284C7;
      box-shadow: 0 0 8px rgba(2, 132, 199, 0.15);
    }

    .badge-sos {
      background: #E53E3E;
      color: #FFFFFF;
      font-family: var(--font-mono);
      font-size: 9.5px;
      font-weight: 800;
      padding: 0.15rem 0.45rem;
      border-radius: 3px;
      display: inline-block;
      margin-bottom: 0.35rem;
      animation: pulseSOS 1.8s infinite;
    }
    @keyframes pulseSOS {
      0%, 100% { opacity: 1; transform: scale(1); }
      50% { opacity: 0.85; transform: scale(1.02); }
    }

    .post-body {
      font-size: 13px;
      color: var(--text);
      word-break: break-word;
      line-height: 1.45;
    }

    footer {
      text-align: center;
      font-family: var(--font-mono);
      font-size: 10.5px;
      color: var(--text-dim);
      margin-top: 1rem;
    }
  </style>
</head>
<body>
  <div class="container">
    <!-- Header -->
    <div class="header-card">
      <div class="header-title">
        <span style="color:var(--neon-emerald); font-size:18px;">📡</span>
        <h1>Mesh Board v2 // Sovereign Discussion Network</h1>
        <span class="badge badge-gossip">GOSSIPSUB TOPICS</span>
      </div>
      <div style="display:flex; align-items:center; gap:0.4rem;">
        <input type="text" id="feed-search-input" placeholder="🔍 Filter bulletins..." oninput="filterFeed(this.value)" style="padding:0.3rem 0.55rem; font-size:11px; max-width:140px;">
        <div class="auth-pill" id="ambient-auth-tag">
          ● Node: Authenticating...
        </div>
      </div>
    </div>

    <!-- Channel Selector -->
    <div class="channel-strip">
      <button class="channel-tab active" data-channel="all" onclick="selectChannel('all')">
        <span>🌐 All Mesh</span>
        <span class="count-tag" id="count-all">0</span>
      </button>
      <button class="channel-tab" data-channel="general" onclick="selectChannel('general')">
        <span>📢 #general</span>
        <span class="count-tag" id="count-general">0</span>
      </button>
      <button class="channel-tab" data-channel="emergency" onclick="selectChannel('emergency')" style="color:#E53E3E; border-color:#E53E3E;">
        <span>🚨 #emergency</span>
        <span class="count-tag" id="count-emergency" style="background:#FFEBEB; color:#E53E3E;">0</span>
      </button>
      <button class="channel-tab" data-channel="trade" onclick="selectChannel('trade')">
        <span>🤝 #trade</span>
        <span class="count-tag" id="count-trade">0</span>
      </button>
      <button class="channel-tab" data-channel="off-grid" onclick="selectChannel('off-grid')">
        <span>🌲 #off-grid</span>
        <span class="count-tag" id="count-offgrid">0</span>
      </button>
      <button class="channel-tab" data-channel="dev" onclick="selectChannel('dev')">
        <span>🛠️ #dev</span>
        <span class="count-tag" id="count-dev">0</span>
      </button>
    </div>

    <!-- Signal Toolbar -->
    <div class="signal-toolbar">
      <span style="font-family:var(--font-mono); font-size:9.5px; font-weight:800; color:#888;">QUICK SIGNAL:</span>
      <button type="button" class="tool-chip chip-sos" onclick="insertSignalSOS()">🚨 Emergency SOS</button>
      <button type="button" class="tool-chip" onclick="insertSignalPay()">◈ Request VLR</button>
      <button type="button" class="tool-chip" onclick="insertSignalPin()">📍 Drop Mesh Pin</button>
      <button type="button" class="tool-chip" onclick="insertSignalTrade()">🤝 Barter Offer</button>
      <button type="button" class="tool-chip" onclick="insertSignalCAS()">📎 Attach CAS</button>
    </div>

    <!-- Composer -->
    <div class="composer-card">
      <div class="composer-row">
        <input type="text" id="post-input" placeholder="Publish authenticated bulletin to #general..." onkeydown="if(event.key==='Enter')submitPost()">
        <button class="btn-publish" onclick="submitPost()">Transmit 🚀</button>
      </div>
      <div style="font-family:var(--font-mono); font-size:10px; color:var(--text-dim); display:flex; justify-content:space-between;">
        <span id="target-channel-label">TARGET: #GENERAL (GOSSIPSUB)</span>
        <span>1,280B SPHINX FRAMING • ED25519 SIGNED</span>
      </div>
    </div>

    <!-- Feed -->
    <div class="feed-container" id="feed-container">
      <!-- Dynamically populated cards -->
    </div>

    <footer>
      Engineered by <strong>NullAI Platform (@1nc0gn30)</strong> • Feeless Vaelor L1 DAG Mesh
    </footer>
  </div>

  <script>
    let currentChannel = 'all';
    let myNodeID = 'local-node';
    let myAlias = 'node';
    let searchQuery = '';
    let posts = [];

    // Load persisted posts from localStorage
    function loadSavedPosts() {
      try {
        const raw = localStorage.getItem('zoth_meshboard_v2_posts');
        if (raw) {
          posts = JSON.parse(raw);
        } else {
          posts = [
            {
              id: 'genesis-1',
              channel: 'general',
              author: 'ZothNet Genesis Node',
              authorPub: 'zoth:genesis',
              content: 'Welcome to Mesh Board v2! Real-time GossipSub topic discussions over constant 1,280-byte Sphinx onion frames.',
              timestamp: new Date().toISOString()
            },
            {
              id: 'genesis-2',
              channel: 'emergency',
              author: 'Storm Beacon Relay',
              authorPub: 'zoth:storm-net',
              content: '🚨 SOS ALERT: Generator running at 142 Maple St. Clean water & radio walkie-talkie hub open to all neighbors.',
              timestamp: new Date(Date.now() - 1800000).toISOString()
            },
            {
              id: 'genesis-3',
              channel: 'trade',
              author: 'Farm Stand',
              authorPub: 'zoth:farm-stand',
              content: '[TRADE:Fresh Raw Honey 1lb:15.00 VLR] Harvested this morning, available at corner table.',
              timestamp: new Date(Date.now() - 3600000).toISOString()
            },
            {
              id: 'genesis-4',
              channel: 'dev',
              author: 'Sphinx Daemon',
              authorPub: 'zoth:core',
              content: 'Distributed Kademlia 256-bucket DHT active. UDP NAT keepalive heartbeats enabled.',
              timestamp: new Date(Date.now() - 7200000).toISOString()
            }
          ];
          savePosts();
        }
      } catch (e) {
        posts = [];
      }
      renderFeed();
      updateCounts();
    }

    function savePosts() {
      try {
        localStorage.setItem('zoth_meshboard_v2_posts', JSON.stringify(posts.slice(0, 200)));
      } catch(e) {}
    }

    function filterFeed(q) {
      searchQuery = (q || '').toLowerCase().trim();
      renderFeed();
    }

    function insertSignalSOS() {
      selectChannel('emergency');
      const input = document.getElementById('post-input');
      input.value = '🚨 SOS ALERT: Need emergency assistance at ';
      input.focus();
    }

    function insertSignalPay() {
      selectChannel('trade');
      const amt = prompt('Amount in VLR:', '15.00');
      if (!amt) return;
      const memo = prompt('Payment description:', 'Fresh Honey 1lb') || 'Payment';
      const input = document.getElementById('post-input');
      input.value = '[VLR-PAY:' + amt + ':' + memo + '] Please settle feeless via DAG lattice.';
      input.focus();
    }

    function insertSignalPin() {
      const label = prompt('Safe Zone or Landmark:', 'Community Charging Station');
      if (!label) return;
      const input = document.getElementById('post-input');
      input.value = '[PIN:37.7749,-122.4194:' + label + '] Safe zone coordinates on local mesh.';
      input.focus();
    }

    function insertSignalTrade() {
      selectChannel('trade');
      const item = prompt('Item for Sale/Trade:', 'Camp Stove / 2-Burner');
      if (!item) return;
      const price = prompt('Asking price / trade:', '20.00 VLR or Dry Firewood') || 'Trade Offer';
      const input = document.getElementById('post-input');
      input.value = '[TRADE:' + item + ':' + price + '] Available for local barter.';
      input.focus();
    }

    function insertSignalCAS() {
      const name = prompt('File name to link:', 'emergency_map.png');
      if (!name) return;
      const input = document.getElementById('post-input');
      input.value = '[CAS:sha256-e3b0c44298fc:' + name + '] Linked from local ZothDrive blockstore.';
      input.focus();
    }

    function selectChannel(ch) {
      currentChannel = ch;
      document.querySelectorAll('.channel-tab').forEach(t => {
        if (t.getAttribute('data-channel') === ch) t.classList.add('active');
        else t.classList.remove('active');
      });

      const label = document.getElementById('target-channel-label');
      const input = document.getElementById('post-input');
      if (ch === 'all') {
        label.textContent = 'TARGET: BROADCAST (ALL NODES)';
        input.placeholder = 'Broadcast bulletin across entire darknet mesh...';
      } else {
        label.textContent = 'TARGET: #' + ch.toUpperCase() + ' (GOSSIPSUB CHANNEL)';
        input.placeholder = 'Publish authenticated bulletin to #' + ch + '...';
      }
      renderFeed();
    }

    function renderFeed() {
      const container = document.getElementById('feed-container');
      let filtered = currentChannel === 'all' 
        ? posts 
        : posts.filter(p => p.channel === currentChannel);

      if (searchQuery) {
        filtered = filtered.filter(p => (p.content || '').toLowerCase().includes(searchQuery) || (p.author || '').toLowerCase().includes(searchQuery));
      }

      if (filtered.length === 0) {
        container.innerHTML = '<div style="text-align:center; padding:2.5rem; background:var(--surface); border:1px solid var(--border); border-radius:8px; color:var(--text-dim); font-family:var(--font-mono); font-size:11px;">No bulletins matching this filter. Be the first to broadcast!</div>';
        return;
      }

      container.innerHTML = '';
      filtered.forEach(p => {
        const card = document.createElement('div');
        const text = p.content || '';
        let cardType = '';
        let specialBadge = '';

        if (text.includes('🚨') || text.includes('SOS') || p.channel === 'emergency') {
          cardType = 'card-sos';
          specialBadge = '<div class="badge-sos">🚨 EMERGENCY SOS BROADCAST</div>';
        } else if (text.includes('[VLR-PAY:')) {
          cardType = 'card-pay';
        } else if (text.includes('[TRADE:')) {
          cardType = 'card-trade';
        } else if (text.includes('[PIN:')) {
          cardType = 'card-pin';
        }

        card.className = 'post-card ' + cardType;
        const tagClass = 'tag-' + (p.channel || 'general');
        const timeStr = new Date(p.timestamp).toLocaleTimeString([], {hour: '2-digit', minute:'2-digit'});

        card.innerHTML = 
          specialBadge +
          '<div class="post-meta">' +
            '<div style="display:flex; align-items:center; gap:0.4rem;">' +
              '<span class="post-author">' + escapeHtml(p.author) + '</span>' +
              '<span style="font-size:9.5px; color:var(--text-dim);">(' + (p.authorPub ? p.authorPub.substring(0, 10) + '..' : 'peer') + ')</span>' +
            '</div>' +
            '<div style="display:flex; align-items:center; gap:0.4rem;">' +
              '<span class="post-channel-tag ' + tagClass + '">#' + escapeHtml(p.channel || 'all') + '</span>' +
              '<span>' + timeStr + '</span>' +
            '</div>' +
          '</div>' +
          '<div class="post-body">' + escapeHtml(p.content) + '</div>';
        container.appendChild(card);
      });
    }

    function updateCounts() {
      document.getElementById('count-all').textContent = posts.length;
      document.getElementById('count-general').textContent = posts.filter(p => p.channel === 'general').length;
      document.getElementById('count-emergency').textContent = posts.filter(p => p.channel === 'emergency').length;
      document.getElementById('count-trade').textContent = posts.filter(p => p.channel === 'trade').length;
      document.getElementById('count-offgrid').textContent = posts.filter(p => p.channel === 'off-grid').length;
      document.getElementById('count-dev').textContent = posts.filter(p => p.channel === 'dev').length;
    }

    function submitPost() {
      const input = document.getElementById('post-input');
      const text = input.value.trim();
      if (!text) return;

      const target = currentChannel === 'all' ? 'general' : currentChannel;
      const newPost = {
        id: 'post-' + Date.now(),
        channel: target,
        author: myAlias + ' (You)',
        authorPub: myNodeID,
        content: text,
        timestamp: new Date().toISOString()
      };

      posts.unshift(newPost);
      savePosts();
      renderFeed();
      updateCounts();
      input.value = '';

      // Publish to mesh parent
      if (currentChannel === 'all') {
        window.parent.postMessage({
          type: 'ZOTH_BROADCAST',
          message: '[#all] ' + text
        }, '*');
      } else {
        window.parent.postMessage({
          type: 'ZOTH_TOPIC_PUBLISH',
          topic: target,
          message: text
        }, '*');
      }
    }

    function escapeHtml(str) {
      if (!str) return '';
      return String(str)
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;');
    }

    // Listen for parent messages (ambient auth and incoming mesh frames)
    window.addEventListener('message', (e) => {
      if (!e.data || !e.data.type) return;

      if (e.data.type === 'ZOTH_AUTH_SUCCESS') {
        myNodeID = e.data.auth.node_id || myNodeID;
        myAlias = e.data.auth.alias || myAlias;
        document.getElementById('ambient-auth-tag').textContent = '● ' + myAlias + ' (' + myNodeID.substring(0, 10) + '..)';
      } else if (e.data.type === 'ZOTH_INCOMING_FRAME') {
        const frame = e.data.frame;
        if (!frame || !frame.content) return;

        let channel = 'all';
        let cleanText = frame.content;
        const match = frame.content.match(/^\[#([a-zA-Z0-9_\-]+)\]\s*(.*)$/);
        if (match) {
          channel = match[1].toLowerCase();
          cleanText = match[2];
        }

        const incomingPost = {
          id: 'in-' + Date.now() + '-' + Math.random(),
          channel: channel,
          author: frame.from_alias || 'Peer',
          authorPub: frame.from_id || 'zoth:peer',
          content: cleanText,
          timestamp: frame.timestamp || new Date().toISOString()
        };

        posts.unshift(incomingPost);
        savePosts();
        renderFeed();
        updateCounts();
      }
    });

    // Request ambient device key auth on startup
    window.parent.postMessage({ type: 'ZOTH_REQUEST_AUTH', appSlug: 'mesh-board' }, '*');
    loadSavedPosts();
  </script>
</body>
</html>
`
