#!/data/data/com.termux/files/usr/bin/bash
# ==============================================================================
# ZothNet Phone Daemon Keeper (Termux / ZothTermux)
# Keeps ZothNet alive 24/7 preventing Android Doze mode and memory kills.
# ==============================================================================

set -e

DIR="$(cd "$(dirname "$0")" && pwd)"
BIN="$DIR/zothnet-android-arm64"

if [ ! -f "$BIN" ]; then
    BIN="$(pwd)/zothnet-android-arm64"
fi

if [ ! -f "$BIN" ]; then
    echo "[-] Error: zothnet-android-arm64 binary not found."
    echo "    Place zothnet-android-arm64 in this folder and try again."
    exit 1
fi

chmod +x "$BIN"

# 1. Acquire Android Wake Lock so CPU doesn't sleep with screen off
if command -v termux-wake-lock >/dev/null 2>&1; then
    echo "[+] Acquiring Termux CPU wake lock (prevents sleep)..."
    termux-wake-lock
fi

ALIAS="${1:-Zoth-Phone-$(hostname | cut -c1-6)}"

echo "=========================================================="
echo "    Starting ZothNet 24/7 Autonomous Mobile Mesh Node     "
echo "    Node Alias: $ALIAS"
echo "=========================================================="

# Auto-respawn supervisor loop
while true; do
    echo "[*] Launching ZothNet node instance at $(date)..."
    "$BIN" run --alias "$ALIAS" --port 42069 --web 0.0.0.0:9900 || true
    echo "[!] ZothNet stopped or interrupted. Respawning in 3s..."
    sleep 3
done
