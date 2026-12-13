package mcp

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/1nc0gn30/zothnet/pkg/identity"
)

func TestMCPServer_InitializeAndToolsList(t *testing.T) {
	id, err := identity.Generate("TestAgent")
	if err != nil {
		t.Fatalf("failed to create identity: %v", err)
	}

	srv := NewServer(id, "http://127.0.0.1:9900")

	// 1. Test initialize
	initReq := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}` + "\n"
	// 2. Test tools/list
	listReq := `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}` + "\n"
	// 3. Test ping
	pingReq := `{"jsonrpc":"2.0","id":3,"method":"ping","params":{}}` + "\n"

	input := initReq + listReq + pingReq
	var output bytes.Buffer

	err = srv.RunWithIO(strings.NewReader(input), &output)
	if err != nil {
		t.Fatalf("RunWithIO returned error: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(output.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 responses, got %d. Output: %s", len(lines), output.String())
	}

	// Verify line 1 (initialize)
	var resp1 JSONRPCResponse
	if err := json.Unmarshal([]byte(lines[0]), &resp1); err != nil {
		t.Fatalf("failed to parse init resp: %v", err)
	}
	if resp1.Error != nil {
		t.Fatalf("unexpected error in init: %v", resp1.Error)
	}
	initMap := resp1.Result.(map[string]interface{})
	if initMap["protocolVersion"] != "2024-11-05" {
		t.Errorf("unexpected protocolVersion: %v", initMap["protocolVersion"])
	}

	// Verify line 2 (tools/list)
	var resp2 JSONRPCResponse
	if err := json.Unmarshal([]byte(lines[1]), &resp2); err != nil {
		t.Fatalf("failed to parse tools/list resp: %v", err)
	}
	toolsMap := resp2.Result.(map[string]interface{})
	toolsList := toolsMap["tools"].([]interface{})
	if len(toolsList) < 10 {
		t.Errorf("expected at least 10 tools, got %d", len(toolsList))
	}

	// Verify line 3 (ping)
	var resp3 JSONRPCResponse
	if err := json.Unmarshal([]byte(lines[2]), &resp3); err != nil {
		t.Fatalf("failed to parse ping resp: %v", err)
	}
	if resp3.Error != nil {
		t.Errorf("ping returned error: %v", resp3.Error)
	}
}

func TestMCPServer_ExecuteToolOfflineFallback(t *testing.T) {
	id, err := identity.Generate("FallbackNode")
	if err != nil {
		t.Fatalf("failed to create identity: %v", err)
	}

	// Point to unreachable port
	srv := NewServer(id, "http://127.0.0.1:49999")

	callReq := `{"jsonrpc":"2.0","id":42,"method":"tools/call","params":{"name":"zothnet_status","arguments":{}}}` + "\n"
	var output bytes.Buffer

	err = srv.RunWithIO(strings.NewReader(callReq), &output)
	if err != nil {
		t.Fatalf("RunWithIO returned error: %v", err)
	}

	var resp JSONRPCResponse
	if err := json.Unmarshal([]byte(strings.TrimSpace(output.String())), &resp); err != nil {
		t.Fatalf("failed to parse tool call resp: %v", err)
	}

	resultMap := resp.Result.(map[string]interface{})
	contentList := resultMap["content"].([]interface{})
	if len(contentList) == 0 {
		t.Fatalf("expected content in tool result")
	}
	firstContent := contentList[0].(map[string]interface{})
	text := firstContent["text"].(string)
	if !strings.Contains(text, "FallbackNode") && !strings.Contains(text, "Daemon Offline") {
		t.Errorf("expected fallback text with node alias, got: %s", text)
	}
}

func TestMCPServer_OnionAndCoreToolsRoutes(t *testing.T) {
	id, err := identity.Generate("MCPOperator")
	if err != nil {
		t.Fatalf("failed to generate identity: %v", err)
	}

	hitPaths := make(map[string]string)
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hitPaths[r.Method+" "+r.URL.Path] = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer mock.Close()

	srv := NewServer(id, mock.URL)
	reqs := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"zothnet_peers","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"zothnet_gossip_publish","arguments":{"topic":"dev","message":"hello"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"zothnet_zns_resolve","arguments":{"domain":"vault.zoth"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"zothnet_zns_register","arguments":{"domain":"agent.zoth","destination":"zoth://radar"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"zothnet_cas_publish","arguments":{"filename":"note.txt","content":"abc"}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"zothnet_cas_fetch","arguments":{"cid":"zoth:cid:abc"}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"zothnet_circuits","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"zothnet_isolate_domain","arguments":{"domain":"vault.zoth"}}}`,
		`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"zothnet_circuit_config","arguments":{"hop_mode":"5hop"}}}`,
		`{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"zothnet_new_identity","arguments":{}}}`,
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := srv.RunWithIO(strings.NewReader(reqs), &out); err != nil {
		t.Fatalf("RunWithIO failed: %v", err)
	}

	expectedRoutes := []string{
		"GET /api/peers",
		"POST /api/topics",
		"GET /api/resolve",
		"POST /api/names",
		"POST /api/blocks/publish",
		"GET /api/blocks/swarm/fetch",
		"GET /api/circuits",
		"POST /api/circuits/isolate",
		"POST /api/circuits/config",
		"POST /api/circuits/new-identity",
	}
	for _, rt := range expectedRoutes {
		if _, ok := hitPaths[rt]; !ok {
			t.Errorf("expected MCP tool to call %s, observed: %v", rt, hitPaths)
		}
	}
}
