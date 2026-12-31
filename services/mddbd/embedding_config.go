package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"mddb/internal/binlog"
	"mddb/internal/embedding"
	"mddb/internal/httpclient"
	"mddb/internal/rerank"
	"net/http"
	"strings"
	"time"

	bolt "go.etcd.io/bbolt"
)

// EmbeddingConfig represents an embedding model configuration
type EmbeddingConfig struct {
	ID         string `json:"id"`         // unique identifier
	Name       string `json:"name"`       // display name
	Provider   string `json:"provider"`   // "openai" or "ollama"
	Model      string `json:"model"`      // model name
	Dimensions int    `json:"dimensions"` // embedding dimensions
	APIKey     string `json:"apiKey"`     // API key (for OpenAI) // #nosec G117
	APIURL     string `json:"apiUrl"`     // API URL (for Ollama)
	IsDefault  bool   `json:"isDefault"`  // is this the default config
	CreatedAt  int64  `json:"createdAt"`  // creation timestamp
	// Kind is what the model does: "" (or "embedding") embeds text, "rerank"
	// orders search candidates (RAG-011). One store and one default per
	// kind, so a reranking model is configured the way an embedding model is
	// and a stored default overrides the environment for both.
	Kind string `json:"kind,omitempty"`
	// TimeoutMs applies to rerank and describe, MaxCandidates to rerank only.
	TimeoutMs     int `json:"timeoutMs,omitempty"`
	MaxCandidates int `json:"maxCandidates,omitempty"`
}

const (
	// ConfigKindRerank marks a stored configuration of a reranking model.
	ConfigKindRerank = "rerank"
	// ConfigKindDescribe marks that of the model that gets medical images
	// (dicom_describe_model.go).
	ConfigKindDescribe = "describe"
)

// kindOf is a configuration's kind with the legacy empty value named.
func kindOf(c *EmbeddingConfig) string {
	if c.Kind == ConfigKindRerank || c.Kind == ConfigKindDescribe {
		return c.Kind
	}
	return ""
}

// public is the configuration as a response carries it. The key of a rerank or
// describe configuration is never returned (RAG-011): the panel shows whether
// one is set, and an update without a key keeps the stored one. Embedding
// configurations keep their documented behaviour.
func (c *EmbeddingConfig) public() *EmbeddingConfig {
	if kindOf(c) == "" {
		return c
	}
	out := *c
	out.APIKey = ""
	return &out
}

// validateModelConfig checks the fields a configuration of its kind needs.
func validateModelConfig(c *EmbeddingConfig) error {
	switch c.Kind {
	case "", "embedding":
		c.Kind = ""
	case ConfigKindRerank, ConfigKindDescribe:
		if c.Provider != rerank.ProviderHTTP {
			return fmt.Errorf("a %s provider must be 'http'", c.Kind)
		}
		if c.APIURL == "" {
			return fmt.Errorf("a %s configuration needs apiUrl", c.Kind)
		}
		return nil
	default:
		return errors.New("kind must be 'embedding', 'rerank' or 'describe'")
	}
	if !validEmbeddingProviders[c.Provider] {
		return errors.New(invalidEmbeddingProvider)
	}
	if c.Dimensions <= 0 {
		return errors.New("dimensions must be positive")
	}
	return nil
}

// validEmbeddingProviders are the providers a stored configuration may name.
// "lexical" (SRCH-014) needs no key or URL, and is never chosen unless named.
var validEmbeddingProviders = map[string]bool{
	"openai":                  true,
	"ollama":                  true,
	"cohere":                  true,
	"voyage":                  true,
	embedding.ProviderLexical: true,
}

// invalidEmbeddingProvider is the answer to a configuration naming any other.
const invalidEmbeddingProvider = "provider must be 'openai', 'ollama', 'cohere', 'voyage' or 'lexical'"

// SaveEmbeddingConfig saves an embedding configuration to the database.
//
// SEC-013: apiUrl is validated here rather than in each handler, because every
// write goes through this function and a rule enforced in two of three places
// is not a rule. Loopback passes without opt-in — a local Ollama is the reason
// these providers bypass the SSRF guard at all — while any other private or
// reserved address needs MDDB_OUTBOUND_ALLOW_PRIVATE or the host allowlist.
func (s *Server) SaveEmbeddingConfig(config *EmbeddingConfig) error {
	// The validated form replaces the stored one, so nothing downstream can
	// reach for the string that was never checked.
	safeURL, err := httpclient.ValidateServiceURL(config.APIURL)
	if err != nil {
		return err
	}
	config.APIURL = safeURL

	var bo binlog.BinlogOps
	err = s.DBUpdate(bo.InTx(s.Binlog, func(tx *bolt.Tx) error {
		bucket := tx.Bucket([]byte("embedding_configs"))
		if bucket == nil {
			return fmt.Errorf("embedding_configs bucket not found")
		}

		// If this is being set as default, unset all other defaults
		if config.IsDefault {
			cursor := bucket.Cursor()
			for k, v := cursor.First(); k != nil; k, v = cursor.Next() {
				var existing EmbeddingConfig
				if err := json.Unmarshal(v, &existing); err != nil {
					continue
				}
				if existing.IsDefault && existing.ID != config.ID && kindOf(&existing) == kindOf(config) {
					existing.IsDefault = false
					data, _ := json.Marshal(existing) // #nosec G117
					_ = bucket.Put([]byte(existing.ID), data)
					bo.Put("embedding_configs", []byte(existing.ID), data)
				}
			}
		}

		data, err := json.Marshal(config) // #nosec G117
		if err != nil {
			return err
		}

		bo.Put("embedding_configs", []byte(config.ID), data)
		return bucket.Put([]byte(config.ID), data)
	}))
	err = bo.Settle(s.Binlog, err)
	return err
}

