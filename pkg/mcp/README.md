# ZothNet Model Context Protocol (MCP) Server (`pkg/mcp`)

> **Autonomous Model Context Protocol (MCP) JSON-RPC 2.0 stdio server enabling AI coding agents to control the sovereign darknet mesh directly.**
> Engineered by **NullAI Platform** • [@1nc0gn30](https://github.com/1nc0gn30).

---

## 1. Overview & Architectural Philosophy

AI coding assistants and autonomous agents (Antigravity, Claude Desktop, Cursor, Zoth Relay) require structured tool interfaces to communicate with decentralized systems.

The **ZothNet MCP Server** implements the official Model Context Protocol over `stdin`/`stdout`. Any agent can launch `zothnet mcp` to inspect real-time peer topology, send 3-hop Sphinx onion encrypted messages, execute feeless Vaelor L1 DAG payments, resolve `.zoth` domains, and publish/fetch files from the parallel CAS swarm.

```
                      +-----------------------------+
                      |   AI Agent (Antigravity)    |
                      +--------------+--------------+
                                     |
                       JSON-RPC 2.0 (stdin / stdout)
                                     |
                                     v
                      +-----------------------------+
                      |   zothnet mcp (pkg/mcp)     |
                      |   Model Context Protocol    |
                      +--------------+--------------+
                                     |
                     HTTP REST Query (/api/*) or IPC
                                     |
                                     v
                      +-----------------------------+
                      | ZothNet Sovereign Mesh Node |
                      |    UDP :42069 / HTTP :9900  |
                      +-----------------------------+
```

---

## 2. Supported MCP Tools

| Tool Name | Description | Key Parameters |
| :--- | :--- | :--- |
| `zothnet_status` | Returns node ID, alias, STUN reflexive WAN endpoint, and wire statistics. | — |
| `zothnet_peers` | Lists all active mesh peers, IP endpoints, and round-trip latencies. | — |
| `zothnet_send_message` | Dispatches an E2EE message over the 3-hop Sphinx mixnet. | `to`, `payload` |
| `zothnet_gossip_publish` | Broadcasts an Ed25519-signed message to a GossipSub channel. | `topic`, `message` |
| `zothnet_vaelor_balance` | Queries Vaelor L1 DAG account lattice balance and transaction history. | `account` (optional) |
| `zothnet_vaelor_transfer`| Sends feeless Vaelor (◈ VLR) cash to a recipient account (<20ms finality). | `to`, `amount` |
| `zothnet_vaelor_faucet` | Requests $+50\text{ ◈ VLR}$ testnet funds from the local genesis faucet. | — |
| `zothnet_zns_resolve` | Resolves human-readable `.zoth` domains (e.g., `store.zoth`). | `domain` |
| `zothnet_zns_register` | Registers custom `.zoth` domains with Ed25519 ownership signatures. | `domain`, `destination` |
| `zothnet_cas_publish` | Chunks data into 1,200B blocks, computes Merkle CID, and seeds swarm. | `content`, `filename` |
| `zothnet_cas_fetch` | Reassembles file chunks from peer nodes using Merkle root CID. | `cid` |

---

## 3. Configuration in AI Assistants

### Claude Desktop (`claude_desktop_config.json`)
```json
{
  "mcpServers": {
    "zothnet": {
      "command": "zothnet",
      "args": ["mcp"]
    }
  }
}
```

### Antigravity (`~/.gemini/antigravity/mcp_config.json`)
```json
{
  "mcpServers": {
    "zothnet": {
      "command": "/usr/local/bin/zothnet",
      "args": ["mcp"]
    }
  }
}
```

---

## 4. Verification & Testing

Execute MCP unit tests:
```bash
go test -v ./pkg/mcp/...
```

Tests verify:
- Complete JSON-RPC 2.0 handshake (`initialize`, `notifications/initialized`, `ping`).
- Schema validation for all 11 MCP tools via `tools/list`.
- Graceful offline fallback when local daemon is unreachable.
