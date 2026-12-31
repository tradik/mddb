---
title: "MDDB Features"
slug: "docs/features"
description: "The complete MDDB feature list by category: storage, search, protocols, authentication, replication, automation, geo and the web admin panel."
status: publish
---

# MDDB Features

MDDB features by category.

## Core Database Features

### Temporal Tracking
- Create, update, and access events per collection
- Activity histogram: event frequency by day, week or month
- Hot documents: the top N most-accessed documents
- Events are written asynchronously in batches, outside the read/write path
- See [TEMPORAL-TRACK.md](TEMPORAL-TRACK.md)

### Spell Correction
- Optional correction of FTS queries before execution (per collection)
- Spell Suggest API: token-level corrections with confidence scores
- Custom dictionaries: per-collection lists of domain terms, stored in BoltDB
- See [SYMSPELL.md](SYMSPELL.md)

### Document Management
- Add, retrieve, update and delete markdown documents
- Multi-value tags and structured metadata per document
- Collections that group documents
- The same document in several languages under one key
- **Template Variables** - Dynamic `{{variable}}` substitution on retrieval
- **Document TTL** - Auto-expiring documents with background cleanup
- **Schema Validation** - Optional per-collection JSON Schema validation for metadata

### Revision History
- Every update creates a new revision with the complete document content
- Any earlier version can be read through the API
- Old revisions can be truncated to save space
- **Per-Collection Retention Cap** - `maxRevisions` on `CollectionConfig` enforces a synchronous cap on every write: older revisions are trimmed in the same BoltDB transaction so the history of a frequently updated collection stays bounded. `0` (default) = unlimited. Configurable via REST `/v1/collection-config`, gRPC `SetCollectionConfig`, MCP `set_collection_config`, and the Admin Panel.

### Search & Discovery

#### Metadata Search
- Searches on metadata tags, answered from an index
- Filters on several values per tag
- Sorting by `addedAt`, `updatedAt`, or custom metadata
- Pagination with limit and offset

#### Vector Search (Semantic)
- **Auto-embeddings** - Documents embedded automatically in background
- **Multiple Providers** - OpenAI, Cohere, Voyage AI, Ollama, plus `lexical` (hashed n-grams, no model, for CI and offline use; matches spelling, not meaning)
- **Similarity Search** - Find documents by meaning
- **Multiple Algorithms** - Flat (exact), HNSW (approximate), IVF (clustered), PQ (compressed), OPQ (rotated PQ), SQ (int8 scalar quantized), SQ4 (int4), BQ (binary quantized), or `auto` to let the server choose per query
- **Query-time Algorithm Selection** - Choose algorithm per request via `algorithm` parameter
- **Threshold Filtering** - Minimum similarity score
- **Metadata Filtering** - Combine semantic + metadata filters
- **Configurable Models** - Switch providers/models without code changes
- **Background Indexing** - Non-blocking embedding generation
- **Automatic Fallback** - Falls back to flat if ANN index not ready
- **Embedding Chunking** - Auto-split long documents into paragraph-based chunks before embedding with sentence and hard-split fallbacks. Multi-key chunk storage with deduplication in search results. Configurable via `MDDB_EMBEDDING_CHUNK_SIZE` and `MDDB_EMBEDDING_CHUNK_ENABLED`; a collection can override size and mode with `embedding: {chunkSize, chunkMode}` in its collection config.
- **Embedding Cache** - Repeated queries are served from memory instead of the provider, and a reindex reuses the vectors of chunks whose text did not change. Hit/miss counters in `/metrics`; `MDDB_EMBEDDING_CACHE_SIZE=0` disables it.

#### Full-Text Search
- **Built-in Inverted Index** - No external search-engine dependency
- **TF-IDF Scoring** - Classic term frequency-inverse document frequency ranking
- **BM25 Scoring** - Okapi BM25 with document length normalization (k1=1.2, b=0.75)
- **BM25F Scoring** - Field-weighted BM25: weight matches in title, tags, description differently from body content
- **PMISparse Scoring** - Two-phase sparse retrieval with PPMI-based automatic query expansion (invented by Tradik Limited). Bridges vocabulary gap between short queries and documents without synonyms or external models. Fuzzy variant with typo tolerance.
- **Query-time Algorithm Selection** - Choose TF-IDF, BM25, BM25F, or PMISparse per request via `algorithm` parameter
- **Typo Tolerance** - Fuzzy matching with configurable edit distance (0-2) via `fuzzy` parameter
- **Porter Stemming** - Reduce words to root forms for better recall (configurable, per-query disable)
- **Synonym Expansion** - Bidirectional query-time synonym expansion with per-collection dictionaries
- **Synonym Management API** - CRUD endpoints for managing synonym dictionaries
- **Stop Word Filtering** - Remove common words
- **Multi-field Search** - Search in content and metadata
- **Language-aware** - Per-language stop words
- **Metadata Pre-filtering** - `filterMeta` parameter to scope FTS results by metadata before BM25 scoring (AND across keys, OR within key)
- **Per-Query Boost/Demote** - `boost` map keyed by `"metaKey:metaValue"` multiplies scores at query time without reindexing. Positive values boost (`5.0` → 5×), negative values demote (`-2.0` → ½×); combined multiplicatively with a `0.001` floor. Works in FTS and Hybrid search.
- **Prefix Autocomplete** - `GET /v1/autocomplete?collection=X&q=mar` returns top-N terms starting with the given prefix, ranked by document frequency. Scans the FTS inverted index and needs no additional storage. Field-scoped via `field` parameter; scan is bounded at 10k entries. Also exposed as MCP `autocomplete` tool.
- **Expression Query DSL** - `mode: "expression"` on `/v1/fts` accepts parenthesized grouping, operator precedence (NOT > AND > OR), implicit AND between adjacent atoms, and mixed atom types (terms, fuzzy `~N`, phrases, proximity, wildcards) in one query. Example: `(rust OR golang) AND "async runtime"~3 NOT legacy`.
- **Search-Result Highlighting** - `highlight: true` on `/v1/fts` returns context snippets around matched terms with each match wrapped in a configurable tag (default `<mark>…</mark>`). Clusters nearby hits, snaps to word boundaries, supports custom `highlightTag` / `maxHighlights` / `fragmentSize`. Works in every FTS mode.
- **Inline Facets** - `facetBy: ["category","lang"]` on `/v1/fts` and `/v1/hybrid-search` returns a `facets` map of per-value counts aggregated over the matched documents, without a separate `/v1/aggregate` call. `facetMaxValues` caps per-key cardinality; counts are taken after filters, boosts and curation.
- **Curation Rules** - `POST/GET/PUT/DELETE /v1/curation` pins specific documents to fixed positions and/or hides others for a given query. Rule shape: `{collection, query, matchMode: exact|contains, pins: [{key, lang, position}], hides: [...], enabled}`. Pinned results carry `pinned: true` on the wire. Applied in FTS and Hybrid pipelines after scoring, before pagination. See [SEARCH.md](SEARCH.md).

