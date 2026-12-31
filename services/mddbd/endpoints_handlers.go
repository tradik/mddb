package main

import (
	"net/http"

	json "mddb/internal/jsonx"
)

// restoreFromBackupDescription describes the restore call, the same on
// every surface that lists it.
const restoreFromBackupDescription = "Restore from backup"

// runAutomationDescription describes running a cron rule now (#377) in
// every catalogue it appears in.
const runAutomationDescription = "Run a sync or backup rule now"

// Methods of an endpoint that answers several, as the catalogue lists them.
const (
	methodsGetPost       = "GET/POST"
	methodsGetPostDelete = "GET/POST/DELETE"
)

// ---- Request/Response types ----

// EndpointsResponse contains all available HTTP, gRPC, and MCP endpoints.
type EndpointsResponse struct {
	HTTP []HTTPEndpoint `json:"http"`
	GRPC []GRPCMethod   `json:"grpc"`
	MCP  []MCPTool      `json:"mcp"`
}

// HTTPEndpoint describes a single HTTP endpoint with its method and path.
type HTTPEndpoint struct {
	Method       string `json:"method"`
	Path         string `json:"path"`
	Description  string `json:"description"`
	RequiresAuth bool   `json:"requiresAuth"`
}

// GRPCMethod describes a single gRPC method.
type GRPCMethod struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// MCPToolAnnotations holds MCP spec tool annotation hints (2025-11-25).
type MCPToolAnnotations struct {
	Title           string `json:"title,omitempty"`
	ReadOnlyHint    *bool  `json:"readOnlyHint,omitempty"`
	DestructiveHint *bool  `json:"destructiveHint,omitempty"`
	IdempotentHint  *bool  `json:"idempotentHint,omitempty"`
	OpenWorldHint   *bool  `json:"openWorldHint,omitempty"`
}

// MCPTool describes a single MCP tool with its input and output schemas.
type MCPTool struct {
	Name         string                 `json:"name"`
	Description  string                 `json:"description"`
	InputSchema  map[string]interface{} `json:"inputSchema,omitempty"`
	OutputSchema map[string]interface{} `json:"outputSchema,omitempty"`
	Annotations  *MCPToolAnnotations    `json:"annotations,omitempty"`
}

// ---- Handlers ----

