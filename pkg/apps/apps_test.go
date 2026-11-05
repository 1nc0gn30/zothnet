package apps

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/1nc0gn30/zothnet/pkg/identity"
)

func createTestIdentity(t *testing.T) *identity.Identity {
	t.Helper()
	id, err := identity.Generate("test-node")
	if err != nil {
		t.Fatalf("failed to generate test identity: %v", err)
	}
	return id
}

func TestManager_SeedDefaultApps(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "zothnet_apps_test_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	id := createTestIdentity(t)
	mgr, err := NewManager(id, tempDir)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	expectedSlugs := []string{
		"welcome",
		"ghost-notes",
		"mesh-board",
		"storefront",
		"zoth-drive",
		"zoth-radio",
		"zoth-chat",
		"zoth-wallet",
		"names",
		"zoth-vault",
		"zoth-pub",
	}

	for _, slug := range expectedSlugs {
		appDir := filepath.Join(tempDir, slug)
		if _, err := os.Stat(appDir); os.IsNotExist(err) {
			t.Errorf("expected seeded app directory %s was not created", slug)
		}

		indexPath := filepath.Join(appDir, "index.html")
		if _, err := os.Stat(indexPath); os.IsNotExist(err) {
			t.Errorf("expected index.html for %s does not exist", slug)
		}

		manifestPath := filepath.Join(appDir, "manifest.json")
		if _, err := os.Stat(manifestPath); os.IsNotExist(err) {
			t.Errorf("expected manifest.json for %s does not exist", slug)
		}
	}

	apps, err := mgr.List()
	if err != nil {
		t.Fatalf("mgr.List failed: %v", err)
	}

	if len(apps) < 11 {
		t.Errorf("expected at least 11 apps, got %d", len(apps))
	}

	foundDrive := false
	foundRadio := false
	foundChat := false
	foundWallet := false
	foundNames := false
	foundVault := false
	foundPub := false
	for _, a := range apps {
		if a.Slug == "zoth-drive" {
			foundDrive = true
			if a.Name != "ZothDrive Vault" {
				t.Errorf("unexpected name for zoth-drive: %s", a.Name)
			}
			if a.IconBraille != "💾" {
				t.Errorf("unexpected icon for zoth-drive: %s", a.IconBraille)
			}
		}
		if a.Slug == "zoth-radio" {
			foundRadio = true
			if a.Name != "ZothRadio Darknet Synth" {
				t.Errorf("unexpected name for zoth-radio: %s", a.Name)
			}
			if a.IconBraille != "📻" {
				t.Errorf("unexpected icon for zoth-radio: %s", a.IconBraille)
			}
		}
		if a.Slug == "zoth-chat" {
			foundChat = true
			if a.Name != "ZothChat E2EE Messenger" {
				t.Errorf("unexpected name for zoth-chat: %s", a.Name)
			}
			if a.IconBraille != "💬" {
				t.Errorf("unexpected icon for zoth-chat: %s", a.IconBraille)
			}
		}
		if a.Slug == "zoth-wallet" {
			foundWallet = true
			if a.Name != "ZothWallet & DAG Explorer" {
				t.Errorf("unexpected name for zoth-wallet: %s", a.Name)
			}
			if a.IconBraille != "◈" {
				t.Errorf("unexpected icon for zoth-wallet: %s", a.IconBraille)
			}
		}
		if a.Slug == "names" {
			foundNames = true
			if a.Name != "ZNS Sovereign Name Service" {
				t.Errorf("unexpected name for names: %s", a.Name)
			}
			if a.IconBraille != "🏷️" {
				t.Errorf("unexpected icon for names: %s", a.IconBraille)
			}
		}
		if a.Slug == "zoth-vault" {
			foundVault = true
			if a.Name != "ZothVault Sovereign Vault" {
				t.Errorf("unexpected name for zoth-vault: %s", a.Name)
			}
			if a.IconBraille != "🔐" {
				t.Errorf("unexpected icon for zoth-vault: %s", a.IconBraille)
			}
		}
		if a.Slug == "zoth-pub" {
			foundPub = true
			if a.Name != "ZothPub Sovereign Press" {
				t.Errorf("unexpected name for zoth-pub: %s", a.Name)
			}
			if a.IconBraille != "¶" {
				t.Errorf("unexpected icon for zoth-pub: %s", a.IconBraille)
			}
		}
	}

	if !foundPub {
		t.Errorf("expected zoth-pub was not found in seeded apps")
	}

	if !foundDrive {
		t.Errorf("zoth-drive not found in mgr.List()")
	}
	if !foundRadio {
		t.Errorf("zoth-radio not found in mgr.List()")
	}
	if !foundChat {
		t.Errorf("zoth-chat not found in mgr.List()")
	}
	if !foundWallet {
		t.Errorf("zoth-wallet not found in mgr.List()")
	}
	if !foundNames {
		t.Errorf("names not found in mgr.List()")
	}
	if !foundVault {
		t.Errorf("zoth-vault not found in mgr.List()")
	}
}

