package main

import (
	"errors"
	"fmt"
	"io"
	"mddb/internal/binlog"
	"mddb/internal/boltx"
	"mddb/internal/encryption"
	"net/http"
	"sync"

	json "mddb/internal/jsonx"

	bolt "go.etcd.io/bbolt"
)

var bucketColMeta = []byte("colmeta")

// CollectionConfig stores per-collection attributes: type, description, icon, color, custom metadata, and storage backend.
type CollectionConfig struct {
	Type           string            `json:"type"` // "default","website","images","audio","documents"
	Description    string            `json:"description,omitempty"`
	Icon           string            `json:"icon,omitempty"`
	Color          string            `json:"color,omitempty"`
	CustomMeta     map[string]string `json:"customMeta,omitempty"`
	StorageBackend string            `json:"storageBackend,omitempty"` // "boltdb" (default), "memory", "s3"
	StorageConfig  *StorageConfigDef `json:"storageConfig,omitempty"`  // backend-specific settings (required for s3)
	Quantization   string            `json:"quantization,omitempty"`   // "float32" (default), "int8", "int4"
	// DiskOnlyVectors keeps only quantized vectors in RAM: full-precision
	// vectors live exclusively in the BoltDB vectors bucket and are read back
	// for exact rescoring of the quantized candidate set. Requires
	// Quantization to be set; ignored otherwise.
	DiskOnlyVectors bool `json:"diskOnlyVectors,omitempty"`
	// Temporal tracking
	TrackAccess bool `json:"trackAccess,omitempty"` // record per-read access events
	TrackHot    bool `json:"trackHot,omitempty"`    // maintain hot-docs leaderboard
	// Spell correction
	SpellCorrect bool   `json:"spellCorrect,omitempty"` // auto-correct FTS queries using spell checker
	SpellLang    string `json:"spellLang,omitempty"`    // override language for spell correction
	// Revision retention. 0 (default) = keep all; N > 0 = keep last N per document; every add/update trims older revs in the same transaction.
	MaxRevisions int `json:"maxRevisions,omitempty"`
	// At-rest encryption (ISO 27001 A.8.24 / SOC 2 CC6.7). When true and
	// MDDB_ENCRYPTION_KEY is configured, documents and revisions in this
	// collection are AES-256-GCM encrypted before being written to the
	// BoltDB docs/rev buckets. FTS and vector indexes remain plaintext
	// because they are queryable structures — see docs/config.md for the
	// full threat model.
	Encrypted bool `json:"encrypted,omitempty"`
	// WordPress remote-publishing target used by the wordpress_publish /
	// wordpress_set_status MCP tools. The URL points at a site running the
	// mddb-sync plugin with "Remote publishing" enabled; APIKey is that
	// plugin's publish key (sent as Authorization: Bearer).
	WordPress *WordPressTargetConfig `json:"wordpress,omitempty"`
	// Retrieval settings for this collection (RAG-001). nil = today's
	// behaviour: every search path keeps its own historical default. See
	// retrieval_profile.go for the precedence rule.
	Retrieval *RetrievalProfileDef `json:"retrieval,omitempty"`
	// ResponsePrompt is how answers drawn from this collection should be
	// formatted (RAG-002) — numbered steps for runbooks, code blocks for API
	// docs. Applied automatically by mddb-chat and returned to MCP agents, so
	// the instruction travels with the data instead of living in every client.
	// Plain text for a model, never rendered as markup. Max 4 KiB.
	ResponsePrompt string `json:"responsePrompt,omitempty"`
	// Code holds settings for collections of source code (#319).
	Code *CodeConfigDef `json:"code,omitempty"`
	// Embedding overrides the server's chunk size and mode (#325).
	Embedding *EmbeddingChunkingDef `json:"embedding,omitempty"`
	// FTS turns full-text indexing off for the collection (#335).
	FTS *CollectionFTSDef `json:"fts,omitempty"`
	// EvalSet holds the collection's evaluation queries (SRCH-019). Managed
	// only through /v1/eval-queries; Set keeps the stored set when a config
	// is rewritten without one. See eval_set.go.
	EvalSet []EvalQuery `json:"evalSet,omitempty"`
	// Quota caps the collection's documents, bytes, vectors and daily
	// embedding use (GO-043). nil = unlimited. Kept by Set when a config is
	// written without one; an empty quota removes it. See quota.go.
	Quota *CollectionQuota `json:"quota,omitempty"`
	// ReadOnly refuses every write to the collection's data (AGT-005). Only
	// a corpus pack install sets it; Set keeps the stored value, so no
	// config write can clear it. See collection_readonly.go.
	ReadOnly bool `json:"readOnly,omitempty"`
	// Corpus describes the corpus pack the collection was installed from
	// (AGT-005), nil for any other collection. Kept by Set like ReadOnly.
	Corpus *CorpusInfo `json:"corpus,omitempty"`
	// Repository is the forge repository the collection is read from
	// (INT-023): a git or issues sync without a url reads it. Kept by Set
	// when a config is written without one; one with an empty url removes
	// it. See sync_repository.go.
	Repository *CollectionRepository `json:"repository,omitempty"`
}

