package main

import (
	"log/slog"
)

// HTTP route registration (TEST-002).
//
// These 107 registrations lived inside a 1089-line main(), where nothing could
// reach them: the file sat at 0.7% coverage while carrying the entire public
// surface of the server. Extracted verbatim so a test can assert what a
// deployment actually exposes — that every documented endpoint is wired, that
// none is registered twice, and that the write-guarded ones really are.
//
// registerRoutes is deliberately not clever: it is a list, and a list is the
// right shape for something whose only job is to be complete and auditable.
func (s *Server) registerRoutes(m routeMux, authEnabled bool) {
	// SEC-019: every route below is registered behind the access gate.
	mux := s.gated(m)
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/v1/health", s.handleHealth)
	mux.HandleFunc("/v1/compliance-status", s.handleComplianceStatus)
	mux.HandleFunc("/v1/add", s.guardWrite(s.handleAdd))
	mux.HandleFunc("/v1/add-batch", s.guardWrite(s.handleAddBatch))
	mux.HandleFunc("/v1/bulk-ingest-job", s.guardWrite(s.handleBulkIngestSubmit))
	mux.HandleFunc("/v1/bulk-ingest-job/", s.handleBulkIngestStatus)
	mux.HandleFunc("/v1/bulk-ingest-jobs", s.handleBulkIngestList)
	mux.HandleFunc("/v1/ingest", s.guardWrite(s.handleIngest))
	mux.HandleFunc("/v1/get", s.handleGet)
	mux.HandleFunc("/v1/search", s.withSearchLimit(s.handleSearch)) // GO-053
	mux.HandleFunc("/v1/export", s.handleExport)
	mux.HandleFunc("/v1/backup", s.handleBackup)
	mux.HandleFunc("/v1/restore", s.guardWrite(s.handleRestore))
	mux.HandleFunc("/v1/backups", s.handleBackups)     // FE-024: the backup files
	mux.HandleFunc("/v1/backups/", s.handleBackupItem) // FE-024: {name}/download
	mux.HandleFunc("/v1/truncate", s.guardWrite(s.handleTruncate))
	mux.HandleFunc("/v1/delete", s.guardWrite(s.handleDelete))
	mux.HandleFunc("/v1/delete-batch", s.guardWrite(s.handleDeleteBatch))
	mux.HandleFunc("/v1/delete-collection", s.guardWrite(s.handleDeleteCollection))
	mux.HandleFunc("/v1/stats", s.handleStats)
	mux.HandleFunc("/v1/storage", s.handleStorage) // #335: bytes per bucket and collection
	// GO-033: the query paths that hold working memory for the length of the
	// request queue behind a semaphore, so a burst becomes a 503 a client can
	// retry rather than an OOM that takes every other request with it. GO-053:
	// gRPC, GraphQL and MCP queue behind the same slots, in the search core
	// (searchSlot); a REST route that reaches the core holds one slot.
	mux.HandleFunc("/v1/vector-search", s.withSearchLimit(s.handleVectorSearch))
	mux.HandleFunc("/v1/vector-reindex", s.guardWrite(s.handleVectorReindex))
	mux.HandleFunc("/v1/vector-stats", s.handleVectorStats)
	mux.HandleFunc("/v1/vector-compact", s.guardWrite(s.handleVectorCompact)) // SRCH-023
	mux.HandleFunc("/v1/vector-reindex/jobs", s.handleVectorReindexJobs)      // #347
	mux.HandleFunc("/v1/vector-reindex/jobs/", s.handleVectorReindexJobs)     // #347
	mux.HandleFunc("/v1/vector-projection", s.handleVectorProjection)
	mux.HandleFunc("/v1/geo-search", s.handleGeoSearch)
	mux.HandleFunc("/v1/geo-within", s.handleGeoWithin)
	mux.HandleFunc("/v1/geo-polygon", s.handleGeoPolygon)
	mux.HandleFunc("/v1/geo-reindex", s.guardWrite(s.handleGeoReindex))
	mux.HandleFunc("/v1/geo-stats", s.handleGeoStats)
	mux.HandleFunc("/v1/geo-encode", s.handleGeoEncode)
	mux.HandleFunc("/v1/geo-decode", s.handleGeoDecode)
	mux.HandleFunc("/v1/embedding-configs", s.handleEmbeddingConfigs)
	mux.HandleFunc("/v1/embedding-configs/", s.handleEmbeddingConfigDetail)
	mux.HandleFunc("/v1/embedding-configs/set-default", s.guardWrite(s.handleSetDefaultEmbeddingConfig))
	mux.HandleFunc("/v1/upload", s.guardWrite(s.handleUpload))
	mux.HandleFunc("/v1/import-url", s.guardWrite(s.handleImportURL))
	mux.HandleFunc("/v1/import-wiki", s.guardWrite(s.handleWikiImport))
	mux.HandleFunc("/v1/set-ttl", s.guardWrite(s.handleSetTTL))
	mux.HandleFunc("/v1/fts", s.withSearchLimit(s.handleFTS))
	mux.HandleFunc("/v1/fts-reindex", s.guardWrite(s.handleFTSReindex))
	mux.HandleFunc("/v1/fts-languages", s.handleFTSLanguages)
	mux.HandleFunc("/v1/autocomplete", s.handleAutocomplete)
	mux.HandleFunc("/v1/meta-keys", s.handleMetaKeys)
	mux.HandleFunc("/v1/code-graph", s.withSearchLimit(s.handleCodeGraph))
	mux.HandleFunc("/v1/symbol", s.withSearchLimit(s.handleSymbol)) // CODE-008
	mux.HandleFunc("/v1/code-languages", s.handleCodeLanguages)     // AGT-001
	mux.HandleFunc("/v1/checksum", s.handleChecksum)
	mux.HandleFunc("/v1/update", s.guardWrite(s.handleUpdate))
	mux.HandleFunc("/v1/doc-meta", s.handleDocMeta)
	mux.HandleFunc("/v1/classify", s.handleClassify)
	mux.HandleFunc("/v1/hybrid-search", s.withSearchLimit(s.handleHybridSearch))
	mux.HandleFunc("/v1/synonyms", s.handleSynonyms)
	mux.HandleFunc("/v1/stopwords", s.handleStopWords)
	mux.HandleFunc("/v1/audit", s.handleAudit)
	mux.HandleFunc("/v1/audit/exporters", s.handleAuditExporters)
	mux.HandleFunc("/v1/admin/diagnose", s.handleDiagnose) // OPS-025: admin-only, read-only
	mux.HandleFunc("/v1/encryption/status", s.handleEncryptionStatus)
	mux.HandleFunc("/v1/encryption/rotate", s.handleEncryptionRotate)
	mux.HandleFunc("/v1/encryption/jobs", s.handleEncryptionJob)
	mux.HandleFunc("/v1/encryption/jobs/", s.handleEncryptionJob)
	mux.HandleFunc("/v1/webhooks", s.handleWebhooks)
	mux.HandleFunc("/v1/webhooks/delete", s.guardWrite(s.handleWebhookDelete))
	mux.HandleFunc("/v1/revisions", s.handleRevisions)
	mux.HandleFunc("/v1/revisions/restore", s.guardWrite(s.handleRevisionRestore))
	if s.AutomationManager != nil {
		mux.HandleFunc("/v1/automation", s.handleAutomation)
		mux.HandleFunc("/v1/automation/", s.handleAutomationDetail)
		mux.HandleFunc(syncRefreshPath, s.guardWrite(s.handleSyncRefresh)) // INT-023
		if s.AutomationLogStore != nil {
			mux.HandleFunc("/v1/automation-logs", s.handleAutomationLogs)
		}
	}
	mux.HandleFunc("/v1/schema/set", s.guardWrite(s.handleSchemaSet))
	mux.HandleFunc("/v1/schema/get", s.handleSchemaGet)
	mux.HandleFunc("/v1/schema/delete", s.guardWrite(s.handleSchemaDelete))
	mux.HandleFunc("/v1/schema/list", s.handleSchemaList)
	mux.HandleFunc("/v1/validate", s.handleValidate)
	// SRCH-010: "how should I search this collection?" — measured from the
	// collection rather than guessed from the algorithm names.
	mux.HandleFunc("/v1/search-advisor", s.handleSearchAdvisor)
	// GO-042: is what I just wrote searchable yet?
	mux.HandleFunc("/v1/indexing-status", s.handleIndexingStatus)
	mux.HandleFunc("/v1/image", s.handleImage) // RAG-010: an image document's bytes
	mux.HandleFunc("/v1/collection-config", s.handleCollectionConfig)
	// SRCH-019: measure retrieval on the collection's own evaluation set.
	mux.HandleFunc("/v1/eval", s.withSearchLimit(s.handleEval))
	mux.HandleFunc("/v1/eval-queries", s.handleEvalQueries)
	// AGT-004: tokens returned and avoided by retrieval, per day.
	mux.HandleFunc("/v1/gain", s.handleGain)
	// GO-044: collection aliases.
	mux.HandleFunc("/v1/aliases", s.handleAliases)
	mux.HandleFunc("/v1/aliases/", s.handleAliases)
	// #403: chat scenarios — the assistant's prompt, collections and limits.
	mux.HandleFunc("/v1/chat/scenarios", s.handleChatScenarios)
	mux.HandleFunc("/v1/chat/scenarios/", s.handleChatScenarios)
	mux.HandleFunc("/v1/chat/skills", s.handleChatSkills)
	mux.HandleFunc("/v1/chat/skills/", s.handleChatSkills)
	// GO-049: module switches.
	mux.HandleFunc("/v1/features", s.handleFeatures)
	mux.HandleFunc("/v1/features/", s.handleFeatures)
	// GO-054: tenant quotas, limits and usage.
	mux.HandleFunc("/v1/tenants", s.handleTenants)
	mux.HandleFunc("/v1/tenants/", s.handleTenants)
	mux.HandleFunc(chatMcpSecretsPath, s.handleChatMcpSecrets) // MCP-005
	mux.HandleFunc(forgeTokensPath, s.handleForgeTokens)       // INT-023
	mux.HandleFunc(chatMcpSecretsPath+"/", s.handleChatMcpSecrets)
	mux.HandleFunc(chatMcpInspectPath, s.handleChatMcpInspect)
	mux.HandleFunc(chatMcpCallPath, s.handleChatMcpCall)
	// #406: the conversation log and the docs gaps, for global admins.
	mux.HandleFunc(chatLogPath, s.handleChatLog)
	mux.HandleFunc(chatLogExportPath, s.handleChatLog)
	mux.HandleFunc(chatGapsPath, s.handleChatGaps)
	// GO-045: delete, update metadata and set TTL by metadata filter.
	mux.HandleFunc("/v1/documents:deleteWhere", s.handleWhere)
	mux.HandleFunc("/v1/documents:updateWhere", s.handleWhere)
	mux.HandleFunc("/v1/documents:setTTLWhere", s.handleWhere)
	mux.HandleFunc("/v1/collection-configs", s.handleCollectionConfigList)
	// AGT-005: corpus packs — read-only collections built once, installed anywhere.
	mux.HandleFunc("/v1/corpus", s.handleCorpusList)
	mux.HandleFunc("/v1/corpus/build", s.handleCorpusBuild)
	mux.HandleFunc("/v1/corpus/install", s.guardWrite(s.handleCorpusInstall))
	mux.HandleFunc("/v1/corpus/inspect", s.handleCorpusInspect) // FE-022
	mux.HandleFunc("/v1/corpus/remove", s.guardWrite(s.handleCorpusRemove))
	// Model training: datasets for, and runs of, the operator's trainers.
	mux.HandleFunc("/v1/training/profiles", s.training(s.handleTrainingProfiles))
	mux.HandleFunc("/v1/training/datasets", s.training(s.handleTrainingDatasets))
	mux.HandleFunc("/v1/training/datasets/", s.training(s.handleTrainingDataset))
	mux.HandleFunc("/v1/training/jobs", s.training(s.handleTrainingJobs))
	mux.HandleFunc("/v1/training/jobs/", s.training(s.handleTrainingJob))
	// Medical imaging (module dicom, off by default).
	mux.HandleFunc("/v1/dicom/region", s.handleDicomRegion)
	mux.HandleFunc("/v1/dicom/review", s.handleDicomReview)
	mux.HandleFunc("/v1/dicom/report", s.handleDicomReport)
	mux.HandleFunc("/v1/dicom/spine", s.handleDicomSpine)
	mux.HandleFunc("/v1/dicom/spine/compare", s.handleDicomSpineCompare)
	mux.HandleFunc("/v1/dicom/aorta", s.handleDicomAorta)
	mux.HandleFunc("/v1/dicom/aorta/compare", s.handleDicomAortaCompare)
	mux.HandleFunc("/v1/dicom/body", s.handleDicomBody)
	mux.HandleFunc("/v1/dicom/body/compare", s.handleDicomBodyCompare)
	mux.HandleFunc("/v1/dicom/wall", s.handleDicomWall)
	mux.HandleFunc("/v1/dicom/wall/compare", s.handleDicomWallCompare)
	mux.HandleFunc("/v1/dicom/bowel", s.handleDicomBowel)
	mux.HandleFunc("/v1/dicom/bowel/compare", s.handleDicomBowelCompare)
	mux.HandleFunc("/v1/dicom/vessels", s.handleDicomVessels)
	mux.HandleFunc("/v1/dicom/vessels/compare", s.handleDicomVesselsCompare)
	mux.HandleFunc("/v1/dicom/appendix", s.handleDicomAppendix)
	mux.HandleFunc("/v1/dicom/appendix/compare", s.handleDicomAppendixCompare)
	mux.HandleFunc("/v1/dicom/entheses", s.handleDicomEntheses)
	mux.HandleFunc("/v1/dicom/entheses/compare", s.handleDicomEnthesesCompare)
	mux.HandleFunc("/v1/dicom/facts", s.handleDicomFacts)
	mux.HandleFunc("/v1/dicom/facts/needed", s.handleDicomFactsNeeded)
	mux.HandleFunc("/v1/dicom/facts/set", s.guardWrite(s.handleDicomFactsSet))
	mux.HandleFunc("/v1/dicom/facts/delete", s.guardWrite(s.handleDicomFactDelete))
	mux.HandleFunc("/v1/dicom/events", s.handleDicomEvents)
	mux.HandleFunc("/v1/dicom/events/add", s.guardWrite(s.handleDicomEventAdd))
	mux.HandleFunc("/v1/dicom/events/update", s.guardWrite(s.handleDicomEventUpdate))
	mux.HandleFunc("/v1/dicom/events/delete", s.guardWrite(s.handleDicomEventDelete))
	mux.HandleFunc("/v1/dicom/history", s.handleDicomHistory)
	mux.HandleFunc("/v1/dicom/card", s.handleDicomCard)
	mux.HandleFunc("/v1/dicom/attachments", s.handleDicomAttachment)
	mux.HandleFunc("/v1/dicom/attachments/add", s.guardWrite(s.handleDicomAttachmentAdd))
	mux.HandleFunc("/v1/dicom/attachments/delete", s.guardWrite(s.handleDicomAttachmentDelete))
	mux.HandleFunc("/v1/dicom/hypotheses", s.handleDicomHypotheses)
	mux.HandleFunc("/v1/dicom/hypotheses/stored", s.handleDicomStoredHypotheses)
	mux.HandleFunc("/v1/dicom/hypotheses/scenarios", s.handleDicomScenarios)
	mux.HandleFunc("/v1/dicom/references", s.handleDicomReferences)
	mux.HandleFunc("/v1/dicom/collections", s.handleDicomCollections)
	mux.HandleFunc("/v1/dicom/timeline", s.handleDicomTimeline)
	mux.HandleFunc("/v1/dicom/image", s.handleDicomImage)
	mux.HandleFunc("/v1/dicom/measure", s.handleDicomMeasure)
	mux.HandleFunc("/v1/dicom/compare", s.handleDicomCompare)
	mux.HandleFunc("/v1/dicom/surface", s.handleDicomSurface)
	mux.HandleFunc("/v1/dicom/segment", s.guardWrite(s.handleDicomSegment))
	mux.HandleFunc("/v1/dicom/organs", s.guardWrite(s.handleDicomOrgans))
	mux.HandleFunc("/v1/dicom/mask", s.guardWrite(s.handleDicomMask))
	mux.HandleFunc("/v1/dicom/mask/current", s.guardWrite(s.handleDicomMaskCurrent))
	mux.HandleFunc("/v1/dicom/segmenter", s.handleDicomSegmenter)
	mux.HandleFunc("/v1/dicom/segmenter/run", s.guardWrite(s.handleDicomSegmenterRun))
	mux.HandleFunc("/v1/dicom/segmenter/job", s.handleDicomSegmenterJob)
	mux.HandleFunc("/v1/dicom/segmenter/cancel", s.guardWrite(s.handleDicomSegmenterCancel))
	mux.HandleFunc("/v1/dicom/describe", s.guardWrite(s.handleDicomDescribe))
	mux.HandleFunc("/v1/dicom/explain", s.guardWrite(s.handleDicomExplain))
	mux.HandleFunc("/v1/dicom/explain/approve", s.guardWrite(s.handleDicomExplainApprove))
	mux.HandleFunc("/v1/dicom/explanations", s.handleDicomExplanations)
	mux.HandleFunc("/v1/curation", s.handleCuration)
	mux.HandleFunc("/v1/events", s.handleSSE)
	// Memory RAG endpoints
	mux.HandleFunc("/v1/memory/session", s.guardWrite(s.handleMemorySessionCreate))
	mux.HandleFunc("/v1/memory/message", s.guardWrite(s.handleMemoryMessageAdd))
	mux.HandleFunc("/v1/memory/recall", s.withSearchLimit(s.handleMemoryRecall)) // GO-053
	mux.HandleFunc("/v1/memory/summarize", s.guardWrite(s.handleMemorySummarize))
	mux.HandleFunc("/v1/memory/sessions", s.handleMemorySessionsList)
	mux.HandleFunc("/v1/memory/history", s.handleMemoryHistory)

	// #405: persistent per-user chat conversations, the host API.
	mux.HandleFunc("/v1/chat/conversations", s.handleChatConversations)
	mux.HandleFunc("/v1/chat/conversations/", s.handleChatConversations)

	mux.HandleFunc("/v1/cross-search", s.withSearchLimit(s.handleCrossSearch))       // GO-053
	mux.HandleFunc("/v1/find-duplicates", s.withSearchLimit(s.handleFindDuplicates)) // GO-053
	mux.HandleFunc("/v1/aggregate", s.withSearchLimit(s.handleAggregate))
	// #446: the OpenAI vector store subset Open WebUI's external knowledge calls.
	mux.HandleFunc(openAIVectorStoresPath, s.handleOpenAIVectorStores)
	mux.HandleFunc(openAIVectorStoresPath+"/", s.withSearchLimit(s.handleOpenAIVectorStoreSubtree))
	// #449-#451: the external web search, reranker and document loader
	// contracts of Open WebUI; each a module that starts off.
	mux.HandleFunc("/v1/web-search", s.withSearchLimit(s.handleWebSearch))
	mux.HandleFunc("/v1/rerank", s.handleRerankAPI)
	mux.HandleFunc("/v1/extract/process", s.handleExtract)
	// Temporal event tracking. Switched off, its routes answer the JSON
	// "feature disabled" 404 rather than the mux's plain-text one.
	if s.TemporalManager != nil {
		mux.HandleFunc("/v1/temporal/query", s.handleTemporalQuery)
		mux.HandleFunc("/v1/temporal/hot", s.handleTemporalHot)
		mux.HandleFunc("/v1/temporal/histogram", s.handleTemporalHistogram)
	} else {
		handleFeatureDisabled(mux, FeatureTemporal, "/v1/temporal/query", "/v1/temporal/hot", "/v1/temporal/histogram")
	}
	// Spell correction, likewise.
	if s.SpellManager != nil {
		mux.HandleFunc("/v1/spell-suggest", s.handleSpellSuggest)
		mux.HandleFunc("/v1/spell-cleanup", s.handleSpellCleanup)
		mux.HandleFunc("/v1/spell-dictionary", s.handleSpellDictionary)
	} else {
		handleFeatureDisabled(mux, FeatureSpell, "/v1/spell-suggest", "/v1/spell-cleanup", "/v1/spell-dictionary")
	}
	mux.HandleFunc("/metrics", s.Metrics.HandleMetrics)
	// INT-019: the Elasticsearch-compatible subset under /es, off by default.
	s.registerESRoutes(mux)
	// #447: the Qdrant-compatible point query under /qdrant, off by default.
	s.registerQdrantRoutes(mux)

	// pprof profiling endpoints (disabled by default, set MDDB_PPROF_ENABLED=true)
	if env("MDDB_PPROF_ENABLED", "false") == "true" {
		registerPprof(mux)
		slog.Info("pprof profiling endpoints enabled at /debug/pprof")
	}

	// Replication status endpoint
	mux.HandleFunc("/v1/replication/status", s.handleReplicationStatus)
	mux.HandleFunc("/v1/replication/promote", s.handleReplicationPromote) // GO-051
	mux.HandleFunc("/v1/replication/demote", s.handleReplicationDemote)
	mux.HandleFunc("/v1/placement", s.handlePlacement) // GO-052
	mux.HandleFunc("/v1/placement/move", s.handlePlacementMove)

	// System info and config endpoints
	mux.HandleFunc("/v1/system/info", s.handleSystemInfo)
	mux.HandleFunc("/v1/config", s.handleConfig)
	mux.HandleFunc("/v1/mcp/config", s.handleMCPConfig)
	mux.HandleFunc("/v1/mcp/keys", s.guardWrite(s.handleMCPAPIKeys))
	mux.HandleFunc("/v1/mcp/keys/disable", s.guardWrite(s.handleMCPAPIKeyDisable))
	mux.HandleFunc("/v1/endpoints", s.handleEndpoints)

	// Auth endpoints (if enabled)
	if authEnabled {
		mux.HandleFunc("/v1/auth/login", s.handleAuthLogin)
		mux.HandleFunc("/v1/auth/register", s.handleAuthRegister)
		mux.HandleFunc("/v1/auth/api-key", s.handleAuthAPIKey)
		mux.HandleFunc("/v1/auth/api-keys/", s.handleAuthAPIKeyDelete) // Note: trailing slash for DELETE /v1/auth/api-keys/:keyHash
		mux.HandleFunc("/v1/auth/api-keys", s.handleAuthAPIKeysList)
		mux.HandleFunc("/v1/auth/me", s.handleAuthMe)
		mux.HandleFunc("/v1/auth/permissions", s.handleAuthPermissions)
		mux.HandleFunc("/v1/auth/users/", s.handleAuthDeleteUser) // Note: trailing slash for DELETE /v1/auth/users/:username
		mux.HandleFunc("/v1/auth/users", s.handleAuthUsersList)
		mux.HandleFunc("/v1/auth/groups", s.handleAuthGroups)
		mux.HandleFunc("/v1/auth/groups/", s.handleAuthGroupDetail)
		mux.HandleFunc("/v1/auth/group-permissions", s.handleAuthGroupPermissions)
	}
}
