/**
 * MDDB API Client
 * Simple client for interacting with MDDB HTTP API
 */

import { authManager } from './auth';
import { reportSessionRejected } from './session-events';
import { reportLimit, limitFromBody, limitFromHeaders } from './limit-notice';

const API_BASE = '/v1';

// Searches whose answers can be capped by MDDB_SEARCH_MAX_LIMIT (#368). Each
// answer is reported to limit-notice, so the notice clears on the next search
// that was not capped.
const SEARCH_ENDPOINTS = new Set([
  '/fts', '/vector-search', '/hybrid-search', '/cross-search',
  '/geo-search', '/geo-within', '/geo-polygon',
]);

// SEC-019/SEC-020: since 2.18.10 every route checks permissions, and admin on
// one collection no longer makes a global admin. A 403 says which rule applies.
export const FORBIDDEN_HINT =
  'Permission denied. A request that names no collection needs the permission on "*"; ' +
  'server-wide operations (users, backups, diagnose, corpus packs, quotas) need admin on "*". ' +
  'Admin on one collection covers that collection only.';

/**
 * Builds the Error for a non-2xx response. The message keeps the
 * "API Error (<status>): <text>" form callers match on; a JSON body's `error`
 * replaces the raw text. The error carries `status`, the body's `code`
 * (e.g. READ_ONLY for a corpus-pack collection) and the parsed `body`.
 */
export async function apiError(response, prefix = 'API Error') {
  if (response.status === 401) reportSessionRejected();
  const text = await response.text();
  let body = null;
  try {
    body = JSON.parse(text);
  } catch {
    // A plain-text error page.
  }
  const detail = typeof body?.error === 'string' ? body.error : text;
  let message = response.status === 401
    ? `Unauthorized: ${detail}`
    : `${prefix} (${response.status}): ${detail}`;
  if (response.status === 403 && body?.code !== 'READ_ONLY') {
    message += ` — ${FORBIDDEN_HINT}`;
  }
  const error = new Error(message);
  error.status = response.status;
  error.code = body?.code;
  error.body = body;
  // Seconds to wait, sent with 429 and 503; undefined when there are none.
  error.retryAfter = Number(response.headers.get('Retry-After')) || undefined;
  return error;
}

/** The body naming an MCP API key: `{ key }` for a key, else the ref as given. */
function mcpKeyRef(ref) {
  return typeof ref === 'string' ? { key: ref } : ref;
}

/**
 * The optional fields of a vector-backed search, sent only when set so a
 * request without them is byte-for-byte what it was before:
 * `explain` (SRCH-013), `queryDecomposition: "auto"` (SRCH-020) and
 * relevance feedback as document keys (SRCH-015).
 */
export function planningOptions({ explain, queryDecomposition, positive, negative, feedbackMode } = {}) {
  const out = {};
  if (explain) out.explain = true;
  if (queryDecomposition && queryDecomposition !== 'off') out.queryDecomposition = queryDecomposition;
  if (positive?.length) out.positive = positive;
  if (negative?.length) out.negative = negative;
  if (out.positive || out.negative) out.feedbackMode = feedbackMode || 'query';
  return out;
}

/** A query string of the set values of `params` ("" when none is set). */
export function chatQuery(params) {
  const query = new URLSearchParams();
  Object.entries(params).forEach(([key, value]) => {
    if (value !== undefined && value !== null && value !== '') query.set(key, String(value));
  });
  const text = query.toString();
  return text ? `?${text}` : '';
}

/** The file name a Content-Disposition header names, or null. */
export function dispositionFilename(header) {
  const match = /filename="?([^";]+)"?/.exec(header || '');
  return match ? match[1] : null;
}

/** How much of a pack file inspectCorpus sends: the manifest is in its first megabytes. */
export const CORPUS_INSPECT_BYTES = 4 * 1024 * 1024;

class MDDBClient {
  constructor(baseUrl = API_BASE) {
    this.baseUrl = baseUrl;
  }

  async request(endpoint, options = {}) {
    const url = `${this.baseUrl}${endpoint}`;
    const token = authManager.getToken();

    // `...options` goes first: spreading it last would replace the merged
    // headers with the caller's object, dropping Content-Type and writing the
    // Authorization header into an object the caller still owns.
    const config = {
      ...options,
      headers: {
        'Content-Type': 'application/json',
        ...options.headers,
      },
    };

    // Add authentication header if token exists
    if (token) {
      config.headers['Authorization'] = `Bearer ${token}`;
    }

    try {
      const response = await fetch(url, config);

      // 401 becomes "Unauthorized: …"; App.jsx shows the login on it.
      if (!response.ok) {
        throw await apiError(response);
      }

      const body = await response.json();
      const path = endpoint.split('?')[0];
      if (SEARCH_ENDPOINTS.has(path)) {
        const capped = limitFromBody(body);
        reportLimit(capped && { endpoint: path, ...capped });
      }
      return body;
    } catch (error) {
      if (error.name === 'AbortError') {
        throw error;
      }
      console.error('MDDB API Error:', error);
      throw error;
    }
  }

  /** The Authorization header for a request the client builds itself. */
  authHeaders() {
    const token = authManager.getToken();
    return token ? { Authorization: `Bearer ${token}` } : {};
  }

  /**
   * A request answered with a file: `{ blob, filename, headers }`, the name
   * taken from Content-Disposition. Used for the diagnose bundle, corpus packs
   * and medical images, whose headers say what is shown.
   */
  async requestBlob(endpoint, { method = 'GET', body, headers = {}, signal } = {}) {
    const response = await fetch(`${this.baseUrl}${endpoint}`, {
      method,
      body,
      signal,
      headers: { ...headers, ...this.authHeaders() },
    });
    if (!response.ok) {
      throw await apiError(response);
    }
    return {
      blob: await response.blob(),
      filename: dispositionFilename(response.headers.get('Content-Disposition')),
      headers: response.headers,
    };
  }

  /** POSTs multipart form data and returns the parsed JSON answer. */
  async postForm(endpoint, formData, { signal, errorPrefix } = {}) {
    const response = await fetch(`${this.baseUrl}${endpoint}`, {
      method: 'POST',
      headers: this.authHeaders(),
      body: formData,
      signal,
    });
    if (!response.ok) {
      throw await apiError(response, errorPrefix);
    }
    return response.json();
  }

