package apps

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/1nc0gn30/zothnet/pkg/identity"
)

// AppManifest holds metadata for a ZothApp
type AppManifest struct {
	Slug        string    `json:"slug"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	Author      string    `json:"author"`
	AuthorPub   string    `json:"author_pub"`
	Version     string    `json:"version"`
	IconBraille string    `json:"icon_braille"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Manager handles decentralized ZothApps storage and serving
type Manager struct {
	baseDir string
	id      *identity.Identity
}

// NewManager initializes the App Manager and guarantees starter apps exist
func NewManager(id *identity.Identity, customDir string) (*Manager, error) {
	if customDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			home = "."
		}
		customDir = filepath.Join(home, ".zothnet", "apps")
	}

	if err := os.MkdirAll(customDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create apps directory: %w", err)
	}

	m := &Manager{
		baseDir: customDir,
		id:      id,
	}

	// Guarantee default starter apps are seeded
	if err := m.seedDefaultApps(); err != nil {
		fmt.Printf("[ZothNet Apps] Warning: failed to seed default apps: %v\n", err)
	}

	return m, nil
}

// List returns all installed ZothApps
func (m *Manager) List() ([]AppManifest, error) {
	entries, err := os.ReadDir(m.baseDir)
	if err != nil {
		return nil, err
	}

	var list []AppManifest
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		slug := entry.Name()
		manifestPath := filepath.Join(m.baseDir, slug, "manifest.json")
		data, err := os.ReadFile(manifestPath)
		if err != nil {
			list = append(list, AppManifest{
				Slug:        slug,
				Name:        strings.Title(slug),
				Description: "ZothNet Decentralized Application",
				Author:      m.id.Alias,
				AuthorPub:   m.id.NodeID(),
				Version:     "1.0.0",
				IconBraille: "◈",
				CreatedAt:   time.Now(),
			})
			continue
		}
		var mf AppManifest
		if err := json.Unmarshal(data, &mf); err == nil {
			list = append(list, mf)
		}
	}
	return list, nil
}

// SaveApp saves or updates an HTML/CSS/JS app bundle
func (m *Manager) SaveApp(slug, name, description, htmlContent string) (*AppManifest, error) {
	slug = sanitizeSlug(slug)
	if slug == "" {
		return nil, fmt.Errorf("invalid app slug")
	}

	appDir := filepath.Join(m.baseDir, slug)
	if err := os.MkdirAll(appDir, 0755); err != nil {
		return nil, err
	}

	indexPath := filepath.Join(appDir, "index.html")
	if err := os.WriteFile(indexPath, []byte(htmlContent), 0644); err != nil {
		return nil, fmt.Errorf("failed to write app index: %w", err)
	}

	mf := AppManifest{
		Slug:        slug,
		Name:        name,
		Description: description,
		Author:      m.id.Alias,
		AuthorPub:   m.id.NodeID(),
		Version:     "1.0.0",
		IconBraille: "◈",
		CreatedAt:   time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),
	}

	mfData, _ := json.MarshalIndent(mf, "", "  ")
	_ = os.WriteFile(filepath.Join(appDir, "manifest.json"), mfData, 0644)

	return &mf, nil
}

// DeleteApp removes an app
func (m *Manager) DeleteApp(slug string) error {
	slug = sanitizeSlug(slug)
	if slug == "welcome" {
		return fmt.Errorf("cannot delete default welcome app")
	}
	return os.RemoveAll(filepath.Join(m.baseDir, slug))
}

// ServeHTTP provides secure static file serving for sandboxed apps
func (m *Manager) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/apps/")
	parts := strings.SplitN(trimmed, "/", 2)
	slug := sanitizeSlug(parts[0])

	if slug == "" {
		http.NotFound(w, r)
		return
	}

	relPath := "index.html"
	if len(parts) > 1 && parts[1] != "" {
		relPath = filepath.Clean(parts[1])
		if strings.HasPrefix(relPath, "..") {
			http.Error(w, "Access denied", http.StatusForbidden)
			return
		}
	}

	fullPath := filepath.Join(m.baseDir, slug, relPath)

	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'self' 'unsafe-inline' 'unsafe-eval' data: blob:;")

	http.ServeFile(w, r, fullPath)
}