// CodeConfigDef configures how source documents in a collection are read.
type CodeConfigDef struct {
	// IncludePaths are collection-relative directories that angle-bracket
	// includes resolve against, as a compiler's -I does. For a tree keyed
	// src/..., ["src"] makes `#include <net/conn.h>` in any file point at
	// the document src/net/conn.h, which is what gives code_graph its
	// include edges. Applied when a document is written; documents stored
	// before it was set keep their old imports until they are written again.
	IncludePaths []string `json:"includePaths,omitempty"`
	// Role says whose code this is (AGT-003): "" for the project's own,
	// "reference" for someone else's code kept to learn from. Cross-search
	// targets "role:reference" select every reference collection at once.
	Role string `json:"role,omitempty"`
}

// CodeRoleReference marks a collection of code to learn from, not to edit.
const CodeRoleReference = "reference"

// Validate rejects a role nothing understands.
func (c *CodeConfigDef) Validate() error {
	if c == nil || c.Role == "" || c.Role == CodeRoleReference {
		return nil
	}
	return fmt.Errorf("invalid code.role %q: must be empty or %q", c.Role, CodeRoleReference)
}

// WordPressTargetConfig holds the outbound publishing endpoint for a collection.
type WordPressTargetConfig struct {
	URL    string `json:"url"`              // site base URL, e.g. https://blog.example.com
	APIKey string `json:"apiKey,omitempty"` // mddb-sync publish key
	// APIKeySet is an output-only flag; see StorageConfigDef.SecretKeySet.
	APIKeySet bool `json:"apiKeySet,omitempty"`
}

// StorageConfigDef holds backend-specific configuration for non-default storage backends.
type StorageConfigDef struct {
	// S3 / MinIO settings
	Endpoint  string `json:"endpoint,omitempty"`
	Bucket    string `json:"bucket,omitempty"`
	Region    string `json:"region,omitempty"`
	AccessKey string `json:"accessKey,omitempty"`
	SecretKey string `json:"secretKey,omitempty"`
	Prefix    string `json:"prefix,omitempty"`
	UseTLS    bool   `json:"useTLS,omitempty"`
	// SecretKeySet is an output-only flag (GO-035). Reads blank SecretKey and
	// set this instead, so a client can tell "a credential is configured" from
	// "none is" without being handed the credential. It is never true in
	// storage — only on the copy the read handlers render.
	SecretKeySet bool `json:"secretKeySet,omitempty"`
}

// CollectionManager manages per-collection configuration in a dedicated BoltDB bucket.
type CollectionManager struct {
	db        *bolt.DB
	follow    func() *bolt.DB // set by FollowDB: the server's current handle after a restore
	mu        sync.RWMutex
	cache     map[string]*CollectionConfig
	binlog    *binlog.Binlog
	encryptor *encryption.Encryptor // optional; when set, cache changes are mirrored into it
}

// FollowDB makes it use the database src returns — the server's current
// handle — so a restore or replication snapshot does not leave it on the
// closed old one.
func (cm *CollectionManager) FollowDB(src func() *bolt.DB) { cm.follow = src }

