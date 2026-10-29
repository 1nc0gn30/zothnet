package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/1nc0gn30/zothnet/pkg/identity"
	"github.com/1nc0gn30/zothnet/pkg/mesh"
	"github.com/1nc0gn30/zothnet/pkg/web"
)

const version = "0.1.0-alpha"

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
			runID()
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

func runID() {
	home, _ := os.UserHomeDir()
	idPath := filepath.Join(home, ".zothnet", "identity.json")
	id, err := identity.LoadOrGenerate(idPath, "")
	if err != nil {
		log.Fatalf("Failed to load identity: %v", err)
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
  id                 Display this node's cryptographic keys and address
  version            Print version information
  help               Show this help message

Options:
  --port <port>      Mesh UDP port for listening and beacons (default: 42069)
  --web <addr>       Mobile web dashboard address (default: 0.0.0.0:9900)
  --alias <name>     Custom node nickname (e.g. "Laptop-Main", "Pixel-7")
  --key <path>       Custom identity file path (default: ~/.zothnet/identity.json)
  --connect <ip:port> Initial remote peer endpoint to probe

Examples:
  # Start node on laptop:
  ./zothnet

  # Start node on phone (via Termux):
  ./zothnet-android-arm64 --alias "Phone-Alpha"

  # Start on custom ports:
  ./zothnet --port 42070 --web 0.0.0.0:8091 --alias "Node-2"
`
	fmt.Print(help)
}
