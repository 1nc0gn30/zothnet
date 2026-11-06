package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/1nc0gn30/zothnet/pkg/identity"
	"github.com/1nc0gn30/zothnet/pkg/mcp"
	"github.com/1nc0gn30/zothnet/pkg/mesh"
	"github.com/1nc0gn30/zothnet/pkg/web"
)

const version = "1.2.0"

func printBanner() {
	banner := `
  ███████╗ ██████╗ ████████╗██╗  ██╗███╗   ██╗███████╗████████╗
  ╚══███╔╝██╔═══██╗╚══██╔══╝██║  ██║████╗  ██║██╔════╝╚══██╔══╝
    ███╔╝ ██║   ██║   ██║   ███████║██╔██╗ ██║█████╗     ██║   
   ███╔╝  ██║   ██║   ██║   ██╔══██║██║╚██╗██║██╔══╝     ██║   
  ███████╗╚██████╔╝   ██║   ██║  ██║██║ ╚████║███████╗   ██║   
  ╚══════╝ ╚═════╝    ╚═╝   ╚═╝  ╚═╝╚═╝  ╚═══╝╚══════╝   ╚═╝   
    Sovereign Darknet Mesh • Zero-DNS • Sphinx Mixnet • v%s
`
	fmt.Printf(banner, version)
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "id":
			isJSON := hasFlag("--json")
			runID(isJSON)
			return
		case "status":
			isJSON := hasFlag("--json")
			runStatus(isJSON)
			return
		case "mcp":
			runMCP()
			return
		case "--json":
			runStatus(true)
			return
		case "version", "--version", "-v":
			fmt.Printf("ZothNet v%s (Engineered by NullAI Platform • @1nc0gn30)\n", version)
			return
		case "help", "--help", "-h":
			printHelp()
			return
		}
	}

	runDaemon()
}

func hasFlag(flagName string) bool {
	for _, arg := range os.Args {
		if arg == flagName {
			return true
		}
	}
	return false
}

func runID(isJSON bool) {
	home, _ := os.UserHomeDir()
	idPath := filepath.Join(home, ".zothnet", "identity.json")
	id, err := identity.LoadOrGenerate(idPath, "")
	if err != nil {
		log.Fatalf("Failed to load identity: %v", err)
	}

	if isJSON {
		data, _ := json.MarshalIndent(map[string]interface{}{
			"tool":          "zothnet",
			"version":       version,
			"alias":         id.Alias,
			"node_address":  id.NodeID(),
			"short_id":      id.ShortID(),
			"fingerprint":   id.Fingerprint(),
			"box_pubkey":    id.BoxPubHex,
			"sign_pubkey":   id.SignPubHex,
			"identity_file": idPath,
		}, "", "  ")
		fmt.Println(string(data))
		return
	}

	fmt.Println("==================================================")
	fmt.Println("           ZOTHNET SOVEREIGN NODE IDENTITY        ")
	fmt.Println("==================================================")
	fmt.Printf("Alias:       %s\n", id.Alias)
	fmt.Printf("Node Address:%s\n", id.NodeID())
	fmt.Printf("Short ID:    %s\n", id.ShortID())
	fmt.Printf("Fingerprint: %s\n", id.Fingerprint())
	fmt.Printf("Box Pubkey:  %s\n", id.BoxPubHex)
	fmt.Printf("Sign Pubkey: %s\n", id.SignPubHex)
	fmt.Printf("Identity File: %s\n", idPath)
	fmt.Println("==================================================")
}

func runStatus(isJSON bool) {
	// Try to query local daemon status via REST endpoint
	client := http.Client{Timeout: 500 * time.Millisecond}
	resp, err := client.Get("http://127.0.0.1:9900/api/status")
	if err == nil && resp.StatusCode == http.StatusOK {
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err == nil {
			if isJSON {
				var parsed map[string]interface{}
				if err := json.Unmarshal(body, &parsed); err == nil {
					parsed["version"] = version
					parsed["daemon_running"] = true
					out, _ := json.MarshalIndent(parsed, "", "  ")
					fmt.Println(string(out))
					return
				}
				fmt.Println(string(body))
				return
			}
			fmt.Println("==================================================")
			fmt.Println("           ZOTHNET LIVE DAEMON STATUS             ")
			fmt.Println("==================================================")
			fmt.Println(string(body))
			return
		}
	}

	// Daemon not reachable - report offline identity
	home, _ := os.UserHomeDir()
	idPath := filepath.Join(home, ".zothnet", "identity.json")
	id, err := identity.LoadOrGenerate(idPath, "")
	if err != nil {
		log.Fatalf("Failed to load identity: %v", err)
	}

	if isJSON {
		data, _ := json.MarshalIndent(map[string]interface{}{
			"tool":           "zothnet",
			"version":        version,
			"daemon_running": false,
			"status":         "offline (daemon not listening on :9900)",
			"alias":          id.Alias,
			"node_address":   id.NodeID(),
			"short_id":       id.ShortID(),
			"fingerprint":    id.Fingerprint(),
			"box_pubkey":     id.BoxPubHex,
			"sign_pubkey":    id.SignPubHex,
			"protocols": []string{
				"Sphinx 1280B Multi-Hop Mixnet",
				"Vaelor Feeless L1 DAG Account Lattice",
				"Kademlia DHT 256-Bit XOR Routing",
				"RFC 5389 STUN Reflexive WAN Mapping",
				"BitTorrent-Style CAS Parallel Swarm",
				"ZNS Sovereign Name Service",
			},
		}, "", "  ")
		fmt.Println(string(data))
		return
	}

	fmt.Println("==================================================")
	fmt.Println("           ZOTHNET OFFLINE NODE STATUS            ")
	fmt.Println("==================================================")
	fmt.Println("Daemon:      Offline (Run 'zothnet run' to start)")
	fmt.Printf("Alias:       %s\n", id.Alias)
	fmt.Printf("Node Address:%s\n", id.NodeID())
	fmt.Printf("Short ID:    %s\n", id.ShortID())
	fmt.Printf("Fingerprint: %s\n", id.Fingerprint())
	fmt.Println("==================================================")
}