func (cm *CollectionManager) handle() *bolt.DB { return boltx.Current(cm.db, cm.follow) }

// NewCollectionManager creates a new collection config manager.
func NewCollectionManager(db *bolt.DB) *CollectionManager {
	return &CollectionManager{
		db:    db,
		cache: make(map[string]*CollectionConfig),
	}
}

// SetBinlog sets the binlog for replication logging.
func (cm *CollectionManager) SetBinlog(bl *binlog.Binlog) {
	cm.binlog = bl
}

// SetEncryptor wires the at-rest encryptor so cache updates can keep
// the encryptor's per-collection flag in sync with CollectionConfig.
func (cm *CollectionManager) SetEncryptor(e *encryption.Encryptor) {
	cm.mu.Lock()
	cm.encryptor = e
	// Mirror existing cache into the encryptor on first wire-up.
	for name, cfg := range cm.cache {
		e.SetCollectionEnabled(name, cfg != nil && cfg.Encrypted)
	}
	cm.mu.Unlock()
}

// EnsureBucket creates the colmeta bucket if it doesn't exist.
func (cm *CollectionManager) EnsureBucket() error {
	return boltx.EnsureBuckets(cm.handle(), bucketColMeta)
}

// LoadAll loads all collection configs from BoltDB into the in-memory cache.
func (cm *CollectionManager) LoadAll() error {
	cm.mu.Lock()
	defer cm.mu.Unlock()
	// Started empty: after a restore, configurations the restored database
	// does not have must not survive from the old one.
	cm.cache = make(map[string]*CollectionConfig)

	return cm.handle().View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketColMeta)
		if b == nil {
			return nil
		}
		return b.ForEach(func(k, v []byte) error {
			var cfg CollectionConfig
			if err := json.Unmarshal(v, &cfg); err != nil {
				return nil // skip corrupt entries
			}
			cm.cache[string(k)] = &cfg
			return nil
		})
	})
}

// Get returns the config for a collection. ok is false if unconfigured.
func (cm *CollectionManager) Get(collection string) (*CollectionConfig, bool) {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	cfg, ok := cm.cache[collection]
	return cfg, ok
}

// Set stores or updates the config for a collection. The evaluation set is
// not part of a config write: the stored one is kept (SRCH-019), and so are
// the read-only flag and the corpus pack it came from (AGT-005).
func (cm *CollectionManager) Set(collection string, cfg *CollectionConfig) error {
	if err := checkNewCollection(collection); err != nil {
		return err
	}
	cfg.ReadOnly, cfg.Corpus = false, nil
	if stored, found := cm.Get(collection); found {
		cfg.EvalSet = stored.EvalSet
		cfg.ReadOnly, cfg.Corpus = stored.ReadOnly, stored.Corpus
		if cfg.Quota == nil {
			cfg.Quota = stored.Quota
		}
		if cfg.Repository == nil {
			cfg.Repository = stored.Repository
		}
	}
	if cfg.Quota.isZero() {
		cfg.Quota = nil
	}
	if cfg.Repository != nil && cfg.Repository.URL == "" {
		cfg.Repository = nil
	}
	return cm.put(collection, cfg)
}

// put stores a config exactly as given.
func (cm *CollectionManager) put(collection string, cfg *CollectionConfig) error {
	if cfg.Type == "" {
		cfg.Type = "default"
	}

	val, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	key := []byte(collection)

	if err := binlog.Logged(cm.handle().Update, cm.binlog, func(tx *bolt.Tx, bo *binlog.BinlogOps) error {
		bo.Put("colmeta", key, val)
		b := tx.Bucket(bucketColMeta)
		return b.Put(key, val)
	}); err != nil {
		return err
	}

	cm.mu.Lock()
	cm.cache[collection] = cfg
	if cm.encryptor != nil {
		cm.encryptor.SetCollectionEnabled(collection, cfg.Encrypted)
	}
	cm.mu.Unlock()
	return nil
}