func TestManager_Search_ZothDrive(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "zothnet_apps_search_drive_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	id := createTestIdentity(t)
	mgr, err := NewManager(id, tempDir)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	queries := []string{"drive", "vault", "encrypt", "1280", "cid", "chunk"}
	for _, q := range queries {
		results, err := mgr.Search(q)
		if err != nil {
			t.Fatalf("Search(%q) failed: %v", q, err)
		}

		matched := false
		for _, r := range results {
			if r.Slug == "zoth-drive" || strings.Contains(strings.ToLower(r.Title), "drive") {
				matched = true
				break
			}
		}
		if !matched {
			t.Errorf("query %q did not match zoth-drive in results", q)
		}
	}
}

func TestManager_Search_ZothRadio(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "zothnet_apps_search_radio_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	id := createTestIdentity(t)
	mgr, err := NewManager(id, tempDir)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	queries := []string{"radio", "synth", "drone", "webaudio", "visualizer", "oscilloscope"}
	for _, q := range queries {
		results, err := mgr.Search(q)
		if err != nil {
			t.Fatalf("Search(%q) failed: %v", q, err)
		}

		matched := false
		for _, r := range results {
			if r.Slug == "zoth-radio" || strings.Contains(strings.ToLower(r.Title), "radio") {
				matched = true
				break
			}
		}
		if !matched {
			t.Errorf("query %q did not match zoth-radio in results", q)
		}
	}
}

func TestManager_Search_ZothChat(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "zothnet_apps_search_chat_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	id := createTestIdentity(t)
	mgr, err := NewManager(id, tempDir)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	queries := []string{"chat", "messenger", "e2ee", "sphinx", "burn", "panic"}
	for _, q := range queries {
		results, err := mgr.Search(q)
		if err != nil {
			t.Fatalf("Search(%q) failed: %v", q, err)
		}

		matched := false
		for _, r := range results {
			if r.Slug == "zoth-chat" || strings.Contains(strings.ToLower(r.Title), "chat") {
				matched = true
				break
			}
		}
		if !matched {
			t.Errorf("query %q did not match zoth-chat in results", q)
		}
	}
}

func TestManager_Search_StorefrontCatalog(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "zothnet_apps_storefront_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	id := createTestIdentity(t)
	mgr, err := NewManager(id, tempDir)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	// Search for the Storefront catalog items
	results, err := mgr.Search("ZothDrive Encrypted Vault")
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}

	foundProduct := false
	for _, r := range results {
		if r.Type == "product" && strings.Contains(r.Title, "ZothDrive") {
			foundProduct = true
			if !strings.Contains(r.Price, "FREE") {
				t.Errorf("expected free price for ZothDrive product, got: %s", r.Price)
			}
			break
		}
	}
	if !foundProduct {
		t.Errorf("ZothDrive product not found in storefront catalog search")
	}

	resultsRadio, err := mgr.Search("ZothRadio Darknet Synth")
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}

	foundRadioProduct := false
	for _, r := range resultsRadio {
		if r.Type == "product" && strings.Contains(r.Title, "ZothRadio") {
			foundRadioProduct = true
			if !strings.Contains(r.Price, "FREE") {
				t.Errorf("expected free price for ZothRadio product, got: %s", r.Price)
			}
			break
		}
	}
	if !foundRadioProduct {
		t.Errorf("ZothRadio product not found in storefront catalog search")
	}
}

