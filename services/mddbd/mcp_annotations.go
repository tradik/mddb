package main

// Annotation helpers — avoid allocating bools everywhere.
var (
	boolTrue  = true
	boolFalse = false
)

func readOnly() *MCPToolAnnotations {
	return &MCPToolAnnotations{ReadOnlyHint: &boolTrue, DestructiveHint: &boolFalse, IdempotentHint: &boolTrue, OpenWorldHint: &boolFalse}
}

func readOnlyOpenWorld() *MCPToolAnnotations {
	return &MCPToolAnnotations{ReadOnlyHint: &boolTrue, DestructiveHint: &boolFalse, IdempotentHint: &boolTrue, OpenWorldHint: &boolTrue}
}

func writeIdempotent() *MCPToolAnnotations {
	return &MCPToolAnnotations{ReadOnlyHint: &boolFalse, DestructiveHint: &boolFalse, IdempotentHint: &boolTrue, OpenWorldHint: &boolFalse}
}

func writeNonIdempotent() *MCPToolAnnotations {
	return &MCPToolAnnotations{ReadOnlyHint: &boolFalse, DestructiveHint: &boolFalse, IdempotentHint: &boolFalse, OpenWorldHint: &boolFalse}
}

func destructive() *MCPToolAnnotations {
	return &MCPToolAnnotations{ReadOnlyHint: &boolFalse, DestructiveHint: &boolTrue, IdempotentHint: &boolFalse, OpenWorldHint: &boolFalse}
}

func destructiveIdempotent() *MCPToolAnnotations {
	return &MCPToolAnnotations{ReadOnlyHint: &boolFalse, DestructiveHint: &boolTrue, IdempotentHint: &boolTrue, OpenWorldHint: &boolFalse}
}

func writeOpenWorld() *MCPToolAnnotations {
	return &MCPToolAnnotations{ReadOnlyHint: &boolFalse, DestructiveHint: &boolFalse, IdempotentHint: &boolFalse, OpenWorldHint: &boolTrue}
}