// Delete removes the config for a collection.
func (cm *CollectionManager) Delete(collection string) error {
	key := []byte(collection)
	if err := binlog.Logged(cm.handle().Update, cm.binlog, func(tx *bolt.Tx, bo *binlog.BinlogOps) error {
		bo.Delete("colmeta", key)
		b := tx.Bucket(bucketColMeta)
		return b.Delete(key)
	}); err != nil {
		return err
	}

	cm.mu.Lock()
	delete(cm.cache, collection)
	if cm.encryptor != nil {
		cm.encryptor.SetCollectionEnabled(collection, false)
	}
	cm.mu.Unlock()
	return nil
}

// ListAll returns all configured collections.
func (cm *CollectionManager) ListAll() map[string]*CollectionConfig {
	cm.mu.RLock()
	defer cm.mu.RUnlock()
	result := make(map[string]*CollectionConfig, len(cm.cache))
	for k, v := range cm.cache {
		result[k] = v
	}
	return result
}

// --- HTTP Handlers ---

// SetCollectionConfigRequest is the request body for PUT /v1/collection-config.
type SetCollectionConfigRequest struct {
	Collection      string                 `json:"collection"`
	Type            string                 `json:"type,omitempty"`
	Description     string                 `json:"description,omitempty"`
	Icon            string                 `json:"icon,omitempty"`
	Color           string                 `json:"color,omitempty"`
	CustomMeta      map[string]string      `json:"customMeta,omitempty"`
	StorageBackend  string                 `json:"storageBackend,omitempty"` // "boltdb", "memory", "s3"
	StorageConfig   *StorageConfigDef      `json:"storageConfig,omitempty"`
	Quantization    string                 `json:"quantization,omitempty"`    // "float32" (default), "int8", "int4"
	DiskOnlyVectors bool                   `json:"diskOnlyVectors,omitempty"` // RAM holds only quantized vectors; full vectors stay on disk
	MaxRevisions    int                    `json:"maxRevisions,omitempty"`    // keep last N revisions per doc (0 = unlimited)
	Encrypted       bool                   `json:"encrypted,omitempty"`       // opt collection into AES-256-GCM at-rest encryption
	WordPress       *WordPressTargetConfig `json:"wordpress,omitempty"`       // outbound publishing target (mddb-sync plugin)
	Retrieval       *RetrievalProfileDef   `json:"retrieval,omitempty"`       // per-collection retrieval defaults (RAG-001)
	ResponsePrompt  string                 `json:"responsePrompt,omitempty"`  // how to format answers from this collection (RAG-002)
	Code            *CodeConfigDef         `json:"code,omitempty"`            // source-code settings, e.g. include paths (#319)
	Embedding       *EmbeddingChunkingDef  `json:"embedding,omitempty"`       // chunk size and mode for embeddings (#325)
	FTS             *CollectionFTSDef      `json:"fts,omitempty"`             // full-text indexing on or off (#335)
	Quota           *CollectionQuota       `json:"quota,omitempty"`           // limits (GO-043); omitted keeps the stored quota, {} removes it
	Repository      *CollectionRepository  `json:"repository,omitempty"`      // forge repository (INT-023); omitted keeps the stored one, {} removes it
	// Temporal tracking and spell correction. These live in CollectionConfig
	// and are read on every request, but were missing here — so the panel's
	// toggles sent values the handler ignored, and every config save silently
	// cleared whatever had been set by other means.
	TrackAccess  bool   `json:"trackAccess,omitempty"`
	TrackHot     bool   `json:"trackHot,omitempty"`
	SpellCorrect bool   `json:"spellCorrect,omitempty"`
	SpellLang    string `json:"spellLang,omitempty"`
}

