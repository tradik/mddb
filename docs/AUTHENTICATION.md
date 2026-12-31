---
title: "MDDB Authentication & Authorization"
slug: "docs/authentication"
description: "JWT authentication and role-based access control in MDDB: users, API keys, per-collection permissions, group grants and per-protocol access modes."
status: publish
---

# MDDB Authentication & Authorization

How to set up JWT authentication and RBAC (Role-Based Access Control) in MDDB.

> - A disabled or unknown user gets the same `invalid token` response as a bad JWT, so error messages do not reveal whether a user exists ([services/mddbd/auth_middleware.go](https://github.com/tradik/mddb/blob/main/services/mddbd/auth_middleware.go)).
> - Every login, JWT verification, API-key check, and missing/invalid/disabled attempt is recorded to a dedicated audit bucket with actor, IP, user agent, and outcome. Enable with `MDDB_AUDIT_ENABLED=true` and query via admin-only `GET /v1/audit`.
> - When the configured number of failures comes from the same `actor@ip` inside the sliding window (`MDDB_INCIDENT_AUTH_*`), MDDB sends the `security.auth_failure_burst` event to every subscriber on `/v1/webhooks` with detail `{actor, ip, count, windowSec}`.
>
> See [SECURITY.md](SECURITY.md) for the control map and [config.md](config.md#audit-log-iso-27001--soc-2) for every related environment variable.

## Table of Contents

- [Overview](#overview)
- [Quick Start](#quick-start)
- [Authentication Methods](#authentication-methods)
- [Authorization (RBAC)](#authorization-rbac)
- [Environment Variables](#environment-variables)
- [API Endpoints](#api-endpoints)
- [Client Configuration](#client-configuration)
- [Security Best Practices](#security-best-practices)
- [Testing](#testing)
- [Troubleshooting](#troubleshooting)

---

## Overview

Authentication is off by default; turn it on with `MDDB_AUTH_ENABLED=true`.

- **JWT tokens** - Stateless authentication with configurable expiry
- **API keys** - Long-lived credentials for services and CI/CD
- **RBAC** - Per-collection read/write/admin permissions

It covers HTTP and gRPC, and auth data is stored in the same BoltDB database as your documents.

---

## Quick Start

### 1. Enable Authentication

Start MDDB with authentication enabled:

```bash
cd services/mddbd

MDDB_AUTH_ENABLED=true \
MDDB_AUTH_JWT_SECRET=$(openssl rand -hex 32) \
MDDB_AUTH_ADMIN_USERNAME=admin \
MDDB_AUTH_ADMIN_PASSWORD=changeme \
go run .
```

### 2. Login

```bash
curl http://localhost:11023/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username":"admin","password":"changeme"}'
```

Response:
```json
{
  "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
  "expiresAt": 1772563099
}
```

### 3. Use Token

```bash
TOKEN="your-token-here"

curl -H "Authorization: Bearer $TOKEN" \
  http://localhost:11023/v1/stats
```

---

## Authentication Methods

### 1. JWT Tokens (Username + Password)

**Best for:** Interactive users, web applications

Login to receive a JWT token:

```bash
curl http://localhost:11023/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{
    "username": "admin",
    "password": "changeme"
  }'
```

Use the token in subsequent requests:

```bash
curl -H "Authorization: Bearer YOUR_TOKEN" \
  http://localhost:11023/v1/add \
  -d '{
    "collection": "docs",
    "key": "readme",
    "lang": "en",
    "contentMd": "# Welcome"
  }'
```

**Token Properties:**
- Default expiry: 24 hours (configurable)
- Algorithm: HS256
- Contains: username, admin flag, expiry

### 2. API Keys

**Best for:** Services, CI/CD pipelines, MCP servers

> The MCP listener has its own keys (`MDDB_MCP_API_KEYS`, `/v1/mcp/keys`)
> and OAuth 2.1 for clients that cannot send a key, such as
> claude.ai connectors. See [MCP.md](MCP.md#oauth-21-for-claudeai-connectors).
> Since v2.19.9 an MCP key can be scoped to collections, to reads, or to a chat
> scenario ([MCP.md](MCP.md#scoped-keys-collections-read-only-a-chat-scenario-v2199)).

Create an API key:

```bash
curl -H "Authorization: Bearer YOUR_TOKEN" \
  http://localhost:11023/v1/auth/api-key \
  -H "Content-Type: application/json" \
  -d '{
    "description": "CI server",
    "expiresAt": 0
  }'
```

Response:
```json
{
  "key": "mddb_live_b9a2604ba923ea920451d139a5f366eb384434600aff7e1d",
  "description": "CI server",
  "expiresAt": 0,
  "createdAt": 1772476811
}
```

**⚠️ Important:** The full API key is shown only once. Save it securely.

Use API key:

```bash
curl -H "X-API-Key: mddb_live_..." \
  http://localhost:11023/v1/stats
```

`Authorization: Bearer mddb_live_...` works too. On the Elasticsearch-compatible
subset under `/es` (`MDDB_ES_COMPAT=true`) the key is also accepted
as `Authorization: ApiKey mddb_live_...`, the header Elasticsearch clients send
for `api_key=...`; `/v1` does not read that scheme. See
[ELASTICSEARCH-COMPAT.md](ELASTICSEARCH-COMPAT.md#authentication-and-permissions). On the Qdrant-compatible point query under `/qdrant` (v2.19.10+,
`MDDB_QDRANT_COMPAT=true`) it is also accepted as `api-key: mddb_live_...`, the
header `qdrant-client` sends; see [QDRANT_COMPAT.md](QDRANT_COMPAT.md#authentication-and-permissions).

**API Key Format:**
- Prefix: `mddb_live_`
- Length: 48 hex characters (24 bytes of randomness)
- Storage: SHA256 hash
- Expiry: Optional (0 = never expires)

---

## Authorization (RBAC)

Permissions are granted per collection.

### Permission Types

| Permission | Operations | Description |
|------------|------------|-------------|
| **read** | Get, Search, Export, FTS, symbol lookup, code graph | View documents |
| **write** | Add, Update, Delete, Import | Modify documents |
| **admin** | Backup, Restore, User management (on `"*"` only) | Database operations |

The three are independent: `write` or `admin` on a collection does not include
`read` on it. Only a global admin (`admin` on `"*"`) passes every check. The
route-by-route list is in [Permissions per endpoint](#permissions-per-endpoint).

### Granting Permissions

Only admins can grant permissions:

```bash
curl -H "Authorization: Bearer ADMIN_TOKEN" \
  http://localhost:11023/v1/auth/permissions \
  -H "Content-Type: application/json" \
  -d '{
    "username": "alice",
    "collection": "blog",
    "read": true,
    "write": false,
    "admin": false
  }'
```

### Removing Permissions (2.19.9+)

A grant is removed with `DELETE`, the user and collection as query
parameters (a body on `DELETE` does not reliably survive proxies):

```bash
curl -X DELETE -H "Authorization: Bearer ADMIN_TOKEN" \
  "http://localhost:11023/v1/auth/permissions?username=alice&collection=blog"
# {"status":"ok"}

# a group's grant
curl -X DELETE -H "Authorization: Bearer ADMIN_TOKEN" \
  "http://localhost:11023/v1/auth/group-permissions?group=editors&collection=blog"
```

Only that grant goes; the user's or group's other grants stay. It stops
applying on the next request, also to login tokens and API keys issued before
the removal. That holds for removing admin on `"*"` as well: the `admin` flag
a login token carries is checked against the user's grants on every request
and dropped when the grant is gone, so the token keeps working with whatever
grants remain. A global admin grant given after login needs a new login.

| Status | When |
|---|---|
| `200` | Removed |
| `400` | `username` / `group` or `collection` missing |
| `403` | The caller is not a global admin |
| `404` | No such grant — `permission not found` (also for an unknown user or group) |
| `409` | `cannot remove your own global admin`: the caller tried to remove their own admin on `"*"`, which would lock them out. Another admin can remove it |

Before 2.19.9 there was no delete: a grant could only be overwritten with
read, write and admin all false, and the empty row stayed in the list. Such
rows can now be removed too. GraphQL has the same operations as
`deletePermission(username, collection)` and
`deleteGroupPermission(groupName, collection)`, and the panel's permission
modals have a remove button on every row.

### Wildcard Collection

Use `"*"` to grant database-wide permissions:

```bash
{
  "username": "bob",
  "collection": "*",
  "read": true,
  "write": true,
  "admin": false
}
```

### Collection admin vs global admin

`"admin": true` on one collection lets the user manage that collection only.
Only `"admin": true` on `"*"` makes a **global admin**: the `admin` flag in
login and API-key tokens, which passes every permission check, manages
users and permissions, and reaches admin-only endpoints.

### Permission Lookup Order

1. Check if user is a global admin (admin on `"*"`; bypasses all checks)
2. Check collection-specific permission
3. Check wildcard (`"*"`) permission
4. Check the user's groups, by name: the group's grant on the collection, then its grant on `"*"`
5. Deny by default

A tenant user is first limited to the tenant's namespace. To see which rule
lets each user read a chat scenario's collections, an admin on `"*"` calls
`GET /v1/chat/scenarios/{name}/access` (2.19.10); the panel shows it in the
scenario's *Access* card. See [API.md](API.md#chat-scenarios-v1chatscenarios).

### Where permissions are enforced

Each REST route, gRPC method, MCP tool and resource, and GraphQL root field
has one rule in a table, and a gate applies that rule before the entry point
runs.

The tables live next to the gates:

| Surface | Table | Gate |
|---------|-------|------|
| REST (API and MCP listeners) | `httpAccessRules` in [access_rules_http.go](https://github.com/tradik/mddb/blob/main/services/mddbd/access_rules_http.go) | every route is registered through the gate |
| gRPC | `grpcAccessRules` in [access_rules_grpc.go](https://github.com/tradik/mddb/blob/main/services/mddbd/access_rules_grpc.go) | unary and stream interceptors, after authentication |
| MCP | `mcpToolAccessRules` in [access_rules_mcp.go](https://github.com/tradik/mddb/blob/main/services/mddbd/access_rules_mcp.go) | every `tools/call` and `resources/read`, after alias resolution |
| GraphQL | `graphqlAccessRules` in [access_rules_graphql.go](https://github.com/tradik/mddb/blob/main/services/mddbd/access_rules_graphql.go) | a field middleware on `Query` and `Mutation` fields |

A rule is one of:

| Class | Needs | Examples |
|-------|-------|----------|
| public | nothing | `/health`, `/v1/auth/login`, `/metrics` with `MDDB_METRICS_PUBLIC=true` |
| authenticated | any valid credential; touches no collection data | `/v1/system/info`, `/v1/fts-languages`, `/v1/geo-encode`, `/v1/auth/me` |
| admin | a global administrator | backup, restore, audit, encryption, automation, embedding configs, corpus build/install, user management, pprof, `/v1/admin/diagnose` |
| collection | read, write (or admin) on **every** collection the request names | `/v1/fts`, `/v1/add-batch`, `/v1/ingest`, `/v1/schema/*`, `/v1/geo-*`, `/v1/synonyms` (GET reads, POST/DELETE write) |
| handler | the entry point checks, because only it knows the collection | a job, alias or curation rule looked up by id, a multipart upload, the `/es` index or `/qdrant` collection in the path, the event stream (filtered per event), replication (its own secret, mTLS or an admin) |

How the collection is found: the query string (`collection`, `collections`)
and a JSON body (`collection`, `sourceCollection`, `collections`,
`targetCollections`) on REST; the same fields of the request message (and of
the messages it holds) on gRPC; the tool's arguments on MCP; the field's
arguments and input objects on GraphQL. All of them are checked, after alias
resolution, so a cross-collection search needs read on its source and on every
target, and a `role:<role>` target needs read on each collection it expands to.
A role that no collection has stands for none; a request that names nothing else
needs read on `"*"`.
A REST body on such a route must be a single JSON object, whatever its
`Content-Type`; anything else is refused with `400`.

A request that names **no** collection is about all of them and needs the
permission on `"*"`. So does one that names a collection only where the
operation does not look for it. `POST /v1/webhooks`, for example, reads it
from the body, so `?collection=docs` does not limit the webhook to `docs`:

| Where the collection counts | Routes and tools |
|---|---|
| Body | `POST /v1/webhooks`, `/v1/spell-suggest`, `/v1/spell-cleanup`, writes to `/v1/spell-dictionary` |
| Query string | `/v1/storage`, `/v1/indexing-status`, `/v1/bulk-ingest-jobs`, reads of `/v1/spell-dictionary` |
| `collection` argument | MCP `register_webhook`, `bulk_ingest_list`, `list_curation_rules`, `get_indexing_status` |
| `collections` argument | MCP `reference_search`, `reference_symbol`, `reference_examples`, `reference_dependencies` |

A tenant user may make a request without a collection only where the answer is
filtered to its tenant (`/v1/stats`, `/v1/vector-stats`, `/v1/storage`,
`/v1/collection-configs`, `/v1/corpus`, gRPC `ListSchemas` and
`ListCollectionConfigs`); everywhere else it must name its collection.

The memory store (`/v1/memory/*`, `memory_*` tools) keeps three shared
collections (`memory_sessions`, `memory_messages`, `memory_summaries`) and
needs the permission on all three.

An entry point missing from its table is refused while auth is on. With `MDDB_AUTH_ENABLED=false` the gates
do nothing.

MCP calls authenticated by an **MCP API key** (`MDDB_MCP_API_KEY_ENABLED=true`)
or arriving over stdio carry no user. Over stdio and on a key without a scope
they are limited by the key's toolsets only. Since v2.19.9 a key can
carry a scope: `collections` (aliases and `role:` targets resolved as RBAC
resolves them), `readOnly`, or a chat `scenario` whose `allowedCollections`
it reaches, read-only. Every `tools/call` and `resources/read` on it is
checked against that scope, also with main auth off: a collection outside it,
a call naming no collection, a write on a read-only key, and the
every-collection, administration and handler tools are refused with
`tool "…": forbidden`. Since v2.19.11 a key may also name
`readOnlyCollections` among its collections, which it reads but cannot write,
and a key limited to collections or a scenario uses the memory tools inside
its own memory namespace (other keys' and older sessions answer `session not
found`); a key that is only read-only is still refused them. An OAuth token
minted from the key has its scope. See
[MCP.md: Scoped keys](MCP.md#scoped-keys-collections-read-only-a-chat-scenario-v2199).
With main auth on and MCP keys off, the MCP listener requires the main
credentials and every tool call is gated by RBAC.

### Permissions per endpoint

What each HTTP route needs while `MDDB_AUTH_ENABLED=true`, as defined in
`httpAccessRules`.

**Permission** column:

| Value | Meaning |
|---|---|
| `none` | No credentials |
| `authenticated` | Any valid credential; the route reads no collection data |
| `read`, `write` | That permission on **every** collection the request names (query `collection`, `collections`; JSON body `collection`, `sourceCollection`, `collections`, `targetCollections`). A request naming none needs it on `"*"`, and a tenant user is refused |
| `read (listing)` | `read` on the named collection; naming none lists every collection the caller's tenant holds |
| `read *`, `write *` | The permission on `"*"`, whatever the request names |
| `read * (listing)` | `read` on `"*"`; a tenant user may call it and sees its tenant's collections only |
| `read memory`, `write memory` | The permission on all three memory collections (`memory_sessions`, `memory_messages`, `memory_summaries`) |
| `write (GET: read)` | `read` for `GET` and `HEAD`, `write` for every other method |
| `admin` | A global admin: `admin` on `"*"` |
| `handler` | The gate lets the request through and the handler checks, once it knows the collection (a job, rule or alias looked up by id, a multipart form, a collection in the path, a protocol carried in the body) |

**Collection-scoped user** column: whether a user (and its `mddb_live_` API
keys) holding the permission on some collections only can call the route.
`its collections` means yes, naming one of them; `no` means it needs the
permission on `"*"` or global admin; `memory grants` means it needs grants on
the three memory collections.

#### Code endpoints

What a client of a collection built by `mddb-cli autoindex` calls. None needs
a code-specific permission: `read` on the collection is enough.

| Endpoint | Permission | Collection-scoped user | Notes |
|---|---|---|---|
| `/v1/symbol` | `read` | `its collections` | `GET` (query `collection`) or `POST` (body `collection`) |
| `/v1/code-graph` | `read` | `its collections` | `GET` or `POST` |
| `/v1/fts` | `read` | `its collections` | Full-text search, `format: "passages"` for code |
| `/v1/hybrid-search` | `read` | `its collections` | |
| `/v1/vector-search` | `read` | `its collections` | |
| `/v1/cross-search` | `read` | `its collections` | `read` on `sourceCollection` and on every target; a `role:<role>` target needs `read` on each collection it expands to (`role:reference` for reference collections) |
| `/v1/search` | `read` | `its collections` | Metadata search, for example by `path` |
| `/v1/get` | `read` | `its collections` | One file by key |
| `/v1/autocomplete` | `read` | `its collections` | |
| `/v1/search-advisor` | `read` | `its collections` | `apply=true` also needs `write`, checked by the handler |
| `/v1/indexing-status` | `read` | `its collections` | Name `?collection=`; without it the route needs `read` on `"*"` |
| `/v1/code-languages` | `authenticated` | `yes` | The extension table; no collection |

`code_search` has no HTTP route; it is an MCP tool (see below).

#### Other endpoints

| Endpoints | Permission | Collection-scoped user | Notes |
|---|---|---|---|
| `/health`, `/v1/health`, `/v1/auth/login` | `none` | `yes` | |
| `/metrics`, `/v1/endpoints`, `/v1/system/info`, `/v1/config`, `/v1/mcp/config`, `/v1/compliance-status`, `/v1/replication/status`, `/v1/fts-languages`, `/v1/features`, `/v1/geo-encode`, `/v1/geo-decode`, `/v1/rerank`, `/v1/extract/process`, `/playground` | `authenticated` | `yes` | Server information and helpers that read no collection. `/metrics` needs nothing with `MDDB_METRICS_PUBLIC=true` |
| `/v1/auth/me`, `/v1/auth/api-key`, `/v1/auth/api-keys`, `/v1/auth/api-keys/` | `authenticated` | `yes` | The caller's own account and keys; deleting another user's key is refused by the handler |
| `/v1/chat/scenarios`, `/v1/vector_stores`, `/v1/chat/mcp/call`, `/v1/dicom/collections`, `/v1/dicom/hypotheses/scenarios`, `/v1/dicom/references` | `authenticated` | `yes` | The lists are filtered to what the caller may read; `/v1/chat/mcp/call` checks the scenario's collections when it reads it |
| `/tools`, `/resources` | `authenticated` | `yes` | MCP listener: the lists |
| `/v1/export`, `/v1/doc-meta`, `/v1/checksum`, `/v1/meta-keys`, `/v1/revisions`, `/v1/image`, `/v1/validate`, `/v1/schema/get` | `read` | `its collections` | |
| `/v1/classify`, `/v1/find-duplicates`, `/v1/aggregate`, `/v1/vector-projection`, `/v1/geo-search`, `/v1/geo-within`, `/v1/geo-polygon`, `/v1/eval`, `/v1/temporal/query`, `/v1/temporal/hot`, `/v1/temporal/histogram`, `/v1/spell-suggest`, `/v1/spell-cleanup`, `/v1/dicom/timeline`, `/v1/dicom/image`, `/v1/dicom/measure`, `/v1/dicom/compare`, `/v1/dicom/surface`, `/v1/dicom/region`, `/v1/dicom/segmenter`, `/v1/dicom/segmenter/job`, `/v1/dicom/review`, `/v1/dicom/spine`, `/v1/dicom/spine/compare`, `/v1/dicom/aorta`, `/v1/dicom/aorta/compare`, `/v1/dicom/body`, `/v1/dicom/body/compare`, `/v1/dicom/wall`, `/v1/dicom/wall/compare`, `/v1/dicom/bowel`, `/v1/dicom/bowel/compare`, `/v1/dicom/vessels`, `/v1/dicom/vessels/compare`, `/v1/dicom/appendix`, `/v1/dicom/appendix/compare`, `/v1/dicom/entheses`, `/v1/dicom/entheses/compare`, `/v1/dicom/report`, `/v1/dicom/explanations`, `/v1/dicom/events`, `/v1/dicom/facts`, `/v1/dicom/facts/needed`, `/v1/dicom/attachments`, `/v1/dicom/history`, `/v1/dicom/card`, `/v1/dicom/hypotheses`, `/v1/dicom/hypotheses/stored` | `read` | `its collections` | |
| `/v1/documents:deleteWhere`, `/v1/documents:updateWhere`, `/v1/documents:setTTLWhere` | `read` | `its collections` | `read` for `dryRun`; the handler requires `write` for a real run |
| `/v1/bulk-ingest-jobs` | `read` | `its collections` | Name `?collection=`; without it the route lists every job and needs `read` on `"*"` |
| `/v1/add`, `/v1/add-batch`, `/v1/ingest`, `/v1/bulk-ingest-job`, `/v1/update`, `/v1/set-ttl`, `/v1/import-url`, `/v1/delete`, `/v1/delete-batch`, `/v1/delete-collection`, `/v1/truncate`, `/v1/revisions/restore`, `/v1/dicom/segment`, `/v1/dicom/organs`, `/v1/dicom/segmenter/run`, `/v1/dicom/segmenter/cancel`, `/v1/dicom/mask/current`, `/v1/dicom/describe`, `/v1/dicom/explain`, `/v1/dicom/explain/approve`, `/v1/dicom/events/add`, `/v1/dicom/events/update`, `/v1/dicom/events/delete`, `/v1/dicom/facts/set`, `/v1/dicom/facts/delete`, `/v1/dicom/attachments/delete` | `write` | `its collections` | |
| `/v1/schema/set`, `/v1/schema/delete`, `/v1/vector-reindex`, `/v1/vector-compact`, `/v1/fts-reindex`, `/v1/sync/refresh` | `write` | `its collections` | `/v1/sync/refresh` runs only the sync rules that write to the named collection |
| `/v1/synonyms`, `/v1/stopwords`, `/v1/spell-dictionary`, `/v1/collection-config`, `/v1/eval-queries` | `write (GET: read)` | `its collections` | |
| `/v1/webhooks` | `write (GET: admin)` | `its collections (GET: no)` | `POST` registers a hook on its collection (`"*"` when none); the `GET` list shows every hook's URL |
| `/v1/webhooks/delete` | `write *` | `no` | |
| `/v1/storage` | `read (listing)` | `its collections` | |
| `/v1/stats`, `/v1/vector-stats`, `/v1/collection-configs`, `/v1/corpus` | `read * (listing)` | `no` | |
| `/v1/geo-stats`, `/v1/schema/list`, `/v1/gain` | `read *` | `no` | |
| `/v1/memory/recall`, `/v1/memory/sessions`, `/v1/memory/history` | `read memory` | `memory grants` | |
| `/v1/memory/session`, `/v1/memory/message`, `/v1/memory/summarize` | `write memory` | `memory grants` | |
| `/v1/upload`, `/v1/import-wiki`, `/v1/dicom/mask`, `/v1/dicom/attachments/add` | `handler` | `per handler` | `write` on the multipart form's `collection` |
| `/v1/bulk-ingest-job/`, `/v1/vector-reindex/jobs`, `/v1/vector-reindex/jobs/`, `/v1/curation`, `/v1/aliases`, `/v1/aliases/` | `handler` | `per handler` | The collection of the job, rule or alias looked up |
| `/v1/chat/scenarios/`, `/v1/chat/conversations`, `/v1/chat/conversations/`, `/v1/features/`, `/v1/tenants/` | `handler` | `per handler` | Scenario writes and `/access` need a global admin, reads the scenario's collections; conversations live in the caller's tenant's chat collection; `PUT /v1/features/{name}` needs a global admin; a tenant's own admin may read its tenant |
| `/v1/web-search`, `/v1/events`, `/events` | `handler` | `per handler` | Every collection the caller may read, checked one by one; events are filtered per event |
| `/v1/vector_stores/`, `/es`, `/es/`, `/qdrant`, `/qdrant/` | `handler` | `per handler` | `read` (or `write`) on the collection or index in the path |
| `/graphql` | `handler` | `per handler` | Per field, `graphqlAccessRules` |
| `/mcp`, `/sse`, `/message`, `/tools/call`, `/resources/read` | `handler` | `per handler` | MCP listener: per tool and resource, `mcpToolAccessRules` |
| `/v1/backup`, `/v1/restore`, `/v1/backups`, `/v1/backups/`, `/v1/tenants`, `/v1/replication/promote`, `/v1/replication/demote`, `/v1/placement`, `/v1/placement/move`, `/v1/geo-reindex`, `/v1/admin/diagnose`, `/v1/audit`, `/v1/audit/exporters`, `/v1/encryption/status`, `/v1/encryption/rotate`, `/v1/encryption/jobs`, `/v1/encryption/jobs/` | `admin` | `no` | |
| `/v1/embedding-configs`, `/v1/embedding-configs/`, `/v1/embedding-configs/set-default`, `/v1/automation`, `/v1/automation/`, `/v1/automation-logs`, `/v1/forge-tokens`, `/v1/corpus/build`, `/v1/corpus/install`, `/v1/corpus/inspect`, `/v1/corpus/remove`, `/v1/training/profiles`, `/v1/training/datasets`, `/v1/training/datasets/`, `/v1/training/jobs`, `/v1/training/jobs/` | `admin` | `no` | A sync's webhook, `/v1/automation/{id}/hook`, needs no credentials: its handler verifies the signature |
| `/v1/chat/skills`, `/v1/chat/skills/`, `/v1/chat/mcp-secrets`, `/v1/chat/mcp-secrets/`, `/v1/chat/mcp/inspect`, `/v1/chat/log`, `/v1/chat/log/export`, `/v1/chat/gaps`, `/v1/mcp/keys`, `/v1/mcp/keys/disable` | `admin` | `no` | |
| `/v1/auth/register`, `/v1/auth/permissions`, `/v1/auth/users`, `/v1/auth/users/`, `/v1/auth/groups`, `/v1/auth/groups/`, `/v1/auth/group-permissions`, `/debug/pprof/`, `/debug/pprof/cmdline`, `/debug/pprof/profile`, `/debug/pprof/symbol`, `/debug/pprof/trace` | `admin` | `no` | pprof only with `MDDB_PPROF_ENABLED=true` |

gRPC methods follow the same rules (`grpcAccessRules`): `CodeSymbol` and `FTS`
need `read` on their collection.

#### Refusals

The auth middleware answers a request it cannot authenticate; the access gate
answers one whose credential lacks the permission. The gate runs before the
handler, so a `403` says nothing about whether the collection exists.

| Case | Status | Body | Content-Type |
|---|---|---|---|
| No credentials | `401` | `{"error":"missing authentication"}` | `application/json` |
| Unknown or expired API key, in `X-API-Key` or as `Authorization: Bearer mddb_live_…` | `401` | `{"error":"invalid api key"}` | `application/json` |
| Invalid or expired JWT, or a JWT whose user was deleted or disabled | `401` | `{"error":"invalid token"}` | `application/json` |
| An MCP API key (`mcp_…`) on the HTTP API, which does not accept them | `401` | `{"error":"invalid api key"}` in `X-API-Key`, `{"error":"invalid token"}` as `Bearer` | `application/json` |
| Valid credential without the permission: another collection, `write` without `read`, or no collection named and no grant on `"*"` | `403` | `{"error":"forbidden"}` | `application/json` |
| Valid credential without a grant on `"*"`, no collection in the query string, and a body that is not a JSON object (form fields, broken JSON) | `400` | `{"error":"the request body is not a JSON object"}` | `application/json` |

A client can tell the cases apart by status alone: `401` means the credential
was not accepted (log in again or fix the key), `403` means it was accepted
and lacks a grant, `400` means the server could not read a collection name
from the body.

#### A least-privilege client for code search

A client that calls `POST /v1/symbol` and `POST /v1/fts` on the collection
`repo` needs:

1. **Which permission:** `read` on `repo`. There is no code-specific scope;
   `write` and `admin` on `repo` are not needed and do not include `read`.
2. **Whether a collection-scoped credential works:** yes. A user granted
   `read` on `repo` only, and that user's `mddb_live_` API keys, can call both
   routes on `repo`. The same calls on any other collection answer `403`. An
   MCP API key scoped with `collections` (see below) is for the MCP listener
   and is refused by the HTTP API with `401`.
3. **What a refusal looks like:** `401` when the key is missing or not
   accepted, `403 {"error":"forbidden"}` when the key is valid but holds no
   `read` on the collection (table above).

```bash
# as an admin: a user that may read repo, and nothing else
curl -H "Authorization: Bearer $ADMIN_TOKEN" http://localhost:11023/v1/auth/register \
  -d '{"username":"code-reader","password":"…"}'
curl -H "Authorization: Bearer $ADMIN_TOKEN" http://localhost:11023/v1/auth/permissions \
  -d '{"username":"code-reader","collection":"repo","read":true,"write":false,"admin":false}'

# as code-reader: its API key
curl -H "Authorization: Bearer $READER_TOKEN" http://localhost:11023/v1/auth/api-key \
  -d '{"description":"code search"}'

# the client
curl -H "X-API-Key: mddb_live_…" http://localhost:11023/v1/symbol \
  -d '{"collection":"repo","name":"SearchHybrid","include":["definitions","callers"]}'
curl -H "X-API-Key: mddb_live_…" http://localhost:11023/v1/fts \
  -d '{"collection":"repo","query":"hybrid search"}'
```

#### MCP

On the MCP listener every `tools/call` and `resources/read` is checked
against `mcpToolAccessRules`. With main auth (MCP API keys off) the rules
above apply by RBAC: the code tools `code_symbol`, `code_search` and
`code_graph` need `read` on their collection, and the `reference_*` tools
`read` on the named collections or, naming none, on every reference
collection. A refused call answers `tool "…": forbidden`. An MCP API key
scoped to collections, `readOnly` or a chat scenario may call the read tools
on the collections in its scope, and never the every-collection,
administration or handler tools; tools it can never call are left out of
`tools/list`. Details, including how an unscoped key is limited by toolsets
only: [MCP.md: Scoped keys](MCP.md#scoped-keys-collections-read-only-a-chat-scenario-v2199).

### Example Scenarios

#### Scenario 1: Read-only user for analytics

```bash
# Create user
curl -H "Authorization: Bearer $ADMIN_TOKEN" \
  http://localhost:11023/v1/auth/register \
  -d '{"username":"analyst","password":"view123"}'

# Grant read-only to all collections
curl -H "Authorization: Bearer $ADMIN_TOKEN" \
  http://localhost:11023/v1/auth/permissions \
  -d '{
    "username": "analyst",
    "collection": "*",
    "read": true,
    "write": false,
    "admin": false
  }'
```

#### Scenario 2: Collection-specific editor

```bash
# Create user
curl -H "Authorization: Bearer $ADMIN_TOKEN" \
  http://localhost:11023/v1/auth/register \
  -d '{"username":"editor","password":"edit123"}'

# Grant read/write to "articles" collection only
curl -H "Authorization: Bearer $ADMIN_TOKEN" \
  http://localhost:11023/v1/auth/permissions \
  -d '{
    "username": "editor",
    "collection": "articles",
    "read": true,
    "write": true,
    "admin": false
  }'
```

---

## Environment Variables

| Variable | Default | Required | Description |
|----------|---------|----------|-------------|
| `MDDB_AUTH_ENABLED` | `false` | No | Enable authentication |
| `MDDB_AUTH_JWT_SECRET` | - | Yes (if auth enabled) | Secret for JWT signing (use strong random value) |
| `MDDB_AUTH_JWT_EXPIRY` | `24h` | No | JWT token expiration (e.g., `1h`, `7d`) |
| `MDDB_AUTH_ADMIN_USERNAME` | `admin` | No | Bootstrap admin username |
| `MDDB_AUTH_ADMIN_PASSWORD` | - | Yes (if auth enabled) | Bootstrap admin password |

### Example Configuration

**Development:**
```bash
export MDDB_AUTH_ENABLED=true
export MDDB_AUTH_JWT_SECRET=$(openssl rand -hex 32)
export MDDB_AUTH_ADMIN_USERNAME=admin
export MDDB_AUTH_ADMIN_PASSWORD=dev123
```

**Production (Docker):**
```bash
docker run -d \
  -e MDDB_AUTH_ENABLED=true \
  -e MDDB_AUTH_JWT_SECRET=your-secret-key-here \
  -e MDDB_AUTH_ADMIN_USERNAME=admin \
  -e MDDB_AUTH_ADMIN_PASSWORD=secure-password \
  -v /data:/data \
  mddb:latest
```

---

## API Endpoints

### Authentication Endpoints

#### POST /v1/auth/login
Login with username and password.

**Request:**
```json
{
  "username": "admin",
  "password": "changeme"
}
```

**Response:**
```json
{
  "token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
  "expiresAt": 1772563099
}
```

#### POST /v1/auth/register
Create new user (admin only).

**Request:**
```json
{
  "username": "alice",
  "password": "secret123"
}
```

**Response:**
```json
{
  "username": "alice",
  "createdAt": 1772476836
}
```

#### POST /v1/auth/api-key
Generate API key (authenticated users).

**Request:**
```json
{
  "description": "CI server",
  "expiresAt": 0
}
```

**Response:**
```json
{
  "key": "mddb_live_b9a2604ba923ea920451d139a5f366eb...",
  "description": "CI server",
  "expiresAt": 0,
  "createdAt": 1772476811
}
```

**What a key may do.** A key has no permissions of its own: it acts as the
user who created it, with exactly that user's permissions at the time of each
request (direct and through groups, and the user's tenant). It cannot be
narrowed to read-only or to chosen collections. The request takes only
`description` and `expiresAt`; any other field (`readOnly`, `collections`, …)
is ignored without an error. Changing the user's permissions changes what
every key of that user may do, from the next request on.

For a key that only reads some collections, create a user that has `read` on
those collections and nothing else, and create the key as that user:

```bash
# as an admin
curl -X POST http://localhost:11023/v1/auth/register -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"username":"reader","password":"<password>"}'
curl -X POST http://localhost:11023/v1/auth/permissions -H "Authorization: Bearer $ADMIN_TOKEN" \
  -d '{"username":"reader","collection":"docs","read":true,"write":false}'
# as reader
curl -X POST http://localhost:11023/v1/auth/api-key -H "Authorization: Bearer $READER_TOKEN" \
  -d '{"description":"read-only, docs"}'
```

**Status codes on collection endpoints.** A request without credentials gets
`401`. A request for a collection the caller may not use gets
`403 {"error":"forbidden"}`, whether or not the collection exists: permission
is checked before the collection is looked up, so `403` does not tell a caller
that a collection is there. This holds for every endpoint that names a
collection (`/v1/fts`, `/v1/vector-search`, `/v1/symbol`, `/v1/add`, …).

#### GET /v1/auth/me
Get current user information.

**Response:**
```json
{
  "username": "admin",
  "admin": true,
  "createdAt": 1772476700
}
```

### Authorization Endpoints (Admin Only)

#### POST /v1/auth/permissions
Set user permissions.

**Request:**
```json
{
  "username": "alice",
  "collection": "blog",
  "read": true,
  "write": false,
  "admin": false
}
```

#### GET /v1/auth/permissions?username=alice
Get user permissions.

**Response:**
```json
[
  {
    "username": "alice",
    "collection": "blog",
    "read": true,
    "write": false,
    "admin": false
  }
]
```

#### DELETE /v1/auth/permissions?username=alice&collection=blog
Remove one user permission (2.19.9+). `200 {"status":"ok"}`; `400` without
both parameters, `404` when there is no such grant, `409` when an admin
removes their own admin on `"*"`. The group counterpart is
`DELETE /v1/auth/group-permissions?group=editors&collection=blog`. See
[Removing Permissions](#removing-permissions-2199).

#### DELETE /v1/auth/users/:username
Delete user (admin only).

Removes the account and everything that grants it access: the record, its API
keys, its per-collection permissions, and its membership of any group. The
username is free immediately, so rotating a tenant's credentials by deleting and
registering the same name works.

**Response:**
```json
{
  "status": "deleted"
}
```

> Whoever registers the name next does not inherit the old account's groups or
> permissions.
>
> The audit log keeps its entries about the deleted user and who removed it.

### Public Endpoints (No Authentication Required)

- `GET /health`
- `GET /v1/health`
- `POST /v1/auth/login`
- `GET /metrics`, only with `MDDB_METRICS_PUBLIC=true` (SEC-009)

---

## Client Configuration

### CLI (mddb-cli)

#### Using JWT Token

```bash
# Login
mddb-cli login admin changeme

# Use token
mddb-cli --token YOUR_TOKEN stats
mddb-cli --token YOUR_TOKEN add docs readme en -f README.md
```

#### Using API Key

```bash
mddb-cli --api-key mddb_live_... stats
```

### MCP Server

The MCP server is built into `mddbd`; there is no separate process to give a
key to. With `MDDB_AUTH_ENABLED=true` an MCP client sends the same credentials
as a REST client, in the `X-API-Key` header or as `Authorization: Bearer`:

```json
{
  "mcpServers": {
    "mddb": {
      "transport": "streamable-http",
      "url": "http://localhost:9000/mcp",
      "headers": { "X-API-Key": "mddb_live_your-api-key-here" }
    }
  }
}
```

MCP-only keys (`MDDB_MCP_API_KEY_ENABLED`, `/v1/mcp/keys`) are described in
[MCP.md](MCP.md#api-key-authentication).

### Panel (React UI)

The Panel automatically detects if authentication is enabled:

1. On first load, attempts to access `/v1/stats`
2. If `401 Unauthorized`, shows login form
3. Stores JWT token in `localStorage`
4. Includes `Authorization: Bearer TOKEN` in all requests
5. Logout button clears token and reloads page

The panel needs no configuration for this.

---

## Security Best Practices

### 1. **Use Strong JWT Secret**

Generate a cryptographically secure secret:

```bash
openssl rand -hex 32
```

Never use a weak or default secret in production.

### 2. **Change Default Admin Password**

Immediately after first deployment:

```bash
# Login as admin
TOKEN=$(curl -s http://localhost:11023/v1/auth/login \
  -d '{"username":"admin","password":"changeme"}' | jq -r .token)

# Create new admin user
curl -H "Authorization: Bearer $TOKEN" \
  http://localhost:11023/v1/auth/register \
  -d '{"username":"newadmin","password":"strong-password-here"}'

# Grant admin permissions
curl -H "Authorization: Bearer $TOKEN" \
  http://localhost:11023/v1/auth/permissions \
  -d '{
    "username": "newadmin",
    "collection": "*",
    "read": true,
    "write": true,
    "admin": true
  }'

# Delete default admin
curl -X DELETE -H "Authorization: Bearer $TOKEN" \
  http://localhost:11023/v1/auth/users/admin
```

### 3. **Principle of Least Privilege**

Grant minimum permissions needed:

- **Read-only** for analytics/reporting
- **Collection-specific** for editors
- **Admin** only for trusted operators

### 4. **Rotate API Keys Periodically**

```bash
# Create new key with expiry
curl -H "Authorization: Bearer $TOKEN" \
  http://localhost:11023/v1/auth/api-key \
  -d '{
    "description": "Q1 2026 CI key",
    "expiresAt": 1735689600
  }'
```

### 5. **Use HTTPS in Production**

Never send credentials over unencrypted HTTP in production. Use a reverse proxy that terminates TLS. An nginx example:

```nginx
server {
    listen 443 ssl;
    server_name mddb.example.com;

    ssl_certificate /path/to/cert.pem;
    ssl_certificate_key /path/to/key.pem;

    location / {
        proxy_pass http://localhost:11023;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
    }
}
```

### 6. **Monitor Authentication Logs**

Watch for suspicious activity:

```bash
# In production, pipe to log aggregation service
tail -f /var/log/mddb.log | grep "authentication failed"
```

### 7. **Secure Environment Variables**

In production:
- Use Docker secrets or Kubernetes secrets
- Never commit `.env` files with real credentials
- Rotate secrets regularly

---

## Testing

### Automated Tests

Run the test scripts:

```bash
# Test authentication, RBAC, and CLI
./test-auth.sh

# Test MCP service integration
./test-mcp.sh

# Test Panel (manual browser testing)
./test-panel.sh
```

### Manual Testing

#### 1. Test Login Flow

```bash
# Should fail (401)
curl http://localhost:11023/v1/stats

# Login
TOKEN=$(curl -s http://localhost:11023/v1/auth/login \
  -d '{"username":"admin","password":"changeme"}' | jq -r .token)

# Should succeed (200)
curl -H "Authorization: Bearer $TOKEN" \
  http://localhost:11023/v1/stats
```

#### 2. Test RBAC

```bash
# Create limited user
curl -H "Authorization: Bearer $ADMIN_TOKEN" \
  http://localhost:11023/v1/auth/register \
  -d '{"username":"readonly","password":"view123"}'

# Grant read-only
curl -H "Authorization: Bearer $ADMIN_TOKEN" \
  http://localhost:11023/v1/auth/permissions \
  -d '{
    "username": "readonly",
    "collection": "docs",
    "read": true,
    "write": false
  }'

# Login as readonly user
RO_TOKEN=$(curl -s http://localhost:11023/v1/auth/login \
  -d '{"username":"readonly","password":"view123"}' | jq -r .token)

# Should succeed
curl -H "Authorization: Bearer $RO_TOKEN" \
  http://localhost:11023/v1/search \
  -d '{"collection":"docs","limit":10}'

# Should fail (403)
curl -H "Authorization: Bearer $RO_TOKEN" \
  http://localhost:11023/v1/add \
  -d '{"collection":"docs","key":"test","lang":"en","contentMd":"# Test"}'
```

---

## Troubleshooting

### Problem: "missing authentication" error

**Cause:** No token provided or public endpoint misconfigured.

**Solution:**
```bash
# Check if you're including the Authorization header
curl -H "Authorization: Bearer YOUR_TOKEN" http://localhost:11023/v1/stats
```

### Problem: "invalid token" error

**Cause:** Token expired or JWT secret mismatch.

**Solution:**
1. Check token expiry: `echo $TOKEN | base64 -d | jq .exp`
2. Login again to get fresh token
3. Verify `MDDB_AUTH_JWT_SECRET` hasn't changed

### Problem: "forbidden" error (403)

**Cause:** User lacks permissions for the operation.

**Solution:**
```bash
# Check user permissions
curl -H "Authorization: Bearer $ADMIN_TOKEN" \
  "http://localhost:11023/v1/auth/permissions?username=alice"

# Grant required permissions
curl -H "Authorization: Bearer $ADMIN_TOKEN" \
  http://localhost:11023/v1/auth/permissions \
  -d '{
    "username": "alice",
    "collection": "docs",
    "read": true,
    "write": true
  }'
```

### Problem: Can't login as admin

**Cause:** Admin user not created or wrong password.

**Solution:**
1. Check environment variables:
   ```bash
   echo $MDDB_AUTH_ADMIN_USERNAME
   echo $MDDB_AUTH_ADMIN_PASSWORD
   ```

2. Check server logs for bootstrap admin creation:
   ```bash
   tail -f /var/log/mddb.log | grep "bootstrap admin"
   ```

3. On a new installation with no data yet, recreate the database. This deletes every collection, document and user in the file:
   ```bash
   rm mddb.db
   # Restart server to recreate bootstrap admin
   ```

### Problem: MCP client can't authenticate

**Cause:** the MCP client sends no key, or a key the server does not accept.

**Solution:** add the key to the client's MCP configuration as a header,
`"headers": {"X-API-Key": "mddb_live_your-key-here"}` (or
`Authorization: Bearer …`); see [MCP Server](#mcp-server). With
`MDDB_MCP_API_KEY_ENABLED=true`, use an MCP key from `/v1/mcp/keys` instead.

---

## Storage Details

### BoltDB Buckets

Authentication data is stored in three BoltDB buckets:

1. **auth_users**
   - Key: `user|{username}`
   - Value: JSON with username, passwordHash (bcrypt), createdAt, disabled

2. **auth_apikeys**
   - Key: `apikey|{keyHash}`
   - Value: JSON with keyHash (SHA256), username, createdAt, expiresAt, description

3. **auth_permissions**
   - Key: `perm|{username}|{collection}`
   - Value: JSON with collection, read, write, admin flags

### Password Hashing

- Algorithm: bcrypt
- Cost factor: 12
- Salt: Automatically generated per password

### API Key Generation

- Random bytes: 24 (crypto/rand)
- Encoding: Hex (48 characters)
- Prefix: `mddb_live_`
- Storage: SHA256 hash (for constant-time comparison)

---

## Migration Guide

### From No Auth to Auth Enabled

1. **Plan migration window** (brief downtime required)

2. **Backup database:**
   ```bash
   cp mddb.db mddb.db.backup
   ```

3. **Enable auth:**
   ```bash
   export MDDB_AUTH_ENABLED=true
   export MDDB_AUTH_JWT_SECRET=$(openssl rand -hex 32)
   export MDDB_AUTH_ADMIN_USERNAME=admin
   export MDDB_AUTH_ADMIN_PASSWORD=changeme
   ```

4. **Restart MDDB**

5. **Create users and API keys** for all services

6. **Update all clients** (CLI, MCP, Panel, custom apps)

7. **Test every client** before promoting to production

### Rolling Back

If you need to disable auth:

```bash
export MDDB_AUTH_ENABLED=false
# Restart server
```

Auth data (users, keys, permissions) remains in database but is not enforced.

---

## See Also

- [Authentication Quick Start](AUTH_QUICKSTART.md) - Five-minute setup for the first admin user and JWT
- [Implementation Summary](https://github.com/tradik/mddb/blob/main/docs/AUTH_IMPLEMENTATION_SUMMARY.md) - What the JWT/RBAC work changed across the HTTP, gRPC, GraphQL and MCP surfaces
- [Security Model](SECURITY.md) - ISO 27001 / SOC 2 control map and threat model

---

## Support

For issues or questions:

- GitHub Issues: https://github.com/tradik/mddb/issues
- Documentation: https://mddb.tradik.com/docs/readme/
- Security reports: security@tradik.com

---

**Last Updated:** March 2, 2026
