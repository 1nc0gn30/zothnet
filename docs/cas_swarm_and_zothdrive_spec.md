# Content-Addressable Storage (CAS) & Parallel BitTorrent-Style Swarm Specification

> **Version**: 1.2.0  
> **Status**: Production / Live  
> **Package**: `github.com/1nc0gn30/zothnet/pkg/storage`  
> **Engineered by**: Neal Frazier Tech (@1nc0gn30) • NullAI Platform

---

## 1. Abstract

Centralized cloud file storage (e.g. Google Drive, Dropbox, AWS S3) links files to brittle server URLs and subjects user data to corporate surveillance, automated AI model scraping, and arbitrary account revocations.

**ZothDrive** and the **ZothNet CAS Merkle Swarm** implement zero-cloud, cryptographically sovereign storage:
- Files are chunked into small slices ($\le 1,200$ bytes) fitting strictly inside a single 1,280-byte constant MTU wire frame.
- Blocks are addressed exclusively by their deterministic **SHA-256 Content Identifier (CID)**: `zoth:blk:<hex>`.
- Files are reconstructed via a **Merkle Tree Manifest**: `zoth:cid:<merkle-hex>`.
- Retrieval uses a **Parallel Swarm Scheduler** (`SwarmScheduler`), downloading missing chunks concurrently across multiple peers with automatic cryptographic validation and reassembly.

---

## 2. Block Storage Architecture

### 2.1 Fixed Block Sizing (The 1,200-Byte Rule)
To eliminate traffic analysis and allow file chunks to traverse the 3-hop Sphinx mixnet without packet fragmentation:
$$\text{MaxBlockSize} = 1,200\text{ bytes}$$

$$\text{Wire Packet} = \text{Sphinx Header (40B)} + \text{Chunk Payload (1,200B)} + \text{Padding (40B)} = 1,280\text{ bytes}$$

### 2.2 Content Identifiers (CIDs)
- **Block CID**: `zoth:blk:<sha256(raw_bytes)>`
- **Manifest Root CID**: `zoth:cid:<sha256(concat(BlockCIDs))>`

```
                     [Root CID: zoth:cid:2f7512ec...]
                                   |
         +-------------------------+-------------------------+
         |                         |                         |
  [zoth:blk:50c9bb5e...]   [zoth:blk:81d5bf24...]   [zoth:blk:c91ca84a...]
       (1,200 Bytes)             (1,200 Bytes)             (850 Bytes)
```

---

## 3. Parallel Multi-Peer Swarm Engine (`SwarmScheduler`)

When downloading a multi-block file from the mesh:
1. **Local Presence Audit**: Inspect the local CAS store to determine which block CIDs are already present on disk (`HasBlock(cid)`).
2. **Worker Pool Concurrency**: Allocate a worker pool with `concurrency = 6`.
3. **Multi-Peer Work Distribution**: Missing blocks are scheduled across active mesh peers holding block announcements on topic `#blocks`.
4. **Cryptographic Integrity Verification**: Upon chunk arrival, the worker verifies `ComputeBlockCID(data) == targetCID`. Tampered chunks trigger an `ErrCorruptBlock` rejection and re-queue the task for another peer.
5. **Deterministic Sequential Reassembly**: Once all blocks reside in the local CAS store, `ReassembleFile` reads them in canonical index order and streams the complete file.

---

## 4. REST API & Integration Endpoints

| Endpoint | Method | Description |
| :--- | :--- | :--- |
| `/api/blocks/publish` | `POST` | Uploads file payload up to 50MB, chunks into 1,200B blocks, and saves `FileManifest` |
| `/api/blocks/swarm/fetch?root=<cid>` | `GET` | Coordinates parallel swarm retrieval and streams reassembled file |
| `/api/blocks/manifest?root=<cid>` | `GET` | Retrieves JSON manifest structure for a root CID |
| `/api/blocks/get?cid=<cid>` | `GET` | Fetches a single raw 1,200-byte block by its CID |
| `/api/blocks/stats` | `GET` | Returns CAS store stats (`total_blocks`, `total_bytes`, `total_manifests`) |

### Example File Upload & Chunking
```bash
curl -X POST --data-binary @photo.jpg "http://127.0.0.1:9900/api/blocks/publish?name=photo.jpg&mime=image/jpeg"
```
```json
{
  "root_cid": "zoth:cid:a4b8773098f64878...",
  "file_name": "photo.jpg",
  "file_size": 245000,
  "mime_type": "image/jpeg",
  "block_cids": [
    "zoth:blk:34e2791b...",
    "zoth:blk:6b4b74fc..."
  ],
  "total_blocks": 205,
  "created_at": "2026-11-05T22:00:00Z"
}
```