func (s *Server) handleCollectionConfig(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.handleCollectionConfigGet(w, r)
	case http.MethodPut:
		s.handleCollectionConfigSet(w, r)
	case http.MethodDelete:
		s.handleCollectionConfigDelete(w, r)
	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleCollectionConfigGet(w http.ResponseWriter, r *http.Request) {
	collection := r.URL.Query().Get("collection")
	if collection == "" {
		bad(w, errors.New("missing collection"))
		return
	}

	// Check read permission
	if s.AuthManager != nil {
		if err := s.AuthManager.CheckPermission(r.Context(), collection, PermRead); err != nil {
			http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
			return
		}
	}

	if s.Metrics != nil {
		s.Metrics.IncOp("collection_config_get", collection)
	}

	cfg, found := s.CollectionManager.Get(collection)
	if !found {
		cfg = &CollectionConfig{Type: "default"}
	}
	resp := map[string]interface{}{
		"collection": collection,
		// GO-035: credentials are masked; see collection_config_secrets.go.
		"config":     redactCollectionConfig(cfg),
		"configured": found,
	}
	// GO-043: what the collection uses of its quota, next to the quota.
	if usage := s.quotaUsageReport(collection, cfg.Quota); usage != nil {
		resp["usage"] = usage
	}
	ok(w, resp)
}

func (s *Server) handleCollectionConfigSet(w http.ResponseWriter, r *http.Request) {
	if s.Mode == ModeRead {
		http.Error(w, `{"error":"read-only mode"}`, http.StatusForbidden)
		return
	}

	var req SetCollectionConfigRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		bad(w, err)
		return
	}
	if req.Collection == "" {
		bad(w, errors.New("missing collection"))
		return
	}

	// Check write permission
	if s.AuthManager != nil {
		if err := s.AuthManager.CheckPermission(r.Context(), req.Collection, PermWrite); err != nil {
			http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
			return
		}
	}

	if s.Metrics != nil {
		s.Metrics.IncOp("collection_config_set", req.Collection)
	}

	if err := req.validate(); err != nil {
		bad(w, err)
		return
	}
	// GO-043: a quota is a limit on the caller, so only a global admin may
	// change one.
	if err := s.checkQuotaChange(r.Context(), req.Collection, req.Quota); err != nil {
		writeQuotaChangeError(w, err)
		return
	}
	if err := s.checkRepositorySecret(req.Repository); err != nil {
		bad(w, err)
		return
	}

	cfg := req.config()
	// GO-035: a client that read this config back saw masked credentials, so
	// an empty one means "unchanged", not "remove it". Runs before the backend
	// is applied — connecting to S3 with a blanked secret would fail here for
	// a reason that has nothing to do with the config being wrong. An
	// unconfigured collection has no stored config (nil).
	stored, _ := s.CollectionManager.Get(req.Collection)
	carryOverSecrets(cfg, stored)

	// GO-021: create or drop the storage backend this config asks for, before
	// storing it — a config that names a backend which cannot be reached
	// should be refused rather than accepted and silently ignored, which is
	// what this whole change exists to stop.
	if err := s.ApplyStorageBackend(req.Collection, cfg); err != nil {
		bad(w, err)
		return
	}

	if err := s.CollectionManager.Set(req.Collection, cfg); err != nil {
		bad(w, err)
		return
	}
	ok(w, map[string]string{"status": "ok", "collection": req.Collection})
}

// writeQuotaChangeError answers a refused quota change: 403 for a caller who
// may not change quotas, 400 for a quota that is not valid.
func writeQuotaChangeError(w http.ResponseWriter, err error) {
	if errors.Is(err, errQuotaAdminOnly) {
		http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
		return
	}
	bad(w, err)
}

// validate refuses a request whose values cannot mean anything. A retrieval
// profile, a prompt or a chunking setting is stored data, so it is refused
// here rather than surfacing as a strange result months later (RAG-001).
func (req *SetCollectionConfigRequest) validate() error {
	if err := req.validateStorage(); err != nil {
		return err
	}
	if req.MaxRevisions < 0 {
		return errors.New("invalid maxRevisions: must be >= 0 (0 = unlimited)")
	}
	if err := validateWordPressTarget(req.WordPress); err != nil {
		return err
	}
	if err := req.Retrieval.Validate(); err != nil {
		return err
	}
	if err := req.Code.Validate(); err != nil {
		return err
	}
	if err := req.Repository.normalize(); err != nil {
		return err
	}
	// RAG-002: this text is prepended to prompts automatically, so an
	// unbounded value would silently eat the context the answer needs.
	if err := ValidateResponsePrompt(req.ResponsePrompt); err != nil {
		return err
	}
	return validateChunking(req.Embedding)
}

