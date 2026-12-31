---
title: "Security: ISO 27001 and SOC 2 Control Map"
slug: "docs/security"
description: "MDDB's ISO 27001 and SOC 2 control map, threat model and operator checklist, tracing every requirement from the control down to the source file."
status: publish
---

# MDDB Security — ISO 27001 / SOC 2 Compliance

## Overview

MDDB is a source-available embedded document database (licences in [LICENSING.md](https://github.com/tradik/mddb/blob/main/LICENSING.md)). This page maps its security controls to **ISO/IEC 27001:2022 Annex A** and the **SOC 2 Trust Services Criteria** (Security, Confidentiality, Availability), with the source file of each control, and gives the threat model and the operator checklist. For vulnerability disclosure and the public security policy, see [`/SECURITY.md`](https://github.com/tradik/mddb/blob/main/SECURITY.md) at the repo root.

The environment variables are specified in [docs/config.md](config.md) and the endpoints in [docs/API.md](API.md).

---

## ISO 27001:2022 Annex A coverage

| Control | Requirement | Implementation | File |
|---------|-------------|----------------|------|
| A.5.15 | Access control | JWT + API key authentication; per-collection RBAC (`read`, `write`, `admin`); group-based inheritance; timing-safe error unification | `services/mddbd/auth_middleware.go`, `services/mddbd/auth_manager.go`, `services/mddbd/auth_handlers.go` |
| A.5.30 | ICT readiness for business continuity | HTTP + gRPC sliding-window rate limiter protecting against resource exhaustion; separate MCP budget; health/metrics endpoints exempt | `services/mddbd/ratelimit.go` |
| A.8.9 | Configuration management | `MDDB_PRODUCTION=true` refuses to boot unless every ISO/SOC guardrail is satisfied; `/v1/compliance-status` publishes the live state for operator health checks (any authenticated caller) | `services/mddbd/production_guard.go`, `services/mddbd/main.go` |
| A.8.15 | Logging | Structured JSON audit log (`AuditManager`) persisted to a dedicated BoltDB bucket; async flush so hot-path handlers never block on disk I/O; configurable retention | `services/mddbd/audit.go`, `services/mddbd/auth_middleware.go` |
| A.8.16 | Monitoring activities | Incident detectors emit webhook events for auth-failure bursts, rate-limit rejections, replication lag, recovered panics, and disk pressure; panic-recovery middleware converts handler crashes into structured 500 + event | `services/mddbd/incident_detector.go`, `services/mddbd/webhook_manager.go` |
| A.8.23 | Web filtering | Explicit `MDDB_CORS_ORIGINS` (allowlist) required in production (rejects `*`); per-origin allow list enforced before any handler runs | `services/mddbd/main.go`, `services/mddbd/production_guard.go` |
| A.8.24 | Use of cryptography | AES-256-GCM at-rest encryption (opt-in per collection); TLS 1.2+ in transit on HTTP and gRPC listeners; mTLS option with client-CA verification; JWT secret ≥32 bytes enforced in production | `services/mddbd/encryption.go`, `services/mddbd/tls_config.go` |

---

## SOC 2 Trust Services Criteria coverage

| Criterion | Requirement | Implementation | File |
|-----------|-------------|----------------|------|
| CC6.1 | Logical and physical access controls | `MDDB_PRODUCTION=true` guard enforces auth + TLS + CORS + audit + rate limit at startup; `/v1/compliance-status` exposes live state | `services/mddbd/production_guard.go` |
| CC6.6 | Logical access boundaries | HTTP + gRPC rate limiter per-IP or per-user; `X-RateLimit-*` headers, `429 Retry-After`, gRPC `ResourceExhausted`; explicit CORS origin required | `services/mddbd/ratelimit.go`, `services/mddbd/main.go` |
| CC6.7 | Data in transit and at rest | TLS 1.2+ on HTTP/gRPC; AES-256-GCM at-rest encryption of documents, revisions, image bytes, and stored DICOM pixels and masks; `MDDB_ENC_V1\x00` magic + 12 B nonce + ciphertext + auth tag | `services/mddbd/encryption.go`, `services/mddbd/tls_config.go` |
| CC7.2 | System monitoring | Structured audit log of auth attempts, writes and medical imaging requests; admin-only `GET /v1/audit` with time/actor/action/result filters; configurable retention + hourly trimmer | `services/mddbd/audit.go` |
| CC7.3 | Evaluating security events | Incident detectors correlate repeated auth failures, rate-limit rejections, replication lag, disk pressure, and handler panics into named webhook events | `services/mddbd/incident_detector.go` |
| CC7.4 | Responding to identified security events | Webhook delivery shared with document-lifecycle path: retries, exponential backoff (0s/1s/5s/15s), `X-MDDB-Event` / `X-MDDB-Webhook-ID` headers; operators can wire any receiver | `services/mddbd/webhook_manager.go`, `services/mddbd/incident_detector.go` |

---

## Feature reference

### 1. Audit log

**What it protects.** Non-repudiation and forensic reconstruction. Every authentication attempt (success and failure), every mutating request and every request to the medical imaging module is recorded with a nanosecond timestamp, authenticated actor, source IP, user agent, target resource, and outcome.

**How to enable.** Set `MDDB_AUDIT_ENABLED=true`. The manager buffers events in memory and flushes asynchronously to a dedicated `audit` BoltDB bucket, so hot-path handlers never block on disk I/O. Query via admin-only `GET /v1/audit?from=…&to=…&actor=…&action=…&result=…&limit=…`. Retention defaults to 90 days (`MDDB_AUDIT_RETENTION_DAYS`); an hourly trimmer deletes events past the cutoff. See [config.md#audit-log-iso-27001--soc-2](config.md#audit-log-iso-27001--soc-2).

**Medical imaging events.** Requests to `/v1/dicom/*`, calls of the `dicom_*` tools and imports are recorded as `dicom.collections`, `dicom.timeline`, `dicom.image`, `dicom.measure`, `dicom.compare`, `dicom.surface`, `dicom.region`, `dicom.segment`, `dicom.review`, `dicom.spine`, `dicom.spine.compare`, `dicom.aorta`, `dicom.aorta.compare`, `dicom.body`, `dicom.body.compare`, `dicom.wall`, `dicom.wall.compare`, `dicom.bowel`, `dicom.bowel.compare`, `dicom.vessels`, `dicom.vessels.compare`, `dicom.report`, `dicom.mask`, `dicom.mask.current`, `dicom.segmenter`, `dicom.segmenter.run`, `dicom.segmenter.send`, `dicom.segmenter.job`, `dicom.segmenter.cancel`, `dicom.describe`, `dicom.explain`, `dicom.explain.approve`, `dicom.explanations` and `dicom.import`, reads included.

| Field | Content |
|---|---|
| `actor` | The user, or `mcpKey:<name>` for an MCP API key |
| `resource` | The path of the route, or the name of the tool |
| `collection`, `ip`, `userAgent` | As for other events; `userAgent` over REST only |
| `result` | `ok` or `fail`. Requests refused for missing rights are `fail` |
| `detail` | JSON with `status`, and with `subjectId` and `apiKeyId` when they are known. When `dicom.describe` sent images to the model, also `images` (their number) and `model`; when `dicom.explain` sent results to it, also `model`. `dicom.segmenter.send`, one for each series sent, has the `host` it went to and `seriesRef`, a [hash that names the series](DICOM.md#audit-trail) |

An import gives one event per study, and one event without a subject when the whole request is refused. While the module is on, any upload refused before its files are read is recorded as a failed `dicom.import`. The events hold no UIDs, document keys or patient names. Making a mask, storing a description or an explanation, and importing also give the usual `write.*` event. Requests that fail before the server knows what they ask for are not recorded: a malformed body, a write on a read-only server, a request over a tenant's limit, and a tool the caller's toolset hides.

**Known limitations.** The audit stream is local-only. Forwarding to a central SIEM is an operator responsibility; typical patterns are a sidecar that polls `GET /v1/audit` on a watermark, or a BoltDB tail reader. The in-memory buffer holds 1024 events. When it is full, further events are lost, and the `dropped` counter in the answer of `GET /v1/audit` rises. Treat any non-zero value as a capacity signal.

### 2. `MDDB_PRODUCTION=true` guard

**What it protects.** Misconfiguration. With `MDDB_PRODUCTION=true` the server refuses to accept connections unless every control listed below is configured.

**How to enable.** Export `MDDB_PRODUCTION=true` alongside the six required variables: `MDDB_AUTH_ENABLED=true`, `MDDB_AUTH_JWT_SECRET` ≥32 bytes, `MDDB_TLS_ENABLED=true` (or explicit `MDDB_TLS_INSECURE_OK=true` for dev), `MDDB_CORS_ORIGINS` not `*`, `MDDB_AUDIT_ENABLED=true`, `MDDB_RATE_LIMIT_ENABLED=true`. A missing requirement aborts startup with a per-variable checklist pointing at the failing control. Live state is readable at `GET /v1/compliance-status` by any authenticated caller (a probe uses an API key), so a liveness probe can alert if `compliant=false`. See [config.md#production-hardening-iso-27001--soc-2](config.md#production-hardening-iso-27001--soc-2).

**Known limitations.** The guard checks configuration inputs, not the runtime health of every downstream dependency. A valid JWT secret does not prove keys have been rotated; a CORS origin being non-`*` does not prove it matches your actual frontend. Combine this guard with periodic access reviews.

### 3. HTTP + gRPC rate limiter

**What it protects.** Denial-of-service via application-layer flooding, and blast-radius containment after credential theft. Both transports consume a single shared budget so an attacker cannot dodge the limit by hopping protocols.

**How to enable.** `MDDB_RATE_LIMIT_ENABLED=true`. Tuning knobs: `MDDB_RATE_LIMIT_REQUESTS` (sustained, default 100), `MDDB_RATE_LIMIT_WINDOW` seconds (default 60), `MDDB_RATE_LIMIT_BURST` (default 50), `MDDB_RATE_LIMIT_BY` (`ip` or `user`). HTTP responses carry `X-RateLimit-Limit`, `X-RateLimit-Remaining`, `X-RateLimit-Reset`; rejections return `429 Too Many Requests` with `Retry-After`. gRPC rejects with `codes.ResourceExhausted`. Paths `/health`, `/v1/health`, and `/metrics` are exempt so monitoring never trips the limiter. The pre-existing `MDDB_MCP_RATE_LIMIT_*` budget for MCP is independent and still applies. See [config.md#rate-limiting-http--grpc](config.md#rate-limiting-http--grpc).

**Client IP.** Per-IP buckets, the SSE connection cap and the audit log's IP all use one rule: the client IP header (`MDDB_CLIENT_IP_HEADER`, `X-Forwarded-For` by default, or `Forwarded`, `X-Real-IP`, `CF-Connecting-IP`, ...) and PROXY protocol headers (`MDDB_PROXY_PROTOCOL=on`) count only when the connecting peer is listed in `MDDB_TRUSTED_PROXIES` (comma-separated IPs/CIDRs, empty by default). Chains are read right to left so the client's own entries cannot win, and every value must be an IP address. With PROXY protocol on, a trusted peer without a header and an untrusted peer with one are both refused. Behind a reverse proxy, set it to the proxy's address; `0.0.0.0/0` or `::/0` trusts every client again, logs a warning and fails `MDDB_PRODUCTION=true`. See [config.md#client-ip-and-trusted-proxies](config.md#client-ip-and-trusted-proxies).

**Response size.** A rate limit counts requests, not bytes: one public `POST /v1/fts` with `"limit": 100000` returned 21 MB without a cap. Every search returns at most `MDDB_SEARCH_MAX_LIMIT` results (default 1000) on REST, gRPC, MCP and GraphQL, and says `"limitCapped": true` when it lowered a request. For a deployment that serves search to the public (a static site calling `/v1/fts` or `/v1/autocomplete` from the browser), set it to what the site asks for, e.g. `MDDB_SEARCH_MAX_LIMIT=50`, and set `retrieval.maxTopK` per collection. A collection's `maxTopK` only ever lowers the server value: the server value is the operator's limit, and anyone with config write access on one collection must not be able to lift it. See [SEARCH.md](SEARCH.md#result-limits).

**Known limitations.** Buckets are per-process and in-memory. A multi-node replica set enforces the limit per-node, not per-cluster. For a global rate limit, front the fleet with a dedicated reverse proxy or API gateway that implements shared token buckets.

### 4. AES-256-GCM at-rest encryption

**What it protects.** Offline filesystem compromise, stolen backup, and insider read-access to the raw BoltDB file. Every encrypted document, revision, image, mask and block of stored DICOM pixels is wrapped as `MDDB_ENC_V1\x00` (12 B magic) + 12 B unique nonce + AES-256-GCM ciphertext + 16 B auth tag.

**How to enable.** Export `MDDB_ENCRYPTION_KEY`: 32 bytes of random material, base64-encoded (`openssl rand -base64 32`). Flip `CollectionConfig.encrypted=true` on each collection that must be encrypted. Either setting alone is a no-op. Legacy plaintext documents remain readable after a collection is flipped: the read path detects the magic prefix and decrypts transparently; new writes produce ciphertext. See [config.md#at-rest-encryption-iso-27001--soc-2](config.md#at-rest-encryption-iso-27001--soc-2).

**Known limitations.** Scope is documents, revisions, image bytes, and stored DICOM pixels and masks (the `docs`, `rev`, `images` and `volumes` buckets). Document keys, the metadata index, FTS inverted indexes and vector embeddings remain plaintext by design, because encrypting a queryable structure breaks the query. If your threat model treats those indexes as sensitive, disable FTS and vector search on the affected collections. **Key loss is terminal**: encrypted data cannot be recovered if `MDDB_ENCRYPTION_KEY` is lost. Escrow the key out-of-band.

**Key rotation.** The V2 wire format (`MDDB_ENC_V2\x00 | keyID | nonce | ciphertext+tag`) carries a 1-byte key identifier so the encryptor can hold a primary plus any number of read-only previous keys. Operators rotate by introducing a new `MDDB_ENCRYPTION_KEY` + `MDDB_ENCRYPTION_KEY_ID`, listing the superseded key in `MDDB_ENCRYPTION_KEYS_PREVIOUS`, and triggering `POST /v1/encryption/rotate` to re-seal historical entries under the new primary. V1 ciphertexts continue to decrypt under the current primary so the upgrade is non-breaking. See [config.md#key-rotation](config.md#key-rotation).

### 5. Audit log export to SIEM / syslog

**What it protects.** Tamper-evidence of the audit trail itself. Local BoltDB is the source of truth, but if the database is compromised so is its evidence. Off-host export to a SIEM webhook or a syslog collector keeps an attacker from rewriting history in place.

**How to enable.** Set `MDDB_AUDIT_EXPORT_WEBHOOK_URL` (with arbitrary auth headers via `MDDB_AUDIT_EXPORT_WEBHOOK_HEADER`) and/or `MDDB_AUDIT_EXPORT_SYSLOG_ADDR`. Both sinks can run together. Per-sink counters at `GET /v1/audit/exporters`. See [config.md#audit-log-export-iso-27001--soc-2](config.md#audit-log-export-iso-27001--soc-2).

**Known limitations.** Delivery is best-effort: sink failures never block the BoltDB write, and there is no on-disk retry queue beyond the in-memory channel. A long SIEM outage drops events past the buffer (counted as `dropped`); operators should backfill from `GET /v1/audit` once the sink recovers. Webhook payloads include the full `AuditEvent` JSON; treat the sink as confidential.

### 6. Incident events via WebhookManager

**What it protects.** Mean time to detect (MTTD). Five named events are delivered through `/v1/webhooks`, so operators can send them to an alerting system or a SIEM:

| Event | Fires when | Detail fields |
|-------|-----------|---------------|
| `security.auth_failure_burst` | N auth failures from same `actor@ip` inside the window | `actor`, `ip`, `count`, `windowSec` |
| `security.rate_limit_exceeded` | HTTP/gRPC limiter rejects a request | `clientId`, `transport` |
| `ops.replication_lag_high` | Follower lag exceeds threshold | `lagMs`, `thresholdMs` |
| `ops.panic_recovered` | Recovery middleware caught a handler panic | `method`, `path`, `panic`, `ip` |
| `ops.disk_usage_high` | DB filesystem usage ≥ threshold | `path`, `usedBytes`, `totalBytes`, `usedPct`, `thresholdPct` |

**How to enable.** Register on `/v1/webhooks` with the desired event names:
```bash
curl -X POST localhost:11023/v1/webhooks \
  -H "Content-Type: application/json" \
  -d '{"url":"https://ops.example.com/mddb","events":["security.auth_failure_burst","ops.panic_recovered"]}'
```
Per-detector thresholds and cool-downs live in `MDDB_INCIDENT_*` (see [config.md](config.md)). `WebhookPayload` has a `detail map[string]interface{}` field, so incident context does not collide with document fields.

**Known limitations.** `ops.disk_usage_high` uses `syscall.Statfs`; its behaviour on Windows is unspecified. The panic-recovery middleware returns a structured `500` to the client; the request itself is not retried.

---

## Outbound request egress controls (SSRF)

Endpoints that make the server issue outbound HTTP requests (`/v1/import-url`,
webhook deliveries, and remote publishing) are guarded against Server-Side
Request Forgery:

- Requests to **private, loopback, and link-local IP ranges are blocked by
  default**, so a crafted URL cannot pivot into the internal network or cloud
  metadata services.
- `MDDB_OUTBOUND_ALLOW_PRIVATE=true` opts out of the private-range block for
  trusted environments (e.g. webhooks to an internal service mesh).
- `MDDB_OUTBOUND_ALLOWLIST=host1,host2` restricts outbound requests to an
  explicit set of hostnames; anything else is refused regardless of IP class.

### Embedding provider endpoints

An embedding provider's `apiUrl` does not go through the guard above, because
its most common use, a local Ollama on `http://localhost:11434`, is an address
the guard refuses. Providers build their own HTTP client. These rules apply to
the field:

- **Loopback needs no opt-in.** It reaches only the machine running mddbd,
  which whoever configures the server already controls.
- **Every other private or reserved address is refused** at configuration time
  unless `MDDB_OUTBOUND_ALLOW_PRIVATE=true` or the host is in
  `MDDB_OUTBOUND_ALLOWLIST`. An `apiUrl` of `http://169.254.169.254/…` is not
  an embedding service, and setting it through this field would be Server-Side
  Request Forgery. Setting it needs admin permission, but that
  does not limit which address it can reach, and the configuration is replicated
  to other nodes.
- **A failing provider's response body is capped at 512 bytes** in the error it
  produces. That is enough for a message such as "model not found" and too
  little to return a page.

Related request-size guards: `MDDB_MAX_BODY_BYTES` caps HTTP request bodies
(default 32 MB), and `MDDB_WIKI_MAX_PAGES` / `MDDB_WIKI_MAX_DECOMPRESSED_BYTES`
bound wiki-dump imports against decompression bombs.

## Medical images

The `dicom` module ([DICOM.md](DICOM.md)) stores CT and X-ray studies. It is
off by default and answers `403` on a server without authentication, unless
`MDDB_DICOM_ALLOW_NO_AUTH=true`.

The stored data is pseudonymised and still belongs to a person. The patient's
name, ID, birth date, sex and age band, the free-text descriptions and the original file are
not stored by default. Study dates and UIDs are, and they lead back to the
source system. A picture can have a name burned into it, and the images or the
surface of a head scan can show a face. Whoever has
`MDDB_DICOM_PSEUDONYM_KEY` can test patient IDs against the stored subject
IDs, so keep it apart from the database and its backups.

### What stays readable on disk

Encryption at rest covers the text and metadata of the documents, their
revisions, the pixels and the masks. These stay readable in the database file,
also when the collection is encrypted:

- document keys, which contain the study and series UIDs, and the labels of
  masks;
- the metadata index with every key and value: subject IDs, study dates, body
  parts, the patient's name, ID and birth date when
  `MDDB_DICOM_KEEP_IDENTIFIERS=true`, and the sex, age band, weight and height when
  `MDDB_DICOM_KEEP_DEMOGRAPHICS=true`;
- [clinical events](DICOM.md#clinical-events) with their notes, results and the
  names of their files,
  [patient facts](DICOM.md#patient-facts), and stored
  calculations, which are metadata too;
- the full-text index of the generated text, of findings and of machine-written
  descriptions and explanations, and vectors when
  `MDDB_DICOM_EMBED=true`.

To protect these too, encrypt the disk and the backups. An upload is
written unencrypted to the server's temporary directory (`TMPDIR`) while it is
read.

### Who receives the data

`read` on a collection gives access to its images. Answers with imaging data
carry `Cache-Control: no-store`.

An MCP client passes what it gets to its model. `MDDB_DICOM_BURNED_IN` decides
which images MCP clients receive
([DICOM-API.md](DICOM-API.md#images-for-an-ai-client)), and stored names, IDs,
birth dates, sexes, age bands, weights and heights, and the patient facts and results a
clinician entered, are left out of MCP answers unless
[`MDDB_DICOM_MCP_IDENTIFIERS=true`](config.md#medical-imaging-dicom). Notes and other
text a clinician typed, and [files](DICOM.md#attached-files) added to an event, are never
sent to an MCP client.

With `MDDB_DICOM_DESCRIBE=true` and a describing model configured, users with
`write` can send images of a patient to the provider of that model
([what leaves the server](DICOM.md#what-leaves-the-server)). This is off by
default, needs authentication, and uses no other provider's settings. Series
marked as containing burned-in text are refused, and those that show a head or a
face unless the request allows them. MCP clients have no tool for it, and the
audit log records how many images went to which model. The same setting lets them
have results explained to the patient: the measurements then go to that model, without
images, keys, dates and facts about the patient
([what is sent](DICOM.md#explanation-for-the-patient)).

With `MDDB_DICOM_SEGMENTER_URL` set, users with `write` can send the voxels of a CT series
to the segmentation model at that address ([what is sent](DICOM.md#sending-a-series)). MCP clients
can only with `MDDB_DICOM_MCP_SEGMENTER=true` as well. No header, name, date, UID or key goes with them,
but the voxels show the body, and a head can be recognised. Such a series is refused
unless a request over REST or the CLI allows it, and one marked as containing burned-in text always
is. The address comes only from the configuration, redirects are not followed, the
certificate is always checked, and an address without TLS is refused unless it is loopback or
`MDDB_DICOM_SEGMENTER_ALLOW_HTTP=true`. The answer is checked for its size and against the series
before anything is stored. Whoever runs the model receives patient data, and is asked to delete it
after each job.

Documents of the module go to the embedding, reranking and chat providers only
with `MDDB_DICOM_EMBED=true`, and pixels never go to these. An `mddb-chat` older than
2.19.16 does not follow this rule, so upgrade it with the server. The rule does
not cover a chat scenario whose external MCP server reads the same database.
Webhooks, automations, exports and training datasets carry documents of the module like
any others.

### Integrity

The import stores a SHA-256 of every slice, and every read checks it. Damaged
pixels answer `500`, and the server logs the slice. The checksums detect
damage. They do not prove that a file is authentic: someone who can write to an
unencrypted database file can change the pixels and the checksum together. In
an encrypted collection, writing new pixels that pass needs the encryption key.

Whether the values are calibrated, and whether a picture is refused or carries
a warning, follow what the import recorded with the pixels. The metadata that
describes the images [cannot be changed](DICOM.md#documents-and-queries) by an
ordinary write.

[Privacy](DICOM.md#privacy) and [Erasing a subject](DICOM.md#erasing-a-subject)
describe the daily handling.

### Log messages

Log lines about failed indexing, embedding, expiry and replication name a
document by a short reference, because a document key can hold a UID or a
name. Most lines have `docRef`, made from the document ID; lines about expiry
have `collection`, `lang` and `keyRef`, made from the key. To find the line of
a document you know, compute its reference:

```bash
printf %s 'DOCUMENT_ID_OR_KEY' | sha256sum | cut -c1-12
```

Leave out the `#n` at the end of a chunk's ID. The status of a key rotation and
the errors of corpus packs use the same reference for keys.

---

## Threat model

### In scope

- **Unauthenticated RCE via HTTP/gRPC/GraphQL/MCP endpoints**: every mutating request runs through auth middleware when `MDDB_AUTH_ENABLED=true`, through RBAC permission checks, and (when configured) through the rate limiter. The production guard prevents a server from coming up without these in place.
- **Privilege escalation between collections and tenants**: one access gate per surface applies each entry point's rule before it runs: permission on every collection the request names, admin for administration, and tenant confinement. Every REST route, gRPC method, MCP tool and GraphQL field is classified in a table; see [AUTHENTICATION.md](AUTHENTICATION.md#where-permissions-are-enforced).
- **Data exfiltration via stolen backup or filesystem snapshot**: at-rest encryption protects documents, revisions, image bytes, and stored DICOM pixels and masks in the collections where it is switched on.
- **Credential stuffing / brute force**: `security.auth_failure_burst` fires a webhook above threshold; rate limiter caps request volume regardless of auth state; timing-safe "invalid token" response prevents user-existence enumeration.
- **Replay / MITM**: TLS 1.2+ on HTTP and gRPC; optional mTLS with operator-supplied client CA bundle.
- **Forensic gap after an incident**: structured audit log persists every auth attempt, write and medical imaging request with actor, IP, user agent, and timestamp.

### Explicitly out of scope

- **Host-level compromise**: a root shell on the server host bypasses every in-process control. Use OS-level hardening (SELinux/AppArmor, unprivileged user, read-only filesystem for the binary) and physical/virtual host isolation.
- **Key-custody failures**: MDDB does not manage the lifecycle of `MDDB_ENCRYPTION_KEY` or `MDDB_AUTH_JWT_SECRET`. Store them in an HSM / KMS / secret manager; rotate per your policy. Key loss is terminal for encryption.
- **DoS at the network layer**: SYN floods, UDP reflection, BGP hijack. Filter such traffic in the network in front of the deployment.
- **Side-channel timing on FTS/vector search**: the current implementation does not constant-time-compare inverted-index hits or embedding-distance ordering. If your threat model includes an attacker measuring microsecond differences to infer indexed content, disable FTS on sensitive collections.
- **Supply-chain compromise upstream of MDDB**: compromised Go toolchain, compromised BoltDB, compromised embedding provider. The `govulncheck` CI workflow catches known CVEs in direct + transitive deps; operators are still responsible for pinning versions in their own builds.
- **Abuse of legitimate admin access**: an admin can read anything and disable audit. Mitigate with separation of duties, break-glass procedures, and offsite audit log forwarding.

---

## Known limitations

1. **Document keys and the metadata, FTS and vector indexes remain plaintext.** Encrypting them would break the query path. Treat them as accessible to anyone with filesystem read access and scope sensitive collections accordingly.
2. **`MDDB_ENCRYPTION_KEY` lives in the process environment.** HSM / KMS integration is not bundled. Provide the key through the secret manager of your platform.
3. **Audit log is local-only.** A SIEM forwarder is an operator integration, not a shipped component. The recommended pattern is a watermarked sidecar polling `GET /v1/audit`.
4. **Rate-limiter buckets are in-memory and per-node.** Followers and leaders each enforce their own budget. For a cluster-wide limit, use an external gateway.
5. **`ops.disk_usage_high` uses `syscall.Statfs`.** It works on Linux and macOS. On Windows its behaviour is unspecified; use an external disk monitor there.
6. **GraphQL field-level auth** is a field middleware that applies `graphqlAccessRules` to every `Query` and `Mutation` field (SEC-019); the `@auth` / `@hasRole` directives are intentional pass-throughs.
7. **In-process MCP direct client** bypasses HTTP middleware (auth, rate limit). Tool calls that carry the main auth's claims are gated per tool (SEC-019); calls over stdio are scoped by toolsets only, and calls authenticated by an MCP API key by its toolsets and its scope (collections, read-only, a chat scenario since v2.19.9; read-only collections and a memory namespace since v2.19.11, [MCP.md](MCP.md#scoped-keys-collections-read-only-a-chat-scenario-v2199)). Do not expose the in-process embedding to untrusted callers.
8. **Model training starts the operator's commands.** The `modelTraining` module (off by default) starts only commands named in the server's `MDDB_TRAINERS_CONFIG`, with an argument list (no shell), parameter values checked against the profile, an environment allowlist that never includes an `MDDB_*` setting, and every file reached through an `os.Root` on the job's directory. It is admin only, refused to scoped MCP keys, absent from MCP, gRPC and GraphQL, and audited (`training.*`). MDDB does not sandbox the command: it runs with the server's user and rights, and with auth off anyone who reaches the API can start one. See [MODEL-TRAINING.md](MODEL-TRAINING.md#security-model).

---

## Operational checklist (production)

Do all of these before a production start.

1. Generate a JWT signing secret of at least 32 bytes: `MDDB_AUTH_JWT_SECRET=$(openssl rand -hex 32)`.
2. Provision a TLS certificate chain from a CA your clients trust; install as `MDDB_TLS_CERT` + `MDDB_TLS_KEY`.
3. Set `MDDB_TLS_ENABLED=true`. Do not use `MDDB_TLS_INSECURE_OK=true` outside a dev box.
4. If you require mTLS, set `MDDB_TLS_CLIENT_CA` to the trusted client-CA bundle and `MDDB_TLS_CLIENT_AUTH=require`.
5. Lock CORS down: `MDDB_CORS_ORIGINS=https://app.example.com` (never `*`).
6. Enable the audit log: `MDDB_AUDIT_ENABLED=true`. Set the retention window you need with `MDDB_AUDIT_RETENTION_DAYS` (default 90).
7. Enable the rate limiter: `MDDB_RATE_LIMIT_ENABLED=true`. Tune `REQUESTS`, `WINDOW`, `BURST`, `BY` to your SLOs. Behind a reverse proxy, set `MDDB_TRUSTED_PROXIES` to the proxy's address (and `MDDB_CLIENT_IP_HEADER` or `MDDB_PROXY_PROTOCOL=on` if it does not send `X-Forwarded-For`) so limits and the audit log see the real client. If search is public, lower `MDDB_SEARCH_MAX_LIMIT` (default 1000) to the largest page your clients use.
8. Generate an encryption key: `MDDB_ENCRYPTION_KEY=$(openssl rand -base64 32)`. Store the key in your secret manager and keep an offline escrow copy. Test the recovery procedure before going live.
9. Flip `CollectionConfig.encrypted=true` on every collection holding sensitive content. Documents written before the flip stay plaintext until they are re-written; check that none you need encrypted are left.
10. Register at least one incident webhook subscribed to `security.auth_failure_burst`, `security.rate_limit_exceeded`, `ops.replication_lag_high`, `ops.panic_recovered`, `ops.disk_usage_high`.
11. Tune incident thresholds: `MDDB_INCIDENT_AUTH_THRESHOLD`, `MDDB_INCIDENT_DISK_THRESHOLD_PCT`, and friends. Adjust the defaults to your traffic and disk size.
12. Export `MDDB_PRODUCTION=true` last; the server refuses to boot if a required setting is missing. Point a liveness probe at `/v1/compliance-status` to detect misconfiguration after a config-management change.
13. Forward the audit log to your SIEM via a sidecar or scheduled job polling `GET /v1/audit`. Preserve the nanosecond timestamps.
14. Run a periodic access review (monthly or quarterly) against the user and group tables; rotate JWT secrets and API keys per your policy.
15. Back up the BoltDB file + the `MDDB_ENCRYPTION_KEY` escrow on independent media. Verify restore procedures at least yearly. Without the key, an encrypted backup is unrecoverable.

---

## Reporting vulnerabilities

Email **security@tradik.com** with:

- A description of the issue and reproduction steps.
- Affected version(s) and deployment topology (standalone, leader-follower, encrypted vs plaintext collections).
- Any proof-of-concept code or captured traffic.

We commit to:

- Acknowledge receipt within 3 business days.
- Triage and confirm within 10 business days.
- Coordinated disclosure within 90 days of confirmation, extendable by mutual agreement when a fix requires an upstream change.

Please do not file public GitHub issues for security reports.

## Acknowledgments

Security researchers who have responsibly disclosed issues will be listed here by name or handle, at their option, after the coordinated disclosure window closes.

---

**[← Back to README](../README.md)** | **[Config Reference](config.md)** | **[API Reference](API.md)** | **[Authentication](AUTHENTICATION.md)**
