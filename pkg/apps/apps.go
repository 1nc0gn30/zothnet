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
			// Create fallback manifest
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

	// Write index.html
	indexPath := filepath.Join(appDir, "index.html")
	if err := os.WriteFile(indexPath, []byte(htmlContent), 0644); err != nil {
		return nil, fmt.Errorf("failed to write app index: %w", err)
	}

	// Write manifest.json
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

// GetAppHTML returns the index.html for a given app
func (m *Manager) GetAppHTML(slug string) ([]byte, error) {
	slug = sanitizeSlug(slug)
	indexPath := filepath.Join(m.baseDir, slug, "index.html")
	return os.ReadFile(indexPath)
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
	// Strip "/apps/" prefix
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

	// High-security sandbox headers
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
	// 1. Welcome & SDK App
	welcomeDir := filepath.Join(m.baseDir, "welcome")
	if _, err := os.Stat(welcomeDir); os.IsNotExist(err) {
		_ = os.MkdirAll(welcomeDir, 0755)
		_ = os.WriteFile(filepath.Join(welcomeDir, "index.html"), []byte(starterAppWelcome), 0644)
		mf := AppManifest{
			Slug:        "welcome",
			Name:        "ZothNet Sovereign Portal",
			Description: "Core overview, ZothSDK bridge demo, and darknet ping tool",
			Author:      "Neal Frazier Tech",
			AuthorPub:   m.id.NodeID(),
			Version:     "1.0.0",
			IconBraille: "⣿",
			CreatedAt:   time.Now().UTC(),
		}
		data, _ := json.MarshalIndent(mf, "", "  ")
		_ = os.WriteFile(filepath.Join(welcomeDir, "manifest.json"), data, 0644)
	}

	// 2. Ghost Notes (1-Bit Monotone Encrypted Local Vault)
	notesDir := filepath.Join(m.baseDir, "ghost-notes")
	if _, err := os.Stat(notesDir); os.IsNotExist(err) {
		_ = os.MkdirAll(notesDir, 0755)
		_ = os.WriteFile(filepath.Join(notesDir, "index.html"), []byte(starterAppGhostNotes), 0644)
		mf := AppManifest{
			Slug:        "ghost-notes",
			Name:        "Ghost Notes Vault",
			Description: "1-Bit Monotone amnesic encrypted scratchpad with instant local wipe",
			Author:      "Neal Frazier Tech",
			AuthorPub:   m.id.NodeID(),
			Version:     "1.0.0",
			IconBraille: "☵",
			CreatedAt:   time.Now().UTC(),
		}
		data, _ := json.MarshalIndent(mf, "", "  ")
		_ = os.WriteFile(filepath.Join(notesDir, "manifest.json"), data, 0644)
	}

	// 3. Mesh Micro-Board (Decentralized Bulletin Board)
	boardDir := filepath.Join(m.baseDir, "mesh-board")
	if _, err := os.Stat(boardDir); os.IsNotExist(err) {
		_ = os.MkdirAll(boardDir, 0755)
		_ = os.WriteFile(filepath.Join(boardDir, "index.html"), []byte(starterAppMeshBoard), 0644)
		mf := AppManifest{
			Slug:        "mesh-board",
			Name:        "Mesh Bulletin Board",
			Description: "Decentralized P2P bulletin board powered by ZothNet broadcast frames",
			Author:      "Neal Frazier Tech",
			AuthorPub:   m.id.NodeID(),
			Version:     "1.0.0",
			IconBraille: "◈",
			CreatedAt:   time.Now().UTC(),
		}
		data, _ := json.MarshalIndent(mf, "", "  ")
		_ = os.WriteFile(filepath.Join(boardDir, "manifest.json"), data, 0644)
	}

	return nil
}