// validateStorage checks the storage backend, its settings and the vector
// quantization.
func (req *SetCollectionConfigRequest) validateStorage() error {
	sb := req.StorageBackend
	if sb != "" && sb != "boltdb" && sb != "memory" && sb != "s3" {
		return errors.New("invalid storageBackend: must be boltdb, memory, or s3")
	}
	if sb == "s3" && (req.StorageConfig == nil || req.StorageConfig.Endpoint == "" || req.StorageConfig.Bucket == "") {
		return errors.New("s3 storageBackend requires storageConfig with endpoint and bucket")
	}
	qt := req.Quantization
	if qt != "" && qt != "float32" && qt != "int8" && qt != "int4" {
		return errors.New("invalid quantization: must be float32, int8, or int4")
	}
	if req.DiskOnlyVectors && (qt == "" || qt == "float32") {
		return errors.New("diskOnlyVectors requires quantization (int8 or int4)")
	}
	return nil
}

// config is the collection config the request describes.
func (req *SetCollectionConfigRequest) config() *CollectionConfig {
	return &CollectionConfig{
		Type:            req.Type,
		Description:     req.Description,
		Icon:            req.Icon,
		Color:           req.Color,
		CustomMeta:      req.CustomMeta,
		StorageBackend:  req.StorageBackend,
		StorageConfig:   req.StorageConfig,
		Quantization:    req.Quantization,
		DiskOnlyVectors: req.DiskOnlyVectors,
		MaxRevisions:    req.MaxRevisions,
		Encrypted:       req.Encrypted,
		WordPress:       req.WordPress,
		Retrieval:       req.Retrieval,
		TrackAccess:     req.TrackAccess,
		TrackHot:        req.TrackHot,
		SpellCorrect:    req.SpellCorrect,
		SpellLang:       req.SpellLang,
		ResponsePrompt:  req.ResponsePrompt,
		Code:            req.Code,
		Embedding:       req.Embedding,
		FTS:             req.FTS,
		Quota:           req.Quota,
		Repository:      req.Repository,
	}
}

func (s *Server) handleCollectionConfigDelete(w http.ResponseWriter, r *http.Request) {
	if s.Mode == ModeRead {
		http.Error(w, `{"error":"read-only mode"}`, http.StatusForbidden)
		return
	}

	collection := r.URL.Query().Get("collection")
	if collection == "" {
		bad(w, errors.New("missing collection"))
		return
	}

	// Check write permission
	if s.AuthManager != nil {
		if err := s.AuthManager.CheckPermission(r.Context(), collection, PermWrite); err != nil {
			http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
			return
		}
	}

	// AGT-005: a pack's config is what keeps it read-only; deleting it would
	// open the pack to writes. `corpus remove` deletes both together.
	if err := s.checkCollectionWritable(collection); err != nil {
		bad(w, err)
		return
	}

	if s.Metrics != nil {
		s.Metrics.IncOp("collection_config_delete", collection)
	}

	if err := s.CollectionManager.Delete(collection); err != nil {
		bad(w, err)
		return
	}
	ok(w, map[string]string{"status": "ok", "collection": collection})
}

func (s *Server) handleCollectionConfigList(w http.ResponseWriter, r *http.Request) {
	// Check read permission
	if s.AuthManager != nil {
		if err := s.AuthManager.CheckPermission(r.Context(), "*", PermRead); err != nil {
			http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
			return
		}
	}

	if s.Metrics != nil {
		s.Metrics.IncOp("collection_config_list", "")
	}

	_, _ = io.Copy(io.Discard, r.Body)
	configs := s.CollectionManager.ListAll()

	type configInfo struct {
		Collection string            `json:"collection"`
		Config     *CollectionConfig `json:"config"`
	}
	tenant := TenantFromContext(r.Context())
	var result []configInfo
	for col, cfg := range configs {
		if !CollectionInTenant(tenant, col) {
			continue
		}
		// GO-035: masked here too. A listing that leaked what the single-config
		// read withholds would make the masking decorative.
		result = append(result, configInfo{Collection: col, Config: redactCollectionConfig(cfg)})
	}
	if result == nil {
		result = []configInfo{}
	}
	ok(w, map[string]interface{}{
		"configs": result,
		"total":   len(result),
	})
}