  /**
   * Get server statistics
   */
  async getStats() {
    return this.request('/stats', { method: 'GET' });
  }

  /**
   * Get replication/cluster status
   */
  async getReplicationStatus() {
    return this.request('/replication/status', { method: 'GET' });
  }

  /**
   * Search documents in a collection
   */
  async search({ collection, filterMeta = {}, sort = 'addedAt', asc = false, limit = 100, offset = 0 }) {
    const response = await fetch(`${this.baseUrl}/search`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', ...this.authHeaders() },
      body: JSON.stringify({ collection, filterMeta, sort, asc, limit, offset }),
    });
    if (!response.ok) {
      throw await apiError(response);
    }
    const totalCount = parseInt(response.headers.get('X-Total-Count') || '0', 10);
    // The body is an array, so a cap (#368) comes in headers.
    const capped = limitFromHeaders(response.headers);
    reportLimit(capped && { endpoint: '/search', ...capped });
    const documents = await response.json();
    return { documents: Array.isArray(documents) ? documents : [], totalCount };
  }

  /**
   * Get a specific document
   */
  async getDocument({ collection, key, lang, env = {} }) {
    return this.request('/get', {
      method: 'POST',
      body: JSON.stringify({
        collection,
        key,
        lang,
        env,
      }),
    });
  }

  /**
   * Add or update a document. With `expectedRevision` the write is
   * conditional (INT-021, 2.18.8+): the server answers 409 — `error.body` holds
   * `currentRevision` — when the document is no longer at that revision.
   */
  async addDocument({ collection, key, lang, meta = {}, contentMd, expectedRevision }) {
    const body = { collection, key, lang, meta, contentMd };
    if (expectedRevision) body.expectedRevision = expectedRevision;
    return this.request('/add', {
      method: 'POST',
      body: JSON.stringify(body),
    });
  }

  /**
   * Export documents as a file: `{ blob, filename }`. The answer is NDJSON or
   * a ZIP, not JSON; the server names it (`<collection>.ndjson` or `.zip`,
   * Content-Disposition, 2.19.0+) — `filename` is null from an older server.
   * `keys` (`[{ key, lang }]`, 2.19.7+) exports only those documents; left
   * out or empty, the whole collection (or what `filterMeta` selects).
   */
  async export({ collection, filterMeta = {}, format = 'ndjson', keys = [] }) {
    return this.requestBlob('/export', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        collection,
        filterMeta,
        format,
        ...(keys.length > 0 && { keys }),
      }),
    });
  }

  /**
   * Create database backup
   */
  async backup(filename) {
    // Through request() so the backup carries the session token like every
    // other admin call; the filename is encoded so it cannot add parameters.
    const query = filename ? `?to=${encodeURIComponent(filename)}` : '';
    return this.request(`/backup${query}`, { method: 'GET' });
  }

  /**
   * Truncate old revisions
   */
  async truncate({ collection, keepRevs = 3, dropCache = true }) {
    return this.request('/truncate', {
      method: 'POST',
      body: JSON.stringify({
        collection,
        keepRevs,
        dropCache,
      }),
    });
  }

  /**
   * Delete a single document
   */
  async deleteDocument({ collection, key, lang }) {
    return this.request('/delete', {
      method: 'POST',
      body: JSON.stringify({
        collection,
        key,
        lang,
      }),
    });
  }

  /**
   * Vector/semantic search
   */
  async vectorSearch({ collection, query, topK = 5, threshold = 0.0, filterMeta = {}, includeContent = false, algorithm = 'flat', distanceMetric = 'cosine', signal, ...options }) {
    return this.request('/vector-search', {
      method: 'POST',
      body: JSON.stringify({
        collection,
        query,
        topK,
        threshold,
        filterMeta,
        includeContent,
        algorithm,
        distanceMetric,
        ...planningOptions(options),
      }),
      signal,
    });
  }

  /**
   * Re-embed documents in a collection
   */
  async vectorReindex({ collection, force = false }) {
    return this.request('/vector-reindex', {
      method: 'POST',
      body: JSON.stringify({ collection, force }),
    });
  }

  /**
   * Get vector/embedding statistics
   */
  async vectorStats() {
    return this.request('/vector-stats', { method: 'GET' });
  }

  /**
   * 2D PCA projection of a collection's embedding vectors for visualization.
   * @param {object} opts
   * @param {string} opts.collection - collection to project
   * @param {number} [opts.sample=1000] - max points (server caps at 2000)
   * @param {string} [opts.query] - optional text query to embed and overlay
   */
  async vectorProjection({ collection, sample = 1000, query }) {
    return this.request('/vector-projection', {
      method: 'POST',
      body: JSON.stringify({ collection, sample, query }),
    });
  }

  /**
   * Geo radius search: find docs within N meters of (lat, lng).
   * @param {object} opts
   * @param {string} opts.collection
   * @param {number} opts.lat
   * @param {number} opts.lng
   * @param {number} opts.radiusMeters
   * @param {number} [opts.topK=10]
   * @param {'rtree'|'geohash'} [opts.algorithm='rtree']
   * @param {object} [opts.filterMeta]
   * @param {boolean} [opts.includeContent=false]
   */
  async geoSearch({ collection, lat, lng, radiusMeters, topK = 10, algorithm = 'rtree', filterMeta = {}, includeContent = false, signal }) {
    return this.request('/geo-search', {
      method: 'POST',
      body: JSON.stringify({ collection, lat, lng, radiusMeters, topK, algorithm, filterMeta, includeContent }),
      signal,
    });
  }

  /** Geo bbox search. */
  async geoWithin({ collection, minLat, maxLat, minLng, maxLng, filterMeta = {}, includeContent = false, signal }) {
    return this.request('/geo-within', {
      method: 'POST',
      body: JSON.stringify({ collection, minLat, maxLat, minLng, maxLng, filterMeta, includeContent }),
      signal,
    });
  }

  /**
   * GeoJSON Polygon / MultiPolygon containment. Exactly one of `polygon` or
   * `multiPolygon` must be supplied. Coordinates follow GeoJSON order [lng, lat].
   */
  async geoPolygon({ collection, polygon, multiPolygon, filterMeta = {}, includeContent = false, signal }) {
    const body = { collection, filterMeta, includeContent };
    if (polygon) body.polygon = polygon;
    if (multiPolygon) body.multiPolygon = multiPolygon;
    return this.request('/geo-polygon', {
      method: 'POST',
      body: JSON.stringify(body),
      signal,
    });
  }

  /** Geo index statistics. */
  async geoStats() {
    return this.request('/geo-stats', { method: 'GET' });
  }

  /** Encode (lat, lng) → geohash string. */
  async geoEncode({ lat, lng, precision = 12 }) {
    return this.request('/geo-encode', {
      method: 'POST',
      body: JSON.stringify({ lat, lng, precision }),
    });
  }

  /** Decode geohash → (lat, lng) centroid + bbox. */
  async geoDecode({ geohash }) {
    return this.request('/geo-decode', {
      method: 'POST',
      body: JSON.stringify({ geohash }),
    });
  }

  /** Force-rebuild geo index and optionally load postcode CSVs. */
  async geoReindex({ collection = '', loadPostcodes = [] } = {}) {
    return this.request('/geo-reindex', {
      method: 'POST',
      body: JSON.stringify({ collection, loadPostcodes }),
    });
  }

  /**
   * Import document from URL
   */
  async importURL({ collection, url, lang, key, meta = {}, ttl = 0 }) {
    const body = { collection, url, lang };
    if (key) body.key = key;
    if (Object.keys(meta).length > 0) body.meta = meta;
    if (ttl > 0) body.ttl = ttl;
    return this.request('/import-url', {
      method: 'POST',
      body: JSON.stringify(body),
    });
  }

  /**
   * Set TTL on a document
   */
  async setTTL({ collection, key, lang, ttl }) {
    return this.request('/set-ttl', {
      method: 'POST',
      body: JSON.stringify({ collection, key, lang, ttl }),
    });
  }

  /**
   * Get MCP configuration (returns YAML text, not JSON)
   */
  async getMCPConfigText() {
    const url = `${this.baseUrl}/mcp/config`;
    const token = authManager.getToken();
    const headers = {};
    if (token) headers['Authorization'] = `Bearer ${token}`;
    const response = await fetch(url, { headers });
    if (!response.ok) throw new Error('Failed to load MCP config');
    return response.text();
  }

  /**
   * Full-text search
   */
  async ftsSearch({ collection, query, limit = 50, algorithm = 'tfidf', fuzzy = 0, mode = 'auto', distance, disableStem = false, disableSynonyms = false, fieldWeights = null, filterMeta = {}, rangeMeta, lang, boost, highlight, highlightTag, maxHighlights, fragmentSize, signal }) {
    const body = { collection, query, limit, algorithm, fuzzy, disableStem, disableSynonyms };
    if (mode && mode !== 'auto') {
      body.mode = mode;
    }
    if (mode === 'proximity' && distance) {
      body.distance = distance;
    }
    if (filterMeta && Object.keys(filterMeta).length > 0) {
      body.filterMeta = filterMeta;
    }
    if (rangeMeta && rangeMeta.length > 0) {
      body.rangeMeta = rangeMeta;
    }
    if (algorithm === 'bm25f' && fieldWeights) {
      body.fieldWeights = fieldWeights;
    }
    if (lang) {
      body.lang = lang;
    }
    if (boost && Object.keys(boost).length > 0) {
      body.boost = boost;
    }
    if (highlight) {
      body.highlight = true;
      if (highlightTag) body.highlightTag = highlightTag;
      if (maxHighlights) body.maxHighlights = maxHighlights;
      if (fragmentSize) body.fragmentSize = fragmentSize;
    }
    return this.request('/fts', {
      method: 'POST',
      body: JSON.stringify(body),
      signal,
    });
  }

  /**
   * Reindex FTS for a collection (re-applies language-aware stemming)
   */
  async ftsReindex({ collection }) {
    return this.request('/fts-reindex', {
      method: 'POST',
      body: JSON.stringify({ collection }),
    });
  }

  /**
   * List supported FTS languages
   */
  async ftsLanguages() {
    return this.request('/fts-languages', { method: 'GET' });
  }

  /**
   * Prefix autocomplete over the FTS inverted index. Returns up to `topN`
   * terms starting with the given prefix, ranked by document frequency.
   */
  async autocomplete({ collection, q, field = '', topN = 10, signal }) {
    const params = new URLSearchParams({ collection, q, topN: String(topN) });
    if (field) params.set('field', field);
    return this.request(`/autocomplete?${params.toString()}`, { method: 'GET', signal });
  }

  /**
   * Get metadata keys and values for a collection
   */
  async getMetaKeys(collection) {
    return this.request(`/meta-keys?collection=${encodeURIComponent(collection)}`);
  }

  /**
   * Hybrid search (sparse + dense)
   */
  async hybridSearch({ collection, query, topK = 10, algorithm = 'bm25', vectorAlgorithm = 'flat', alpha = 0.5, strategy = 'alpha', rrfK = 60, fuzzy = 0, threshold = 0.0, filterMeta = {}, includeContent = false, distanceMetric = 'cosine', lang, boost, geo, sort, signals, signal, ...options }) {
    const body = {
      collection,
      query,
      topK,
      algorithm,
      vectorAlgorithm,
      alpha,
      strategy,
      rrfK,
      fuzzy,
      threshold,
      filterMeta,
      includeContent,
      distanceMetric,
      ...planningOptions(options),
    };
    if (lang) {
      body.lang = lang;
    }
    // SRCH-002: sent only when a weight is set, so a "weighted" request with
    // no signals behaves exactly like "alpha" rather than carrying an empty
    // object the server has to interpret.
    if (signals && Object.values(signals).some((v) => Number(v) > 0)) {
      body.signals = signals;
    }
    if (boost && Object.keys(boost).length > 0) {
      body.boost = boost;
    }
    if (geo) {
      body.geo = geo;
    }
    if (sort) {
      body.sort = sort;
    }
    return this.request('/hybrid-search', {
      method: 'POST',
      body: JSON.stringify(body),
      signal,
    });
  }

  /**
   * Synonyms CRUD
   */
  async listSynonyms(collection) {
    return this.request(`/synonyms?collection=${encodeURIComponent(collection)}`, { method: 'GET' });
  }

  async setSynonym({ collection, term, synonyms }) {
    return this.request('/synonyms', {
      method: 'POST',
      body: JSON.stringify({ collection, term, synonyms }),
    });
  }

  async deleteSynonym({ collection, term }) {
    return this.request('/synonyms', {
      method: 'DELETE',
      body: JSON.stringify({ collection, term }),
    });
  }

  /**
   * Stop Words CRUD
   */
  async listStopWords(collection, lang) {
    let url = `/stopwords?collection=${encodeURIComponent(collection)}`;
    if (lang) url += `&lang=${encodeURIComponent(lang)}`;
    return this.request(url, { method: 'GET' });
  }

  async addStopWords({ collection, words }) {
    return this.request('/stopwords', {
      method: 'POST',
      body: JSON.stringify({ collection, words }),
    });
  }

  async deleteStopWord({ collection, words }) {
    return this.request('/stopwords', {
      method: 'DELETE',
      body: JSON.stringify({ collection, words }),
    });
  }

  /**
   * Register a webhook
   */
  async registerWebhook({ url, events, collection }) {
    const body = { url, events };
    if (collection) body.collection = collection;
    return this.request('/webhooks', {
      method: 'POST',
      body: JSON.stringify(body),
    });
  }

  /**
   * List all webhooks
   */
  async listWebhooks() {
    return this.request('/webhooks', { method: 'GET' });
  }

  /**
   * Delete a webhook
   */
  async deleteWebhook(id) {
    return this.request('/webhooks/delete', {
      method: 'POST',
      body: JSON.stringify({ id }),
    });
  }

  /**
   * Delete entire collection
   */
  async deleteCollection({ collection }) {
    return this.request('/delete-collection', {
      method: 'POST',
      body: JSON.stringify({
        collection,
      }),
    });
  }

  // ---- System & Configuration Methods ----

  /**
   * Get system information
   */
  async getSystemInfo() {
    return this.request('/system/info', { method: 'GET' });
  }

  /**
   * Get server configuration
   */
  async getConfig() {
    return this.request('/config', { method: 'GET' });
  }

  /**
   * Get MCP configuration YAML
   */
  async getMCPConfig() {
    return this.request('/mcp/config', { method: 'GET' });
  }

  async listMCPAPIKeys() {
    return this.request('/mcp/keys', { method: 'GET' });
  }

  /**
   * Creates an MCP API key. `scope` (#439) may hold `collections`, `readOnly`
   * and `scenario`, and since 2.19.11 `readOnlyCollections` and
   * `memoryNamespace`; build it with scopeBody (lib/mcp-key-scope.js), which
   * leaves the empty ones out.
   */
  async createMCPAPIKey(name, expiresAt = 0, scope = {}) {
    return this.request('/mcp/keys', { method: 'POST', body: JSON.stringify({ name, expiresAt, ...scope }) });
  }

  /**
   * Deletes an MCP API key named by its value (a string) or, since 2.19.6,
   * by `{ fingerprint }` — the identifier the listing shows.
   */
  async deleteMCPAPIKey(ref) {
    return this.request('/mcp/keys', { method: 'DELETE', body: JSON.stringify(mcpKeyRef(ref)) });
  }

  /** Disables an MCP API key named as deleteMCPAPIKey names it. */
  async disableMCPAPIKey(ref) {
    return this.request('/mcp/keys/disable', { method: 'POST', body: JSON.stringify(mcpKeyRef(ref)) });
  }

  /**
   * Get all API endpoints
   */
  async getEndpoints() {
    return this.request('/endpoints', { method: 'GET' });
  }

  /**
   * Get vector search statistics
   */
  async getVectorStats() {
    return this.request('/vector-stats', { method: 'GET' });
  }

  // ---- User Management Methods ----

  /**
   * List all users (admin only)
   */
  async listUsers() {
    return this.request('/auth/users', { method: 'GET' });
  }

  /**
   * Create a new user (admin only)
   */
  async createUser({ username, password, admin = false }) {
    return this.request('/auth/register', {
      method: 'POST',
      body: JSON.stringify({ username, password, admin }),
    });
  }

  /**
   * Delete a user (admin only)
   */
  async deleteUser(username) {
    return this.request(`/auth/users/${encodeURIComponent(username)}`, { method: 'DELETE' });
  }

  /**
   * Set user permission
   */
  async setUserPermission({ username, collection, read, write, admin }) {
    return this.request('/auth/permissions', {
      method: 'POST',
      body: JSON.stringify({ username, collection, read, write, admin }),
    });
  }

  /**
   * Get user permissions
   */
  async getUserPermissions(username) {
    return this.request(`/auth/permissions?username=${encodeURIComponent(username)}`, {
      method: 'GET',
    });
  }

  /**
   * Remove a user's permission on one collection (#438)
   */
  async deleteUserPermission(username, collection) {
    const query = `username=${encodeURIComponent(username)}&collection=${encodeURIComponent(collection)}`;
    return this.request(`/auth/permissions?${query}`, { method: 'DELETE' });
  }

  // ---- Group Management Methods ----

  /**
   * Create a new group
   */
  async createGroup({ name, description, members = [] }) {
    return this.request('/auth/groups', {
      method: 'POST',
      body: JSON.stringify({ name, description, members }),
    });
  }

  /**
   * List all groups
   */
  async listGroups() {
    return this.request('/auth/groups', { method: 'GET' });
  }

  /**
   * Get group details
   */
  async getGroup(name) {
    return this.request(`/auth/groups/${encodeURIComponent(name)}`, { method: 'GET' });
  }

  /**
   * Update group
   */
  async updateGroup(name, { description, members }) {
    return this.request(`/auth/groups/${encodeURIComponent(name)}`, {
      method: 'PUT',
      body: JSON.stringify({ description, members }),
    });
  }

  /**
   * Delete group
   */
  async deleteGroup(name) {
    return this.request(`/auth/groups/${encodeURIComponent(name)}`, { method: 'DELETE' });
  }

  /**
   * Set group permission
   */
  async setGroupPermission({ groupName, collection, read, write, admin }) {
    return this.request('/auth/group-permissions', {
      method: 'POST',
      body: JSON.stringify({ groupName, collection, read, write, admin }),
    });
  }

  /**
   * Get group permissions
   */
  async getGroupPermissions(groupName) {
    return this.request(`/auth/group-permissions?group=${encodeURIComponent(groupName)}`, {
      method: 'GET',
    });
  }

  /**
   * Remove a group's permission on one collection (#438)
   */
  async deleteGroupPermission(groupName, collection) {
    const query = `group=${encodeURIComponent(groupName)}&collection=${encodeURIComponent(collection)}`;
    return this.request(`/auth/group-permissions?${query}`, { method: 'DELETE' });
  }

  /**
   * Embedding Configurations
   */

  /**
   * List all embedding configurations
   */
  async listEmbeddingConfigs() {
    return this.request('/embedding-configs', { method: 'GET' });
  }

  /**
   * Get embedding configuration by ID
   */
  async getEmbeddingConfig(id) {
    return this.request(`/embedding-configs/${encodeURIComponent(id)}`, { method: 'GET' });
  }

  /**
   * Create embedding configuration
   */
  async createEmbeddingConfig({ id, name, provider, model, dimensions, apiKey, apiUrl, isDefault }) {
    return this.request('/embedding-configs', {
      method: 'POST',
      body: JSON.stringify({ id, name, provider, model, dimensions, apiKey, apiUrl, isDefault }),
    });
  }

  /**
   * Update embedding configuration
   */
  async updateEmbeddingConfig(id, { name, provider, model, dimensions, apiKey, apiUrl, isDefault }) {
    return this.request(`/embedding-configs/${encodeURIComponent(id)}`, {
      method: 'PUT',
      body: JSON.stringify({ name, provider, model, dimensions, apiKey, apiUrl, isDefault }),
    });
  }

  /**
   * Delete embedding configuration
   */
  async deleteEmbeddingConfig(id) {
    return this.request(`/embedding-configs/${encodeURIComponent(id)}`, { method: 'DELETE' });
  }

  /**
   * Set default embedding configuration
   */
  async setDefaultEmbeddingConfig(id) {
    return this.request('/embedding-configs/set-default', {
      method: 'POST',
      body: JSON.stringify({ id }),
    });
  }

  /**
   * Partial document update (meta and/or content independently)
   */
  async updateDocument({ collection, key, lang, meta, contentMd, ttl }) {
    const body = { collection, key, lang };
    if (meta !== undefined) body.meta = meta;
    if (contentMd !== undefined) body.contentMd = contentMd;
    if (ttl !== undefined) body.ttl = ttl;
    return this.request('/update', { method: 'PATCH', body: JSON.stringify(body) });
  }

  /**
   * Get document metadata only (without content)
   */
  async getDocumentMeta({ collection, key, lang }) {
    return this.request(`/doc-meta?collection=${encodeURIComponent(collection)}&key=${encodeURIComponent(key)}&lang=${encodeURIComponent(lang || 'en')}`);
  }

  /**
   * Zero-shot document classification
   */
  async classify({ collection, key, lang, text, labels, topK, multi, threshold }) {
    return this.request('/classify', {
      method: 'POST',
      body: JSON.stringify({ collection, key, lang, text, labels, topK, multi, threshold }),
    });
  }

  // ---- Automation Methods ----

  /**
   * List automation rules, optionally filtered by type
   */
  async listAutomation(type, { collection } = {}) {
    const params = new URLSearchParams();
    if (type) params.set('type', type);
    // 2.19.0: the syncs writing to and triggers watching one collection.
    if (collection) params.set('collection', collection);
    const query = params.toString();
    return this.request(`/automation${query ? `?${query}` : ''}`, { method: 'GET' });
  }

  /**
   * Create an automation rule
   */
  async createAutomation(rule) {
    return this.request('/automation', {
      method: 'POST',
      body: JSON.stringify(rule),
    });
  }

  /**
   * Get a single automation rule by ID
   */
  async getAutomation(id) {
    return this.request(`/automation/${encodeURIComponent(id)}`, { method: 'GET' });
  }

  /**
   * Update an automation rule
   */
  async updateAutomation(id, rule) {
    return this.request(`/automation/${encodeURIComponent(id)}`, {
      method: 'PUT',
      body: JSON.stringify(rule),
    });
  }

  /**
   * Delete an automation rule
   */
  async deleteAutomation(id) {
    return this.request(`/automation/${encodeURIComponent(id)}`, { method: 'DELETE' });
  }

  /**
   * Test an automation rule (trigger)
   */
  async testAutomation(id) {
    return this.request(`/automation/${encodeURIComponent(id)}/test`, { method: 'POST' });
  }

  /**
   * Run a cron rule's sync or backup now (2.19.0): resolves to the run,
   * { ruleId, action, status, jobId, startedAt }; a 409 while its previous
   * run is still going.
   */
  async runAutomation(id) {
    return this.request(`/automation/${encodeURIComponent(id)}/run`, { method: 'POST' });
  }

  /**
   * Refresh the syncs writing to a collection now (INT-023): `{ collection,
   * number? }` → `{ collection, runs: [{ ruleId, status, added, updated, … }] }`;
   * a 429 when every rule ran under 30 s ago, a 404 when no sync writes there.
   */
  async syncRefresh(collection, number) {
    const body = number ? { collection, number } : { collection };
    return this.request('/sync/refresh', { method: 'POST', body: JSON.stringify(body) });
  }

  /** The server's default forge tokens (INT-023): `{ defaults: { host: secretName } }`. */
  async getForgeTokens() {
    return this.request('/forge-tokens', { method: 'GET' });
  }

  /** Replaces the default forge tokens with `defaults`, `{ host: secretName }`; admin only. */
  async setForgeTokens(defaults) {
    return this.request('/forge-tokens', { method: 'PUT', body: JSON.stringify({ defaults }) });
  }

  /**
   * List automation logs
   */
  async listAutomationLogs({ limit = 50, cursor = '', ruleId = '', status = '' } = {}) {
    const params = new URLSearchParams();
    if (limit) params.set('limit', limit);
    if (cursor) params.set('cursor', cursor);
    if (ruleId) params.set('ruleId', ruleId);
    if (status) params.set('status', status);
    return this.request(`/automation-logs?${params.toString()}`, { method: 'GET' });
  }

  // ---- Collection Config Methods ----

  /**
   * Get collection configuration
   */
  // SRCH-010: ask the server how a collection should be searched, instead of
  // making the operator choose between eight vector algorithms by name.
  async searchAdvisor(collection, { apply = false } = {}) {
    const params = new URLSearchParams({ collection });
    if (apply) params.set('apply', 'true');
    return this.request(`/search-advisor?${params.toString()}`);
  }

  // AGT-004: tokens returned and avoided by retrieval over a window of days.
  async getGain({ window = '30d' } = {}) {
    return this.request(`/gain?${new URLSearchParams({ window }).toString()}`);
  }

  // CODE-005: what depends on this document, and what it depends on.
  async codeGraph({ collection, key, direction = 'both', depth = 1, maxDegree = 100, lines = false }) {
    const params = new URLSearchParams({ collection, key, direction, depth: String(depth), maxDegree: String(maxDegree) });
    if (lines) params.set('lines', 'true');
    return this.request(`/code-graph?${params.toString()}`);
  }

  async getCollectionConfig(collection) {
    return this.request(`/collection-config?collection=${encodeURIComponent(collection)}`);
  }

  /**
   * Set collection configuration
   */
  async setCollectionConfig(data) {
    return this.request('/collection-config', {
      method: 'PUT',
      body: JSON.stringify(data),
    });
  }

  /**
   * Delete collection configuration
   */
  async deleteCollectionConfig(collection) {
    return this.request(`/collection-config?collection=${encodeURIComponent(collection)}`, {
      method: 'DELETE',
    });
  }

  /**
   * List all collection configurations
   */
  async listCollectionConfigs() {
    return this.request('/collection-configs');
  }

  // ---- Curation Rules (v2.9.14+) ----

  /** List curation rules — scope by collection when given, otherwise return all. */
  async listCurationRules(collection) {
    const q = collection ? `?collection=${encodeURIComponent(collection)}` : '';
    return this.request(`/curation${q}`);
  }

  /** Get a single curation rule by id. */
  async getCurationRule(id) {
    return this.request(`/curation?id=${encodeURIComponent(id)}`);
  }

  /** Create a new curation rule. Server assigns the id. */
  async createCurationRule(rule) {
    return this.request('/curation', {
      method: 'POST',
      body: JSON.stringify(rule),
    });
  }

  /** Replace an existing curation rule. `rule.id` is required. */
  async updateCurationRule(rule) {
    return this.request('/curation', {
      method: 'PUT',
      body: JSON.stringify(rule),
    });
  }

  /** Remove a curation rule by id. */
  async deleteCurationRule(id) {
    return this.request(`/curation?id=${encodeURIComponent(id)}`, {
      method: 'DELETE',
    });
  }

  // ---- Cross-Search Methods ----

  /**
   * Cross-collection semantic search
   */
  async crossSearch(params, { signal } = {}) {
    return this.request('/cross-search', {
      method: 'POST',
      body: JSON.stringify(params),
      signal,
    });
  }

  /**
   * Upload files via multipart/form-data (supports md/txt/html/pdf/docx)
   */
  async uploadFile({ files, collection, lang, key, extractImages = false, signal }) {
    const formData = new FormData();
    // The files last: the server limits how much it reads before it knows the collection.
    if (collection) formData.append('collection', collection);
    if (lang) formData.append('lang', lang);
    if (key) formData.append('key', key);
    if (extractImages) formData.append('extractImages', 'true');
    if (Array.isArray(files)) {
      files.forEach((f) => formData.append('files[]', f));
    } else {
      formData.append('file', files);
    }
    return this.postForm('/upload', formData, { signal, errorPrefix: 'Upload Error' });
  }

  // ---- Chat scenarios (#403, 2.19.0+) ----

  /** The scenarios the caller may read: `{ scenarios: [...], version }`. */
  async listChatScenarios() {
    return this.request('/chat/scenarios', { method: 'GET' });
  }

  /** The store's version counter, `{ version }`: it grows on every change. */
  async getChatScenariosVersion() {
    return this.request('/chat/scenarios/version', { method: 'GET' });
  }

  /** One scenario by name. */
  async getChatScenario(name) {
    return this.request(`/chat/scenarios/${encodeURIComponent(name)}`, { method: 'GET' });
  }

  /** Creates a scenario or replaces it whole (admin on "*"). */
  async putChatScenario(name, scenario) {
    return this.request(`/chat/scenarios/${encodeURIComponent(name)}`, {
      method: 'PUT',
      body: JSON.stringify(scenario),
    });
  }

  /** Deletes a scenario (admin on "*"). */
  async deleteChatScenario(name) {
    return this.request(`/chat/scenarios/${encodeURIComponent(name)}`, { method: 'DELETE' });
  }

  /** The composed system prompt of a stored scenario: `{ name, prompt, version, bytes, approxTokens, warning, missingSkills }`. */
  async getChatScenarioPrompt(name) {
    return this.request(`/chat/scenarios/${encodeURIComponent(name)}/prompt`, { method: 'GET' });
  }

  /** Who can read a stored scenario (admin on "*", #441): `{ scenario, authEnabled, collections, users: [{ username, admin, disabled, full, grants: [{ collection, via }] }] }`. */
  async getChatScenarioAccess(name) {
    return this.request(`/chat/scenarios/${encodeURIComponent(name)}/access`, { method: 'GET' });
  }

  // ---- Chat skills (#404, 2.19.0+): admin on "*" for every call ----

  /** Every skill without content: `{ skills: [...], version }`. */
  async listChatSkills() {
    return this.request('/chat/skills', { method: 'GET' });
  }

  /** One skill with its content and history; `version` reads a kept earlier one. */
  async getChatSkill(name, version) {
    const query = version ? `?version=${encodeURIComponent(version)}` : '';
    return this.request(`/chat/skills/${encodeURIComponent(name)}${query}`, { method: 'GET' });
  }

  /** Creates a skill or stores a new version: `{ description, content, source }`. */
  async putChatSkill(name, skill) {
    return this.request(`/chat/skills/${encodeURIComponent(name)}`, {
      method: 'PUT',
      body: JSON.stringify(skill),
    });
  }

  /** Deletes a skill; a 409 names the scenarios that attach it. */
  async deleteChatSkill(name) {
    return this.request(`/chat/skills/${encodeURIComponent(name)}`, { method: 'DELETE' });
  }

  /** A preview of a SKILL.md, `{ url }` or `{ content }`; stores nothing. */
  async importChatSkill(source) {
    return this.request('/chat/skills/import', { method: 'POST', body: JSON.stringify(source) });
  }

  /** Fetches a skill's source again: a preview, stored with `{ confirm: true, sha256 }`. */
  async updateChatSkill(name, options = {}) {
    return this.request(`/chat/skills/${encodeURIComponent(name)}/update`, {
      method: 'POST',
      body: JSON.stringify(options),
    });
  }

  /** The scenarios attaching a skill: `{ name, scenarios }`. */
  async getChatSkillUsedBy(name) {
    return this.request(`/chat/skills/${encodeURIComponent(name)}/used-by`, { method: 'GET' });
  }

  // ---- External MCP servers of the chat (MCP-005, 2.19.0+): admin on "*" ----

  /** The MCP secrets: `{ secrets: [{ name, header, set, updatedAt, usedBy }] }`; never a value. */
  async listChatMcpSecrets() {
    return this.request('/chat/mcp-secrets', { method: 'GET' });
  }

  /** Sets or replaces a secret, `{ value, header }`; the answer carries no value. */
  async putChatMcpSecret(name, secret) {
    return this.request(`/chat/mcp-secrets/${encodeURIComponent(name)}`, { method: 'PUT', body: JSON.stringify(secret) });
  }

  /** Deletes a secret; a 409 names the scenarios using it. */
  async deleteChatMcpSecret(name) {
    return this.request(`/chat/mcp-secrets/${encodeURIComponent(name)}`, { method: 'DELETE' });
  }

  /** A server's tools, `{ url, secretRef }` → `{ serverName, tools }`; 404 with `feature` while chatExternalMcp is off. */
  async inspectChatMcpServer(target) {
    return this.request('/chat/mcp/inspect', { method: 'POST', body: JSON.stringify(target) });
  }

  // ---- Chat conversation log (#406, 2.19.0+): global admin only ----

  /**
   * One page of logged chat turns, newest first: `{ turns, nextCursor }`.
   * `params`: scenario, from, to (unix seconds, RFC 3339 or YYYY-MM-DD),
   * rating (up, down, none, any), outcome, cursor, limit; empty ones are left out.
   */
  async chatLog(params = {}) {
    return this.request(`/chat/log${chatQuery(params)}`, { method: 'GET' });
  }

  /** The log's turns selected by `params` as a file: `{ blob, filename }`, CSV or JSON. */
  async chatLogExport(params = {}, format = 'csv') {
    return this.requestBlob(`/chat/log/export${chatQuery({ ...params, format })}`);
  }

  /** Docs gaps — questions whose searches found little — grouped: `{ gaps, threshold }`. */
  async chatGaps(params = {}) {
    return this.request(`/chat/gaps${chatQuery(params)}`, { method: 'GET' });
  }

  // ---- Corpus packs (AGT-005, 2.18.10+) ----

  /** Installed packs: `{ packs: [{ collection, readOnly, corpus }], total }`. */
  async listCorpus() {
    return this.request('/corpus', { method: 'GET' });
  }

  /** Installs a `.mddbpack` file: its collections, read-only (admin on "*"). */
  async installCorpus(file, { signal } = {}) {
    const formData = new FormData();
    formData.append('pack', file);
    return this.postForm('/corpus/install', formData, { signal });
  }

  /**
   * What a pack file holds, before it is installed: `{ manifest, conflicts }`
   * (FE-022, admin on "*"). Only the file's first megabytes are sent — the
   * manifest comes first in a pack.
   */
  async inspectCorpus(file, { signal } = {}) {
    const formData = new FormData();
    formData.append('pack', file.slice(0, CORPUS_INSPECT_BYTES), file.name);
    return this.postForm('/corpus/inspect', formData, { signal });
  }

  /** Removes an installed pack and its collections (admin on "*"). */
  async removeCorpus(name) {
    return this.request('/corpus/remove', {
      method: 'POST',
      body: JSON.stringify({ name }),
    });
  }

  /**
   * Builds a pack of a collection — or of several: `collections` and the
   * pack's `name` (FE-022) — and returns it as `{ blob, filename }`. The
   * server refuses a pack without a licence. Empty fields are left out.
   */
  async buildCorpus(request) {
    const body = Object.fromEntries(Object.entries(request).filter(([, v]) => v !== undefined && v !== ''));
    return this.requestBlob('/corpus/build', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    });
  }

  // ---- Diagnose bundle (OPS-025, 2.18.10+) ----

  /**
   * The diagnose bundle (tar.gz, admin on "*") as `{ blob, filename }`.
   * Opt-in parts: runtime counters (goroutines, heap, GC), a bbolt integrity check, and real
   * collection names instead of hashes.
   */
  async downloadDiagnose({ profiles = false, integrity = false, keepNames = false } = {}) {
    const params = new URLSearchParams();
    if (profiles) params.set('profiles', 'true');
    if (integrity) params.set('integrity', 'true');
    if (keepNames) params.set('keepNames', 'true');
    const query = params.toString();
    const suffix = query ? '?' + query : '';
    return this.requestBlob(`/admin/diagnose${suffix}`);
  }

  async getRevisions({ collection, key, lang }) {
    return this.request('/revisions', {
      method: 'POST',
      body: JSON.stringify({ collection, key, lang }),
    });
  }

  async restoreRevision({ collection, key, lang, timestamp }) {
    return this.request('/revisions/restore', {
      method: 'POST',
      body: JSON.stringify({ collection, key, lang, timestamp }),
    });
  }

  /**
   * Temporal event tracking
   */
  async temporalQuery({ collection, key, lang, eventType, from, to, limit }) {
    return this.request('/temporal/query', {
      method: 'POST',
      body: JSON.stringify({ collection, key, lang, eventType, from, to, limit }),
    });
  }

  async temporalHot({ collection, topN, since }) {
    return this.request('/temporal/hot', {
      method: 'POST',
      body: JSON.stringify({ collection, topN, since }),
    });
  }

  async temporalHistogram({ collection, eventType, interval, from, to }) {
    return this.request('/temporal/histogram', {
      method: 'POST',
      body: JSON.stringify({ collection, eventType, interval, from, to }),
    });
  }

  /**
   * Spell correction
   */
  async spellSuggest({ collection, text, lang, maxSuggestions }) {
    return this.request('/spell-suggest', {
      method: 'POST',
      body: JSON.stringify({ collection, text, lang, maxSuggestions }),
    });
  }

  async spellCleanup({ collection, text, lang }) {
    return this.request('/spell-cleanup', {
      method: 'POST',
      body: JSON.stringify({ collection, text, lang }),
    });
  }

  // ---- Audit / Compliance / Health (ISO 27001 / SOC 2) ----

  /**
   * Query the audit log. Accepts optional filters: actor, action, result,
   * from / to (RFC3339), fromNanos / toNanos, limit.
   */
  async listAuditEvents(filters = {}) {
    const params = new URLSearchParams();
    for (const [k, v] of Object.entries(filters)) {
      if (v !== undefined && v !== null && v !== '') params.append(k, v);
    }
    const qs = params.toString();
    return this.request(`/audit${qs ? '?' + qs : ''}`, { method: 'GET' });
  }

  /**
   * Get the production-guard compliance status for the compliance banner
   * and the Security dashboard. Returns {production, compliant, missing[]}.
   */
  async getComplianceStatus() {
    return this.request('/compliance-status', { method: 'GET' });
  }

  /** Basic health probe. */
  async getHealth() {
    return this.request('/health', { method: 'GET' });
  }

  /** Audit log exporter health (per-sink delivery counters). */
  async listAuditExporters() {
    return this.request('/audit/exporters', { method: 'GET' });
  }

  /**
   * At-rest encryption posture: primary keyID, configured previous
   * keyIDs, per-collection counts of documents sealed under primary
   * vs legacy keys.
   */
  async getEncryptionStatus() {
    return this.request('/encryption/status', { method: 'GET' });
  }

  /** Start a re-encryption job; optional collection scope. */
  async rotateEncryption({ collection } = {}) {
    return this.request('/encryption/rotate', {
      method: 'POST',
      body: JSON.stringify({ collection: collection || '' }),
    });
  }

  /** List rotation jobs (newest first). */
  async listRotationJobs() {
    return this.request('/encryption/jobs', { method: 'GET' });
  }

  /** Single rotation job status. */
  async getRotationJob(id) {
    return this.request(`/encryption/jobs/${encodeURIComponent(id)}`, { method: 'GET' });
  }

  // ---- 2.18.2–2.18.10 server features the panel did not reach yet ----

  /** Collection aliases (2.18.8, GO-044): `{ aliases: { alias: collection } }`. */
  async listAliases() {
    return this.request('/aliases', { method: 'GET' });
  }

  /** Point an alias at a collection; moving an existing alias is atomic. */
  async setAlias(alias, collection) {
    return this.request(`/aliases/${encodeURIComponent(alias)}`, {
      method: 'PUT',
      body: JSON.stringify({ collection }),
    });
  }

  /** Delete an alias; its collection stays. */
  async deleteAlias(alias) {
    return this.request(`/aliases/${encodeURIComponent(alias)}`, { method: 'DELETE' });
  }

  /** A collection's stored evaluation set (2.18.8, SRCH-019). */
  async listEvalQueries(collection) {
    return this.request(`/eval-queries?${new URLSearchParams({ collection })}`, { method: 'GET' });
  }

  /** Add or replace one evaluation query: { collection, id, query, expectedKeys, grades }. */
  async saveEvalQuery(query) {
    return this.request('/eval-queries', { method: 'POST', body: JSON.stringify(query) });
  }

  /** Remove one evaluation query by id. */
  async deleteEvalQuery(collection, id) {
    return this.request(`/eval-queries?${new URLSearchParams({ collection, id })}`, { method: 'DELETE' });
  }

  /** Run the evaluation set under up to 8 search configurations. */
  async runEval({ collection, k, configs, details = false, signal }) {
    const body = { collection };
    if (k) body.k = k;
    if (configs?.length) body.configs = configs;
    if (details) body.details = true;
    return this.request('/eval', { method: 'POST', body: JSON.stringify(body), signal });
  }

  /** Bytes per bucket and per collection (2.18.2); slow on a large file. */
  async getStorage({ collection, signal } = {}) {
    const query = collection ? `?${new URLSearchParams({ collection })}` : '';
    return this.request(`/storage${query}`, { method: 'GET', signal });
  }

  /** Queued embedding and metadata work (2.18.8, GO-042). */
  async getIndexingStatus(collection) {
    const query = collection ? `?${new URLSearchParams({ collection })}` : '';
    return this.request(`/indexing-status${query}`, { method: 'GET' });
  }

  /** Start a vector reindex as a background job (2.18.4): 202 with the job. */
  async startVectorReindexJob({ collection, force = false }) {
    return this.request('/vector-reindex', {
      method: 'POST',
      body: JSON.stringify({ collection, force, async: true }),
    });
  }

  /** Recent vector reindex jobs, newest first (kept in memory, last 50). */
  async listVectorReindexJobs() {
    return this.request('/vector-reindex/jobs', { method: 'GET' });
  }

  /** One vector reindex job: status, done, percent, etaSeconds, result. */
  async getVectorReindexJob(id) {
    return this.request(`/vector-reindex/jobs/${encodeURIComponent(id)}`, { method: 'GET' });
  }

  /**
   * Where a code symbol is defined, used, called and tested (2.18.8); path
   * picks one definition of an ambiguous name (2.19.3).
   */
  async codeSymbol({ collection, name, path = '', include = [], limit, includeContent = false, signal }) {
    const params = new URLSearchParams({ collection, name });
    if (path) params.set('path', path);
    if (include.length) params.set('include', include.join(','));
    if (limit) params.set('limit', String(limit));
    if (includeContent) params.set('includeContent', 'true');
    return this.request(`/symbol?${params}`, { method: 'GET', signal });
  }

  /** The extension → language table the server classifies source by. */
  async codeLanguages() {
    return this.request('/code-languages', { method: 'GET' });
  }

  /** An image document's bytes (2.18.9) as `{ blob, filename }`. */
  async getImage({ collection, key, lang }) {
    const params = new URLSearchParams({ collection, key });
    if (lang) params.set('lang', lang);
    return this.requestBlob(`/image?${params}`);
  }

  async spellDictionary(method, { collection, lang, words, frequency }) {
    if (method === 'GET') {
      const params = new URLSearchParams({ lang });
      if (collection) params.set('collection', collection);
      return this.request(`/spell-dictionary?${params}`, { method: 'GET' });
    }
    return this.request('/spell-dictionary', {
      method,
      body: JSON.stringify({ collection, lang, words, frequency }),
    });
  }
}

export default new MDDBClient();

// 2.19.0: the admin features the panel reached last — agent memory, schemas,
// bulk ingest jobs, personal API keys, facets, duplicates, wiki import, batch
// writes, checksum and restore. One module per feature in ./client/, mixed in
// here so each method shares request() and its error handling.
import { adminMethods } from './client';

Object.assign(MDDBClient.prototype, adminMethods);
