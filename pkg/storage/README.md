# Content-Addressable Storage (CAS) & Parallel Mesh Swarm (`pkg/storage`)

> **Autonomous BitTorrent-style parallel swarm chunking engine with 1,200-byte Sphinx block framing and SHA-256 Merkle root CIDs.**
> Engineered by **NullAI Platform** • [@1nc0gn30](https://github.com/1nc0gn30).

---

## 1. Architectural Architecture & Principles

`pkg/storage` provides peer-to-peer file distribution without centralized S3 buckets, IPFS gateway choke points, or centralized servers. 

Files are split into content-addressable blocks, indexed via cryptographic SHA-256 hashes, organized into Merkle manifests, and distributed across the mesh using a **parallel worker swarm scheduler** (`concurrency = 6`).

```
+-------------------------------------------------------------------------------+
|                       ZothNet CAS Parallel Swarm Pipeline                     |
+-------------------------------------------------------------------------------+
|                                                                               |
|  [ Original File (e.g. 10 KB) ]                                               |
|           │                                                                   |
|           ▼                                                                   |
|  +───────────────────────────────────────────────────+                        |
|  | Chunking Engine: 1,200 Bytes per Block (9 Chunks) |                        |
|  +───────────────────────────────────────────────────+                        |
|           │                                                                   |
|           ▼                                                                   |
|  +───────────────────────────────────────────────────+                        |
|  | SHA-256 Content-Addressable Blocks: CID_0 .. CID_8|                        |
|  +───────────────────────────────────────────────────+                        |
|           │                                                                   |
|           ▼                                                                   |
|  +───────────────────────────────────────────────────+                        |
|  | Merkle Manifest (Root CID: zoth:cid:<root-sha256>)|                        |
|  +───────────────────────────────────────────────────+                        |
|           │                                                                   |
|           ▼                                                                   |
|  +───────────────────────────────────────────────────+                        |
|  | Parallel Swarm Scheduler (Concurrency = 6 Workers)|                        |
|  | Peer A (Chunk 0, 6)   Peer B (Chunk 1, 7)         |                        |
|  | Peer C (Chunk 2, 8)   Peer D (Chunk 3, 4, 5)      |                        |
|  +───────────────────────────────────────────────────+                        |
|                                                                               |
+-------------------------------------------------------------------------------+
```

---

## 2. Technical Specifications & Invariants

### A. 1,200-Byte Block Sizing
Every block payload is capped at **1,200 bytes**:
- Leaves 80 bytes of overhead for Sphinx onion transport headers, signatures, and routing tags.
- Fits perfectly into the **1,280-byte constant MTU wire frame** without fragmentation.

### B. Merkle Root CIDs & Manifests
A published file is identified by its Root CID:
$$\text{Root CID} = \text{"zoth:cid:"} + \text{SHA256}(\text{Chunk}_0 \parallel \text{Chunk}_1 \parallel \dots \parallel \text{Chunk}_{N-1})$$

The manifest records:
- `RootCID`: Unique identifier for the dataset.
- `Filename`: Optional human-readable metadata.
- `TotalSize`: Size in bytes.
- `BlockCount`: Number of 1,200-byte blocks.
- `BlockHashes`: Ordered list of 64-character SHA-256 hexadecimal digests.

### C. Parallel Swarm Scheduler (`concurrency = 6`)
To eliminate $O(N)$ sequential fetch bottlenecks across high-latency mixnets:
- Dispatches up to **6 concurrent worker routines**.
- Workers pull chunks in parallel across available peer nodes.
- Each downloaded block is validated against its pre-computed SHA-256 digest before being written to disk.
- Corrupted chunks trigger instant rejection and automatic retry from an alternate peer.

---

## 3. Storage Hierarchy & Local Warm Cache

Blocks are stored locally on each node under `~/.zothnet/blocks/`:
- `~/.zothnet/blocks/manifests/<root_cid>.json`
- `~/.zothnet/blocks/data/<block_hash>.bin`

Upon daemon startup, `BlockStore.WarmIndex()` preloads all local block CIDs into memory for $O(1)$ lookup speed.

---

## 4. REST API Endpoints

| Endpoint | Method | Parameters | Description |
| :--- | :--- | :--- | :--- |
| `/api/blocks/publish` | `POST` | `filename`, `content` | Chunks data into 1,200B blocks, stores locally, and returns Merkle root CID. |
| `/api/blocks/swarm/fetch` | `GET` | `cid` | Reassembles file via parallel swarm scheduler and returns text/binary. |
| `/api/blocks/get` | `GET` | `cid` | Returns raw block binary or manifest JSON. |
| `/api/blocks/list` | `GET` | — | Lists all manifests currently pinned by this node. |

---

## 5. Verification & Testing

Execute the storage test suite:
```bash
go test -v ./pkg/storage/...
```

Tests verify:
- Deterministic 1,200-byte block chunking and reassembly.
- SHA-256 content-addressable hash validation.
- Rejection of blocks exceeding 1,200 bytes.
- Detection and retry upon chunk tampering or corruption.
- High-speed parallel swarm download across multi-worker pools.