func TestManager_ServeHTTP(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "zothnet_apps_serve_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	id := createTestIdentity(t)
	mgr, err := NewManager(id, tempDir)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	// Test serving zoth-drive
	reqDrive := httptest.NewRequest("GET", "/apps/zoth-drive/", nil)
	rrDrive := httptest.NewRecorder()
	mgr.ServeHTTP(rrDrive, reqDrive)

	if rrDrive.Code != http.StatusOK {
		t.Errorf("expected 200 OK for /apps/zoth-drive/, got %d", rrDrive.Code)
	}
	if !strings.Contains(rrDrive.Body.String(), "ZOTHDRIVE") {
		t.Errorf("expected response to contain ZOTHDRIVE")
	}
	if rrDrive.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("missing nosniff header")
	}

	// Test serving zoth-radio
	reqRadio := httptest.NewRequest("GET", "/apps/zoth-radio/", nil)
	rrRadio := httptest.NewRecorder()
	mgr.ServeHTTP(rrRadio, reqRadio)

	if rrRadio.Code != http.StatusOK {
		t.Errorf("expected 200 OK for /apps/zoth-radio/, got %d", rrRadio.Code)
	}
	if !strings.Contains(rrRadio.Body.String(), "ZOTHRADIO") {
		t.Errorf("expected response to contain ZOTHRADIO")
	}

	// Test serving zoth-chat
	reqChat := httptest.NewRequest("GET", "/apps/zoth-chat/", nil)
	rrChat := httptest.NewRecorder()
	mgr.ServeHTTP(rrChat, reqChat)

	if rrChat.Code != http.StatusOK {
		t.Errorf("expected 200 OK for /apps/zoth-chat/, got %d", rrChat.Code)
	}
	if !strings.Contains(rrChat.Body.String(), "ZothChat") {
		t.Errorf("expected response to contain ZothChat")
	}

	// Test serving zoth-wallet
	reqWallet := httptest.NewRequest("GET", "/apps/zoth-wallet/", nil)
	rrWallet := httptest.NewRecorder()
	mgr.ServeHTTP(rrWallet, reqWallet)

	if rrWallet.Code != http.StatusOK {
		t.Errorf("expected 200 OK for /apps/zoth-wallet/, got %d", rrWallet.Code)
	}
	if !strings.Contains(rrWallet.Body.String(), "ZothWallet") {
		t.Errorf("expected response to contain ZothWallet")
	}

	// Test serving names
	reqNames := httptest.NewRequest("GET", "/apps/names/", nil)
	rrNames := httptest.NewRecorder()
	mgr.ServeHTTP(rrNames, reqNames)

	if rrNames.Code != http.StatusOK {
		t.Errorf("expected 200 OK for /apps/names/, got %d", rrNames.Code)
	}
	if !strings.Contains(rrNames.Body.String(), "SOVEREIGN NAME SERVICE") {
		t.Errorf("expected response to contain SOVEREIGN NAME SERVICE")
	}
}

func TestManager_Search_ZothWallet(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "zothnet_apps_search_wallet_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	id := createTestIdentity(t)
	mgr, err := NewManager(id, tempDir)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	results, err := mgr.Search("vaelor")
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}

	foundWallet := false
	for _, r := range results {
		if r.Slug == "zoth-wallet" {
			foundWallet = true
			if !strings.Contains(r.Title, "ZothWallet") {
				t.Errorf("expected title to contain ZothWallet, got: %s", r.Title)
			}
			break
		}
	}
	if !foundWallet {
		t.Errorf("zoth-wallet was not found searching for 'vaelor'")
	}
}

func TestManager_Search_ZNS(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "zothnet_apps_search_zns_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	id := createTestIdentity(t)
	mgr, err := NewManager(id, tempDir)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	results, err := mgr.Search("domain")
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}

	foundZNS := false
	for _, r := range results {
		if r.Slug == "names" {
			foundZNS = true
			if !strings.Contains(r.Title, "Sovereign Name Service") {
				t.Errorf("expected title to contain Sovereign Name Service, got: %s", r.Title)
			}
			break
		}
	}
	if !foundZNS {
		t.Errorf("names was not found searching for 'domain'")
	}
}

func TestManager_Search_ZothVault(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "zothnet_apps_search_vault_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	id := createTestIdentity(t)
	mgr, err := NewManager(id, tempDir)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	queries := []string{"vault", "aes", "credentials", "notebook", "secrets"}
	for _, q := range queries {
		results, err := mgr.Search(q)
		if err != nil {
			t.Fatalf("Search failed for query %q: %v", q, err)
		}
		found := false
		for _, r := range results {
			if r.Slug == "zoth-vault" {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("zoth-vault was not found searching for %q", q)
		}
	}
}

func TestManager_Search_ZothPub(t *testing.T) {
	tempDir, err := os.MkdirTemp("", "zothnet_apps_search_pub_*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tempDir)

	id := createTestIdentity(t)
	mgr, err := NewManager(id, tempDir)
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}

	queries := []string{"pub", "press", "markdown", "publishing", "reader"}
	for _, q := range queries {
		results, err := mgr.Search(q)
		if err != nil {
			t.Fatalf("Search failed for query %q: %v", q, err)
		}
		found := false
		for _, r := range results {
			if r.Slug == "zoth-pub" {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("zoth-pub was not found searching for %q", q)
		}
	}
}
