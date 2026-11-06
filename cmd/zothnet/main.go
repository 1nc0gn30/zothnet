package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/1nc0gn30/zothnet/pkg/identity"
	"github.com/1nc0gn30/zothnet/pkg/mcp"
	"github.com/1nc0gn30/zothnet/pkg/mesh"
	"github.com/1nc0gn30/zothnet/pkg/web"
)

const version = "1.2.1"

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
		case "peers", "peer":
			isJSON := hasFlag("--json")
			runPeers(isJSON)
			return
		case "send":
			runSend(os.Args[2:])
			return
		case "broadcast":
			runBroadcast(os.Args[2:])
			return
		case "zns":
			runZNS(os.Args[2:])
			return
		case "ledger":
			runLedger(os.Args[2:])
			return
		case "cas":
			runCAS(os.Args[2:])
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
	fmt.Println("Daemon:      Offline (Run 'zothnet run' or 'systemctl --user start zothnet')")
	fmt.Printf("Alias:       %s\n", id.Alias)
	fmt.Printf("Node Address:%s\n", id.NodeID())
	fmt.Printf("Short ID:    %s\n", id.ShortID())
	fmt.Printf("Fingerprint: %s\n", id.Fingerprint())
	fmt.Println("==================================================")
}

func runPeers(isJSON bool) {
	client := http.Client{Timeout: 1 * time.Second}
	resp, err := client.Get("http://127.0.0.1:9900/api/status")
	if err != nil || resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "[!] Error: ZothNet daemon is offline. Run 'zothnet run' first.")
		os.Exit(1)
	}
	defer resp.Body.Close()

	var status struct {
		PeerCount int `json:"peer_count"`
		Peers     []struct {
			ID        string  `json:"id"`
			Alias     string  `json:"alias"`
			Endpoint  string  `json:"endpoint"`
			LatencyMS float64 `json:"latency_ms"`
			IsActive  bool    `json:"is_active"`
		} `json:"peers"`
		PublicEndpoint string `json:"public_endpoint"`
		Stats          struct {
			PacketsSent int64 `json:"packets_sent"`
			PacketsRecv int64 `json:"packets_received"`
			BytesSent   int64 `json:"bytes_sent"`
			BytesRecv   int64 `json:"bytes_received"`
		} `json:"stats"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&status); err != nil {
		fmt.Fprintf(os.Stderr, "[!] Error parsing status JSON: %v\n", err)
		os.Exit(1)
	}

	if isJSON {
		out, _ := json.MarshalIndent(status, "", "  ")
		fmt.Println(string(out))
		return
	}

	fmt.Println("==================================================")
	fmt.Println("              ZOTHNET ACTIVE PEER MESH            ")
	fmt.Println("==================================================")
	fmt.Printf("Reflexive WAN:  %s\n", status.PublicEndpoint)
	fmt.Printf("Connected Peers:%d\n", status.PeerCount)
	fmt.Printf("Traffic Stats:  %d pkts sent (%d bytes) | %d pkts recv (%d bytes)\n",
		status.Stats.PacketsSent, status.Stats.BytesSent, status.Stats.PacketsRecv, status.Stats.BytesRecv)
	fmt.Println("--------------------------------------------------")
	if len(status.Peers) == 0 {
		fmt.Println("No remote peers currently paired. P2P discovery listening on UDP :42069.")
	} else {
		for i, p := range status.Peers {
			fmt.Printf("[%d] %-16s | %-21s | Ping: %5.1fms | %s\n", i+1, p.Alias, p.Endpoint, p.LatencyMS, p.ID)
		}
	}
	fmt.Println("==================================================")
}

func runSend(args []string) {
	if len(args) < 2 {
		fmt.Println("Usage: zothnet send <dest_node_or_#topic> <message>")
		fmt.Println("Example: zothnet send zoth:81d5bf... 'Encrypted sovereign payload'")
		fmt.Println("         zothnet send #trade 'VLR market order'")
		os.Exit(1)
	}
	dest := args[0]
	msg := strings.Join(args[1:], " ")

	payload, _ := json.Marshal(map[string]string{
		"dest_id": dest,
		"message": msg,
	})

	client := http.Client{Timeout: 3 * time.Second}
	resp, err := client.Post("http://127.0.0.1:9900/api/send", "application/json", bytes.NewBuffer(payload))
	if err != nil || resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "[!] Failed to send message over mesh: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	fmt.Printf("[+] Dispatched Sphinx 1280B onion frame to %s\n", dest)
	fmt.Printf("    Response: %s\n", string(body))
}

func runBroadcast(args []string) {
	if len(args) < 1 {
		fmt.Println("Usage: zothnet broadcast <message>")
		os.Exit(1)
	}
	msg := strings.Join(args, " ")
	runSend([]string{"#general", msg})
}

func runZNS(args []string) {
	if len(args) < 1 {
		fmt.Println("Usage: zothnet zns <lookup|register> [args]")
		fmt.Println("Examples:")
		fmt.Println("  zothnet zns lookup portal.zoth")
		fmt.Println("  zothnet zns register mynode.zoth zoth://welcome")
		os.Exit(1)
	}

	client := http.Client{Timeout: 2 * time.Second}

	switch args[0] {
	case "lookup", "resolve":
		if len(args) < 2 {
			fmt.Println("Usage: zothnet zns lookup <domain>")
			os.Exit(1)
		}
		domain := args[1]
		resp, err := client.Get("http://127.0.0.1:9900/api/resolve?name=" + url.QueryEscape(domain))
		if err != nil || resp.StatusCode != http.StatusOK {
			fmt.Fprintf(os.Stderr, "[!] Domain '%s' not found or daemon offline.\n", domain)
			os.Exit(1)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		var rec map[string]interface{}
		_ = json.Unmarshal(body, &rec)
		out, _ := json.MarshalIndent(rec, "", "  ")
		fmt.Println(string(out))

	case "register", "claim":
		if len(args) < 2 {
			fmt.Println("Usage: zothnet zns register <domain> [target_route]")
			os.Exit(1)
		}
		domain := args[1]
		route := "zoth://radar"
		if len(args) >= 3 {
			route = args[2]
		}
		payload, _ := json.Marshal(map[string]string{
			"domain":       domain,
			"target_route": route,
		})
		resp, err := client.Post("http://127.0.0.1:9900/api/names", "application/json", bytes.NewBuffer(payload))
		if err != nil || resp.StatusCode != http.StatusOK {
			fmt.Fprintf(os.Stderr, "[!] Failed to register domain '%s'\n", domain)
			os.Exit(1)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		fmt.Printf("[+] Successfully registered %s:\n%s\n", domain, string(body))

	default:
		fmt.Println("Unknown zns subcommand:", args[0])
		os.Exit(1)
	}
}

func runLedger(args []string) {
	if len(args) < 1 {
		fmt.Println("Usage: zothnet ledger <balance|faucet|transfer|history> [args]")
		os.Exit(1)
	}

	client := http.Client{Timeout: 3 * time.Second}

	switch args[0] {
	case "balance", "account":
		resp, err := client.Get("http://127.0.0.1:9900/api/ledger/account")
		if err != nil || resp.StatusCode != http.StatusOK {
			fmt.Fprintln(os.Stderr, "[!] Error: ZothNet daemon offline or ledger unavailable.")
			os.Exit(1)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		var acc map[string]interface{}
		_ = json.Unmarshal(body, &acc)
		fmt.Printf("Account: %v\n", acc["account"])
		fmt.Printf("Balance: %.2f ◈ VLR\n", acc["balance"])
		fmt.Printf("Nonce:   %v\n", acc["nonce"])

	case "faucet":
		amount := 50.0
		if len(args) >= 2 {
			if a, err := strconv.ParseFloat(args[1], 64); err == nil {
				amount = a
			}
		}
		payload, _ := json.Marshal(map[string]float64{"amount": amount})
		resp, err := client.Post("http://127.0.0.1:9900/api/ledger/faucet", "application/json", bytes.NewBuffer(payload))
		if err != nil || resp.StatusCode != http.StatusOK {
			fmt.Fprintln(os.Stderr, "[!] Faucet claim failed.")
			os.Exit(1)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		fmt.Printf("[+] Dispensed %.2f ◈ VLR from Testnet Faucet:\n%s\n", amount, string(body))

	case "transfer", "send":
		if len(args) < 3 {
			fmt.Println("Usage: zothnet ledger transfer <recipient_addr> <amount> [memo]")
			os.Exit(1)
		}
		recipient := args[1]
		amount, err := strconv.ParseFloat(args[2], 64)
		if err != nil || amount <= 0 {
			fmt.Fprintln(os.Stderr, "[!] Invalid amount")
			os.Exit(1)
		}
		memo := "CLI Vaelor Transfer"
		if len(args) >= 4 {
			memo = strings.Join(args[3:], " ")
		}
		payload, _ := json.Marshal(map[string]interface{}{
			"recipient": recipient,
			"amount":    amount,
			"memo":      memo,
		})
		resp, err := client.Post("http://127.0.0.1:9900/api/ledger/send", "application/json", bytes.NewBuffer(payload))
		if err != nil || resp.StatusCode != http.StatusOK {
			fmt.Fprintln(os.Stderr, "[!] Vaelor transfer failed.")
			os.Exit(1)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		fmt.Printf("[+] Settled Vaelor L1 DAG Transfer:\n%s\n", string(body))

	case "history":
		resp, err := client.Get("http://127.0.0.1:9900/api/ledger/history")
		if err != nil || resp.StatusCode != http.StatusOK {
			fmt.Fprintln(os.Stderr, "[!] Failed to query ledger history.")
			os.Exit(1)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		fmt.Println(string(body))

	default:
		fmt.Println("Unknown ledger command:", args[0])
		os.Exit(1)
	}
}

func runCAS(args []string) {
	if len(args) < 1 {
		fmt.Println("Usage: zothnet cas <stats|put|get> [args]")
		os.Exit(1)
	}

	client := http.Client{Timeout: 5 * time.Second}

	switch args[0] {
	case "stats":
		resp, err := client.Get("http://127.0.0.1:9900/api/blocks/stats")
		if err != nil || resp.StatusCode != http.StatusOK {
			fmt.Fprintln(os.Stderr, "[!] Storage daemon offline.")
			os.Exit(1)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		fmt.Println(string(body))

	case "put":
		if len(args) < 2 {
			fmt.Println("Usage: zothnet cas put <file_path>")
			os.Exit(1)
		}
		filePath := args[1]
		data, err := os.ReadFile(filePath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[!] Failed to read file %s: %v\n", filePath, err)
			os.Exit(1)
		}
		fileName := filepath.Base(filePath)
		reqURL := fmt.Sprintf("http://127.0.0.1:9900/api/blocks/publish?name=%s", url.QueryEscape(fileName))
		resp, err := client.Post(reqURL, "application/octet-stream", bytes.NewBuffer(data))
		if err != nil || resp.StatusCode != http.StatusOK {
			fmt.Fprintln(os.Stderr, "[!] Failed to publish file to CAS swarm.")
			os.Exit(1)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		fmt.Printf("[+] Successfully Chunked & Published to CAS Swarm:\n%s\n", string(body))

	case "get":
		if len(args) < 2 {
			fmt.Println("Usage: zothnet cas get <root_or_block_cid> [out_file]")
			os.Exit(1)
		}
		cid := args[1]
		resp, err := client.Get("http://127.0.0.1:9900/api/blocks/get?cid=" + url.QueryEscape(cid))
		if err != nil || resp.StatusCode != http.StatusOK {
			fmt.Fprintf(os.Stderr, "[!] Block/file %s not found in swarm.\n", cid)
			os.Exit(1)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		outFile := cid + ".bin"
		if len(args) >= 3 {
			outFile = args[2]
		}
		if err := os.WriteFile(outFile, data, 0644); err != nil {
			fmt.Fprintf(os.Stderr, "[!] Failed to write out file: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("[+] Retrieved %d bytes -> saved to %s\n", len(data), outFile)

	default:
		fmt.Println("Unknown cas subcommand:", args[0])
		os.Exit(1)
	}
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

	args := os.Args[1:]
	if len(args) > 0 && args[0] == "run" {
		args = args[1:]
	}
	_ = fs.Parse(args)

	printBanner()

	id, err := identity.LoadOrGenerate(*keyPath, *alias)
	if err != nil {
		log.Fatalf("[FATAL] Failed to initialize node identity: %v", err)
	}

	fmt.Printf("[+] Node Alias:       %s\n", id.Alias)
	fmt.Printf("[+] Node ID (Address):%s\n", id.NodeID())
	fmt.Printf("[+] Short ID:         %s\n", id.ShortID())
	fmt.Printf("[+] Fingerprint:      %s\n", id.Fingerprint())

	node, err := mesh.NewNode(id, *port)
	if err != nil {
		log.Fatalf("[FATAL] Failed to configure mesh node: %v", err)
	}

	if err := node.Start(); err != nil {
		log.Fatalf("[FATAL] Failed to start mesh node: %v", err)
	}
	defer node.Stop()

	_, _ = node.SubscribeTopic("general")
	_, _ = node.SubscribeTopic("dev")
	_, _ = node.SubscribeTopic("trade")

	if *connectPeer != "" {
		go func() {
			fmt.Printf("[+] Probing manual peer link: %s...\n", *connectPeer)
			if err := node.ConnectManual(*connectPeer); err != nil {
				log.Printf("[-] Failed to link with %s: %v", *connectPeer, err)
			}
		}()
	}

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

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	fmt.Println("\n[!] Shutting down ZothNet sovereign node...")
}

func printHelp() {
	printBanner()
	help := `Usage:
  zothnet [command] [options]

Core Commands:
  run [options]      Start the ZothNet mesh node daemon (default)
  id [--json]        Display this node's cryptographic keys and address
  status [--json]    Query status and live peer telemetry from local daemon
  peers [--json]     Display active peer table, latencies, and traffic stats
  send <dest> <msg>  Transmit anonymous 3-hop Sphinx onion packet directly
  broadcast <msg>    Publish a message to the public #general mesh topic
  mcp                Launch Model Context Protocol (MCP) JSON-RPC stdio server
  version            Print version information
  help               Show this help message

Sovereign Ecosystem Subcommands:
  zns lookup <domain>                 Resolve a .zoth domain to node route
  zns register <domain> [route]       Claim a decentralized sovereign domain
  ledger balance                      Check local Vaelor L1 DAG balance
  ledger faucet [amount]              Claim testnet ◈ VLR faucet funds
  ledger transfer <addr> <amt> [memo] Settle instant P2P feeless DAG payment
  cas stats                           Inspect Content-Addressed Storage blocks
  cas put <file>                      Chunk and publish file to local/mesh swarm
  cas get <cid> [out_file]            Fetch and reassemble file from swarm

Daemon Options:
  --port <port>      Mesh UDP port for listening and beacons (default: 42069)
  --web <addr>       Mobile web dashboard address (default: 0.0.0.0:9900)
  --alias <name>     Custom node nickname (e.g. "Laptop-Main", "Pixel-7")
  --key <path>       Custom identity file path (default: ~/.zothnet/identity.json)
  --connect <ip:port> Initial remote peer endpoint to probe
  --json             Format output as machine-readable JSON

Examples:
  zothnet peers
  zothnet send zoth:81d5bf241b152eaf... "Sovereign darknet message"
  zothnet broadcast "Greetings to all nodes"
  zothnet zns lookup portal.zoth
  zothnet ledger faucet 100.0
  zothnet ledger balance
  zothnet cas put whitepaper.pdf
`
	fmt.Print(help)
}