// handleEndpoints returns a list of all available endpoints
func (s *Server) handleEndpoints(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	authEnabled := env("MDDB_AUTH_ENABLED", "false") == "true"

	// HTTP Endpoints
	httpEndpoints := s.httpEndpointCatalogue(authEnabled)

	// Add GraphQL endpoint if enabled
	graphqlEnabled := env("MDDB_GRAPHQL_ENABLED", "true") != "false"
	if graphqlEnabled {
		httpEndpoints = append(httpEndpoints,
			HTTPEndpoint{Method: "POST", Path: "/graphql", Description: "GraphQL API endpoint", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "GET", Path: "/playground", Description: "GraphQL Playground", RequiresAuth: false},
		)
	}

	// Add auth endpoints if auth is enabled
	if authEnabled {
		authEndpoints := []HTTPEndpoint{
			{Method: "POST", Path: "/v1/auth/login", Description: "Login with username/password", RequiresAuth: false},
			{Method: "POST", Path: "/v1/auth/register", Description: "Register new user", RequiresAuth: true},
			{Method: "POST", Path: "/v1/auth/api-key", Description: "Create/manage API keys", RequiresAuth: true},
			{Method: "GET", Path: "/v1/auth/api-keys", Description: "List API keys", RequiresAuth: true},
			{Method: "DELETE", Path: "/v1/auth/api-keys/{keyHash}", Description: "Delete API key", RequiresAuth: true},
			{Method: "POST", Path: "/v1/auth/me", Description: "Get current user info", RequiresAuth: true},
			{Method: "GET", Path: "/v1/auth/permissions", Description: "Get user permissions", RequiresAuth: true},
			{Method: "POST", Path: "/v1/auth/permissions", Description: "Set user permission", RequiresAuth: true},
			{Method: "DELETE", Path: "/v1/auth/permissions", Description: "Delete user permission", RequiresAuth: true},
			{Method: "GET", Path: "/v1/auth/users", Description: "List all users", RequiresAuth: true},
			{Method: "DELETE", Path: "/v1/auth/users/{username}", Description: "Delete user", RequiresAuth: true},
			{Method: "GET", Path: "/v1/auth/groups", Description: "List all groups", RequiresAuth: true},
			{Method: "POST", Path: "/v1/auth/groups", Description: "Create group", RequiresAuth: true},
			{Method: "GET", Path: "/v1/auth/groups/{name}", Description: "Get group details", RequiresAuth: true},
			{Method: "PUT", Path: "/v1/auth/groups/{name}", Description: "Update group", RequiresAuth: true},
			{Method: "DELETE", Path: "/v1/auth/groups/{name}", Description: "Delete group", RequiresAuth: true},
			{Method: "GET", Path: "/v1/auth/group-permissions", Description: "Get group permissions", RequiresAuth: true},
			{Method: "POST", Path: "/v1/auth/group-permissions", Description: "Set group permission", RequiresAuth: true},
			{Method: "DELETE", Path: "/v1/auth/group-permissions", Description: "Delete group permission", RequiresAuth: true},
		}
		httpEndpoints = append(httpEndpoints, authEndpoints...)
	}

	// gRPC Methods
	grpcMethods := []GRPCMethod{
		// Document Management
		{Name: "Add", Description: "Add/update document"},
		{Name: "AddBatch", Description: "Batch add documents"},
		{Name: "Ingest", Description: "Bulk ingest with URL key derivation, dedup, and auto-metadata"},
		{Name: "UpdateDocument", Description: "Partial document update (meta/content/ttl)"},
		{Name: "UpdateBatch", Description: "Batch update documents"},
		{Name: "DeleteDocument", Description: "Delete a single document"},
		{Name: "DeleteBatch", Description: "Batch delete documents"},
		{Name: "DeleteCollection", Description: "Delete entire collection"},
		{Name: "Get", Description: "Get document by key"},
		{Name: "GetDocumentMeta", Description: "Get document metadata without content"},
		{Name: "Search", Description: "Search documents with filters"},
		{Name: "ImportURL", Description: "Import markdown from URL"},
		{Name: "SetTTL", Description: "Set document time-to-live"},
		// Full-Text Search
		{Name: "FTS", Description: "Full-text search (tfidf, bm25, bm25f, pmisparse)"},
		// Vector / Semantic
		{Name: "VectorSearch", Description: "Semantic search using embeddings"},
		{Name: "VectorReindex", Description: "Re-embed collection documents"},
		{Name: "VectorStats", Description: "Vector/embedding statistics"},
		// Hybrid & Cross
		{Name: "HybridSearch", Description: "Hybrid sparse+dense search (FTS + vector)"},
		{Name: "CrossSearch", Description: "Cross-collection vector search"},
		// Analysis
		{Name: "Classify", Description: "Zero-shot document classification"},
		{Name: "FindDuplicates", Description: "Find duplicate and similar documents"},
		{Name: "GetChecksum", Description: "Collection CRC32 checksum"},
		{Name: "GetMetaKeys", Description: "List metadata keys and values"},
		// Revisions
		{Name: "ListRevisions", Description: "List document revision history"},
		{Name: "RestoreRevision", Description: "Restore document to a previous revision"},
		{Name: "Truncate", Description: "Truncate revision history"},
		// Export & Backup
		{Name: "Export", Description: "Export collection (streaming)"},
		{Name: "Backup", Description: "Create database backup"},
		{Name: "Restore", Description: restoreFromBackupDescription},
		// FTS Config
		{Name: "ListSynonyms", Description: "List FTS synonyms"},
		{Name: "AddSynonym", Description: "Add/update synonym group"},
		{Name: "DeleteSynonym", Description: "Delete synonym group"},
		{Name: "ListStopwords", Description: "List FTS stop words"},
		{Name: "AddStopwords", Description: "Add custom stop words"},
		{Name: "DeleteStopwords", Description: "Remove custom stop words"},
		// Schemas
		{Name: "SetSchema", Description: "Set JSON schema"},
		{Name: "GetSchema", Description: "Get collection schema"},
		{Name: "DeleteSchema", Description: "Delete schema"},
		{Name: "ListSchemas", Description: "List all schemas"},
		{Name: "ValidateDocument", Description: "Validate document metadata"},
		// Webhooks
		{Name: "RegisterWebhook", Description: "Register webhook"},
		{Name: "ListWebhooks", Description: "List webhooks"},
		{Name: "DeleteWebhook", Description: "Delete webhook"},
		// Automation
		{Name: "ListAutomation", Description: "List automation rules"},
		{Name: "CreateAutomation", Description: "Create automation rule"},
		{Name: "GetAutomation", Description: "Get automation rule by ID"},
		{Name: "UpdateAutomation", Description: "Update automation rule"},
		{Name: "DeleteAutomation", Description: "Delete automation rule"},
		{Name: "TestAutomation", Description: "Test trigger (dry run)"},
		{Name: "GetAutomationLogs", Description: "List automation execution logs"},
		{Name: "RunAutomation", Description: runAutomationDescription},
		// Collection Config
		{Name: "GetCollectionConfig", Description: "Get collection configuration"},
		{Name: "SetCollectionConfig", Description: "Set collection configuration"},
		{Name: "ListCollectionConfigs", Description: "List all collection configurations"},
		// System
		{Name: "Stats", Description: "Database statistics"},
	}

	// MCP Tools
	mcpTools := []MCPTool{
		{Name: "add_document", Description: "Add/update document"},
		{Name: "search_documents", Description: "Search with filters and sorting"},
		{Name: "delete_document", Description: "Delete document"},
		{Name: "get_stats", Description: "Get server statistics"},
		{Name: "add_documents_batch", Description: "Batch add documents"},
		{Name: "delete_documents_batch", Description: "Batch delete documents"},
		{Name: "export_documents", Description: "Export collection"},
		{Name: "create_backup", Description: "Create database backup"},
		{Name: "restore_backup", Description: restoreFromBackupDescription},
		{Name: "semantic_search", Description: "Semantic/vector search"},
		{Name: "hybrid_search", Description: "Hybrid sparse+dense search (FTS + vector)"},
		{Name: "vector_reindex", Description: "Re-embed collection"},
		{Name: "vector_stats", Description: "Vector statistics"},
		{Name: "import_url", Description: "Import from URL"},
		{Name: "set_ttl", Description: "Set document TTL"},
		{Name: "full_text_search", Description: "Full-text search (with in-graph filtering, multi-language stemming)"},
		{Name: "fts_reindex", Description: "Reindex FTS for a collection"},
		{Name: "fts_languages", Description: "List supported FTS languages"},
		{Name: "register_webhook", Description: "Register webhook"},
		{Name: "list_webhooks", Description: "List webhooks"},
		{Name: "delete_webhook", Description: "Delete webhook"},
		{Name: "set_schema", Description: "Set JSON schema"},
		{Name: "get_schema", Description: "Get schema"},
		{Name: "delete_schema", Description: "Delete schema"},
		{Name: "list_schemas", Description: "List schemas"},
		{Name: "validate_document", Description: "Validate metadata"},
		{Name: "update_document", Description: "Partial document update"},
		{Name: "get_document_meta", Description: "Get document metadata"},
		{Name: "classify_document", Description: "Zero-shot classification"},
		{Name: "delete_collection", Description: "Delete entire collection"},
		{Name: "truncate_revisions", Description: "Truncate revision history"},
		{Name: "list_synonyms", Description: "List FTS synonyms"},
		{Name: "add_synonym", Description: "Add/update synonym group"},
		{Name: "delete_synonym", Description: "Delete synonym group"},
		{Name: "list_stopwords", Description: "List FTS stop words"},
		{Name: "add_stopwords", Description: "Add custom stop words"},
		{Name: "delete_stopwords", Description: "Remove custom stop words"},
		{Name: "get_meta_keys", Description: "List metadata keys and values"},
		{Name: "get_checksum", Description: "Collection CRC32 checksum"},
		{Name: "list_automation", Description: "List automation rules"},
		{Name: "create_automation", Description: "Create automation rule"},
		{Name: "get_automation", Description: "Get automation rule by ID"},
		{Name: "update_automation", Description: "Update automation rule"},
		{Name: "delete_automation", Description: "Delete automation rule"},
		{Name: "test_automation", Description: "Test trigger (dry run)"},
		{Name: "get_automation_logs", Description: "List automation execution logs"},
		{Name: "run_automation", Description: runAutomationDescription},
		{Name: "list_revisions", Description: "List document revision history"},
		{Name: "restore_revision", Description: "Restore document to a previous revision"},
		{Name: "get_collection_config", Description: "Get collection configuration"},
		{Name: "set_collection_config", Description: "Set collection configuration"},
		{Name: "list_collection_configs", Description: "List all collection configurations"},
		{Name: "cross_search", Description: "Cross-collection vector search"},
		{Name: "find_duplicates", Description: "Find duplicate and similar documents"},
		{Name: "aggregate", Description: "Aggregate metadata facets and date histograms for a collection"},
		{Name: "ingest_documents", Description: "Bulk ingest with URL key derivation, dedup, and auto-metadata"},
		{Name: "sync_refresh", Description: syncRefreshDescription},
		{Name: "upload_file", Description: "Upload file (PDF, DOCX, HTML, TXT, MD, ODT, RTF, YAML, TEX, LOG) with auto-conversion"},
	}

	if s.featureEnabled(FeatureDicom) {
		for _, tool := range append(append(mcpDicomTools(), mcpDicomReviewTool(), mcpDicomReportTool(), mcpDicomSegmentTool(), mcpDicomOrgansTool()), append(append(mcpDicomAnalysisTools(), mcpDicomSegmenterTools()...), mcpDicomHistoryTools()...)...) {
			if _, shown := s.withoutSegmenter(tool.Name, tool); shown {
				mcpTools = append(mcpTools, MCPTool{Name: tool.Name, Description: tool.Description})
			}
		}
	}

	response := EndpointsResponse{
		HTTP: httpEndpoints,
		GRPC: grpcMethods,
		MCP:  mcpTools,
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(response); err != nil {
		http.Error(w, `{"error":"failed to encode response"}`, http.StatusInternalServerError)
	}
}

// httpEndpointCatalogue is MDDB's own statement of what it serves.
//
// Extracted from handleEndpoints so a test can hold it against the routes
// actually registered (TEST-002). A server advertising an endpoint it does not
// serve sends every caller to a 404 with no explanation; the two lists must
// agree, and now something checks that they do.
func (s *Server) httpEndpointCatalogue(authEnabled bool) []HTTPEndpoint {
	endpoints := []HTTPEndpoint{
		{Method: methodsGetPost, Path: "/v1/health", Description: "Server health check", RequiresAuth: false},
		{Method: "GET", Path: "/v1/stats", Description: "Database statistics", RequiresAuth: authEnabled},
		{Method: "GET", Path: "/metrics", Description: "Prometheus metrics", RequiresAuth: false},

		// Core document operations
		{Method: "POST", Path: "/v1/add", Description: "Add/update document", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/add-batch", Description: "Batch add/update documents", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/ingest", Description: "Bulk ingest with URL key derivation, frontmatter extraction, dedup, and auto-metadata", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/get", Description: "Get document by key", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/search", Description: "Search documents with filters", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/delete", Description: "Delete document", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/delete-batch", Description: "Batch delete documents", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/delete-collection", Description: "Delete entire collection", RequiresAuth: authEnabled},

		// Export & backup
		{Method: "POST", Path: "/v1/export", Description: "Export collection (NDJSON/ZIP)", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/backup", Description: "Create database backup", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/restore", Description: restoreFromBackupDescription, RequiresAuth: authEnabled},
		{Method: "GET", Path: "/v1/backups", Description: "List the backup files in the backup directory", RequiresAuth: authEnabled},
		{Method: "GET", Path: "/v1/backups/{name}/download", Description: "Download one backup file", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/truncate", Description: "Truncate revision history", RequiresAuth: authEnabled},
		{Method: "GET", Path: "/v1/admin/diagnose", Description: "Diagnose bundle without user data (tar.gz, admin)", RequiresAuth: authEnabled},

		// Corpus packs (AGT-005)
		{Method: "GET", Path: "/v1/corpus", Description: "List installed corpus packs", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/corpus/build", Description: "Build a corpus pack of one or several collections (tar.zst stream)", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/corpus/install", Description: "Install an uploaded corpus pack: its collections, read-only", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/corpus/inspect", Description: "Read an uploaded corpus pack's manifest without installing it", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/corpus/remove", Description: "Remove an installed corpus pack", RequiresAuth: authEnabled},

		// Model training (admin, module off by default)
		{Method: "GET", Path: "/v1/training/profiles", Description: "Trainer profiles the operator configured", RequiresAuth: authEnabled},
		{Method: methodsGetPost, Path: "/v1/training/datasets", Description: "List training datasets / build one from collections", RequiresAuth: authEnabled},
		{Method: "GET/DELETE", Path: "/v1/training/datasets/{id}", Description: "Dataset status and summary / delete it; /download?part=train|validation", RequiresAuth: authEnabled},
		{Method: methodsGetPost, Path: "/v1/training/jobs", Description: "List training runs / start one with a profile", RequiresAuth: authEnabled},
		{Method: methodsGetPostDelete, Path: "/v1/training/jobs/{id}", Description: "Run status and log / cancel, evaluate, download, delete", RequiresAuth: authEnabled},

		// Vector search
		{Method: "POST", Path: "/v1/vector-search", Description: "Semantic search using embeddings", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/vector-reindex", Description: "Re-embed collection documents", RequiresAuth: authEnabled},
		{Method: "GET", Path: "/v1/vector-stats", Description: "Vector/embedding statistics", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/vector-compact", Description: "Rebuild a collection's HNSW graph without its tombstones", RequiresAuth: authEnabled},

		// Geo search
		{Method: "POST", Path: "/v1/geo-search", Description: "Radius search (R-tree or geohash)", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/geo-within", Description: "Bounding-box search", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/geo-reindex", Description: "Force-rebuild geo indexes from BoltDB", RequiresAuth: authEnabled},
		{Method: "GET", Path: "/v1/geo-stats", Description: "Geo index statistics", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/geo-encode", Description: "Encode (lat, lng) → geohash", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/geo-decode", Description: "Decode geohash → (lat, lng) + bbox", RequiresAuth: authEnabled},

		// Search features
		{Method: "POST", Path: "/v1/upload", Description: "Upload files (md/txt/html/pdf/docx/odt/rtf/yaml/tex/log) with auto-conversion to markdown", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/import-url", Description: "Import markdown from URL", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/set-ttl", Description: "Set document time-to-live", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/fts", Description: "Full-text search (with in-graph metadata filtering)", RequiresAuth: authEnabled},
		{Method: methodsGetPost, Path: "/v1/code-graph", Description: "Code connection graph: which documents define, use or import a symbol", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/hybrid-search", Description: "Hybrid sparse+dense search (FTS + vector)", RequiresAuth: authEnabled},
		{Method: methodsGetPostDelete, Path: "/v1/synonyms", Description: "Manage FTS synonyms", RequiresAuth: authEnabled},
		{Method: methodsGetPostDelete, Path: "/v1/stopwords", Description: "Manage FTS stop words", RequiresAuth: authEnabled},

		// Metadata & checksum
		{Method: "GET", Path: "/v1/meta-keys", Description: "List unique metadata keys and values", RequiresAuth: authEnabled},
		{Method: "GET", Path: "/v1/checksum", Description: "Collection CRC32 checksum", RequiresAuth: authEnabled},

		// Partial update & doc-meta
		{Method: "PATCH", Path: "/v1/update", Description: "Partial document update (meta/content/ttl)", RequiresAuth: authEnabled},
		{Method: "GET", Path: "/v1/doc-meta", Description: "Get document metadata without content", RequiresAuth: authEnabled},

		// Zero-shot classification
		{Method: "POST", Path: "/v1/classify", Description: "Zero-shot document classification using embeddings", RequiresAuth: authEnabled},

		// Revisions
		{Method: "POST", Path: "/v1/revisions", Description: "List document revision history", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/revisions/restore", Description: "Restore document to a previous revision", RequiresAuth: authEnabled},

		// Webhooks
		{Method: "POST", Path: "/v1/webhooks", Description: "List/register webhooks", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/webhooks/delete", Description: "Delete webhook", RequiresAuth: authEnabled},

		// Automation (triggers, crons, webhook targets)

		// Schema validation
		{Method: "POST", Path: "/v1/schema/set", Description: "Set JSON schema for collection", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/schema/get", Description: "Get collection schema", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/schema/delete", Description: "Delete schema", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/schema/list", Description: "List all schemas", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/validate", Description: "Validate document metadata", RequiresAuth: authEnabled},

		// Collection config
		{Method: "GET", Path: "/v1/collection-config", Description: "Get collection configuration", RequiresAuth: authEnabled},
		{Method: "PUT", Path: "/v1/collection-config", Description: "Set collection configuration", RequiresAuth: authEnabled},
		{Method: "DELETE", Path: "/v1/collection-config", Description: "Delete collection configuration", RequiresAuth: authEnabled},
		{Method: "GET", Path: "/v1/collection-configs", Description: "List all collection configurations", RequiresAuth: authEnabled},

		// Cross-collection search
		{Method: "POST", Path: "/v1/cross-search", Description: "Cross-collection vector search", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/web-search", Description: "Search readable collections in the Open WebUI external web search shape (module webSearch)", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/rerank", Description: "Score texts with the reranking model (module rerankApi)", RequiresAuth: authEnabled},
		{Method: "PUT", Path: "/v1/extract/process", Description: "Convert a file to Markdown without storing it (module extractApi)", RequiresAuth: authEnabled},

		// Duplicate detection
		{Method: "POST", Path: "/v1/find-duplicates", Description: "Find duplicate and similar documents in a collection", RequiresAuth: authEnabled},

		// Aggregations
		{Method: "POST", Path: "/v1/aggregate", Description: "Aggregate metadata facets and date histograms", RequiresAuth: authEnabled},

		// Embedding configuration
		{Method: "GET", Path: "/v1/embedding-configs", Description: "List embedding configurations", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/embedding-configs", Description: "Create embedding configuration", RequiresAuth: authEnabled},
		{Method: "GET", Path: "/v1/embedding-configs/{id}", Description: "Get embedding configuration", RequiresAuth: authEnabled},
		{Method: "PUT", Path: "/v1/embedding-configs/{id}", Description: "Update embedding configuration", RequiresAuth: authEnabled},
		{Method: "DELETE", Path: "/v1/embedding-configs/{id}", Description: "Delete embedding configuration", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/embedding-configs/set-default", Description: "Set default embedding config", RequiresAuth: authEnabled},

		// Replication
		{Method: "GET", Path: "/v1/replication/status", Description: "Replication/cluster status", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/replication/promote", Description: "Make this cluster node the leader (admin)", RequiresAuth: authEnabled},
		{Method: "POST", Path: "/v1/replication/demote", Description: "Step this cluster leader down (admin)", RequiresAuth: authEnabled},

		// System info
		{Method: "GET", Path: "/v1/system/info", Description: "System information", RequiresAuth: authEnabled},
		{Method: "GET", Path: "/v1/config", Description: "Server configuration", RequiresAuth: authEnabled},
		{Method: "GET", Path: "/v1/mcp/config", Description: "MCP YAML configuration", RequiresAuth: authEnabled},
		{Method: "GET", Path: "/v1/endpoints", Description: "List all endpoints", RequiresAuth: false},
	}

	// Subsystems that can be switched off. Listing an endpoint this server
	// does not serve sends every caller reading /v1/endpoints to a 404 with
	// no explanation, and omitting one it does serve hides a capability
	// (TEST-002).
	if s != nil && s.AutomationManager != nil {
		endpoints = append(endpoints,
			HTTPEndpoint{Method: methodsGetPost, Path: "/v1/automation", Description: "List/create automation rules", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "GET/PUT/DELETE", Path: "/v1/automation/{id}", Description: "Get/update/delete automation rule", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/automation/{id}/test", Description: "Test trigger (dry run)", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/automation/{id}/run", Description: runAutomationDescription, RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: syncRefreshPath, Description: syncRefreshDescription, RequiresAuth: authEnabled},
		)
		if s.AutomationLogStore != nil {
			endpoints = append(endpoints,
				HTTPEndpoint{Method: "GET", Path: "/v1/automation-logs", Description: "Get automation execution logs", RequiresAuth: authEnabled},
			)
		}
	}

	if s != nil && s.TemporalManager != nil {
		endpoints = append(endpoints,
			HTTPEndpoint{Method: "POST", Path: "/v1/temporal/query", Description: "Query documents by access history", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "GET", Path: "/v1/temporal/hot", Description: "Hot-documents leaderboard", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "GET", Path: "/v1/temporal/histogram", Description: "Access histogram over time", RequiresAuth: authEnabled},
		)
	}

	if s != nil && s.SpellManager != nil {
		endpoints = append(endpoints,
			HTTPEndpoint{Method: methodsGetPost, Path: "/v1/spell-suggest", Description: "Spelling suggestions for a query", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/spell-cleanup", Description: "Rebuild the spelling dictionary", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: methodsGetPost, Path: "/v1/spell-dictionary", Description: "Inspect or extend the spelling dictionary", RequiresAuth: authEnabled},
		)
	}

	if s != nil && s.featureEnabled(FeatureDicom) {
		endpoints = append(endpoints,
			HTTPEndpoint{Method: "GET", Path: "/v1/dicom/collections", Description: "Collections with imaging studies the caller may read", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "GET", Path: "/v1/dicom/timeline", Description: "One subject's CT and X-ray studies by date, with series and findings", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "GET", Path: "/v1/dicom/image", Description: "One slice of a series as a PNG image", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "GET", Path: "/v1/dicom/report", Description: "Everything stored and measured about a study, as JSON or text", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/spine", Description: "Measure the vertebral bodies and disc spaces of a CT series", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/spine/compare", Description: "Changes of the vertebral column between two series", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/aorta", Description: "Measure the aorta of a CT series along its centreline", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/aorta/compare", Description: "Changes of the aorta between two series", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/body", Description: "Measure the trunk, its fat and its muscles in a CT series", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/body/compare", Description: "Changes of fat, muscle and size between two series", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/wall", Description: "Follow the abdominal wall in a CT series and suggest places to look at", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/wall/compare", Description: "Changes of the abdominal wall between two series", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/bowel", Description: "Measure gas, content and calibre of the bowel in a CT series", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/bowel/compare", Description: "Changes of the bowel between two series", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/vessels", Description: "Follow and measure the blood vessels of the trunk in a CT series", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/vessels/compare", Description: "Changes of the blood vessels between two series", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/appendix", Description: "Look for the appendix in a CT series and measure it", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/appendix/compare", Description: "Changes of the appendix between two series", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/entheses", Description: "Look for calcium at the attachments of tendons to the pelvis and the thigh in a CT series", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/entheses/compare", Description: "Changes at the attachments of tendons between two series", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/review", Description: "What to look at inside a mask, and what changed between dates", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "GET", Path: "/v1/dicom/region", Description: "The surroundings of a mask as cubes, on those of another study", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/measure", Description: "Value statistics and volumes per value range of a series", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/compare", Description: "Measured differences between one subject's series across dates", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/segment", Description: "Grow a region from seed voxels and store it as a mask of the series", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/organs", Description: "Find every organ the server can find in a CT series and store the masks", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/mask", Description: "Store the masks of a label volume made elsewhere (multipart form)", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/mask/current", Description: "Choose which outline of an organ reports use", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "GET", Path: "/v1/dicom/segmenter", Description: "The connected segmentation model and its jobs", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/segmenter/run", Description: "Send a series or a study to the segmentation model and store its masks", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "GET", Path: "/v1/dicom/segmenter/job", Description: "State and results of a segmentation job", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/segmenter/cancel", Description: "Cancel a segmentation job", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/describe", Description: "Send slices of a series as images to the configured language model and store its description", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/explain", Description: "Have the results of a study explained for the patient by the configured language model, as a draft", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/explain/approve", Description: "Store the explanation a clinician approves", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "GET", Path: "/v1/dicom/explanations", Description: "Drafts and approved explanations of a study", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "GET", Path: "/v1/dicom/facts", Description: "Facts about a subject, such as height and weight, with their sources", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "GET", Path: "/v1/dicom/facts/needed", Description: "Facts that are missing, and the values of a report that need them", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/facts/set", Description: "Enter facts about a subject", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/facts/delete", Description: "Delete a fact with its earlier versions", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "GET", Path: "/v1/dicom/events", Description: "Clinical events entered about a subject", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/events/add", Description: "Enter a clinical event", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/events/update", Description: "Change a clinical event; the earlier version is kept", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/events/delete", Description: "Delete a clinical event with its earlier versions", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "GET", Path: "/v1/dicom/attachments", Description: "Download a file added to a clinical event", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/attachments/add", Description: "Add a file to a clinical event: PDF, PNG, JPEG or plain text", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/attachments/delete", Description: "Delete a file of a clinical event", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "GET", Path: "/v1/dicom/card", Description: "The patient card: facts, studies, events, results of other examinations and notes of one subject, sorted by what they are about", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "GET", Path: "/v1/dicom/history", Description: "One subject's studies, findings, decisions and clinical events in order of time", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "POST", Path: "/v1/dicom/hypotheses", Description: "Weigh the explanations for a followed focus from the inputs of a clinician", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "GET", Path: "/v1/dicom/hypotheses/stored", Description: "Stored comparisons of explanations about a subject", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "GET", Path: "/v1/dicom/hypotheses/scenarios", Description: "Scenarios with their inputs and published sources", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "GET", Path: "/v1/dicom/references", Description: "Published reference values with their studies", RequiresAuth: authEnabled},
			HTTPEndpoint{Method: "GET", Path: "/v1/dicom/surface", Description: "Surface around a value range of a series (binary glTF)", RequiresAuth: authEnabled},
		)
	}

	return endpoints
}