func runMCP() {
	home, _ := os.UserHomeDir()
	idPath := filepath.Join(home, ".zothnet", "identity.json")
	id, err := identity.LoadOrGenerate(idPath, "")
	if err != nil {
		log.Fatalf("Failed to initialize identity for MCP: %v", err)
	}

	server := mcp.NewServer(id, "http://127.0.0.1:9900")
	if err := server.Run(); err != nil && err != io.EOF {
		log.Fatalf("MCP Server error: %v", err)
	}
}

func runDaemon() {
	fs := flag.NewFlagSet("zothnet", flag.ExitOnError)
	port := fs.Int("port", 42069, "UDP port for mesh listen & broadcast beaconing")
	webAddr := fs.String("web", "0.0.0.0:9900", "HTTP address for mobile web dashboard (or 'none' to disable)")
	alias := fs.String("alias", "", "Human-readable node nickname (default: hostname)")
	keyPath := fs.String("key", "", "Path to identity file (default: ~/.zothnet/identity.json)")
	connectPeer := fs.String("connect", "", "Optional initial remote peer to link with (IP:Port)")

	// Parse flags starting from os.Args[1] if no subcommand was consumed
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "run" {
		args = args[1:]
	}
	_ = fs.Parse(args)

	printBanner()

	// 1. Load or generate node identity
	id, err := identity.LoadOrGenerate(*keyPath, *alias)
	if err != nil {
		log.Fatalf("[FATAL] Failed to initialize node identity: %v", err)
	}

	fmt.Printf("[+] Node Alias:       %s\n", id.Alias)
	fmt.Printf("[+] Node ID (Address):%s\n", id.NodeID())
	fmt.Printf("[+] Short ID:         %s\n", id.ShortID())
	fmt.Printf("[+] Fingerprint:      %s\n", id.Fingerprint())

	// 2. Initialize Mesh Node
	node, err := mesh.NewNode(id, *port)
	if err != nil {
		log.Fatalf("[FATAL] Failed to configure mesh node: %v", err)
	}

	if err := node.Start(); err != nil {
		log.Fatalf("[FATAL] Failed to start mesh node: %v", err)
	}
	defer node.Stop()

	// Subscribe to default sovereign GossipSub channels
	_, _ = node.SubscribeTopic("general")
	_, _ = node.SubscribeTopic("dev")
	_, _ = node.SubscribeTopic("trade")

	// 3. Connect to initial peer if provided
	if *connectPeer != "" {
		go func() {
			fmt.Printf("[+] Probing manual peer link: %s...\n", *connectPeer)
			if err := node.ConnectManual(*connectPeer); err != nil {
				log.Printf("[-] Failed to link with %s: %v", *connectPeer, err)
			}
		}()
	}

	// 4. Start Embedded Mobile Web Dashboard
	if *webAddr != "none" {
		webServer := web.NewServer(node, *webAddr)
		if err := webServer.Start(); err != nil {
			log.Printf("[!] Failed to launch web dashboard on %s: %v", *webAddr, err)
		} else {
			fmt.Printf("[+] Mobile Web Dashboard: http://%s\n", *webAddr)
			fmt.Printf("    Open this URL on your phone's browser (or hotspot) to view mesh & chat live!\n")
		}
		defer webServer.Stop()
	}

	fmt.Println("\n[★] ZothNet mesh node running. Press Ctrl+C to terminate.")

	// Wait for termination signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	fmt.Println("\n[!] Shutting down ZothNet sovereign node...")
}

func printHelp() {
	printBanner()
	help := `Usage:
  zothnet [command] [options]

Commands:
  run [options]      Start the ZothNet mesh node daemon (default)
  id [--json]        Display this node's cryptographic keys and address
  status [--json]    Query status and live peer telemetry from local daemon
  mcp                Launch Model Context Protocol (MCP) JSON-RPC stdio server
  version            Print version information
  help               Show this help message

Options:
  --port <port>      Mesh UDP port for listening and beacons (default: 42069)
  --web <addr>       Mobile web dashboard address (default: 0.0.0.0:9900)
  --alias <name>     Custom node nickname (e.g. "Laptop-Main", "Pixel-7")
  --key <path>       Custom identity file path (default: ~/.zothnet/identity.json)
  --connect <ip:port> Initial remote peer endpoint to probe
  --json             Format output as machine-readable JSON (with id or status)

Examples:
  # Start mesh node daemon on laptop:
  zothnet run --alias "Laptop-Main"

  # Query node identity in JSON format:
  zothnet id --json

  # Query live mesh daemon status:
  zothnet status --json

  # Start node on phone (via Termux):
  zothnet-android-arm64 --alias "Phone-Alpha"
`
	fmt.Print(help)
}