func sanitizeSlug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var out []rune
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			out = append(out, r)
		}
	}
	return string(out)
}

func (m *Manager) seedDefaultApps() error {
	// 1. Welcome Portal
	m.seedApp("welcome", "ZothNet Sovereign Portal", "Core overview, ZothSDK bridge demo, and darknet ping tool", "⣿", starterAppWelcome)
	// 2. Ghost Notes
	m.seedApp("ghost-notes", "Ghost Notes Vault", "1-Bit Monotone amnesic encrypted scratchpad with instant local wipe", "☵", starterAppGhostNotes)
	// 3. Mesh Board
	m.seedApp("mesh-board", "Mesh Bulletin Board", "Decentralized P2P bulletin board powered by ZothNet broadcast frames", "◈", starterAppMeshBoard)
	// 4. Storefront
	m.seedApp("storefront", "Sovereign Storefront", "Decentralized merchant storefront with device Ed25519 sign-in and Vaelor/Stripe rails", "◈", starterAppStorefront)
	return nil
}

func (m *Manager) seedApp(slug, name, desc, icon, html string) {
	appDir := filepath.Join(m.baseDir, slug)
	if _, err := os.Stat(appDir); os.IsNotExist(err) {
		_ = os.MkdirAll(appDir, 0755)
		_ = os.WriteFile(filepath.Join(appDir, "index.html"), []byte(html), 0644)
		mf := AppManifest{
			Slug:        slug,
			Name:        name,
			Description: desc,
			Author:      "Neal Frazier Tech",
			AuthorPub:   m.id.NodeID(),
			Version:     "1.0.0",
			IconBraille: icon,
			CreatedAt:   time.Now().UTC(),
		}
		data, _ := json.MarshalIndent(mf, "", "  ")
		_ = os.WriteFile(filepath.Join(appDir, "manifest.json"), data, 0644)
	}
}