#### Hybrid Search
- **Combined Retrieval** - Merge BM25/BM25F/PMISparse keyword scores with vector semantic scores in a single query
- **Alpha Blending** - Weighted linear interpolation: `combined = (1-alpha) * FTS + alpha * vector`
- **RRF (Reciprocal Rank Fusion)** - Rank-based fusion that does not depend on how scores are distributed
- **Configurable Parameters** - `strategy`, `alpha`, `rrfK`, `algorithm`, `vectorAlgorithm`
- **API Endpoint** - `POST /v1/hybrid-search` with gRPC `HybridSearch` RPC and `hybrid_search` MCP tool
- **Distance Sort** - With a `geo` filter attached, `sort: "distance"` re-orders post-merge results by proximity ascending instead of fused score

#### Code Search & Code Graph
- **Code is indexed as code** - Identifiers are kept whole and split into parts (`parse_request`, `request`), nothing is stemmed, keywords stay searchable. A document is code by its extension or `meta.language`
- **Chunking on brackets** - `embedding.chunkMode: code` splits code for embedding where brackets balance, so a chunk is a whole function
- **Symbols** - `defines`, `uses` and `imports` extracted on save for CSS, JavaScript/TypeScript, HTML, C, C++, assembly, Go, Rust, Java, Python, Ruby, PHP, Terraform, Kubernetes/OpenShift manifests, Kustomize and Ansible; filter on them with `meta.defines=` / `meta.uses=`
- **Connection graph** - `GET /v1/code-graph` and the `code_graph` MCP tool return what a file depends on and what depends on it, with `uses-selector`, `calls`, `references` and `imports` edges and the symbol behind each. See [API.md](API.md#the-connection-graph)
- **Semantic facts (v2.19.3+)** - `mddb-cli autoindex --semantic` runs gopls, basedpyright, phpactor, clangd (C and C++, v2.19.4, with the build's `compile_commands.json`) or rust-analyzer (Rust, v2.19.4) over the checkout; `code_symbol` then answers with qualified names, the exact references per definition, `implementations` and a `precision` field. See [CODE-INTELLIGENCE.md](CODE-INTELLIGENCE.md)
- **Line answers (v2.19.13+)** - The `code_search` MCP tool lists every line holding an identifier or literal (`mode: "exact"`), or ranked hits by words or meaning, as `path:line` lines with a count; `code_symbol` takes `format: "lines"`, `exclude_tests` and a directory `path`. See [CODE-INTELLIGENCE.md](CODE-INTELLIGENCE.md#answers-in-lines-21913)

#### Geospatial Search
- **R-tree Index** - Radius and bounding-box queries over lat/lng points
- **Geohash Index** - Alternative geohash-prefix index with same API
- **GeoJSON Polygon Containment** - `POST /v1/geo-polygon` accepts GeoJSON Polygon (outer ring + holes) or MultiPolygon (union); bounding-box prefilter + ray-cast. MCP tool `geo_polygon`
- **Postcode Lookup** - Optional per-country CSV lookups for postcode → lat/lng resolution
- **Composable with FTS and vector** - Spatial filter combines freely with other search modes

#### Memory RAG (Conversational Memory)
- **Session Management**: Create, list, and track conversation sessions with user/scenario metadata
- **Message Storage**: Store user/assistant/system/tool messages with auto-embedding
- **Semantic Recall**: Retrieve relevant past messages using vector similarity search
- **Keyword Recall**: FTS-based conversation search with BM25 scoring
- **Hybrid Recall**: Combined semantic + keyword search with Reciprocal Rank Fusion (RRF)
- **Session Summarization**: Generate and store conversation summaries with embeddings
- **User/Session Filtering**: Scope recall to specific users, sessions, or message roles
- **Session TTL**: Auto-expiring sessions (default: 30 days, configurable)
- **6 MCP Tools**: `memory_start_session`, `memory_add_message`, `memory_recall`, `memory_summarize`, `memory_list_sessions`, `memory_session_history`
- **API Endpoints**: `POST /v1/memory/session`, `/message`, `/recall`, `/summarize`, `/sessions`, `/history`

#### Persistent Chat Conversations (v2.19.0)
- **Per-user conversations**: The conversations of `mddb-chat` users stored in mddbd: messages, tool calls, model, provider, token usage, times
- **Bound to the user**: Every read and write names the `sub` of the host's signed join token; another user's conversation answers 404
- **Resume**: Read a conversation with its last N messages after a reconnect, a new pod or a restart
- **User controls**: New conversation, end, delete one, delete or export everything of a user
- **Retention per scenario**: `retentionDays` per conversation, refreshed on every write, enforced by the TTL reaper
- **Tenant-scoped**: `<tenant>/chat_conversations`; least privilege is read/write on that one collection
- **API Endpoints**: `/v1/chat/conversations` (REST), 8 gRPC RPCs, read-only MCP tools `chat_conversation_list`, `chat_conversation_get`. See [API.md](API.md#chat-conversations-v1chatconversations)

#### Zero-Shot Classification
- **Embedding-based**: Classify documents against candidate labels using cosine similarity
- **No Training Data**: Works with any embedding provider
- **Document or Text**: Classify by document reference (reuses existing embedding) or raw text
- **Batch Labels**: All candidate labels embedded in a single batch call
- **Configurable**: `topK`, `multi` (return all above threshold), `threshold`
- **API Endpoint**: `POST /v1/classify` with gRPC `Classify` RPC and `classify_document` MCP tool

## Optional modules

Parts of the server an administrator switches on and off on the panel's
*Features* page, with `PUT /v1/features/{name}`, gRPC `SetFeature` or the MCP
tool `feature_set`. A module that is off answers its API routes with 404
`{"error":"feature disabled"}`, its MCP tools leave `tools/list`, and its panel
pages leave the menu; what it stored stays and is back when it is switched on
again. Documents, collections, full-text and vector search, sign-in and
backups are always on. The operator can lock modules off with
`MDDB_FEATURES_FORCE_OFF` (a comma-separated list of setting names).

`GET /v1/features` returns, per module, the short `title` and one-sentence
`summary` shown on the Features page (2.19.11) and the technical
`description` shown behind its help control.

| Module | Setting name | What switching it on gives you | Technical detail | New server |
|---|---|---|---|---|
| Chat assistants | `chat` | Chat assistants that answer questions from your collections. | Chat scenarios, conversations and skills, and the join of the mddb-chat service. | on |
| Tools from other MCP servers | `chatExternalMcp` | Lets chat assistants use read-only tools of other MCP servers you add. | A scenario lists the external MCP servers and tools it may call; each tool is checked against its server when the scenario is saved. Needs chat. | off |
| Geo search | `geo` | Find documents near a place, inside a box or inside a drawn area. | Radius, bounding box and polygon queries over location metadata, geohash helpers and the geo index. | on |
| Activity over time | `temporal` | Shows which documents are created, changed or read most, and when. | Document events, hot documents and histograms under /v1/temporal/. | on |
| Spell checker | `spell` | Suggests corrections for misspelled search words. | Suggestions, cleanup and a dictionary per collection. | on |
| Pinned and hidden results | `curation` | Pin chosen documents to the top of a query's results, or hide them. | Curation rules per collection and query. | on |
| Automation | `automation` | Runs triggers, scheduled jobs and webhooks on the server for you. | Triggers, crons and webhook actions run by the server, and their run logs. | on |
| Agent memory | `memory` | Lets AI agents keep conversations and recall them later. | Sessions, messages, recall and summaries. | on |
| Code intelligence | `codeIntel` | Find functions and classes in source code, and what uses them. | Symbols, the code graph and the reference tools over code collections. | on |
| Search quality checks | `eval` | Measures how well search finds the right documents for your test questions. | A collection's evaluation queries with their expected documents, and their scores. | on |
| Corpus packs | `corpus` | Package a collection once as a read-only pack and install it on any server. | Build, list and install corpus packs; an installed pack is a read-only collection. | on |
| Classification | `classify` | Ranks your labels against a document or a piece of text. | Labels are scored by similarity to the document or text. | on |
| Duplicate finder | `duplicates` | Finds documents that are identical or nearly the same. | Identical, similar and MinHash groups per collection. | on |
| Image documents | `images` | Serves the original picture of an image document. | The bytes of an image document over /v1/image. | on |
| Webhooks | `webhooks` | Add, list and remove webhooks. | Webhook management; webhooks already registered are delivered whether this is on or off. | on |
| Collection schemas | `schemas` | Define which metadata fields a collection's documents must have. | Schema management and /v1/validate; stored schemas are checked on every write whether this is on or off. | on |
| Collection aliases | `aliases` | Give a collection a second name, for example to switch versions without changing clients. | Create, list and delete aliases; existing aliases resolve whether this is on or off. | on |
| Search across collections | `crossSearch` | Run one query over several collections at once. | Cross search over the collections the caller may read. | on |
| Search tuning tools | `searchTuning` | Advice on search settings, and a map of how your documents relate. | The Search Advisor and the vector space projection. | on |
| Synonyms and stop words | `ftsTuning` | Edit synonyms and the words full-text search ignores. | Synonym and stop word management; stored ones apply whether this is on or off. | on |
| Web search endpoint | `webSearch` | Lets a chat front end use your collections as its web search source. | POST /v1/web-search searches the collections the caller may read, in the Open WebUI external web search shape. | off |
| Rerank endpoint | `rerankApi` | Lets other tools reorder their search results with this server's reranking model. | POST /v1/rerank scores texts with the configured reranking model. | off |
| File-to-Markdown endpoint | `extractApi` | Lets other tools convert a file to Markdown here without storing it. | PUT /v1/extract/process converts an uploaded file and returns the Markdown. | off |
| Vector store API | `vectorStores` | Lets apps built for a vector store API search your collections. | OpenAI-compatible GET /v1/vector_stores and POST /v1/vector_stores/{id}/search. | off |
| Search API under /es | `esCompat` | Lets existing search clients query your collections without code changes. | Elasticsearch-compatible subset under /es. MDDB_ES_COMPAT=true turns it on by default. | off (see detail) |
| Vector query under /qdrant | `qdrantCompat` | Lets existing vector search clients query your collections without code changes. | Qdrant-compatible point query under /qdrant. MDDB_QDRANT_COMPAT=true turns it on by default. | off (see detail) |
| Model training | `modelTraining` | Turns collections into a training dataset and starts the training tool your server operator set up. | Routes under /v1/training. Trainer commands come only from the file `MDDB_TRAINERS_CONFIG` names; without one, datasets can still be built. See [MODEL-TRAINING.md](MODEL-TRAINING.md). | off |
| Medical imaging | `dicom` | Reads CT and X-ray images in DICOM format, measures them and compares them over time. | Routes under /v1/dicom and the `imaging` toolset. Needs authentication, unless `MDDB_DICOM_ALLOW_NO_AUTH=true`. Results are measurements and suggestions for a clinician to review. See [DICOM.md](DICOM.md). | off |

## APIs & Protocols

### HTTP/JSON REST API
- Standard HTTP methods (GET, POST, DELETE) with JSON payloads
- OpenAPI/Swagger spec and interactive docs
- CORS and content negotiation
- Configurable rate limits
- `GET /v1/meta-keys` lists unique metadata keys and values for a collection
- `GET /v1/checksum` returns a collection checksum for cache invalidation

### gRPC/Protobuf API
- 16x faster than HTTP/JSON, with 70% smaller payloads
- Concurrent requests on a single HTTP/2 connection
- Bi-directional streaming
- gRPC reflection, for debugging with grpcurl
- Typed contracts in Protocol Buffers, with generated clients for Go, Python, Node.js, PHP

### GraphQL API
- Request only the fields you need, and fetch related data in a single request
- Schema introspection
- **GraphQL Playground** - Interactive development tool
- **Authentication Directives** - `@auth`, `@hasRole`, `@hasPermission`
- Mutations to create, update and delete
- Typed schema with compile-time validation
- Query complexity limits

### MCP Server (Model Context Protocol)
- HTTP server and stdio mode for IDE integration
- Works with Windsurf, Claude Desktop and other AI tools
- Custom tools for your site, defined in YAML
- Semantic, document and full-text search tools preconfigured
- One Docker image, with the mode set by an environment variable
- gRPC connection to MDDB, with REST as the fallback

## Security & Access Control

### Authentication
- **JWT Tokens** - JSON Web Tokens with configurable expiry, renewed without signing in again
- **API Keys** - Long-lived keys for scripts and automation
- Passwords stored as bcrypt hashes
- Credentials in `Authorization: Bearer <token>` or `X-API-Key: <key>`

### Authorization (RBAC)
- Read, write and admin permissions per collection, checked on every API call
- Permissions for users and for groups; a group's permissions apply to all its members
- Admins have full access to all collections

### User Management
- Any number of users, with admin accounts that have full access
- Admins create, read, update, delete and list users
- Users change their own password and manage their own API keys

### Group Management
- Admins create groups, add or remove users, and grant groups collection permissions
- A user can belong to several groups and gets the permissions of all of them

### Compliance & Hardening (ISO 27001 / SOC 2)
- **Audit Log** - Structured JSON events (auth attempts, writes, deletes, every request to the medical imaging module) persisted to a dedicated BoltDB bucket; admin-only `GET /v1/audit` with actor/action/result/time filters; retention configurable via `MDDB_AUDIT_RETENTION_DAYS` (default 90). ISO A.8.15 / SOC 2 CC7.2. See [config.md#audit-log-iso-27001--soc-2](config.md#audit-log-iso-27001--soc-2) and [SECURITY.md](SECURITY.md).
- **Production Hardening Switch** - `MDDB_PRODUCTION=true` refuses startup unless every requirement is met (auth on, JWT secret ≥32 B, TLS on, CORS explicit, audit + rate limit enabled). `GET /v1/compliance-status` publishes live state for operator probes (any authenticated caller). ISO A.8.9 / SOC 2 CC6.1. See [config.md#production-hardening-iso-27001--soc-2](config.md#production-hardening-iso-27001--soc-2) and [SECURITY.md](SECURITY.md).
- **HTTP + gRPC Rate Limiting** - Single sliding-window limiter shared across both transports; per-IP or per-user keying; `X-RateLimit-*` headers, `429 Retry-After`, gRPC `ResourceExhausted`. `/health`, `/v1/health`, `/metrics` exempt. Independent from MCP limiter. ISO A.5.30 / SOC 2 CC6.6. See [config.md#rate-limiting-http--grpc](config.md#rate-limiting-http--grpc) and [SECURITY.md](SECURITY.md).
- **At-Rest Encryption** - Opt-in per-collection AES-256-GCM for documents, revisions, image bytes, and stored DICOM pixels and masks. Enable globally with `MDDB_ENCRYPTION_KEY` (32 B base64) and flip `CollectionConfig.encrypted=true` per collection. Transparent read path, legacy plaintext stays readable, key loss is terminal. ISO A.8.24 / SOC 2 CC6.7. See [config.md#at-rest-encryption-iso-27001--soc-2](config.md#at-rest-encryption-iso-27001--soc-2) and [SECURITY.md](SECURITY.md).
- **Incident Webhook Events** - Five named events on `/v1/webhooks`: `security.auth_failure_burst`, `security.rate_limit_exceeded`, `ops.replication_lag_high`, `ops.panic_recovered`, `ops.disk_usage_high`. Panic-recovery middleware turns handler crashes into 500 + event. Structured `detail` payload. ISO A.8.16 / SOC 2 CC7.3–7.4. See [config.md#incident-webhook-events](config.md) and [SECURITY.md](SECURITY.md).

## Integration & Automation

### Automation System
- **Triggers** - Fire webhooks when new/updated/deleted documents match search criteria (FTS/vector/hybrid) above configurable threshold
- **Crons** - Schedule periodic trigger execution using cron expressions (5 fields, or 6 with seconds first)
- **Scheduled Backups** - A cron's `backup` action: verified backups with sha256 checksum files to a local directory or an S3-compatible bucket, `keep: N` retention applied only after a successful run, `backup.failed` webhook event, `mddb_backup_last_success_timestamp` metric, `mddb-cli backup schedule add|list|remove`. See [BACKUP.md](BACKUP.md#scheduled-backups)
- **Synced Sources** - A cron's `sync` action: a sitemap, a URL list or an S3 prefix kept in step with a collection; unchanged sources are not written (ETag / Last-Modified / sha256), `prune` deletes documents whose source is gone, every request through the SSRF guard, robots.txt honoured, `source.synced` webhook event. See [AUTOMATIONS.md](AUTOMATIONS.md#synced-sources)
- **Webhook Targets** - Named HTTP endpoints with custom method (POST/GET/PUT), custom headers, and template variable substitution (`{{doc.id}}`, `{{collection}}`, etc.)
- **Sentiment Analysis** - Optional keyword-based sentiment condition (-1.0 to +1.0) on triggers with AND/OR logic for combining with search
- **Execution Logs** - `GET /v1/automation-logs` with cursor-based pagination, status filtering, TTL-based cleanup
- **Template Variables** - Dynamic `{{variable}}` substitution in webhook URLs and headers with document fields, meta, scores, and context
- **Retry Logic** - Exponential backoff (0s, 1s, 5s, 15s) with custom X-MDDB headers
- **Unified Storage** - All rules (webhooks, triggers, crons) in single `automation` BoltDB bucket
- **Run now and source status** (v2.19.0+) - `POST /v1/automation/{id}/run` runs a sync or backup rule at once through the scheduled path (409 while its previous run is going); `GET /v1/automation?collection=` lists the sources feeding a collection, each with `lastResult` (status, counts, error); gRPC `RunAutomation`, MCP `run_automation`, `mddb-cli sync`, the panel's Run now button
- **HTTP API** - `GET/POST /v1/automation`, `GET/PUT/DELETE /v1/automation/{id}`, `POST /v1/automation/{id}/test`, `POST /v1/automation/{id}/run`
- **MCP Tools** - `list_automation`, `create_automation`, `get_automation`, `update_automation`, `delete_automation`, `test_automation`, `get_automation_logs`, `run_automation`
- **Configurable** - `MDDB_AUTOMATIONS`, `MDDB_AUTOMATION_LOGS`, `MDDB_AUTOMATION_LOGS_TTL`, `MDDB_TRIGGERS`, `MDDB_CRONS`

### Import from URL
- Downloads markdown from any HTTP/HTTPS URL
- Reads YAML frontmatter into document metadata and strips it from the content
- Derives the key from the filename if you give none
- Reports HTTP errors and invalid markdown

### Telemetry (Prometheus)
- `GET /metrics` (Prometheus-compatible); disable with `MDDB_METRICS=false`
- Requests by method, path and status, with duration histograms
- Document count, revision count, DB size
- Embedding count and queue size
- Go runtime: goroutines, memory, GC

### Bulk Import
- Loads all `.md` files from a directory, with subdirectories if you ask
- Reads metadata from YAML frontmatter, and can add metadata to all imported files
- Shows progress, continues on errors and reports failures
- **Dry Run** - Preview what would be imported
- **Async Bulk Ingest Jobs** - `/v1/bulk-ingest-job*` endpoints for long-running imports. Queue jobs that return HTTP 202 immediately, poll status, cancel pending, list all jobs newest-first. Single FIFO worker processes 500-doc chunks; orphan jobs from crashed runs are marked `failed` on startup. Optional `callbackUrl` fires a webhook on completion. 4 MCP tools (`bulk_ingest_submit/status/list/cancel`) mirror the HTTP API.

## Developer Tools

### CLI Client
- All server operations
- Markdown input from files or Unix pipes
- JSON, pretty-print, or raw output
- GraphQL instead of REST with `--graphql`; `mddb-cli playground` opens the Playground in a browser
- JWT and API key authentication
- Man page

### Web Admin Panel
- **Server Statistics** - Metrics dashboard
- **Collection Browser** - Browse all collections and documents
- **Document Viewer** - View markdown with syntax highlighting
- **Document Editor** - Edit with live preview, in edit, preview or split view, with a formatting toolbar
- **Templates** - Pre-built templates (blog, docs, README, API)
- Filtering by metadata
- **Pagination** - Offset-based pagination with total count for metadata search
- **Result Counts** - Shows number of results for FTS and vector search
- **Resizable Sidebar** - Drag to resize, collapsible with persist to localStorage
- **API Mode Toggle** - Switch between REST and GraphQL
- **Authentication** - Login with username/password
- **User Management** - Manage users and groups (admin only)
- **Conditional UI** - Users & Groups hidden when auth is disabled
- **Vector Search** - Semantic search interface with auto-retry on index loading
- **LLM Connections** - Config templates for Claude, ChatGPT, Ollama, DeepSeek, Manus, Bielik.ai
- **CPU & Memory Monitoring** - Live CPU usage bar, heap memory bar with color coding
- **Version Display** - Server and panel version always visible in sidebar
- **Automation Tab** - Full automation management UI with type filter tabs, dynamic forms, enable/disable toggle, test button
- **Automation Logs Tab** - Execution log viewer with status filter, auto-refresh, cursor-based pagination
- **Hybrid Search Mode** - Combined FTS + vector search with strategy/alpha/algorithm controls
- **Command Modal** - Copy-ready API examples in curl, PHP, Python, and JavaScript for all search operations
- **Webhook Template Variables Help** - Collapsible reference for available `{{variable}}` names in webhook forms
- **Metadata Tag Filter**: Filter search results by metadata tags across FTS, vector, and hybrid modes. Dynamically loads available tags from collection. Multi-select with AND/OR semantics.
- **API Endpoints Browser**: Tabbed view of all HTTP endpoints, gRPC methods, and MCP tools with auth status indicators. Includes link to versioned OpenAPI spec on GitHub.

### Docker Support
- Images for amd64, arm64, armv7
- Alpine Linux base, image size (~47MB compressed)
- Built-in health check endpoint
- Mount `/data` for the database
- All settings via env vars
- Docker Compose files for development and production, with automatic restart after a crash

### Development Mode
- Automatic restart on code changes (with air)
- Verbose debug output
- CORS enabled for local development
- JavaScript source maps

## Horizontal Scaling

### Leader-Follower Replication
- **Single-leader Replication** - One write node, multiple read-only followers
- **Binary Replication Log** - Compact binlog with LSN-based change tracking
- **Real-time Streaming** - gRPC-based binlog streaming; followers report their position as an LSN (no lag figure is measured or guaranteed)
- **Full Snapshot Sync** - Automatic snapshot transfer for new followers
- **Automatic Reconnection** - Followers reconnect and catch up after disconnects
- **Subsystem Replication** - Documents, vectors, FTS, webhooks, schemas, auth all replicated
- **Cluster Dashboard** - Web panel shows node status, lag, and follower health
- **Prometheus Metrics** - `mddb_replication_lsn`, `mddb_binlog_size_bytes`, follower count
- Replication is off by default; turn it on with `MDDB_REPLICATION_ROLE`

See [Replication Guide](REPLICATION.md) for setup instructions and examples.

### Leader Election (2.19.8+)
- **Elected leader** - With `MDDB_CLUSTER_PEERS` three or more nodes elect the leader by majority and replace a failed one
- **Quorum acknowledgements** - `MDDB_REPLICATION_ACK=quorum` returns a write once a majority holds it

### Collection Placement (2.19.8+)
- **Node groups** - With `MDDB_PLACEMENT_GROUPS` several clusters share the collections; each collection belongs as a whole to one group
- **Routing on every node** - REST and gRPC requests go to the group holding the collection; writes to users, keys and other global settings go to the meta group
- **Consistent-hash default** - A new collection goes to the group its name hashes to; existing ones are pinned, so adding a group moves nothing
- **Cross-group answers** - Cross-search and `/v1/stats` ask every group and merge the results
- **Moves under load** - `mddb-cli placement move <collection> <group>` copies a collection to another group while it takes reads and writes, then switches over without losing an acknowledged write
- **Limits** - One collection is never split across groups; no automatic rebalancing

See [Cluster Guide](CLUSTER.md) for leader election and placement.

## Operations & Management

### Export & Backup
- Export as NDJSON or as a ZIP with metadata, streamed for large datasets
- Export of specific collections or metadata filters
- Full database backup (BoltDB file) and restore from it

### Model Training (module `modelTraining`, off by default)
- **Training datasets** - One or several collections exported as JSON Lines: `text` (one record per document) or `pairs` (input and output from templates over the content and metadata), with filter, language, limit, seeded shuffle, validation split and exact-duplicate removal
- **Licences** - Each record carries its collection's licence when known; collections without one need an explicit acknowledgement
- **Operator's trainers** - Starts the trainer commands listed in `MDDB_TRAINERS_CONFIG` (no shell, checked parameter values, per-profile concurrency, timeout, cancel, durable job list, log and result download); MDDB itself trains nothing
- **Trial run and evaluation** - A quick run on a small sample, and the operator's evaluate command scoring the model before and after
- See [MODEL-TRAINING.md](MODEL-TRAINING.md) and the [step-by-step guide](MODEL-TRAINING-GUIDE.md)

### Medical Imaging (module `dicom`, off by default)

Imports CT and X-ray studies as DICOM files or ZIPs, through `/v1/upload` or
`mddb-cli dicom import`. Each study and series becomes a document, with the
pixels stored next to it.

- Axial, coronal and sagittal images as PNG with an adjustable window, and a viewer in the panel with linked planes and two dates side by side
- Descriptions of slices written by a language model, as drafts for review. Off by default, because it sends images of a patient to the configured provider
- Statistics, voxel counts and volumes per range of Hounsfield units, for a series or a part of it
- Liver, spleen, kidneys, gallbladder, stomach, body and tail of the pancreas, urinary bladder, psoas muscles, lungs, ribs, hip bones, sacrum and femoral heads found in CT scans of the abdomen, one by one or all in one call, or refused with a reason. Other structures are marked from points you give or imported as a label volume. Each is stored as a mask with volume, outline and mean value
- Connection to a segmentation model you run yourself, off by default: a CT series goes to it without names, dates or UIDs, and what it outlines is stored beside the masks of the server. A clinician chooses which outline counts
- Review of a mask for a clinician: parts of another density, dense foci such as possible stones with size and reasons, the density of the liver, the thickness and density of the pancreas, what an earlier scan shows at the place of a focus, and the changes between dates. Every measurement has its error, and a change within it is not flagged. On request, regions unlike the rest of the organ, earlier dates or other subjects, compared by vectors
- The same box around an organ from several dates, laid on each other by its outline
- Comparison of one subject's studies by date, for whole series or for one labelled structure, with checks of what can be compared and a list of changes for a person to review
- A report of a study as JSON or text with every measure and its definition, also without anything that names the patient or a date
- Facts about the patient, such as height and weight, entered by a clinician or taken from the files, with values worked out from them: age, body surface, and organ, aorta, muscle and fat sizes per body surface or height
- A patient card: facts, studies with their measurements and notes, events, and results of other examinations with their values over time and the files added to them
- A subject's history: studies, treatments, laboratory values and other events a clinician entered, decisions, and each organ and finding over the studies
- A comparison of the explanations for a dense focus seen again after shock wave treatment, from published rates, measurements and inputs of the clinician, each marked as such
- Dense foci of a kidney measured as possible stones: size, density, distance to the skin and position, with reference points and the success rates of published scores for shock wave treatment, each with its citation
- Places in the abdominal wall, the bowel and the blood vessels for a clinician to look at in a whole CT series, with what could not be assessed, and the distance between the rectus muscles over their height
- The appendix in a CT series, with its diameter, wall, content and the fat around it, or the reason why the scan does not show it
- Calcium at the attachments of tendons around the pelvis, told apart from outgrowths of bone and calcium of vessels, and both iliopsoas muscles measured
- Published reference values beside organ volumes, liver density, vertebrae, discs, aorta, muscle and fat, for people of the patient's age and sex, with the study group and the citation
- An explanation of the results for the patient, drafted by a language model and released by a clinician. Off by default, because it sends measured results to the configured provider
- 3D surfaces as binary glTF files, and a 3D view in the panel
- Patient names, IDs, birth dates, sex, age band, weight and height are not stored unless configured, and MCP clients do not get them; a keyed hash gives every study of a patient the same subject ID
- An audit event for every request to the module

Available over REST, the MCP toolset `imaging` and the panel's Imaging page.
The module makes no diagnosis and has not been assessed for conformity as a medical device. See [DICOM.md](DICOM.md) and the
[API reference](DICOM-API.md).

### Database Maintenance
- **Truncate Revisions** - Remove old revisions to save space
- **Keep N Revisions** - Configurable retention policy
- **Cache Invalidation** - Drop cache after truncate
- **No Scheduled Vacuum Needed** - The embedded storage engine reuses freed
  pages automatically, so there is no routine vacuum/compaction job to run or
  schedule. Reclaiming disk space after mass deletions is an optional one-off
  (`mddbd -compact-db`, see [BACKUP.md](BACKUP.md)); day-to-day operation needs no maintenance.
- **Statistics** - Server and DB metrics

### Access Modes
- **Read-only** - Prevent all writes
- **Write-only** - Prevent reads (rare use case)
- **Read-write** - Default mode
- **Environment Config** - `MDDB_MODE=read` (`read`, `write` or `wr`; per protocol with `MDDB_API_MODE`, `MDDB_GRPC_MODE`, `MDDB_MCP_MODE`, `MDDB_HTTP3_MODE`)

### Monitoring
- **Health Check** - `GET /health`
- **Statistics** - `GET /v1/stats` for server info
- Prometheus metrics, Grafana dashboards and Alertmanager rules
- Structured JSON logs

## Performance Features

### Storage Optimizations
- **BoltDB** - Embedded ACID key-value store with the entire database in one file
- **B+Tree Index** - Fast lookups and range scans
- **MVCC** - Multi-version concurrency control
- **Prefix Indices** - Composite keys for fast metadata queries
- **NoFreelistSync** - Faster writes (configurable)
- **Initial mmap** - 100MB pre-allocated

### Caching
- Lock-free cache with 16 shards for concurrent reads
- LRU eviction with a configurable cache size
- Index metadata kept in memory
- Cached search results
- Expiry of cached entries by TTL

### Batch Operations
- Add multiple documents in a single ACID transaction
- Concurrent batch processing
- Partial success reporting

### Async Processing
- Vector indexing in the background
- Removal of expired documents
- Webhook delivery
- Configurable queue sizes

### Advanced (Extreme Mode)
Enable with `MDDB_EXTREME=true`:
- **Write-Ahead Log** - WAL with periodic sync
- **Adaptive Compression** - Snappy/Zstd based on size (configurable thresholds)
- **Delta Encoding** - 5-10x smaller revision storage
- **Bloom Filters** - Fast negative lookups (1% FP)
- **Zero-Copy I/O** - Direct memory access
- **Vectorized Operations** - SIMD instructions
- **HTTP/3 + QUIC**

## Extensibility

### Protocol Buffers
- One shared API definition with contract versioning
- Generated clients for Go, Python, Node.js, PHP, Java, C++
- Compile-time type checks

### Client Libraries
- **Go** - Native client library
- **Python** - Zero-dependency single file
- **PHP** - Zero-dependency single file (PHP 8.0+)
- **Node.js** - npm package
- Clients generated from the protobuf definitions

### Custom MCP Tools
- Tools for your site, defined in YAML
- Semantic search, document search and FTS preconfigured
- Your own tool descriptions through prompt templates
- Parameters validated with JSON Schema
- Hot reload of tool definitions

## Platform Support

### Operating Systems
- **Linux** - Ubuntu, Debian, RHEL, CentOS, Fedora, Arch
- **macOS** - Intel and Apple Silicon
- **FreeBSD** - amd64
- **Windows** - WSL2 recommended
- **Docker** - Any platform with Docker

### Architectures
- **amd64** - Intel/AMD 64-bit
- **arm64** - ARM 64-bit (Apple Silicon, Raspberry Pi 4)
- **armv7** - ARM 32-bit (Raspberry Pi 3)

### Package Formats
- **DEB** - Debian/Ubuntu packages
- **RPM** - RHEL/CentOS/Fedora packages
- **Tarball** - Standalone binaries
- **Docker** - Container images
- **Homebrew** - macOS (coming soon)

## Configuration

### Environment Variables
- `MDDB_PATH` - Database file path
- `MDDB_HTTP_PORT` - HTTP API port (default: 11023)
- `MDDB_GRPC_PORT` - gRPC API port (default: 11024)
- `MDDB_MODE` - Access mode: `read`, `write` or `wr` (default: `wr`)
- `MDDB_EXTREME` - Enable extreme performance mode
- `MDDB_GRAPHQL_ENABLED` - Enable GraphQL endpoint
- `MDDB_GRAPHQL_PLAYGROUND` - Enable GraphQL Playground
- `MDDB_METRICS` - Enable Prometheus metrics
- `MDDB_EMBEDDING_PROVIDER` - openai, cohere, voyage, ollama, lexical
- `MDDB_EMBEDDING_API_KEY` - API key for embedding provider
- `MDDB_EMBEDDING_MODEL` - Model name
- `MDDB_EMBEDDING_DIMENSIONS` - Vector dimensions
- `MDDB_FTS_STEMMING` - Enable/disable Porter stemming (default: true)
- `MDDB_FTS_SYNONYMS` - Enable/disable synonym expansion (default: true)
- `MDDB_COMPRESSION_ENABLED` - Enable/disable adaptive compression (default: true)
- `MDDB_COMPRESSION_SMALL_THRESHOLD` - Snappy threshold in bytes (default: 1024)
- `MDDB_COMPRESSION_MEDIUM_THRESHOLD` - Zstd threshold in bytes (default: 10240)
- `MDDB_AUTH_ENABLED` - Enable authentication
- `MDDB_AUTH_JWT_SECRET` - JWT signing secret
- `MDDB_REPLICATION_ROLE` - leader, follower, or empty (standalone)
- `MDDB_REPLICATION_LEADER_ADDR` - Follower: gRPC address of the leader
- `MDDB_BINLOG_ENABLED` - Enable binlog (auto-enabled for leader)
- `MDDB_NODE_ID` - Unique node identifier
- `MDDB_AUTOMATIONS` - Enable/disable entire automation system (default: enabled)
- `MDDB_AUTOMATION_LOGS` - Enable/disable automation execution logging (default: enabled)
- `MDDB_AUTOMATION_LOGS_TTL` - Automation log retention period (default: 7d)
- `MDDB_TRIGGERS` - Enable/disable triggers (default: false)
- `MDDB_CRONS` - Enable/disable crons (default: false)
- `MDDB_EMBEDDING_CHUNK_ENABLED` - Enable/disable embedding chunking (default: true)
- `MDDB_EMBEDDING_CHUNK_SIZE` - Maximum chunk size in characters (default: 1500)
- `MDDB_EMBEDDING_CACHE_SIZE` - Embeddings held in the query cache (default: 1024; `0` disables)
- `MDDB_EMBEDDING_CACHE_TTL` - Cache entry lifetime in seconds (default: 3600)
- `MDDB_PANEL_MODE` - Panel mode: internal (CORS) or external (reverse proxy)

### CLI Flags
- `--db` - Database file path
- `--http-port` - HTTP API port
- `--grpc-port` - gRPC API port
- `--access-mode` - Access mode
- `--graphql` - Enable GraphQL
- `--extreme` - Enable extreme mode
- `--help` - Show help

**[← Back to README](../README.md)**
