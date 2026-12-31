# MDDB: AI-Native Document Database

[![Go Version](https://img.shields.io/badge/Go-1.27-blue.svg)](https://golang.org)
[![License: BUSL-1.1](https://img.shields.io/badge/license-BUSL--1.1-blue.svg)](LICENSE)
[![Clients: BSD-3-Clause](https://img.shields.io/badge/clients-BSD--3--Clause-green.svg)](LICENSING.md)
[![Release](https://img.shields.io/github/v/release/tradik/mddb)](https://github.com/tradik/mddb/releases)
[![Docker](https://img.shields.io/docker/v/tradik/mddb?label=docker)](https://hub.docker.com/r/tradik/mddb)
[![Docker Pulls](https://img.shields.io/docker/pulls/tradik/mddb)](https://hub.docker.com/r/tradik/mddb)
[![MCP Registry](https://img.shields.io/badge/MCP%20Registry-com.tradik%2Fmddb-5a3ea0.svg)](https://registry.modelcontextprotocol.io/v0.1/servers/com.tradik%2Fmddb/versions/latest)
[![Tests](https://github.com/tradik/mddb/workflows/Tests/badge.svg)](https://github.com/tradik/mddb/actions)
[![codecov](https://codecov.io/gh/tradik/mddb/branch/main/graph/badge.svg)](https://codecov.io/gh/tradik/mddb)
[![Quality Gate Status](https://sonarcloud.io/api/project_badges/measure?project=tradik_mddb&metric=alert_status)](https://sonarcloud.io/summary/new_code?id=tradik_mddb)

**AI-native document database with built-in MCP server, file upload (PDF/DOCX/XLSX/PPTX/EPUB/EML/HTML/ODT/RTF/TEX/YAML/Wikipedia XML to Markdown), vector search, RAG pipelines, and 146 MCP tools. Plugs directly into Claude, ChatGPT, Cursor, Windsurf, and any MCP-compatible agent.**

MDDB is a document database purpose-built for AI agents and LLM workflows. Upload files (PDF, DOCX, XLSX, CSV, PPTX, EPUB, EML/MBOX, HTML, ODT, ODS, ODP, RTF, TEX, YAML, TXT). They are auto-converted to Markdown and embedded for semantic search. Expose everything to AI agents via 146 built-in MCP tools. Integrates with [Docling](docs/INTEGRATIONS.md#1-docling--mddb-document-ingestion), [Langflow](docs/INTEGRATIONS.md#2-langflow--mddb-visual-rag-orchestration), [OpenSearch](docs/INTEGRATIONS.md#3-opensearch--mddb), [SSG](docs/INTEGRATIONS.md#4-ssg--static-site-generator-from-mddb), [wpexporter](docs/INTEGRATIONS.md#5-wpexporter--wordpress-to-mddb-migration), [Airbyte](docs/INTEGRATIONS.md#6-airbyte--mddb-elt-destination-connector), [WordPress Sync](docs/INTEGRATIONS.md#7-wordpress--mddb-sync-plugin), a [GitHub Action](docs/INTEGRATIONS.md#8-github-action--mddb-ci-sync), a [Grafana datasource](docs/INTEGRATIONS.md#9-grafana--mddb-datasource-plugin), and a [Chrome browser extension](docs/INTEGRATIONS.md#10-chrome-extension--mddb-browser-toolbar) for production pipelines. Single ~36MB binary, zero configuration, BoltDB embedded storage, triple-protocol APIs (HTTP + gRPC + GraphQL).

**MCP quick start:** MDDB is in the [MCP Registry](https://registry.modelcontextprotocol.io/v0.1/servers/com.tradik%2Fmddb/versions/latest) as `com.tradik/mddb`, and the whole client configuration is one `docker run` line.
The snippet for Claude, Cursor and Windsurf is in [Connect to Claude / Cursor / Windsurf (MCP)](#connect-to-claude--cursor--windsurf-mcp);
the tool catalogue, transports and toolsets are in [docs/MCP.md](docs/MCP.md).

## 🎯 What is MDDB?

MDDB gives your AI agents a persistent, searchable knowledge base:

- **File Upload** - Upload PDF, DOCX, XLSX, CSV, PPTX, EPUB, EML/MBOX, HTML, ODT, ODS, ODP, RTF, TEX, YAML, TXT files, auto-converted to Markdown and indexed, each with a conversion confidence score
- **Wikipedia Import** - Stream and import MediaWiki XML dumps (`.xml.bz2`). Wikitext is auto-converted to Markdown, with namespace filtering, and multi-GB files are handled
- **Built-in MCP Server** - 146 tools for Claude Desktop, Cursor, Windsurf, or any MCP client
- **Vector Search** - Auto-embed documents, semantic similarity with 8 index algorithms (Flat, HNSW, IVF, PQ, OPQ, SQ, SQ4, BQ, or `auto` to let the server choose) + per-collection quantization (int8/int4) + [disk-only low-memory mode](docs/QUANTIZATION.md#disk-only-vectors--low-memory-mode) + ARM NEON/SME hardware acceleration + goroutine parallel search
- **Embedding Providers** - Pluggable: OpenAI, Ollama, Voyage, Cohere, plus an offline lexical provider (spelling, not meaning), configured per server or per collection ([guide](docs/EMBEDDING_PROVIDERS.md))
- **[Geo Search](docs/GEOSEARCH.md)** - R-tree and geohash indexes for radius/bounding-box queries, composable with FTS/vector via `hybrid-search`, optional postcode lookup
- **RAG-Ready** - Hybrid search (BM25 keyword + vector, fused with RRF or alpha blending), [parent/chunk/window retrieval modes](docs/SEARCH.md#retrieval-modes--parent-chunk-window) for precise LLM context, [MMR result diversification](docs/SEARCH.md#mmr-result-diversification), and per-query metadata boosting (freshness/recency ranking)
- **Native Multi-Tenancy** - [Namespace isolation per tenant](docs/MULTI_TENANCY.md) across HTTP/gRPC/GraphQL/MCP, ready for SaaS backends
- **Zero-Maintenance Storage** - Single-file embedded database with automatic space management: no vacuum, compaction jobs, or index maintenance windows
- **Memory RAG** - Conversational memory system: store, recall, and summarize chat sessions with semantic search
- **Integrations** - [Docling](docs/INTEGRATIONS.md), [Langflow](docs/INTEGRATIONS.md), [OpenSearch](docs/INTEGRATIONS.md), [SSG](docs/INTEGRATIONS.md), [wpexporter](docs/INTEGRATIONS.md), [Airbyte](docs/INTEGRATIONS.md#6-airbyte--mddb-elt-destination-connector), [WordPress Sync](docs/INTEGRATIONS.md#7-wordpress--mddb-sync-plugin), [GitHub Action](docs/INTEGRATIONS.md#8-github-action--mddb-ci-sync), [Grafana datasource](docs/INTEGRATIONS.md#9-grafana--mddb-datasource-plugin), [Chrome extension](docs/INTEGRATIONS.md#10-chrome-extension--mddb-browser-toolbar) for production pipelines
- **Zero-Shot Classification** - Classify documents against candidate labels using embeddings, no training data
- **Custom AI Tools** - Define YAML-based MCP tools for domain-specific workflows
- **Code Documents** - Store HTML/CSS/JS alongside prose; a `kind: ["code"]` convention on the existing flat meta switches to a source-aware tokeniser that keeps `.hero-banner` and `checkoutHandler` findable whole and in parts ([API.md](docs/API.md#code-documents))
- **Code Symbols** - Each code document records what it `defines`, `uses` and `imports` in its meta, so `meta.defines=.hero-banner` returns the stylesheet that declares the selector instead of the twelve templates that apply it. CSS, JavaScript/TypeScript, HTML, C, C++ and assembly (with `#include` resolved against per-collection include paths), Go, Rust, Java, Python, Ruby and PHP, plus Terraform, Kubernetes/OpenShift manifests, Kustomize and Ansible ([language table in API.md](docs/API.md#symbols-which-file-declares-this), [blog](blog/2026-10-24-mddb-reads-c-code.md))
- **Code Connection Graph** - What breaks if this selector changes, which pages load this script, what calls this C function, what does nothing reference any more. Edges are derived from the symbol meta, never stored, so a reindex reproduces the graph exactly ([API.md](docs/API.md#the-connection-graph))
- **Per-Collection Retrieval Profiles** - Search type, topK, granularity, hybrid strategy and a context token budget stored with the collection instead of repeated by every client; an explicit request parameter always wins ([API.md](docs/API.md#retrieval-defaults))
- **Embedding Cache** - Repeated queries never reach the provider twice, and a reindex reuses the vectors of chunks whose text is unchanged. Editing one paragraph of a 50-chunk document embeds one chunk ([config.md](docs/config.md))
- **Answer Formatting per Collection** - A `responsePrompt` stored with the collection tells every consumer how its answers should be shaped; MCP agents receive it with their search results, in the same round trip ([API.md](docs/API.md#answer-formatting))
- **`fast` Ingest Profile** - Text-only parsing, no revisions and no webhooks under one name, 43x faster on HTML. Embeddings and full-text stay on, so the documents remain searchable ([API.md](docs/API.md#the-fast-ingest-profile))
- **`oversample` Knob** - Recall/latency dial per query or per collection, where the `topK * 3` constant used to be. At 1x a chunked collection returns half the documents you asked for; at 10x it returns all of them, for about 1% more time on a flat index ([SEARCH.md](docs/SEARCH.md#oversampling))
- **Passages, not files** - `format: "passages"` on every search returns a path, the lines, the enclosing function or type and the text. On 15 find-the-code tasks over this repository, vector passages reached the same answers as grep-and-read with 0.6x the tokens of grep's best case ([BENCHMARK.md](docs/BENCHMARK.md#finding-code-grep-and-read-vs-mddb-passages))
- **Line answers for agents (v2.19.13)** - The `code_search` MCP tool (`exact`, `words`, `meaning`) and `code_symbol` with `format: "lines"` answer like grep: `path:line` lines and a count that says whether the list is complete ([MCP.md](docs/MCP.md#line-answers-for-agents-v21913))
- **A missing collection says so** - A search or symbol lookup of a collection that does not exist answers `404` over HTTP (`collectionExists: false` over MCP) instead of an empty result that looks like no match, and `/v1/stats` lists a collection from its first document ([API.md](docs/API.md#post-v1fts)).
- **Search Evaluation** - Evaluation sets score search configurations on your own questions (recall@k, nDCG@k, MRR, latency, tokens), `mddb-cli eval --fail-below` gates CI, and the advisor recommends from the measurement, BM25 `k1`/`b` included. `mddb-cli gain` reports the tokens retrieval returned and saved ([SEARCH.md](docs/SEARCH.md#measuring-instead-of-guessing))
- **Safe for many agents** - Conditional writes with `expectedRevision`, collection aliases for blue/green rebuilds (`mddb-cli reindex-swap`), and delete/update/TTL by metadata filter with a dry run ([API.md](docs/API.md#collection-aliases-v1aliases))
- **Agent Instructions** - Ready-made guidance for Claude Code, Cursor and Windsurf on which tool fits a question and how to ask for chunks instead of whole documents ([integrations/agent-instructions/](integrations/agent-instructions/)), measured at 60x fewer tokens for the same search
- **Full-Text Search** - Built-in inverted index with TF-IDF, BM25, BM25F, PMISparse, 8 search modes (simple, boolean, phrase, wildcard, proximity, **expression**, range, fuzzy), typo tolerance, multi-language stemming (17 languages), synonyms, per-query metadata boost/demote, prefix autocomplete, **search-result highlighting with fragments**, incremental re-indexing (an update writes only the fields it changed) and per-collection `excludeMetaKeys`
- **Geosearch** - R-tree + geohash radius/bbox queries, **GeoJSON polygon and multi-polygon containment**, postcode lookup, **distance-sorted hybrid search** combining proximity with keyword/vector relevance
- **Async Bulk Ingest** - Queue long-running document imports with job tracking, progress polling, and optional webhook callback
- **Full Revision History** - Every update creates a new revision with complete snapshots
- **Multi-Protocol APIs** - HTTP/JSON (easy), gRPC (fast), GraphQL (flexible), and WebSocket streaming via [mddb-chat](services/mddb-chat/) for LLM chat pipelines
- **Automation** - Triggers, crons, webhooks with template variables and sentiment analysis
- **Real-Time Events** - Server-Sent Events (SSE) for live document change notifications
- **MCP Transports** - Streamable HTTP (`/mcp`, 2026-07-28 + 2025-11-25), legacy SSE (`/sse`), and stdio
- **Built-in TLS** - Native HTTPS support, connection pooling, pprof profiling
- **Zero Configuration** - Single ~36MB binary, embedded database, no dependencies

**Perfect for:** AI agent memory, RAG pipelines, knowledge bases for LLMs, documentation chatbots, semantic search APIs, document processing (PDF/DOCX to Markdown), static site generation, WordPress migration

## 🚀 Quick Start

### Docker Compose (Recommended) - Full Stack

Start all services with one command:

```bash
git clone https://github.com/tradik/mddb.git
cd mddb

# Production mode (all services). Set the secrets first, see below
cp .env.example .env && $EDITOR .env
docker compose up -d

# Development mode (with hot reload)
make dev-start

# Development + Ollama for embeddings
make dev-start-with-ollama
```

> **The production compose refuses to start without credentials.** The image
> defaults to `MDDB_AUTH_ENABLED=false`, which suits a throwaway `docker run`
> but not `docker-compose.yml`, which runs the server read-write and publishes
> HTTP, gRPC and MCP. So the compose file turns authentication on and reads
> `MDDB_AUTH_JWT_SECRET` and `MDDB_AUTH_ADMIN_PASSWORD` from `.env` with no
> fallback: leave either unset and compose stops with an error naming the
> variable.
>
> Every port is published on `127.0.0.1` by default. A reverse proxy or
> cloudflared reaches the containers over `mddb-network` and needs no published
> port at all; to expose the stack on the host's interfaces, set
> `MDDB_BIND_ADDR=0.0.0.0`, deliberately, and only with authentication on.
> Behind cloudflared, set `MDDB_CLIENT_IP_HEADER=CF-Connecting-IP` and
> `MDDB_TRUSTED_PROXIES` to the cloudflared container's address or the
> compose network in `.env`, or every client shares the tunnel's IP
> ([details](docs/config.md#proxies-and-load-balancers)).

> **Importing existing content:** MDDB does not automatically index bind-mounted
> directories. Use [`scripts/load-md-folder.sh`](docs/BULK-IMPORT.md) or the ingest
> API to load existing Markdown files.

**Services started:**

| Service | Port | Image | Description |
|---------|------|-------|-------------|
| **mddbd** | 11023 (HTTP), 11024 (gRPC), 9000 (MCP), 11443 (HTTP/3) | `tradik/mddb:latest` | Database server with MCP built-in |
| **mddb-panel** | 3000 | `tradik/mddb:panel` | React web admin UI |
| **mddb-viewer** | 3200 | built from the repository | Imaging viewer for clinicians ([docs](docs/VIEWER.md)) |

### Index a Repository in One Command

```bash
mddb-cli autoindex .
```

Every text file under the directory goes into one collection (named after the
repository), with `path`, `kind`, `language`, `size`, `modified` and the git
commit in its metadata; the server extracts symbols, and the search advisor
stores a retrieval profile. Running it again only rewrites what changed;
`--prune` removes what was deleted, `--dry-run` shows the plan first. While you
work, `mddb-cli autoindex . --watch` follows every save, and `mddb-cli autoindex
hook install` re-indexes after each commit in the background. See
[Bulk Import](docs/BULK-IMPORT.md#autoindex-one-command).

Add `--semantic` to take definitions, references and implementations from a
language server (gopls, basedpyright, phpactor, clangd for C/C++, or rust-analyzer) instead of heuristics; see
[semantic facts](docs/BULK-IMPORT.md#semantic-facts-from-a-language-server---semantic-v2193).

Learning from another project before implementing something:
`mddb-cli reference add github.com/etcd-io/bbolt` indexes it as a reference
collection, and `mddb-cli reference search "..."` (or the `reference_search`
MCP tool) answers with path:lines passages and the licence. See
[Reference Coding](docs/REFERENCE-CODING.md).

### Connect to Claude / Cursor / Windsurf (MCP)

MDDB has a built-in MCP server, so no extra service is needed. Add to your MCP config:

```json
{
  "mcpServers": {
    "mddb": {
      "command": "docker",
      "args": [
        "run", "-i", "--rm", "--network", "host",
        "-v", "mddb-data:/app/data",
        "-e", "MDDB_MCP_STDIO=true",
        "tradik/mddb:latest"
      ]
    }
  }
}
```

Your AI agent now has full access to your knowledge base with 146 built-in tools (add, search, vector search, classify, and more).

The stdio config above starts a separate local database; it does not connect to a running server. To connect Claude Code to a running server, use its MCP URL (`MDDB_MCP_PUBLIC_URL` + `/mcp`, or `http://<host>:9000/mcp`), with the header when `MDDB_MCP_API_KEY_ENABLED=true`:

```bash
claude mcp add --transport http mddb https://mcp.example.com/mcp --header "X-API-Key: mcp_…"
```

The panel's *LLM Connections → Claude* tab generates this command, a project `.mcp.json` and the custom connector steps for your server.

**[Full MCP setup guide](docs/LLM_CONNECTIONS.md)** | **[MCP server config](docs/MCP.md)** | **[Custom MCP tools](docs/CUSTOM-TOOLS.md)**

### Docker - Individual Services

```bash
# MDDB Server only
docker run -d --name mddb \
  -p 11023:11023 -p 11024:11024 -p 9000:9000 \
  -v mddb-data:/app/data \
  tradik/mddb:latest

# Web Panel (connect to existing server)
docker run -d --name mddb-panel \
  -p 3000:3000 \
  -e VITE_MDDB_SERVER=host.docker.internal:11023 \
  tradik/mddb:panel

# MCP stdio mode (for Claude Desktop, Windsurf, etc.)
docker run -i --rm --network host \
  -v mddb-data:/app/data \
  -e MDDB_MCP_STDIO=true \
  tradik/mddb:latest

# Test it
curl http://localhost:11023/health
```

**Docker Hub:** https://hub.docker.com/r/tradik/mddb

### Install Binary

**Linux (Debian/Ubuntu):**
```bash
wget https://github.com/tradik/mddb/releases/latest/download/mddbd-latest-linux-amd64.deb
sudo dpkg -i mddbd-latest-linux-amd64.deb
sudo systemctl start mddbd
```

**macOS (Apple Silicon):**
```bash
wget https://github.com/tradik/mddb/releases/latest/download/mddbd-latest-darwin-arm64.tar.gz
tar xzf mddbd-latest-darwin-arm64.tar.gz
sudo mv mddbd-latest-darwin-arm64/mddbd /usr/local/bin/
mddbd
```

**CLI Client:**
```bash
# Linux
wget https://github.com/tradik/mddb/releases/latest/download/mddb-cli-latest-linux-amd64.deb
sudo dpkg -i mddb-cli-latest-linux-amd64.deb

# Usage
mddb-cli stats
mddb-cli add blog hello en_US -f post.md
mddb-cli search blog -f "tags=tutorial"
mddb-cli fts blog --query="getting started" --algorithm=bm25
```

**Other platforms:** See [Installation Guide](docs/INSTALLATION.md)

### Platform support

| Platform | Release binary | Test suite runs in CI |
|---|---|---|
| linux/amd64, linux/arm64 | ✅ | ✅ every push |
| darwin/amd64, darwin/arm64 | ✅ | compiled and vetted, not run |
| freebsd/amd64, freebsd/arm64 | ✅ | compiled and vetted, not run |
| **windows/amd64** | ❌ build from source | ✅ every push |
| windows/arm64 | ❌ | ❌ not a target |

**macOS and FreeBSD ship binaries that no CI job executes.** They are built and
type-checked on every push, including test files, so a platform split that fails
to compile is caught. A syscall that compiles and returns the wrong thing is not.

**Windows has no release artifacts.** The full test suite runs
on `windows-latest` on every push, and native `windows/amd64` binaries build from
source with `make build-windows`.
Unix domain sockets are refused on Windows by design, because the listener's security model
is owner-only mode bits, which Windows cannot express. WSL2 remains the route
that runs the same binary every release is built and tested against. See the
[Installation Guide](docs/INSTALLATION.md#windows).

### Build from Source

```bash
git clone https://github.com/tradik/mddb.git
cd mddb
make build                 # host platform
make build-windows         # cross-compile windows/amd64 into dist/
./services/mddbd/mddbd
```

### Development with Go Workspace

MDDB is a Go monorepo with multiple modules (`services/mddbd`, `services/mddb-cli`, `clients/go/mddb`, `tools/bench`). A [`go.work`](go.work) file at the repo root enables Go workspace mode for local development:

- **Cross-module refactoring**: renaming a symbol in `services/mddbd` immediately updates references in `services/mddb-cli` via `gopls`.
- **Unified build**: `go build ./services/mddbd/... ./services/mddb-cli/... ./tools/bench/...` from the repo root.
- **IDE "goto definition"** works across module boundaries without opening each module separately.

#### `services/mddbd` internal package structure (GO-015)

The daemon is split into importable `internal/` packages that can be tested on their own:

| Area | Packages |
|---|---|
| Storage & docs | `internal/storage` (the `Doc` type, key builders, proto conversion), `internal/binlog` (replication log), `internal/compression`, `internal/delta` |
| Search | `internal/fts` (full-text), `internal/vector` (ANN/embeddings/SIMD), `internal/geo`, `internal/spell`, `internal/embedding` |
| Subsystems | `internal/cache`, `internal/metrics` (inverted via `StatsProvider`), `internal/indexqueue` (inverted via `Store`), `internal/ttl` (inverted via `Reaper`), `internal/encryption`, `internal/webhooks`, `internal/automationlog`, `internal/schema`, `internal/temporal`, `internal/audit` |
| Shared utilities | `internal/envconf`, `internal/sliceutil`, `internal/httpclient` (pooled SSRF-safe client), `internal/wikitext`, `internal/sentiment` |

HTTP/gRPC/MCP/GraphQL handlers are in `package main`, as thin transport over these packages. The HTTP API client is a separate shared module, [`clients/go/mddb`](clients/go/mddb/) (`github.com/tradik/mddb/clients/go/mddb/v2`), consumed by `mddb-cli` and external Go integrations.

**CI runs in module-isolation mode** (`GOWORK=off` in [`.github/workflows/test.yml`](.github/workflows/test.yml) and [`release.yml`](.github/workflows/release.yml)) so each module builds and tests independently. This catches missing `require` entries that workspace mode would transparently resolve from sibling modules.

To use the same mode locally for debugging:

```bash
GOWORK=off go build ./...   # from inside services/mddbd
```

Regenerating protos (`buf generate`) and Docker builds are unaffected by `go.work`. They operate on individual modules.

## 📦 Packages & Client Libraries

MDDB ships as a monorepo with multiple packages:

### Server & Tools

| Package | Language | Location | Description |
|---------|----------|----------|-------------|
| **mddbd** | Go | `services/mddbd/` | Database server (HTTP + gRPC + GraphQL + MCP) |
| **mddb-panel** | React/JS | `services/mddb-panel/` | Web admin panel |
| **mddb-viewer** | React/JS | `services/mddb-viewer/` | Web app where clinicians sign in and read CT and X-ray studies |
| **mddb-cli** | Go | `services/mddb-cli/` | Command-line client with GraphQL support |
| **mddb-chat** | Rust | `services/mddb-chat/` | WebSocket chat server with LLM integration |
| **mddb-chat-widget** | JS/TS | `services/mddb-chat-widget/` | Embeddable JS chat widget |

### Client Libraries (REST)

Zero-dependency HTTP clients - copy a single file into your project:

| Library | Language | Location | Install |
|---------|----------|----------|---------|
| **PHP Extension** | PHP 8.0+ | `services/php-extension/mddb.php` | Copy `mddb.php` into your project |
| **Python Extension** | Python 3.8+ | `services/python-extension/mddb.py` | Copy `mddb.py` into your project |

**PHP:**
```php
require_once 'mddb.php';
$db = mddb::connect('localhost:11023', 'write');
$db->collection('blog')->add('hello', 'en_US', ['author' => ['John']], '# Hello');
$results = $db->collection('blog')->vectorSearch('cancel subscription', 5, 0.7);
```

**Python:**
```python
from mddb import MDDB
db = MDDB.connect('localhost:11023', 'write').collection('blog')
db.add('hello', 'en_US', {'author': ['John']}, '# Hello')
results = db.vector_search('cancel subscription', top_k=5)
```

### Client Libraries (gRPC)

High-performance clients generated from Protocol Buffers:

| Library | Language | Location | Description |
|---------|----------|----------|-------------|
| **Go HTTP client** | Go | [`clients/go/mddb/`](clients/go/mddb/) | Official HTTP/JSON SDK, shared by `mddb-cli` and external Go integrations |
| **Go gRPC stubs** | Go | `services/mddbd/proto/` | Native Go gRPC stubs |
| **Python gRPC** | Python | `clients/python/` | Generated Python gRPC client |
| **Node.js gRPC** | Node.js | `clients/nodejs/` | Uses `@grpc/grpc-js` |

Proto definitions at `proto/mddb.proto` - generate clients for any language supported by protobuf.

The Go HTTP SDK is a standalone module, `github.com/tradik/mddb/clients/go/mddb/v2`, tagged `clients/go/mddb/vX.Y.Z` with each server release (`go get github.com/tradik/mddb/clients/go/mddb/v2@latest`):

```go
import mddb "github.com/tradik/mddb/clients/go/mddb/v2" // replace => ./clients/go/mddb in the monorepo

c := mddb.New("http://localhost:11023", mddb.WithAPIKey(os.Getenv("MDDB_API_KEY")))
doc, err := c.Add(ctx, mddb.AddRequest{Collection: "blog", Key: "hello", Lang: "en", ContentMD: "# Hi"})
```

### Docker Images ([Docker Hub](https://hub.docker.com/r/tradik/mddb))

| Image | Size | Description |
|-------|------|-------------|
| `tradik/mddb:latest` | ~47MB | Database server with MCP built-in (Alpine) |
| `tradik/mddb:panel` | ~88MB | Web admin panel (Node Alpine) |

There is no CLI image. `mddb-cli` ships in the release archives (`.tar.gz`, `.deb`, `.rpm`), Homebrew (`brew install tradik/tap/mddb-cli`) and snap (`snap install mddb-cli`). To run it in a container, build it from the repository root: `docker build -f services/mddb-cli/Dockerfile -t mddb-cli .`

### System Packages

| Format | Platform | Contents |
|--------|----------|----------|
| `.deb` | Debian/Ubuntu | mddbd + systemd unit + man page |
| `.rpm` | RHEL/CentOS/Fedora | mddbd + systemd unit + man page |
| `.tar.gz` | Any (Linux, macOS, FreeBSD) | Standalone binary |

## 💡 Key Features

### AI & Search
- ✅ **MCP Server** - 146 built-in tools via Model Context Protocol 2026-07-28 and 2025-11-25, served side by side (stdio + Streamable HTTP + SSE) with `server/discover`, tool annotations, prompts, completion, and structured output
- ✅ **Chat Scenarios** (2.19.0) - An assistant's prompt, guardrails, allowed collections, style, LLM parameters and limits stored in MDDB (`/v1/chat/scenarios`, gRPC and MCP alike), edited in the panel, with a composed-prompt preview and one version counter a chat service polls to pick up changes without a restart ([API.md](docs/API.md#chat-scenarios-v1chatscenarios))
- ✅ **Chat Skills** (2.19.0) - Reusable `SKILL.md` instruction blocks attached to scenarios in a chosen order and composed after the guardrails; paste or import from an https URL (full text shown before saving, GitHub URLs pinned to a commit), versioned with a diff on update, a "used by" list and size limits; admin only ([API.md](docs/API.md#chat-skills-v1chatskills))
- ✅ **WordPress Publishing** - `wordpress_publish` / `wordpress_set_status` MCP tools create, update and (un)publish posts & pages on sites running the [mddb-sync plugin](integrations/wordpress-plugin/README.md), including tags, categories, meta fields and Polylang/WPML translations ([docs](docs/MCP.md#wordpress-publishing-tools))
- ✅ **File Upload** - Upload PDF, DOCX, XLSX, CSV, PPTX, EPUB, EML/MBOX, HTML, ODT, ODS, ODP, RTF, TEX, YAML, TXT, auto-converted to Markdown (single, batch, ingest and `mddb-cli autoindex`; `meta.conversionConfidence` flags scans and broken files)
- ✅ **Wikipedia Import** - Stream MediaWiki XML dumps (`.xml.bz2`) with wikitext to Markdown conversion, namespace filtering, batch processing
- ✅ **Vector Search** - Semantic similarity with auto-embeddings (OpenAI, Ollama, Cohere, Voyage), ARM NEON/SME SIMD acceleration
- ✅ **Query Planner & Relevance Feedback** - `algorithm: "auto"` picks the vector index per query (`explain: true` shows why); `positive`/`negative` examples correct a search with Rocchio or rescoring; client-written document summaries as a second representation (`summaryMode: blend|expand`); images from Markdown and PDF attached to hits (`includeImages`) and searchable by picture with Voyage or Cohere; `queryDecomposition: "auto"` searches a question with several needs clause by clause; after a restart a collection answers with flat and HNSW as soon as its vectors are loaded, while IVF/PQ/OPQ/SQ train in the background and `auto` skips them until they are ready ([guide](docs/SEARCH.md))
- ✅ **Full-Text Search** - Built-in inverted index with TF-IDF, BM25, BM25F, PMISparse scoring, 8 search modes (simple, boolean, phrase, wildcard, proximity, expression, range, fuzzy), typo tolerance, metadata pre-filtering, multi-language stemming and stop words (17 languages)
- ✅ **Hybrid Search** - Sparse (BM25) + dense (vector) fusion with alpha blending or RRF
- ✅ **Aggregations** - Metadata facets (value counts) and date histograms with optional pre-filtering
- ✅ **Inline Facets on Search** - Pass `facetBy` to `/v1/fts` or `/v1/hybrid-search` and get per-key value counts alongside results, with no separate aggregate call
- ✅ **Curation Rules** - Pin or hide documents for specific queries via `/v1/curation` (CRUD); applied in FTS + Hybrid pipelines
- ✅ **Zero-Shot Classification** - Classify documents against candidate labels using embedding similarity
- ✅ **Custom MCP Tools** - Define YAML-based AI tools for domain-specific workflows
- ✅ **RAG Pipeline** - Built-in support for retrieval-augmented generation workflows
- ✅ **Integrations** - Docling, Langflow, OpenSearch, SSG, wpexporter, Airbyte, WordPress Sync, GitHub Action, Grafana datasource, Chrome browser extension ([guide](docs/INTEGRATIONS.md))
- ✅ **Elasticsearch-compatible subset** - the `esCompat` module (System → Features, or `MDDB_ES_COMPAT=true`) mounts `_search`, `_count`, `_doc`, `_bulk` under `/es`, translated onto MDDB's full-text, vector (`auto`), hybrid (`rrf`) and metadata paths with the same auth, permissions and limits as `/v1`; works with the unmodified `elasticsearch-py` ([details](docs/ELASTICSEARCH-COMPAT.md))

### Core Functionality
- ✅ **Document Management** - Full CRUD with metadata and collections
- ✅ **Revision History** - Complete version control with snapshots, per-collection retention cap (`maxRevisions`) trimmed synchronously on every write
- ✅ **Metadata Search** - Fast indexed queries with multi-value tags
- ✅ **Collection Checksum** - Lightweight CRC32 checksum per collection for cache invalidation
- ✅ **Partial Document Update** - Update metadata and/or content independently
- ✅ **Document TTL** - Time-to-live with automatic cleanup
- ✅ **Temporal Tracking** - Document event history (create/update/access), hot-docs leaderboard, activity histograms (env `MDDB_TEMPORAL=true`)
- ✅ **Spell Correction** - SymSpell-based FTS spell suggestions, text cleanup, per-collection custom dictionaries (env `MDDB_SPELL=true`)
- ✅ **Automation** - Triggers, crons, webhooks with template variables, sentiment analysis, execution logs
- ✅ **Multi-language** - Same key, multiple languages
- ✅ **Schema Validation** - JSON Schema validation per collection
- ✅ **Per-Collection Storage Backends** - Choose BoltDB (default), in-memory (ephemeral), or S3/MinIO per collection
- ✅ **Persistent Chat Conversations** (2.19.0) - Per-user conversations for `mddb-chat` stored in mddbd: a host API over REST and gRPC (create, resume with the last N messages, end, export and delete everything of a user for GDPR), every call bound to the user id (`sub`) of the host's signed join token, per-scenario retention, tenant-scoped, read-only MCP tools ([API](docs/API.md#chat-conversations-v1chatconversations))
- ✅ **Corpus Packs** - Build a collection once (documents, full-text index, vectors) and install it read-only on any server with `mddb-cli corpus install`, no re-embedding or reindexing; licences mandatory
- ✅ **Medical Imaging** - The `dicom` module (off by default) imports CT and X-ray studies, finds abdominal organs, measures them, suggests places for a clinician to review, measures the spine, the aorta and body composition, looks at the abdominal wall, the bowel and the vessels, reports on a study, sets measurements beside published reference values, compares one subject's studies over time, and puts them in one history with the treatments and other events a clinician enters ([docs](docs/DICOM.md))

### APIs & Protocols
- ✅ **HTTP/JSON REST** - Easy debugging, extensive docs
- ✅ **gRPC/Protobuf** - 16x faster, 70% smaller payload
- ✅ **GraphQL** - Flexible queries, schema introspection, Playground
- ✅ **CLI Client** - Full-featured command-line with GraphQL support
- ✅ **Web Panel** - React UI with REST/GraphQL toggle

### Security & Access
- ✅ **Authentication** - JWT tokens and API keys; OAuth 2.1 on the MCP listener for claude.ai connectors ([MCP.md](docs/MCP.md#oauth-21-for-claudeai-connectors))
- ✅ **Authorization** - Collection-level RBAC (Read/Write/Admin)
- ✅ **Per-Protocol Access Modes** - `MDDB_MCP_MODE=read` (MCP read-only), `MDDB_API_MODE`, `MDDB_GRPC_MODE`, `MDDB_HTTP3_MODE`
- ✅ **MCP Tool Control** - `MDDB_MCP_BUILTIN_TOOLS=false` to expose only custom YAML tools; `MDDB_MCP_TOOLSETS=search,code` (or per API key) to expose only some groups
- ✅ **Confirm Destructive MCP Tools** - `MDDB_MCP_CONFIRM_DESTRUCTIVE=elicit|require` makes deletes, truncation and restore ask the human through MCP elicitation first ([guide](docs/MCP.md))
- ✅ **User Management** - Multi-user with admin roles
- ✅ **[Native Multi-Tenancy](docs/MULTI_TENANCY.md)** - Namespace isolation per tenant, enforced centrally across HTTP/gRPC/GraphQL/MCP; zero config for single-tenant deployments
- ✅ **[Per-Collection Quotas](docs/MULTI_TENANCY.md)** - `maxDocuments`, `maxBytes`, `maxVectors` and a daily embedding budget per collection (507/429 on every protocol), plus `MDDB_DISK_RESERVE_BYTES` and `MDDB_VECTOR_RAM_LIMIT_BYTES`
- ✅ **[Tenant Isolation](docs/MULTI_TENANCY.md#tenant-limits-and-isolation-v2198)** - Tenant-wide quotas (documents, bytes, vectors, collections, embedding budget, vector RAM share), per-tenant and per-key request rate and concurrency limits, background queues shared fairly between tenants, `GET /v1/tenants/{id}/usage` and `mddb_tenant_*` metrics
- ✅ **Group Permissions** - Organize users into groups
- ✅ **[TLS / HTTPS](docs/TLS.md)** - `MDDB_TLS_ENABLED=true`, `MDDB_TLS_CERT`, `MDDB_TLS_KEY`, taking a user-supplied PEM cert and key, TLS 1.2 minimum
- ✅ **[Mutual TLS (mTLS)](docs/TLS.md#quick-start-mtls--clients-must-present-certificates)** - `MDDB_TLS_CLIENT_CA` points to a PEM bundle of trusted client CAs; `MDDB_TLS_CLIENT_AUTH=require` (default) or `request`. Rejects unauthenticated clients when `require`
- ✅ **Unix Domain Socket transport** - `MDDB_HTTP_ADDR=unix:/tmp/mddb-http.sock` and `MDDB_GRPC_ADDR=unix:/tmp/mddb-grpc.sock`, a zero-network local transport with `0600` filesystem perms. Clients in Python (`MDDB.connect('unix:/tmp/mddb-http.sock')`), PHP (`mddb::connect('unix:/tmp/mddb-http.sock')`), Node/Python gRPC (`unix:/tmp/mddb-grpc.sock` channel target)
- ✅ **Audit log (ISO 27001 / SOC 2)** - `MDDB_AUDIT_ENABLED=true` persists structured JSON events (auth attempts, writes, deletes, every request to the medical imaging module) to a dedicated BoltDB bucket. Admin-only `GET /v1/audit` query with actor / action / result / time-window filters. Retention configurable via `MDDB_AUDIT_RETENTION_DAYS` (default 90)
- ✅ **Incident webhook events** - subscribe on `/v1/webhooks` to `security.auth_failure_burst`, `security.rate_limit_exceeded`, `ops.replication_lag_high`, `ops.panic_recovered`, `ops.disk_usage_high`. Panic-recovery middleware turns handler crashes into structured 500 + event instead of process kill
- ✅ **At-rest encryption (opt-in per collection)** - AES-256-GCM on document values. Enable globally with `MDDB_ENCRYPTION_KEY` (32 B base64) and flip `CollectionConfig.encrypted=true` per collection. Legacy plaintext stays readable after flip. FTS / vector indexes remain plaintext (queryable). Losing the key is terminal, so store it in an HSM with escrow
- ✅ **Encryption key rotation** - V2 ciphertext format prefixes the keyID byte so the encryptor can hold a primary plus any number of read-only previous keys. Rotate by setting a fresh `MDDB_ENCRYPTION_KEY` + `MDDB_ENCRYPTION_KEY_ID` and listing every superseded key in `MDDB_ENCRYPTION_KEYS_PREVIOUS` (JSON `[{"id":1,"key":"..."}]`). Old documents stay readable; the admin endpoint `POST /v1/encryption/rotate` (or panel "Encryption", then "Start rotation") rewrites every encrypted entry under the new primary in the background. V1 ciphertexts continue to decrypt, so the change is non-breaking
- ✅ **Audit log export to SIEM / syslog** - `MDDB_AUDIT_EXPORT_WEBHOOK_URL` mirrors every audit event as JSON to a SIEM (Splunk HEC, Datadog Logs, ELK) with custom auth headers from `MDDB_AUDIT_EXPORT_WEBHOOK_HEADER`. `MDDB_AUDIT_EXPORT_SYSLOG_ADDR=host:port` (or `tcp://host:port`) sends RFC 5424 framed messages to a syslog collector. Both can run together. Per-sink delivered/failed/dropped counters at `GET /v1/audit/exporters` and in the Security panel
- ✅ **HTTP + gRPC rate limiting** - `MDDB_RATE_LIMIT_ENABLED=true` enforces a single sliding-window budget across both transports (per-IP by default, `MDDB_RATE_LIMIT_BY=user` keys on authenticated username). Emits `X-RateLimit-*` headers + `429 Retry-After` on HTTP; `ResourceExhausted` on gRPC. Health / metrics endpoints are always exempt. The client IP header (`MDDB_CLIENT_IP_HEADER`: `X-Forwarded-For` by default, `Forwarded`, `CF-Connecting-IP`, `X-Real-IP`, ...) and PROXY protocol v1/v2 (`MDDB_PROXY_PROTOCOL=on`) count only from proxies listed in `MDDB_TRUSTED_PROXIES` (IPs/CIDRs, empty = trust nobody); setup for nginx, Traefik, Caddy, HAProxy, F5, NetScaler, vTM, Cloudflare/cloudflared and AWS ALB/NLB in [config.md](docs/config.md#proxies-and-load-balancers) ([details](docs/config.md#client-ip-and-trusted-proxies))
- ✅ **Server-side result cap** - every search returns at most `MDDB_SEARCH_MAX_LIMIT` results (default 1000) on REST, gRPC, MCP and GraphQL, lowered further per collection by `retrieval.maxTopK`; a capped response says `"limitCapped": true` with the `limit` used ([details](docs/SEARCH.md#result-limits))
- ✅ **Production hardening switch** - `MDDB_PRODUCTION=true` fails startup unless every compliance guardrail is satisfied (auth on, JWT secret of 32 bytes or more, TLS on, CORS explicit, audit + rate limit enabled). Unset = silent warning; no breaking change for existing deployments. **[Details](docs/config.md#production-hardening-iso-27001--soc-2)**

**[Full compliance map, threat model, operational checklist](docs/SECURITY.md)**

### Replication
- ✅ **Leader-Follower Replication** - Binlog streaming over gRPC for read scaling
- ✅ **Leader Election (2.19.8)** - With `MDDB_CLUSTER_PEERS` three or more nodes elect the leader by majority, replace a failed one, answer writes on other nodes with the leader's address, and set aside writes a returning old leader alone had; optional quorum acknowledgements ([CLUSTER.md](docs/CLUSTER.md))
- ✅ **Collection Placement (2.19.8)** - With `MDDB_PLACEMENT_GROUPS` several clusters (node groups) share the collections, each group holding whole collections; any node routes a request to the group holding its collection, cross-search and stats ask every group, and `mddb-cli placement move` moves a collection to another group while it takes writes. One collection is never split across groups, and nothing rebalances on its own ([CLUSTER.md](docs/CLUSTER.md#placing-collections-across-groups))
- ✅ **Scoped MCP API Keys (2.19.9)** - An MCP API key can be limited to chosen collections, to reads, or to one chat scenario (its collections, read-only, with the scenario's prompt as the MCP `instructions`); OAuth tokens carry the scope of their key ([MCP.md](docs/MCP.md))
- ✅ **Removing Permissions (2.19.9)** - `DELETE /v1/auth/permissions` and `/v1/auth/group-permissions`, GraphQL `deletePermission` / `deleteGroupPermission`, and a remove button in the panel ([AUTHENTICATION.md](docs/AUTHENTICATION.md))
- ✅ **Connecting an MCP Client to a Running Server (2.19.9)** - `MDDB_MCP_PUBLIC_URL` and `/v1/config` report how MCP is reached; the panel's Claude tab builds the command, the project file and the connector steps for this server ([LLM_CONNECTIONS.md](docs/LLM_CONNECTIONS.md))
- ✅ **Who Can Read a Chat Scenario (2.19.10)** - `GET /v1/chat/scenarios/{name}/access` lists every user with the grant that lets them read the scenario's collections; the panel shows it in the scenario's *Access* card, with links to LLM Connections, Users and Groups ([API.md](docs/API.md#chat-scenarios-v1chatscenarios))
- ✅ **Open WebUI (2.19.10)** - MDDB plugs into Open WebUI as an External Knowledge source (OpenAI-compatible vector stores at `/v1/vector_stores`, or the Qdrant provider at `/qdrant`), as its web search, reranker and document loader (`/v1/web-search`, `/v1/rerank`, `/v1/extract`), and mddb-chat serves each chat scenario as a model (`/v1/models`, `/v1/chat/completions`); every surface is a module, off by default ([OPENWEBUI.md](docs/OPENWEBUI.md), [LLM_CONNECTIONS.md](docs/LLM_CONNECTIONS.md#open-webui))
- ✅ **Qdrant-compatible point query (2.19.10)** - `qdrant-client`'s `query_points` searches a collection under `/qdrant` ([QDRANT_COMPAT.md](docs/QDRANT_COMPAT.md))
- ✅ **VS Code (2.19.10)** - the panel writes `.vscode/mcp.json` for the chat built into VS Code, with the key kept in VS Code's secret storage ([LLM_CONNECTIONS.md](docs/LLM_CONNECTIONS.md#vs-code-v21910))
- ✅ **Automatic Catch-up** - Followers pull missing transactions
- ✅ **Zero-Downtime Snapshots** - Full sync for new followers
- ✅ **Cluster Monitoring** - Web panel with health and lag metrics

**[See all features](docs/FEATURES.md)** | **[Compare with alternatives](docs/COMPARISON.md)** | **[Measured benchmarks](docs/BENCHMARK.md)**

## 🔄 Replication Architecture

MDDB supports leader-follower replication, so you can scale reads horizontally.

```mermaid
graph LR
    C[Clients] -->|Writes/Reads| L[Leader]
    C -->|Reads| F1[Follower 1]
    C -->|Reads| F2[Follower 2]
    L -->|gRPC StreamBinlog| F1
    L -->|gRPC StreamBinlog| F2
```

- **Leader**: Handles writes, maintains changes in a binary log, and streams them via gRPC.
- **Followers**: Read-only, pulls transactions, reconnects automatically.

**[Read Full Replication Guide](docs/REPLICATION.md)**

## 🎨 Web Admin Panel

Modern React-based UI for managing documents, users, and search with REST/GraphQL API toggle.

![MDDB Web Panel](services/ssg-template/images/panel.png)

**Features:** Browse collections, view/edit documents, vector search, user management, API mode switching (REST and GraphQL), live markdown preview.

**[Panel documentation](docs/PANEL.md)**

## 📖 Quick Examples

### Upload Files (PDF, DOCX, HTML, ODT, RTF, TEX, YAML, TXT)

```bash
# Upload a PDF, auto-converted to Markdown
curl -X POST http://localhost:11023/v1/upload \
  -F "collection=docs" \
  -F "lang=en_US" \
  -F "file=@report.pdf"

# Upload with custom key and metadata
curl -X POST http://localhost:11023/v1/upload \
  -F "collection=docs" \
  -F "key=user-manual" \
  -F "lang=en_US" \
  -F 'meta={"category":["documentation"]}' \
  -F "file=@manual.docx"

# Batch upload multiple files
curl -X POST http://localhost:11023/v1/upload \
  -F "collection=docs" \
  -F "lang=en_US" \
  -F "files[]=@doc1.pdf" \
  -F "files[]=@doc2.html" \
  -F "files[]=@doc3.txt"
```

### Add and Retrieve Documents

```bash
# Add a document
curl -X POST http://localhost:11023/v1/add \
  -H 'Content-Type: application/json' \
  -d '{
    "collection": "blog",
    "key": "hello-world",
    "lang": "en_US",
    "meta": {"author": ["John"], "tags": ["tutorial"]},
    "contentMd": "# Hello World\n\nWelcome to MDDB!"
  }'

# Get document
curl -X POST http://localhost:11023/v1/get \
  -H 'Content-Type: application/json' \
  -d '{"collection": "blog", "key": "hello-world", "lang": "en_US"}'

# Search by metadata
curl -X POST http://localhost:11023/v1/search \
  -H 'Content-Type: application/json' \
  -d '{"collection": "blog", "filterMeta": {"tags": ["tutorial"]}, "limit": 10}'
```

### Vector Search (Semantic)

```bash
# Documents auto-embedded in background
# Search by meaning, not keywords
curl -X POST http://localhost:11023/v1/vector-search \
  -H 'Content-Type: application/json' \
  -d '{
    "collection": "kb",
    "query": "how do I cancel my subscription?",
    "topK": 5,
    "threshold": 0.7,
    "includeContent": true
  }'
```

### Hybrid Search (Sparse + Dense)

Combine keyword (BM25/BM25F) and semantic (vector) search in a single query. Two merge strategies:
- **Alpha Blending**: `combined = (1-a) * BM25_score + a * vector_score`, with a configurable weight
- **RRF (Reciprocal Rank Fusion)**: rank-based fusion that tolerates different score distributions

```bash
curl -X POST http://localhost:11023/v1/hybrid-search \
  -H "Content-Type: application/json" \
  -d '{
    "collection": "docs",
    "query": "machine learning",
    "topK": 10,
    "strategy": "alpha",
    "alpha": 0.5
  }'
```

### Full-Text Search (7 Modes)

FTS supports simple, boolean, phrase, wildcard, proximity, range, and fuzzy modes with auto-detection:

```bash
# Simple search with metadata pre-filtering
curl -X POST http://localhost:11023/v1/fts \
  -H "Content-Type: application/json" \
  -d '{
    "collection": "blog",
    "query": "getting started",
    "limit": 10,
    "algorithm": "bm25",
    "filterMeta": {"category": ["tutorial"]}
  }'

# Boolean search (AND, OR, NOT, +required, -excluded)
curl -X POST http://localhost:11023/v1/fts \
  -H "Content-Type: application/json" \
  -d '{
    "collection": "blog",
    "query": "rust AND performance NOT garbage",
    "mode": "boolean"
  }'

# Phrase search (exact sequence)
curl -X POST http://localhost:11023/v1/fts \
  -H "Content-Type: application/json" \
  -d '{
    "collection": "blog",
    "query": "\"machine learning\"",
    "mode": "phrase"
  }'

# Proximity search (terms within N words)
curl -X POST http://localhost:11023/v1/fts \
  -H "Content-Type: application/json" \
  -d '{
    "collection": "blog",
    "query": "\"database performance\"~5",
    "mode": "proximity",
    "distance": 5
  }'
```

### GraphQL

```bash
# Enable GraphQL
docker run -e MDDB_GRAPHQL_ENABLED=true -p 11023:11023 tradik/mddb

# Query
curl -X POST http://localhost:11023/graphql \
  -H 'Content-Type: application/json' \
  -d '{
    "query": "{ document(collection: \"blog\", key: \"hello-world\", lang: \"en\") { contentMd meta } }"
  }'

# Interactive Playground
open http://localhost:11023/playground
```

### CLI Client

```bash
# Install CLI
wget https://github.com/tradik/mddb/releases/latest/download/mddb-cli-latest-linux-amd64.deb
sudo dpkg -i mddb-cli-latest-linux-amd64.deb

# Use CLI
mddb-cli add blog hello en_US -f post.md -m "author=John,tags=tutorial"
mddb-cli get blog hello en_US
mddb-cli search blog -f "tags=tutorial"
mddb-cli fts blog --query="getting started"
mddb-cli stats

# Share a collection as a read-only corpus pack
mddb-cli corpus build blog --license CC-BY-4.0 --version 1.0
mddb-cli corpus install ./blog-1.0.mddbpack    # on another server

# Import CT or X-ray studies (needs the dicom module)
mddb-cli dicom import ./study -c imaging --subject SUBJ-001
# Find an organ and list places in it for a clinician to review
mddb-cli dicom segment dicom/2.25.1001/2.25.2001 -c imaging --organ leftKidney
mddb-cli dicom review dicom/2.25.1001/2.25.2001/masks/left-kidney -c imaging
# Everything measured about the study, without what identifies the patient
mddb-cli dicom report dicom/2.25.1001 -c imaging --deidentify
# Enter a treatment, and show everything known about the subject by date
mddb-cli dicom events add -c imaging --subject SUBJ-001 --date 2023-05-12 --kind shockWave --side left
mddb-cli dicom history -c imaging --subject SUBJ-001
# State the height, so that the report can relate the measurements to it
mddb-cli dicom facts set -c imaging --subject SUBJ-001 patientHeightM=1.65@2024-05-01
```

**[API reference](docs/API.md)** | **[Use case examples](docs/USE_CASES.md)** | **[Client libraries](docs/EXAMPLES.md)**

## 📚 Documentation

**🌐 [Official Website](https://mddb.tradik.com/mddb/)** - Complete documentation, downloads, examples

### Getting Started
- **[Quick Start Guide](docs/QUICKSTART.md)** - 5-minute setup
- **[Installation Guide](docs/INSTALLATION.md)** - All platforms (Linux, macOS, FreeBSD, Windows)
- **[Use Cases](docs/USE_CASES.md)** - Real-world examples

### API Documentation
- **[HTTP/JSON API](docs/API.md)** - Complete REST API reference
- **[gRPC API](docs/GRPC.md)** - High-performance protocol guide
- **[GraphQL API](docs/GRAPHQL.md)** - Flexible query language
- **[OpenAPI/Swagger](docs/openapi.yaml)** - Machine-readable spec
- **[REST API reference](https://mddb.tradik.com/docs/api/reference/)** - every endpoint and schema from the OpenAPI spec, with a Try it console

### Features & Guides
- **[Vector Search](docs/EMBEDDING_PROVIDERS.md)** - Semantic search setup (OpenAI, Cohere, Voyage, Ollama)
- **[RAG Pipeline](docs/RAG-PIPELINE.md)** - Complete RAG implementation guide
- **[Search Algorithms](docs/SEARCH.md)** - TF-IDF, BM25, BM25F, PMISparse, Flat, HNSW, IVF, PQ, OPQ, SQ, SQ4, BQ, and `algorithm: "auto"`
- **[Vector Quantization](docs/QUANTIZATION.md)** - Per-collection int8/int4 scalar quantization (4-8x compression)
- **[Server-Sent Events](docs/SSE.md)** - Real-time document change notifications with auth and rate limiting
- **[Search algorithms](docs/SEARCH.md)** - Inverted index, four ranking algorithms, multi-language
- **[Zero-Shot Classification](docs/ZERO-SHOT-CLASSIFICATION.md)** - Classify documents against labels using embeddings
- **[PMISparse](docs/PMISPARSE.md)** - Two-phase BM25 + PPMI query expansion (invented by Tradik Limited)
- **[Webhooks](docs/API.md#getpost-v1webhooks)** - Event-driven integration (API reference)
- **[Automations](docs/AUTOMATIONS.md)** - Triggers, crons, webhooks, sentiment, template variables; scheduled backups and synced sources (sitemap, URL list or S3 prefix kept in step with a collection; run now and each source's last result, v2.19.0; a git repository at a branch, tag or its latest release, v2.19.5)
- **[Temporal Tracking](docs/TEMPORAL-TRACK.md)** - Document event history, hot-docs leaderboard, activity histograms
- **[Spell Correction](docs/SYMSPELL.md)** - SymSpell FTS spell suggestions, text cleanup, custom dictionaries
- **[Authentication](docs/AUTHENTICATION.md)** - JWT & API keys, RBAC, MCP OAuth 2.1
- **[Web Panel](docs/PANEL.md)** - Admin UI guide
- **[LLM Connections](docs/LLM_CONNECTIONS.md)** - MCP for Claude, ChatGPT, Ollama, DeepSeek
- **[Using MDDB from AI Agents](docs/AGENTS.md)** - MCP toolsets and keys, agent instructions for Claude Code / Cursor / Windsurf, `autoindex`, passages and the context budget, code symbols and graph, corpus packs, confirming destructive tools
- **[Reference Coding](docs/REFERENCE-CODING.md)** - Other projects' code as searchable references, with their licences
- **[Code Intelligence](docs/CODE-INTELLIGENCE.md)** - Definitions, references, callers and implementations: heuristic for 13 programming languages, precise from a language server with `autoindex --semantic`
- **[Integrations](docs/INTEGRATIONS.md)** - Docling, Langflow, OpenSearch (and when MDDB alone is enough), SSG, wpexporter, Airbyte, WordPress Sync, GitHub Action, Grafana datasource, Chrome browser extension, LangChain / LangGraph
- **[Elasticsearch-compatible subset](docs/ELASTICSEARCH-COMPAT.md)** - the `esCompat` module (or `MDDB_ES_COMPAT=true`): unmodified Elasticsearch clients index, search (`match`, `bool`, `term`, `range`, `knn`, `highlight`, `terms` aggs) and delete under `/es`; unsupported clauses are a 400 naming them
- **[Bulk Import](docs/BULK-IMPORT.md)** - `mddb-cli autoindex` for a directory or repository, and the converters it uses
- **[Blog](blog/)** - Release announcements and engineering notes

### Operations
- **[Docker Guide](docs/DOCKER.md)** - Container deployment
- **[Backup, Restore & Repair](docs/BACKUP.md)** - Consistent verified backups, safe restores, `mddbd -verify-db` / `-repair-db` for a damaged database file; scheduled backups with retention to a local directory or S3
- **[Deployment](docs/DEPLOYMENT.md)** - Production setup
- **[Storage Tuning](docs/STORAGE-TUNING.md)** - Disks, filesystems, WSL2, macOS, FreeBSD, ZFS; fast restarts of large databases
- **[Storage Layout](docs/STORAGE-LAYOUT.md)** - One file, or one file per collection (`MDDB_STORAGE_LAYOUT`)
- **[Corpus Packs](docs/CORPUS-PACKS.md)** - Portable read-only collections: `mddb-cli corpus build` / `install` / `list` / `remove`
- **[Medical Imaging](docs/DICOM.md)** - CT and X-ray studies in DICOM format: import, find organs, measure, review, compare over time, view in 3D; [API reference](docs/DICOM-API.md); [viewer for clinicians](docs/VIEWER.md)
- **[Telemetry](docs/TELEMETRY.md)** - Prometheus metrics (with query-shape counters), Grafana, OpenTelemetry traces over OTLP (`MDDB_OTEL_ENDPOINT`), and the diagnose bundle without user data (`mddb-cli diagnose`) to attach to an issue
- **[Health Checks](docs/HEALTHCHECK.md)** - Docker & Kubernetes
- **[Benchmarks](docs/BENCHMARK.md)** - FTS algorithm comparison, measured; `make bench-profile PROFILE=small|full` measures search latency and recall@10 per vector algorithm, ingest, start-up, kill -9 recovery and follower catch-up into [docs/benchmarks/](docs/benchmarks/) (TEST-005)
- **[Architecture](docs/ARCHITECTURE.md)** - System design

### Development
- **[Client Libraries](docs/EXAMPLES.md)** - PHP, Python, Go, Node.js
- **[Custom MCP Tools](docs/CUSTOM-TOOLS.md)** - YAML-defined AI tools
- **[Examples](docs/EXAMPLES.md)** - Code samples
- **[Contributing](CONTRIBUTING.md)** - Development guide
- **[Versioning](VERSIONING.md)** - What moves with a release, and what does not
- **[Changelog](CHANGELOG.md)** - Version history

## 🏗️ Architecture

```
┌─────────────────────────────────────────────────────┐
│     AI Agents (Claude, ChatGPT, Cursor, Windsurf)   │
│     |  MCP (stdio / HTTP :9000)                     │
├─────────────────────────────────────────────────────┤
│         Other Clients                               │
├──────────┬──────────┬──────────┬────────────────────┤
│HTTP/JSON │gRPC/Proto│ GraphQL  │ HTTP/3             │
│  :11023  │  :11024  │ /graphql │ :11443             │
├──────────┴──────────┴──────────┴────────────────────┤
│           MDDB Server (Go)                          │
│  - File Upload (PDF/DOCX/HTML/TXT to Markdown)      │
│  - Auto-Embeddings (OpenAI, Ollama, Cohere, Voyage) │
│  - Vector + Full-Text + Hybrid Search               │
│  - Zero-Shot Classification                         │
│  - Automation (triggers, crons, webhooks)           │
│  - JWT Auth + RBAC                                  │
├─────────────────────────────────────────────────────┤
│      BoltDB (Embedded ACID Storage)                 │
│  - B+Tree index, single-file, MVCC transactions     │
└─────────────────────────────────────────────────────┘
```

**[Detailed architecture](docs/ARCHITECTURE.md)**

## 🏁 Used by

- **[daemonports.org](https://daemonports.org/)**: about 120,000 pages from the
  ports trees of five BSD systems in one collection, refreshed every 30 minutes;
  its public full-text search and autocomplete (`POST /v1/fts`,
  `GET /v1/autocomplete` behind nginx) are served by mddb on FreeBSD with ZFS. Its
  [stats page](https://daemonports.org/stats/) shows mddb's live memory and
  disk use.

Running mddb in something public? Open an issue or a PR to be listed here and
on [mddb.tradik.com](https://mddb.tradik.com/).

## 🎨 Brand

The logo, its icons and banners live in [`brand/`](brand/). Colours, contrast
ratios (WCAG 2.2), clear space, backgrounds and the size matrix are in
**[brand/USAGE.md](brand/USAGE.md)**. Rasters are generated from the SVG master
with `make brand-icons` and checked with `make test-export-brand`.

## 🤝 Contributing

Contributions welcome! See **[CONTRIBUTING.md](CONTRIBUTING.md)** for guidelines.

**Security issues:** See **[SECURITY.md](SECURITY.md)**

## 📄 License

MDDB is source-available. The server, CLI, panel and chat service are under the
**Business Source License 1.1** ([LICENSE](LICENSE)): free to run in production
inside your organisation, free to modify; offering MDDB itself to third parties as
a hosted or embedded product needs a commercial licence. Each version becomes
Apache-2.0 four years after its release. The client libraries, integrations and
protocol definitions are **BSD-3-Clause**. The directory map, the FAQ and how to
get a commercial licence or support are in **[LICENSING.md](LICENSING.md)**.
Releases up to 2.18.10 stay BSD-3-Clause.

## 🔗 Quick Links

- **[GitHub](https://github.com/tradik/mddb)** - Source code
- **[Docker Hub](https://hub.docker.com/r/tradik/mddb)** - Container images
- **[Releases](https://github.com/tradik/mddb/releases)** - Download binaries
- **[Documentation](https://mddb.tradik.com/mddb/)** - Full docs
- **[LLM Connections](docs/LLM_CONNECTIONS.md)** - Claude, ChatGPT, Ollama, DeepSeek, Manus, Bielik.ai
- **[Issues](https://github.com/tradik/mddb/issues)** - Bug reports