// GetEmbeddingConfig retrieves an embedding configuration by ID
func (s *Server) GetEmbeddingConfig(id string) (*EmbeddingConfig, error) {
	var config EmbeddingConfig
	err := s.DBView(func(tx *bolt.Tx) error {
		bucket := tx.Bucket([]byte("embedding_configs"))
		if bucket == nil {
			return fmt.Errorf("embedding_configs bucket not found")
		}

		data := bucket.Get([]byte(id))
		if data == nil {
			return fmt.Errorf("config not found")
		}

		return json.Unmarshal(data, &config)
	})

	return &config, err
}

// ListEmbeddingConfigs returns all embedding configurations
func (s *Server) ListEmbeddingConfigs() ([]*EmbeddingConfig, error) {
	var configs []*EmbeddingConfig

	err := s.DBView(func(tx *bolt.Tx) error {
		bucket := tx.Bucket([]byte("embedding_configs"))
		if bucket == nil {
			return fmt.Errorf("embedding_configs bucket not found")
		}

		return bucket.ForEach(func(k, v []byte) error {
			var config EmbeddingConfig
			if err := json.Unmarshal(v, &config); err != nil {
				return err
			}
			configs = append(configs, &config)
			return nil
		})
	})

	return configs, err
}

// GetDefaultEmbeddingConfig returns the default embedding configuration
func (s *Server) GetDefaultEmbeddingConfig() (*EmbeddingConfig, error) {
	return s.defaultModelConfig("")
}

// defaultModelConfig returns the default configuration of a kind.
func (s *Server) defaultModelConfig(kind string) (*EmbeddingConfig, error) {
	configs, err := s.ListEmbeddingConfigs()
	if err != nil {
		return nil, err
	}

	for _, config := range configs {
		if config.IsDefault && kindOf(config) == kind {
			return config, nil
		}
	}

	return nil, fmt.Errorf("no default %s config found", cmp.Or(kind, "embedding"))
}

// DeleteEmbeddingConfig deletes an embedding configuration
func (s *Server) DeleteEmbeddingConfig(id string) error {
	key := []byte(id)
	return binlog.Logged(s.DBUpdate, s.Binlog, func(tx *bolt.Tx, bo *binlog.BinlogOps) error {
		bucket := tx.Bucket([]byte("embedding_configs"))
		if bucket == nil {
			return fmt.Errorf("embedding_configs bucket not found")
		}
		bo.Delete("embedding_configs", key)
		return bucket.Delete(key)
	})
}

// HTTP Handlers