// mcpToolAnnotations maps tool name → annotations.
// Tools not in this map get no annotations (defaults per spec: readOnly=false, destructive=true).
var mcpToolAnnotations = map[string]*MCPToolAnnotations{
	// --- Read-only, closed world (database reads) ---
	"get_stats":         readOnly(),
	"search_documents":  readOnly(),
	"get_document_meta": readOnly(),
	"code_graph":        readOnly(),
	// Measures and recommends; changes nothing. Applying the recommendation is
	// a separate, explicit write through /v1/collection-config.
	"search_advisor":          readOnly(),
	"get_indexing_status":     readOnly(),
	"run_eval":                readOnly(),
	"get_gain":                readOnly(),
	"delete_where":            destructive(),
	"update_where":            writeIdempotent(),
	"set_ttl_where":           writeIdempotent(),
	"add_eval_query":          writeIdempotent(),
	"code_symbol":             readOnly(),
	"code_search":             readOnly(),
	"reference_search":        readOnly(),
	"reference_symbol":        readOnly(),
	"reference_examples":      readOnly(),
	"reference_dependencies":  readOnly(),
	"vector_stats":            readOnly(),
	"fts_languages":           readOnly(),
	"list_webhooks":           readOnly(),
	"get_schema":              readOnly(),
	"list_schemas":            readOnly(),
	"validate_document":       readOnly(),
	"list_synonyms":           readOnly(),
	"list_stopwords":          readOnly(),
	"get_meta_keys":           readOnly(),
	"get_checksum":            readOnly(),
	"list_automation":         readOnly(),
	"get_automation":          readOnly(),
	"get_automation_logs":     readOnly(),
	"get_collection_config":   readOnly(),
	"list_collection_configs": readOnly(),
	"list_curation_rules":     readOnly(),
	"list_revisions":          readOnly(),
	"find_duplicates":         readOnly(),
	"aggregate":               readOnly(),
	"test_automation":         readOnly(),
	"export_documents":        readOnly(),

	// --- Read-only, open world (network/AI calls) ---
	"semantic_search":   readOnlyOpenWorld(),
	"full_text_search":  readOnly(),
	"hybrid_search":     readOnlyOpenWorld(),
	"cross_search":      readOnlyOpenWorld(),
	"classify_document": readOnlyOpenWorld(),

	// --- Geo search (read-only, closed world) ---
	"geo_search":  readOnly(),
	"geo_within":  readOnly(),
	"geo_polygon": readOnly(),
	"geo_stats":   readOnly(),
	"geo_encode":  readOnly(),
	"geo_decode":  readOnly(),

	// --- Medical imaging (module dicom) ---
	"dicom_timeline": readOnly(),
	"dicom_image":    readOnly(),
	"dicom_measure":  readOnly(),
	"dicom_compare":  readOnly(),
	"dicom_review":   readOnly(),
	"dicom_report":   readOnly(),
	"dicom_segment":  writeIdempotent(),
	"dicom_organs":   writeIdempotent(),
	// A run sends pixels to the model of the operator.
	"dicom_segmenter": readOnlyOpenWorld(), "dicom_segmenter_job": readOnly(),
	"dicom_segmenter_run": writeOpenWorld(), "dicom_segmenter_cancel": writeIdempotent(),
	// The analyses store no masks when a tool asks for them.
	"dicom_spine":            readOnly(),
	"dicom_spine_compare":    readOnly(),
	"dicom_aorta":            readOnly(),
	"dicom_aorta_compare":    readOnly(),
	"dicom_body":             readOnly(),
	"dicom_body_compare":     readOnly(),
	"dicom_wall":             readOnly(),
	"dicom_wall_compare":     readOnly(),
	"dicom_bowel":            readOnly(),
	"dicom_bowel_compare":    readOnly(),
	"dicom_vessels":          readOnly(),
	"dicom_vessels_compare":  readOnly(),
	"dicom_appendix":         readOnly(),
	"dicom_appendix_compare": readOnly(),
	"dicom_entheses":         readOnly(),
	"dicom_entheses_compare": readOnly(),
	"dicom_history":          readOnly(),
	"dicom_hypotheses":       readOnly(),

	// --- Write, idempotent (upserts) ---
	"add_document":          writeIdempotent(),
	"update_document":       writeIdempotent(),
	"set_ttl":               writeIdempotent(),
	"set_schema":            writeIdempotent(),
	"add_synonym":           writeIdempotent(),
	"add_stopwords":         writeIdempotent(),
	"set_collection_config": writeIdempotent(),
	"update_automation":     writeIdempotent(),
	"restore_revision":      writeIdempotent(),
	"update_curation_rule":  writeIdempotent(),
	"delete_curation_rule":  writeIdempotent(),

	// --- Write, non-idempotent ---
	"add_documents_batch":  writeNonIdempotent(),
	"ingest_documents":     writeNonIdempotent(),
	"sync_refresh":         writeIdempotent(),
	"create_automation":    writeNonIdempotent(),
	"run_automation":       writeNonIdempotent(),
	"register_webhook":     writeNonIdempotent(),
	"create_backup":        writeNonIdempotent(),
	"bulk_ingest_submit":   writeNonIdempotent(),
	"create_curation_rule": writeNonIdempotent(),

	// --- Bulk ingest job management (status/list are read-only, cancel is write) ---
	"bulk_ingest_status": readOnly(),
	"bulk_ingest_list":   readOnly(),
	"bulk_ingest_cancel": writeIdempotent(),

	// --- Autocomplete (prefix search over FTS index) ---
	"autocomplete": readOnly(),

	// --- Corpus packs (#378) ---
	"corpus_list": readOnly(),

	// --- Chat scenarios (#403) ---
	"chat_scenario_list":   readOnly(),
	"chat_scenario_get":    readOnly(),
	"chat_scenario_put":    writeIdempotent(), // a replace: the same call twice stores the same scenario
	"chat_scenario_delete": destructive(),     // MCP-004 asks for the scenario's name

	// --- Module switches (GO-049) ---
	"feature_list": readOnly(),
	"feature_set":  writeIdempotent(), // the same call twice leaves the same switch

	// --- Chat skills (#404) ---
	"chat_skill_list":   readOnly(),
	"chat_skill_get":    readOnly(),
	"chat_skill_put":    writeIdempotent(), // the same call twice stores one version
	"chat_skill_delete": destructive(),     // MCP-004 asks for the skill's name

	// --- Chat MCP secrets (MCP-005): values are write-only ---
	"chat_mcp_secret_list":   readOnly(),
	"chat_mcp_secret_put":    writeIdempotent(), // a replace: the same call twice stores the same secret
	"chat_mcp_secret_delete": destructive(),     // MCP-004 asks for the secret's name

	// --- Chat conversations (#405): read-only, the host writes over REST/gRPC ---
	"chat_conversation_list": readOnly(),
	"chat_conversation_get":  readOnly(),

	// --- The conversation log (#406): read-only, global admin ---
	"chat_log_list": readOnly(),
	"chat_gaps":     readOnly(),

	// --- Write, open world (network calls) ---
	"import_url":     writeOpenWorld(),
	"corpus_install": writeOpenWorld(), // #378: the server downloads the pack
	"upload_file":    writeNonIdempotent(),
	"vector_reindex": writeOpenWorld(),
	"fts_reindex":    writeNonIdempotent(),

	// --- WordPress publishing (outbound HTTP to the mddb-sync plugin) ---
	"wordpress_publish":    writeOpenWorld(),
	"wordpress_set_status": writeOpenWorld(),

	// --- Destructive, idempotent ---
	"delete_document":   destructiveIdempotent(),
	"delete_webhook":    destructiveIdempotent(),
	"delete_schema":     destructiveIdempotent(),
	"delete_synonym":    destructiveIdempotent(),
	"delete_stopwords":  destructiveIdempotent(),
	"delete_automation": destructiveIdempotent(),

	// --- Destructive, non-idempotent ---
	"delete_documents_batch": destructive(),
	"delete_collection":      destructive(),
	"truncate_revisions":     destructive(),
	"restore_backup":         destructive(),
	"corpus_remove":          destructive(), // #378: drops the pack's collection; MCP-004 asks for its name

	// --- Memory (conversation memory / RAG) — GO-016 ---
	"memory_start_session":   writeNonIdempotent(),
	"memory_add_message":     writeNonIdempotent(),
	"memory_recall":          readOnly(),
	"memory_list_sessions":   readOnly(),
	"memory_session_history": readOnly(),
	"memory_summarize":       writeIdempotent(), // persists a session summary doc
}

// annotateTools applies annotations to a tool list in-place.
func annotateTools(tools []MCPTool) []MCPTool {
	for i := range tools {
		if ann, ok := mcpToolAnnotations[tools[i].Name]; ok {
			tools[i].Annotations = ann
		}
	}
	return tools
}
