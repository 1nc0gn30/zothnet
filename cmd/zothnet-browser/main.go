package main

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

const (
	defaultPort = "9900"
	defaultURL  = "http://127.0.0.1:9900/"
)

func main() {
	fmt.Println("◈ ZothNet Sovereign Chromium Browser Launcher")
	fmt.Println("  Initializing hardened sandbox & sovereign mesh daemon...")

	// 1. Check if daemon is active
	if !isDaemonActive() {
		fmt.Println("  --> Starting local ZothNet mesh daemon in background...")
		startDaemon()
		// Wait for daemon to respond
		for i := 0; i < 20; i++ {
			time.Sleep(150 * time.Millisecond)
			if isDaemonActive() {
				fmt.Println("  [✓] ZothNet daemon listening on 127.0.0.1:9900")
				break
			}
		}
	} else {
		fmt.Println("  [✓] Existing ZothNet daemon detected on 127.0.0.1:9900")
	}

	// 2. Launch hardened browser window
	launchBrowser()
}

func isDaemonActive() bool {
	client := http.Client{Timeout: 400 * time.Millisecond}
	resp, err := client.Get("http://127.0.0.1:9900/api/status")
	if err == nil && resp.StatusCode == 200 {
		resp.Body.Close()
		return true
	}
	return false
}

func startDaemon() {
	execPath, err := os.Executable()
	if err != nil {
		execPath = "."
	}
	binDir := filepath.Dir(execPath)
	daemonPath := filepath.Join(binDir, "zothnet")

	if runtime.GOOS == "windows" {
		daemonPath += ".exe"
	}

	if _, err := os.Stat(daemonPath); err != nil {
		// Try system PATH
		daemonPath = "zothnet"
	}

	cmd := exec.Command(daemonPath, "run", "--web", "127.0.0.1:9900")
	_ = cmd.Start()
}

func launchBrowser() {
	execPath, _ := os.Executable()
	binDir := filepath.Dir(execPath)
	electronAppDir := filepath.Join(binDir, "..", "electron")

	hardenedArgs := []string{
		"--app=" + defaultURL,
		"--disable-breakpad",
		"--disable-component-update",
		"--disable-sync",
		"--disable-speech-api",
		"--enforce-webrtc-ip-permission-check",
		"--disable-features=AutofillServerCommunication,OptimizationHints,MediaRouter",
	}

	// Try Electron first if electron folder exists
	if _, err := os.Stat(electronAppDir); err == nil {
		if path, err := exec.LookPath("electron"); err == nil {
			cmd := exec.Command(path, electronAppDir)
			cmd.Stdout = os.Stdout
			cmd.Stderr = os.Stderr
			if err := cmd.Run(); err == nil {
				return
			}
		}
	}

	// Fallback to platform-specific Chromium / Chrome standalone app mode
	var browserBin string
	switch runtime.GOOS {
	case "windows":
		candidates := []string{
			os.Getenv("PROGRAMFILES") + `\Google\Chrome\Application\chrome.exe`,
			os.Getenv("PROGRAMFILES(X86)") + `\Google\Chrome\Application\chrome.exe`,
			os.Getenv("LOCALAPPDATA") + `\Google\Chrome\Application\chrome.exe`,
			os.Getenv("PROGRAMFILES(X86)") + `\Microsoft\Edge\Application\msedge.exe`,
		}
		for _, c := range candidates {
			if _, err := os.Stat(c); err == nil {
				browserBin = c
				break
			}
		}
	case "darwin":
		candidates := []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
		}
		for _, c := range candidates {
			if _, err := os.Stat(c); err == nil {
				browserBin = c
				break
			}
		}
	default: // Linux / ZothOS / ZothOS Lite
		candidates := []string{"electron", "google-chrome-stable", "google-chrome", "chromium", "chromium-browser", "brave-browser"}
		for _, c := range candidates {
			if p, err := exec.LookPath(c); err == nil {
				browserBin = p
				break
			}
		}
	}

	if browserBin != "" {
		fmt.Printf("  --> Launching sovereign window with hardened Chromium: %s\n", browserBin)
		cmd := exec.Command(browserBin, hardenedArgs...)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Printf("Browser exited: %v\n", err)
		}
		return
	}

	fmt.Println("[!] Please open http://127.0.0.1:9900 in your browser.")
}