func (s *Server) handleEmbeddingConfigs(w http.ResponseWriter, r *http.Request) {
	// Check admin permission
	if s.AuthManager != nil {
		if err := s.AuthManager.CheckPermission(r.Context(), "*", PermAdmin); err != nil {
			http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
			return
		}
	}

	switch r.Method {
	case http.MethodGet:
		s.handleListEmbeddingConfigs(w, r)
	case http.MethodPost:
		s.handleCreateEmbeddingConfig(w, r)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleEmbeddingConfigDetail(w http.ResponseWriter, r *http.Request) {
	// Check admin permission
	if s.AuthManager != nil {
		if err := s.AuthManager.CheckPermission(r.Context(), "*", PermAdmin); err != nil {
			http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
			return
		}
	}

	// Extract ID from path: /v1/embedding-configs/{id}
	parts := strings.Split(r.URL.Path, "/")
	if len(parts) < 4 {
		http.Error(w, "invalid path", http.StatusBadRequest)
		return
	}
	id := parts[3]

	switch r.Method {
	case http.MethodGet:
		s.handleGetEmbeddingConfig(w, r, id)
	case http.MethodPut:
		s.handleUpdateEmbeddingConfig(w, r, id)
	case http.MethodDelete:
		s.handleDeleteEmbeddingConfig(w, r, id)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) handleListEmbeddingConfigs(w http.ResponseWriter, r *http.Request) {
	if s.Metrics != nil {
		s.Metrics.IncOp("embedding_config_list", "")
	}

	configs, err := s.ListEmbeddingConfigs()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// ?kind=rerank lists the reranking models (RAG-011), ?kind=describe the
	// describing ones; without it the list is the embedding models it always
	// was.
	kind := r.URL.Query().Get("kind")
	if kind == "embedding" {
		kind = ""
	}
	out := make([]*EmbeddingConfig, 0, len(configs))
	for _, c := range configs {
		if kindOf(c) == kind {
			out = append(out, c.public())
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"configs": out,
	}) // nolint:errcheck // HTTP response already committed
}

func (s *Server) handleCreateEmbeddingConfig(w http.ResponseWriter, r *http.Request) {
	if s.Mode == ModeRead {
		http.Error(w, `{"error":"read-only mode"}`, http.StatusForbidden)
		return
	}

	if s.Metrics != nil {
		s.Metrics.IncOp("embedding_config_create", "")
	}

	var config EmbeddingConfig
	if err := json.NewDecoder(r.Body).Decode(&config); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	// Validate required fields
	if config.ID == "" || config.Name == "" || config.Provider == "" || config.Model == "" {
		http.Error(w, "missing required fields", http.StatusBadRequest)
		return
	}

	if err := validateModelConfig(&config); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	config.CreatedAt = time.Now().Unix()

	if err := s.SaveEmbeddingConfig(&config); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(config.public()) // #nosec G117 -- API key is intentionally returned to authenticated admin
}

func (s *Server) handleGetEmbeddingConfig(w http.ResponseWriter, r *http.Request, id string) {
	if s.Metrics != nil {
		s.Metrics.IncOp("embedding_config_get", id)
	}

	config, err := s.GetEmbeddingConfig(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(config.public()) // #nosec G117 -- API key is intentionally returned to authenticated admin
}

func (s *Server) handleUpdateEmbeddingConfig(w http.ResponseWriter, r *http.Request, id string) {
	if s.Mode == ModeRead {
		http.Error(w, `{"error":"read-only mode"}`, http.StatusForbidden)
		return
	}

	if s.Metrics != nil {
		s.Metrics.IncOp("embedding_config_update", id)
	}

	var config EmbeddingConfig
	if err := json.NewDecoder(r.Body).Decode(&config); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	config.ID = id // Ensure ID matches path

	if err := validateModelConfig(&config); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	s.keepStoredKey(&config)

	if err := s.SaveEmbeddingConfig(&config); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(config.public()) // #nosec G117 -- API key is intentionally returned to authenticated admin
}

func (s *Server) handleDeleteEmbeddingConfig(w http.ResponseWriter, r *http.Request, id string) {
	if s.Mode == ModeRead {
		http.Error(w, `{"error":"read-only mode"}`, http.StatusForbidden)
		return
	}

	if s.Metrics != nil {
		s.Metrics.IncOp("embedding_config_delete", id)
	}

	// Check if it's the default config
	config, err := s.GetEmbeddingConfig(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	if config.IsDefault {
		http.Error(w, "cannot delete default config", http.StatusBadRequest)
		return
	}

	if err := s.DeleteEmbeddingConfig(id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleSetDefaultEmbeddingConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	if s.Mode == ModeRead {
		http.Error(w, `{"error":"read-only mode"}`, http.StatusForbidden)
		return
	}

	// Check admin permission
	if s.AuthManager != nil {
		if err := s.AuthManager.CheckPermission(r.Context(), "*", PermAdmin); err != nil {
			http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
			return
		}
	}

	if s.Metrics != nil {
		s.Metrics.IncOp("embedding_config_set_default", "")
	}

	var req struct {
		ID string `json:"id"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	config, err := s.GetEmbeddingConfig(req.ID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	config.IsDefault = true
	if err := s.SaveEmbeddingConfig(config); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	// Reinitialize the model of this kind with the new default config
	switch kindOf(config) {
	case ConfigKindRerank:
		s.InitializeRerankFromConfig(config)
	case ConfigKindDescribe: // read for every request
	default:
		s.InitializeEmbeddingFromConfig(config)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"message": "default config updated",
	}) // nolint:errcheck // HTTP response already committed
}

// InitializeEmbeddingFromConfig initializes the embedding system from a config
func (s *Server) InitializeEmbeddingFromConfig(config *EmbeddingConfig) {
	if config == nil {
		return
	}

	var emb embedding.Provider
	switch config.Provider {
	case "openai":
		emb = embedding.NewOpenAIProvider(config.APIKey, "https://api.openai.com/v1", config.Model, config.Dimensions)
	case "ollama":
		emb = embedding.NewOllamaProvider(config.APIURL, config.Model, config.Dimensions)
	case "cohere":
		emb = embedding.NewCohereProvider(config.APIKey, config.APIURL, config.Model, config.Dimensions)
	case "voyage":
		emb = embedding.NewVoyageProvider(config.APIKey, config.APIURL, config.Model, config.Dimensions)
	case embedding.ProviderLexical:
		emb = embedding.NewLexicalProvider(config.Dimensions)
	default:
		return
	}

	s.Embedding = emb

	// Restart embedding worker with new config
	if s.EmbeddingWorker != nil {
		s.EmbeddingWorker.Stop()
	}
	if emb != nil {
		s.startEmbeddingWorker(emb)
	}
}