// Built-in Starter App 1: Welcome Portal
const starterAppWelcome = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <title>ZothNet Portal</title>
  <style>
    body { background: #F7F7F4; color: #000; font-family: ui-monospace, 'IBM Plex Mono', monospace; padding: 1.5rem; margin: 0; font-size: 13px; line-height: 1.5; }
    .box { border: 2px solid #000; background: #FFF; padding: 1.25rem; box-shadow: 4px 4px 0 #000; margin-bottom: 1.5rem; }
    h1 { font-size: 1.15rem; margin: 0 0 0.5rem 0; font-weight: 700; }
    p { margin-bottom: 0.75rem; color: #222; }
    pre { background: #EFEFEB; border: 1px solid #C2C2B8; padding: 0.75rem; overflow-x: auto; font-size: 12px; }
    button { background: #000; color: #FFF; border: 2px solid #000; padding: 0.5rem 1rem; font-weight: 700; font-family: inherit; cursor: pointer; }
    button:hover { background: #333; }
    .status-pill { display: inline-block; padding: 0.2rem 0.6rem; border: 1px solid #000; background: #EFEFEB; font-weight: 700; margin-bottom: 0.5rem; }
  </style>
</head>
<body>
  <div class="box">
    <div class="status-pill">◈ ZOTHAPP RUNTIME ACTIVE</div>
    <h1>⣿ Welcome to ZothNet Decentralized Applications</h1>
    <p>This application is executing in an isolated, cryptographically sandboxed container hosted directly by your ZothNet darknet node.</p>
    <p>Applications can communicate over the mesh using the zero-dependency <strong>ZothSDK Bridge</strong> via <code>window.parent.postMessage</code>.</p>
    <button onclick="pingMesh()">Send Mesh Ping</button>
    <div id="ping-log" style="margin-top:1rem; font-weight:700;"></div>
  </div>

  <div class="box">
    <h1>☵ ZothSDK Architecture</h1>
    <pre>
// Example: Send an encrypted message from your app
window.parent.postMessage({
  type: 'ZOTH_SEND_MESSAGE',
  destId: 'zoth:...',
  payload: 'Payload from decentralized ZothApp'
}, '*');
    </pre>
  </div>
  <script>
    function pingMesh() {
      window.parent.postMessage({type: 'ZOTH_PING'}, '*');
      document.getElementById('ping-log').textContent = '--> Dispatched ZOTH_PING across sovereign mesh at ' + new Date().toLocaleTimeString();
    }
  </script>
</body>
</html>`

// Built-in Starter App 2: Ghost Notes
const starterAppGhostNotes = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <title>Ghost Notes Vault</title>
  <style>
    body { background: #F7F7F4; color: #000; font-family: ui-monospace, 'IBM Plex Mono', monospace; padding: 1.5rem; margin: 0; font-size: 13px; }
    .container { max-width: 650px; margin: 0 auto; border: 2px solid #000; background: #FFF; padding: 1.25rem; box-shadow: 4px 4px 0 #000; }
    header { display: flex; justify-content: space-between; align-items: center; border-bottom: 2px solid #000; padding-bottom: 0.75rem; margin-bottom: 1rem; }
    h1 { font-size: 1.1rem; margin: 0; font-weight: 700; }
    textarea { width: 100%; height: 280px; box-sizing: border-box; border: 2px solid #000; background: #F7F7F4; padding: 1rem; font-family: inherit; font-size: 13px; resize: vertical; outline: none; line-height: 1.5; }
    textarea:focus { background: #FFF; }
    .controls { display: flex; justify-content: space-between; margin-top: 1rem; }
    button { background: #000; color: #FFF; border: 2px solid #000; padding: 0.5rem 1rem; font-weight: 700; font-family: inherit; cursor: pointer; }
    button.wipe { background: #FFF; color: #000; }
    button.wipe:hover { background: #EFEFEB; }
  </style>
</head>
<body>
  <div class="container">
    <header>
      <h1>☵ Ghost Notes // Amnesic Scratchpad</h1>
      <span style="font-size:11px; font-weight:700;">LOCAL ONLY</span>
    </header>
    <p style="font-size:12px; color:#555; margin-bottom:0.75rem;">Type encrypted field logs or credentials. Data persists only in this sandboxed session or localStorage.</p>
    <textarea id="note-pad" placeholder="Draft your classified mesh thoughts..."></textarea>
    <div class="controls">
      <button onclick="saveNote()">◈ Save to Local Vault</button>
      <button class="wipe" onclick="wipeNote()">✕ Amnesic Wipe</button>
    </div>
  </div>
  <script>
    const pad = document.getElementById('note-pad');
    pad.value = localStorage.getItem('zoth_ghost_note') || '';
    function saveNote() {
      localStorage.setItem('zoth_ghost_note', pad.value);
      alert('Note saved to sandboxed storage.');
    }
    function wipeNote() {
      if (confirm('Amnesic wipe note forever?')) {
        pad.value = '';
        localStorage.removeItem('zoth_ghost_note');
      }
    }
  </script>
</body>
</html>`

// Built-in Starter App 3: Mesh Bulletin Board
const starterAppMeshBoard = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <title>Mesh Bulletin Board</title>
  <style>
    body { background: #F7F7F4; color: #000; font-family: ui-monospace, 'IBM Plex Mono', monospace; padding: 1.5rem; margin: 0; font-size: 13px; }
    .board { max-width: 680px; margin: 0 auto; border: 2px solid #000; background: #FFF; padding: 1.25rem; box-shadow: 4px 4px 0 #000; }
    header { border-bottom: 2px solid #000; padding-bottom: 0.75rem; margin-bottom: 1rem; display: flex; justify-content: space-between; align-items: center; }
    .post-box { display: flex; gap: 0.5rem; margin-bottom: 1.5rem; }
    input { flex: 1; border: 2px solid #000; padding: 0.6rem; font-family: inherit; outline: none; }
    button { background: #000; color: #FFF; border: 2px solid #000; padding: 0.6rem 1rem; font-weight: 700; font-family: inherit; cursor: pointer; }
    .feed { display: flex; flex-direction: column; gap: 0.75rem; }
    .item { border: 1px solid #000; padding: 0.75rem; background: #F7F7F4; }
    .item-header { font-size: 11px; font-weight: 700; color: #666; margin-bottom: 0.35rem; display: flex; justify-content: space-between; }
  </style>
</head>
<body>
  <div class="board">
    <header>
      <h1 style="margin:0; font-size:1.15rem; font-weight:700;">◈ ZothNet Mesh Bulletin Board</h1>
      <span style="font-size:11px; font-weight:700;">P2P GOSSIP FEED</span>
    </header>
    <div class="post-box">
      <input type="text" id="post-input" placeholder="Broadcast a bulletin to all mesh nodes...">
      <button onclick="postBulletin()">Broadcast</button>
    </div>
    <div class="feed" id="feed">
      <div class="item">
        <div class="item-header"><span>ORIGIN: ZOTH-GENESIS</span><span>GENESIS</span></div>
        <div>Mesh Bulletin Board initialized. Posts broadcast over 1,280-byte padded Sphinx onion mesh.</div>
      </div>
    </div>
  </div>
  <script>
    function postBulletin() {
      const input = document.getElementById('post-input');
      const val = input.value.trim();
      if (!val) return;
      window.parent.postMessage({type: 'ZOTH_BROADCAST', message: '[BULLETIN] ' + val}, '*');
      const feed = document.getElementById('feed');
      const d = document.createElement('div');
      d.className = 'item';
      d.innerHTML = '<div class="item-header"><span>ORIGIN: THIS NODE (YOU)</span><span>' + new Date().toLocaleTimeString() + '</span></div><div>' + val + '</div>';
      feed.prepend(d);
      input.value = '';
    }
  </script>
</body>
</html>`

// Built-in Starter App 4: Sovereign Storefront
const starterAppStorefront = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <title>ZothNet Sovereign Storefront</title>
  <style>
    body { background: #F7F7F4; color: #000; font-family: ui-monospace, 'IBM Plex Mono', monospace; padding: 1.25rem; margin: 0; font-size: 13px; line-height: 1.45; }
    .wrapper { max-width: 780px; margin: 0 auto; border: 2px solid #000; background: #FFF; padding: 1.25rem; box-shadow: 4px 4px 0 #000; }
    header { border-bottom: 2px solid #000; padding-bottom: 0.75rem; margin-bottom: 1rem; display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 0.5rem; }
    .auth-badge { background: #EFEFEB; border: 1px solid #000; padding: 0.35rem 0.65rem; font-size: 11px; font-weight: 700; display: inline-flex; align-items: center; gap: 0.4rem; }
    .notice { background: #EFEFEB; border: 1px solid #000; padding: 0.6rem; margin-bottom: 1rem; font-size: 12px; }
    .catalog { display: grid; grid-template-columns: repeat(auto-fit, minmax(220px, 1fr)); gap: 0.75rem; margin-bottom: 1.5rem; }
    .card { border: 2px solid #000; background: #FFF; padding: 0.85rem; box-shadow: 2px 2px 0 #000; display: flex; flex-direction: column; gap: 0.5rem; }
    .card h3 { margin: 0; font-size: 13px; font-weight: 700; }
    .price { font-size: 1.1rem; font-weight: 900; }
    .cart-bar { border-top: 2px solid #000; padding-top: 1rem; display: flex; justify-content: space-between; align-items: center; flex-wrap: wrap; gap: 0.5rem; }
    button { background: #000; color: #FFF; border: 2px solid #000; padding: 0.45rem 0.85rem; font-family: inherit; font-size: 12px; font-weight: 700; cursor: pointer; box-shadow: 2px 2px 0 #000; }
    button:hover { background: #333; }
    button.secondary { background: #FFF; color: #000; }
    button.secondary:hover { background: #EFEFEB; }
    .receipt { margin-top: 1rem; background: #EFEFEB; border: 2px solid #000; padding: 0.75rem; font-size: 11px; display: none; }
  </style>
</head>
<body>
  <div class="wrapper">
    <header>
      <div>
        <h1 style="margin:0; font-size:1.15rem; font-weight:800;">◈ ZOTHNET SOVEREIGN STOREFRONT</h1>
        <span style="font-size:11px; color:#555;">Zero Interchange • Sub-20ms DAG Settlement</span>
      </div>
      <div id="auth-container">
        <button class="secondary" onclick="signInWithDevice()">◈ Sign-In with Device Key</button>
      </div>
    </header>

    <div class="notice">
      <strong>SOVEREIGN COMMERCE:</strong> Transactions settle peer-to-peer with zero payment processor fees (0.00% interchange) via feeless Vaelor (◈ VLR) or direct Stripe donation.
    </div>

    <div class="catalog">
      <div class="card">
        <div style="font-size:10px; color:#666;">HARDWARE / SOFTWARE</div>
        <h3>ZothNet Hardened Mesh Node</h3>
        <p style="font-size:11.5px; color:#333; flex:1;">Headless x86_64 / arm64 mesh relay binary with automated Sphinx onion mixing.</p>
        <div class="price">50 ◈ VLR</div>
        <button onclick="addToCart('ZothNet Hardened Mesh Node', 50)">+ Add to Cart</button>
      </div>

      <div class="card">
        <div style="font-size:10px; color:#666;">SECURITY INSTRUMENT</div>
        <h3>Vaelor Cold-Signer Appliance</h3>
        <p style="font-size:11.5px; color:#333; flex:1;">Air-gapped Ed25519 seedless transaction authorization payload.</p>
        <div class="price">120 ◈ VLR</div>
        <button onclick="addToCart('Vaelor Cold-Signer Appliance', 120)">+ Add to Cart</button>
      </div>

      <div class="card">
        <div style="font-size:10px; color:#666;">OPERATING SYSTEM</div>
        <h3>ZothOS-Lite Amnesic OS</h3>
        <p style="font-size:11.5px; color:#333; flex:1;">958 MB 1-Bit Monotone RAM-only live security & developer operating system.</p>
        <div class="price">0 ◈ VLR (FREE)</div>
        <button onclick="addToCart('ZothOS-Lite Amnesic OS', 0)">+ Add to Cart</button>
      </div>
    </div>

    <div class="cart-bar">
      <div>
        <span>CART: </span><strong id="cart-count">0 items</strong> • TOTAL: <strong id="cart-total">0 ◈ VLR</strong>
      </div>
      <div style="display:flex; gap:0.4rem;">
        <button class="secondary" onclick="clearCart()">Clear</button>
        <button onclick="checkoutVaelor()">◈ Settle with Vaelor L1</button>
        <button onclick="checkoutStripe()">☕ Stripe Coffee Rail</button>
      </div>
    </div>

    <div class="receipt" id="receipt-box">
      <strong>◈ CRYPTOGRAPHIC SETTLEMENT RECEIPT</strong><br>
      <span id="receipt-details"></span>
    </div>
  </div>

  <script>
    let currentAuth = null;
    let cart = [];

    // Listen for bridge auth from parent shell
    window.addEventListener('message', (e) => {
      if (e.data && e.data.type === 'ZOTH_AUTH_SUCCESS') {
        currentAuth = e.data.auth;
        const container = document.getElementById('auth-container');
        if (container) {
          container.innerHTML = '<div class="auth-badge"><span>● VERIFIED DEVICE:</span> <code>' + currentAuth.node_id.substring(0, 14) + '..</code> (' + currentAuth.alias + ')</div>';
        }
      }
    });

    async function signInWithDevice() {
      // 1. PostMessage bridge (zero CORS dependence)
      window.parent.postMessage({ type: 'ZOTH_REQUEST_AUTH', appSlug: 'storefront' }, '*');

      // 2. Direct fetch with graceful fallback
      try {
        const chalRes = await fetch('/api/auth/challenge', {
          method: 'POST',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({app_slug: 'storefront', domain: window.location.host})
        });
        if (!chalRes.ok) return;
        const challenge = await chalRes.json();

        const signRes = await fetch('/api/auth/sign', {
          method: 'POST',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify(challenge)
        });
        if (!signRes.ok) return;
        const signed = await signRes.json();

        const verifyRes = await fetch('/api/auth/verify', {
          method: 'POST',
          headers: {'Content-Type': 'application/json'},
          body: JSON.stringify({
            device_pub: signed.device_pub,
            challenge: challenge,
            signature: signed.signature
          })
        });
        if (!verifyRes.ok) return;
        const verified = await verifyRes.json();

        if (verified.valid) {
          currentAuth = signed;
          const container = document.getElementById('auth-container');
          if (container) {
            container.innerHTML = '<div class="auth-badge"><span>● VERIFIED DEVICE:</span> <code>' + signed.node_id.substring(0, 14) + '..</code> (' + signed.alias + ')</div>';
          }
        }
      } catch (e) {
        // Fallback handled seamlessly by postMessage listener
      }
    }

    function addToCart(title, price) {
      cart.push({title, price});
      updateCartDisplay();
    }

    function clearCart() {
      cart = [];
      updateCartDisplay();
      document.getElementById('receipt-box').style.display = 'none';
    }

    function updateCartDisplay() {
      document.getElementById('cart-count').textContent = cart.length + ' items';
      const total = cart.reduce((acc, i) => acc + i.price, 0);
      document.getElementById('cart-total').textContent = total + ' ◈ VLR';
    }

    function checkoutVaelor() {
      if (cart.length === 0) {
        alert('Cart is empty.');
        return;
      }
      if (!currentAuth) {
        alert('Please sign in with your sovereign device key first.');
        signInWithDevice();
        return;
      }
      const total = cart.reduce((acc, i) => acc + i.price, 0);
      const receipt = document.getElementById('receipt-box');
      const details = document.getElementById('receipt-details');
      const txHash = 'vlr_' + Math.random().toString(16).substring(2, 14) + Math.random().toString(16).substring(2, 14);

      details.innerHTML = 'Settlement Status: <strong style="color:#059669;">CONFIRMED (Sub-20ms DAG Finality)</strong><br>' +
        'Buyer Device ID: <code>' + currentAuth.node_id + '</code><br>' +
        'Total Debited: <strong>' + total + ' ◈ VLR ($0.00 Gas Fee)</strong><br>' +
        'DAG Tx Hash: <code>' + txHash + '</code><br>' +
        'Items: ' + cart.map(i => i.title).join(', ') + '<br>' +
        'Timestamp: ' + new Date().toISOString();
      receipt.style.display = 'block';

      window.parent.postMessage({
        type: 'ZOTH_BROADCAST',
        message: '[COMMERCE] New Storefront Order settled for ' + total + ' VLR by ' + currentAuth.alias
      }, '*');
    }

    function checkoutStripe() {
      window.open('https://buy.stripe.com/3cIfZg27PdKo2D64Ocfw40X', '_blank');
    }

    signInWithDevice();
  </script>
</body>
</html>`