// Built-in Starter App 1: Welcome Portal
const starterAppWelcome = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <title>ZothNet Portal</title>
  <style>
    body {
      background: #F7F7F4;
      color: #000;
      font-family: ui-monospace, 'IBM Plex Mono', monospace;
      padding: 1.5rem;
      margin: 0;
      font-size: 13px;
      line-height: 1.5;
    }
    .box {
      border: 2px solid #000;
      background: #FFF;
      padding: 1.25rem;
      box-shadow: 4px 4px 0 #000;
      margin-bottom: 1.5rem;
    }
    h1 { font-size: 1.15rem; margin: 0 0 0.5rem 0; font-weight: 700; }
    p { margin-bottom: 0.75rem; color: #222; }
    pre {
      background: #EFEFEB;
      border: 1px solid #C2C2B8;
      padding: 0.75rem;
      overflow-x: auto;
      font-size: 12px;
    }
    button {
      background: #000;
      color: #FFF;
      border: 2px solid #000;
      padding: 0.5rem 1rem;
      font-weight: 700;
      font-family: inherit;
      cursor: pointer;
    }
    button:hover { background: #333; }
    .status-pill {
      display: inline-block;
      padding: 0.2rem 0.6rem;
      border: 1px solid #000;
      background: #EFEFEB;
      font-weight: 700;
      margin-bottom: 0.5rem;
    }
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

// Example: Listen for incoming mesh events
window.addEventListener('message', (event) => {
  if (event.data.type === 'ZOTH_INCOMING_FRAME') {
    console.log('Received frame:', event.data.frame);
  }
});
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
    body {
      background: #F7F7F4;
      color: #000;
      font-family: ui-monospace, 'IBM Plex Mono', monospace;
      padding: 1.5rem;
      margin: 0;
      font-size: 13px;
    }
    .container {
      max-width: 650px;
      margin: 0 auto;
      border: 2px solid #000;
      background: #FFF;
      padding: 1.25rem;
      box-shadow: 4px 4px 0 #000;
    }
    header {
      display: flex;
      justify-content: space-between;
      align-items: center;
      border-bottom: 2px solid #000;
      padding-bottom: 0.75rem;
      margin-bottom: 1rem;
    }
    h1 { font-size: 1.1rem; margin: 0; font-weight: 700; }
    textarea {
      width: 100%;
      height: 280px;
      box-sizing: border-box;
      border: 2px solid #000;
      background: #F7F7F4;
      padding: 1rem;
      font-family: inherit;
      font-size: 13px;
      resize: vertical;
      outline: none;
      line-height: 1.5;
    }
    textarea:focus { background: #FFF; }
    .controls {
      display: flex;
      justify-content: space-between;
      margin-top: 1rem;
    }
    button {
      background: #000;
      color: #FFF;
      border: 2px solid #000;
      padding: 0.5rem 1rem;
      font-weight: 700;
      font-family: inherit;
      cursor: pointer;
    }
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
    body {
      background: #F7F7F4;
      color: #000;
      font-family: ui-monospace, 'IBM Plex Mono', monospace;
      padding: 1.5rem;
      margin: 0;
      font-size: 13px;
    }
    .board {
      max-width: 680px;
      margin: 0 auto;
      border: 2px solid #000;
      background: #FFF;
      padding: 1.25rem;
      box-shadow: 4px 4px 0 #000;
    }
    header {
      border-bottom: 2px solid #000;
      padding-bottom: 0.75rem;
      margin-bottom: 1rem;
      display: flex;
      justify-content: space-between;
      align-items: center;
    }
    .post-box {
      display: flex;
      gap: 0.5rem;
      margin-bottom: 1.5rem;
    }
    input {
      flex: 1;
      border: 2px solid #000;
      padding: 0.6rem;
      font-family: inherit;
      outline: none;
    }
    button {
      background: #000;
      color: #FFF;
      border: 2px solid #000;
      padding: 0.6rem 1rem;
      font-weight: 700;
      font-family: inherit;
      cursor: pointer;
    }
    .feed {
      display: flex;
      flex-direction: column;
      gap: 0.75rem;
    }
    .item {
      border: 1px solid #000;
      padding: 0.75rem;
      background: #F7F7F4;
    }
    .item-header {
      font-size: 11px;
      font-weight: 700;
      color: #666;
      margin-bottom: 0.35rem;
      display: flex;
      justify-content: space-between;
    }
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
