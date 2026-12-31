package main

import (
	"context"
	"fmt"
	json "mddb/internal/jsonx"
	"strings"
)

// MCPToolServer provides tool and resource call dispatch.
type MCPToolServer struct {
	client      MCPClient
	customTools []MCPCustomToolConfig
	globalMode  AccessMode // server-wide mode (from MDDB_MODE / follower)
	mode        AccessMode // per-protocol override (from MDDB_MCP_MODE, "" = inherit global)
}

// isToolReadOnly returns true if a tool (builtin or custom) is safe for read-only mode.
func (s *MCPToolServer) isToolReadOnly(name string) bool {
	// Check builtin tool annotations first
	if ann, ok := mcpToolAnnotations[name]; ok {
		return ann.ReadOnlyHint != nil && *ann.ReadOnlyHint
	}
	// Custom tools: every action one may wrap is read-only (see
	// customToolActions). This had its own list, which the actions added in
	// 2.18.1 — hybrid_search, code_graph, aggregate — never joined, so a
	// custom tool wrapping one was refused in read-only mode.
	for _, ct := range s.customTools {
		if ct.Name == name {
			_, known := customToolActions[ct.Action]
			return known
		}
	}
	return false
}

// mcpCallTool invokes an MCP tool by name.
func (s *MCPToolServer) mcpCallTool(ctx context.Context, name string, args map[string]interface{}) (string, error) {
	ctx = withMCPSurface(ctx) // OPS-025: what the tool runs counts as MCP
	if err := s.gateTool(ctx, name, args); err != nil {
		return "", err
	}
	ctx, release, err := s.admitTool(ctx, name) // GO-054: tenant request limits
	if err != nil {
		return "", err
	}
	defer release()
	return s.withoutIdentifiers(ctx, name, args)
}

// dispatchTool runs the tool of a call that was let in.
func (s *MCPToolServer) dispatchTool(ctx context.Context, name string, args map[string]interface{}) (string, error) {
	switch name {
	case "add_document":
		return s.toolAddDocument(ctx, args)
	case "search_documents":
		return s.toolSearchDocuments(ctx, args)
	case "delete_document":
		return s.toolDeleteDocument(ctx, args)
	case "get_stats":
		return s.toolGetStats(ctx, args)
	case "add_documents_batch":
		return s.toolAddBatch(ctx, args)
	case "delete_documents_batch":
		return s.toolDeleteBatch(ctx, args)
	case "export_documents":
		return s.toolExport(ctx, args)
	case "create_backup":
		return s.toolBackup(ctx, args)
	case "restore_backup":
		return s.toolRestore(ctx, args)
	case "semantic_search":
		return s.toolSemanticSearch(ctx, args)
	case "vector_reindex":
		return s.toolVectorReindex(ctx, args)
	case "vector_stats":
		return s.toolVectorStats(ctx, args)
	case "import_url":
		return s.toolImportURL(ctx, args)
	case "set_ttl":
		return s.toolSetTTL(ctx, args)
	case "bulk_ingest_submit":
		return s.toolBulkIngestSubmit(ctx, args)
	case "bulk_ingest_status":
		return s.toolBulkIngestStatus(ctx, args)
	case "bulk_ingest_list":
		return s.toolBulkIngestList(ctx, args)
	case "bulk_ingest_cancel":
		return s.toolBulkIngestCancel(ctx, args)
	case "full_text_search":
		return s.toolFTSSearch(ctx, args)
	case "fts_reindex":
		return s.toolFTSReindex(ctx, args)
	case "fts_languages":
		return s.toolFTSLanguages(ctx, args)
	case "autocomplete":
		return s.toolAutocomplete(ctx, args)
	case "hybrid_search":
		return s.toolHybridSearch(ctx, args)
	case "geo_search":
		return s.toolGeoSearch(ctx, args)
	case "geo_within":
		return s.toolGeoWithin(ctx, args)
	case "geo_polygon":
		return s.toolGeoPolygon(ctx, args)
	case "geo_stats":
		return s.toolGeoStats(ctx, args)
	case "geo_encode":
		return s.toolGeoEncode(ctx, args)
	case "geo_decode":
		return s.toolGeoDecode(ctx, args)
	case "register_webhook":
		return s.toolRegisterWebhook(ctx, args)
	case "list_webhooks":
		return s.toolListWebhooks(ctx, args)
	case "delete_webhook":
		return s.toolDeleteWebhook(ctx, args)
	case "set_schema":
		return s.toolSetSchema(ctx, args)
	case "get_schema":
		return s.toolGetSchema(ctx, args)
	case "delete_schema":
		return s.toolDeleteSchema(ctx, args)
	case "list_schemas":
		return s.toolListSchemas(ctx, args)
	case "validate_document":
		return s.toolValidateDocument(ctx, args)
	case "update_document":
		return s.toolUpdateDocument(ctx, args)
	case "get_document_meta":
		return s.toolGetDocumentMeta(ctx, args)
	case "code_symbol":
		return s.toolCodeSymbol(ctx, args)
	case "code_search":
		return s.toolCodeSearch(ctx, args)
	case "reference_search":
		return s.toolReferenceSearch(ctx, args)
	case "reference_symbol":
		return s.toolReferenceSymbol(ctx, args)
	case "reference_examples":
		return s.toolReferenceExamples(ctx, args)
	case "reference_dependencies":
		return s.toolReferenceDependencies(ctx, args)
	case "code_graph":
		return s.toolCodeGraph(ctx, args)
	case "search_advisor":
		return s.toolSearchAdvisor(ctx, args)
	case "add_eval_query":
		return s.toolAddEvalQuery(ctx, args)
	case "run_eval":
		return s.toolRunEval(ctx, args)
	case "get_gain":
		return s.toolGetGain(ctx, args)
	case "delete_where":
		return s.toolWhere(ctx, WhereDelete, args)
	case "update_where":
		return s.toolWhere(ctx, WhereUpdate, args)
	case "set_ttl_where":
		return s.toolWhere(ctx, WhereSetTTL, args)
	case "get_indexing_status":
		return s.toolGetIndexingStatus(ctx, args)
	case "classify_document":
		return s.toolClassifyDocument(ctx, args)
	case "delete_collection":
		return s.toolDeleteCollection(ctx, args)
	case "truncate_revisions":
		return s.toolTruncateRevisions(ctx, args)
	case "list_revisions":
		return s.toolListRevisions(ctx, args)
	case "restore_revision":
		return s.toolRestoreRevision(ctx, args)
	case "list_synonyms":
		return s.toolListSynonyms(ctx, args)
	case "add_synonym":
		return s.toolAddSynonym(ctx, args)
	case "delete_synonym":
		return s.toolDeleteSynonym(ctx, args)
	case "list_stopwords":
		return s.toolListStopWords(ctx, args)
	case "add_stopwords":
		return s.toolAddStopWords(ctx, args)
	case "delete_stopwords":
		return s.toolDeleteStopWords(ctx, args)
	case "get_meta_keys":
		return s.toolGetMetaKeys(ctx, args)
	case "get_checksum":
		return s.toolGetChecksum(ctx, args)
	case "list_automation":
		return s.toolListAutomation(ctx, args)
	case "create_automation":
		return s.toolCreateAutomation(ctx, args)
	case "get_automation":
		return s.toolGetAutomation(ctx, args)
	case "update_automation":
		return s.toolUpdateAutomation(ctx, args)
	case "delete_automation":
		return s.toolDeleteAutomation(ctx, args)
	case "test_automation":
		return s.toolTestAutomation(ctx, args)
	case "get_automation_logs":
		return s.toolGetAutomationLogs(ctx, args)
	case "run_automation":
		return s.toolRunAutomation(ctx, args)
	case "sync_refresh":
		return s.toolSyncRefresh(ctx, args)
	case "get_collection_config":
		return s.toolGetCollectionConfig(ctx, args)
	case "set_collection_config":
		return s.toolSetCollectionConfig(ctx, args)
	case "list_collection_configs":
		return s.toolListCollectionConfigs(ctx, args)
	case "list_curation_rules":
		return s.toolListCurationRules(ctx, args)
	case "create_curation_rule":
		return s.toolCreateCurationRule(ctx, args)
	case "update_curation_rule":
		return s.toolUpdateCurationRule(ctx, args)
	case "delete_curation_rule":
		return s.toolDeleteCurationRule(ctx, args)
	case "corpus_list":
		return s.toolCorpusList(ctx, args)
	case "corpus_install":
		return s.toolCorpusInstall(ctx, args)
	case "corpus_remove":
		return s.toolCorpusRemove(ctx, args)
	case "chat_scenario_list":
		return s.toolChatScenarioList(ctx, args)
	case "chat_scenario_get":
		return s.toolChatScenarioGet(ctx, args)
	case "chat_scenario_put":
		return s.toolChatScenarioPut(ctx, args)
	case "chat_scenario_delete":
		return s.toolChatScenarioDelete(ctx, args)
	case "feature_list":
		return s.toolFeatureList(ctx, args)
	case "feature_set":
		return s.toolFeatureSet(ctx, args)
	case "chat_skill_list":
		return s.toolChatSkillList(ctx, args)
	case "chat_skill_get":
		return s.toolChatSkillGet(ctx, args)
	case "chat_skill_put":
		return s.toolChatSkillPut(ctx, args)
	case "chat_skill_delete":
		return s.toolChatSkillDelete(ctx, args)
	case "chat_mcp_secret_list":
		return s.toolChatMcpSecretList(ctx, args)
	case "chat_mcp_secret_put":
		return s.toolChatMcpSecretPut(ctx, args)
	case "chat_mcp_secret_delete":
		return s.toolChatMcpSecretDelete(ctx, args)
	case "chat_conversation_list":
		return s.toolChatConversationList(ctx, args)
	case "chat_conversation_get":
		return s.toolChatConversationGet(ctx, args)
	case "chat_log_list":
		return s.toolChatLogList(ctx, args)
	case "chat_gaps":
		return s.toolChatGaps(ctx, args)
	case "cross_search":
		return s.toolCrossSearch(ctx, args)
	case "find_duplicates":
		return s.toolFindDuplicates(ctx, args)
	case "aggregate":
		return s.toolAggregate(ctx, args)
	case "ingest_documents":
		return s.toolIngest(ctx, args)
	case "upload_file":
		return s.toolUploadFile(ctx, args)
	// Medical imaging tools
	case "dicom_timeline":
		return s.toolDicomTimeline(ctx, args)
	case "dicom_image":
		return s.toolDicomImage(ctx, args)
	case "dicom_measure":
		return s.toolDicomMeasure(ctx, args)
	case "dicom_compare":
		return s.toolDicomCompare(ctx, args)
	case "dicom_review":
		return s.toolDicomReview(ctx, args)
	case "dicom_report":
		return s.toolDicomReport(ctx, args)
	case "dicom_segmenter":
		return s.toolDicomSegmenter(ctx, args)
	case "dicom_segmenter_run":
		return s.toolDicomSegmenterRun(ctx, args)
	case "dicom_segmenter_job":
		return s.toolDicomSegmenterJob(ctx, args)
	case "dicom_segmenter_cancel":
		return s.toolDicomSegmenterCancel(ctx, args)
	case "dicom_segment":
		return s.toolDicomSegment(ctx, args)
	case "dicom_organs":
		return s.toolDicomOrgans(ctx, args)
	case "dicom_spine":
		return s.toolDicomSpine(ctx, args)
	case "dicom_spine_compare":
		return s.toolDicomSpineCompare(ctx, args)
	case "dicom_aorta":
		return s.toolDicomAorta(ctx, args)
	case "dicom_aorta_compare":
		return s.toolDicomAortaCompare(ctx, args)
	case "dicom_body":
		return s.toolDicomBody(ctx, args)
	case "dicom_body_compare":
		return s.toolDicomBodyCompare(ctx, args)
	case "dicom_wall":
		return s.toolDicomWall(ctx, args)
	case "dicom_wall_compare":
		return s.toolDicomWallCompare(ctx, args)
	case "dicom_bowel":
		return s.toolDicomBowel(ctx, args)
	case "dicom_bowel_compare":
		return s.toolDicomBowelCompare(ctx, args)
	case "dicom_vessels":
		return s.toolDicomVessels(ctx, args)
	case "dicom_vessels_compare":
		return s.toolDicomVesselsCompare(ctx, args)
	case "dicom_appendix":
		return s.toolDicomAppendix(ctx, args)
	case "dicom_appendix_compare":
		return s.toolDicomAppendixCompare(ctx, args)
	case "dicom_entheses":
		return s.toolDicomEntheses(ctx, args)
	case "dicom_entheses_compare":
		return s.toolDicomEnthesesCompare(ctx, args)
	case "dicom_history":
		return s.toolDicomHistory(ctx, args)
	case "dicom_hypotheses":
		return s.toolDicomHypotheses(ctx, args)
	// WordPress publishing tools
	case "wordpress_publish":
		return s.toolWordPressPublish(ctx, args)
	case "wordpress_set_status":
		return s.toolWordPressSetStatus(ctx, args)
	// Memory RAG tools
	case "memory_start_session":
		return s.toolMemoryStartSession(ctx, args)
	case "memory_add_message":
		return s.toolMemoryAddMessage(ctx, args)
	case "memory_recall":
		return s.toolMemoryRecall(ctx, args)
	case "memory_summarize":
		return s.toolMemorySummarize(ctx, args)
	case "memory_list_sessions":
		return s.toolMemoryListSessions(ctx, args)
	case "memory_session_history":
		return s.toolMemorySessionHistory(ctx, args)
	default:
		for _, ct := range s.customTools {
			if ct.Name == name {
				return s.mcpCallCustomTool(ctx, ct, args)
			}
		}
		return "", fmt.Errorf("unknown tool: %s", name)
	}
}

// gateTool decides whether a tool call may run: the read-only mode, the
// access rules on the collections its arguments name (aliases resolved in
// args first), a freelist rebuild holding writes, and the confirmation of a
// destructive tool.
func (s *MCPToolServer) gateTool(ctx context.Context, name string, args map[string]interface{}) error {
	// Enforce read-only mode: per-protocol override takes precedence, then global mode.
	if effectiveMode(s.globalMode, s.mode) == ModeRead && !s.isToolReadOnly(name) {
		return fmt.Errorf("tool %q is not available in read-only mode", name)
	}
	if dc, ok := s.client.(*DirectClient); ok {
		if err := s.gateServerRules(ctx, dc.server, name, args); err != nil {
			return fmt.Errorf("tool %q: %w", name, err)
		}
	}
	// MCP-004: the one confirmation gate. A destructive tool asks the human
	// behind the client before anything happens, when the operator enabled it
	// and the client can be asked (mcp_confirm.go).
	return confirmDestructive(ctx, name, args)
}

// gateServerRules applies the rules of the server a direct client runs in:
// the module switches, the aliases, the access rules and the freelist
// rebuild holding writes.
func (s *MCPToolServer) gateServerRules(ctx context.Context, srv *Server, name string, args map[string]interface{}) error {
	// GO-049: a tool of a disabled module is refused (and left out of
	// tools/list); a custom tool, when it calls its action.
	if srv != nil {
		if err := srv.toolFeatureError(name); err != nil {
			return err
		}
	}
	// GO-044: an alias in the arguments becomes its collection here, once,
	// before any tool reads it.
	if args != nil {
		srv.Aliases.resolveAliasArgs(args)
	}
	// SEC-019: the tool's rule, on the collections the aliases resolved to.
	if err := srv.authorizeTool(ctx, name, args); err != nil {
		srv.auditDicomToolRefusal(ctx, name, args, err)
		return err
	}
	// #333: writes wait while the freelist is rebuilt; reads do not.
	if !s.isToolReadOnly(name) {
		return srv.writeBlocked()
	}
	return nil
}

// --- arg helpers ---

func mcpGetString(m map[string]interface{}, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

func mcpGetInt(m map[string]interface{}, key string) int {
	switch v := m[key].(type) {
	case float64:
		// JSON has no integers; every number arrives this way.
		return int(v)
	case int:
		// Not from JSON, but from an internal caller or a YAML default,
		// where returning 0 would silently discard the value.
		return v
	}
	return 0
}

// mcpGetFloatPtr is the number at key, or nil when it is absent: for
// parameters where 0 means something (SRCH-018 bm25_b).
func mcpGetFloatPtr(m map[string]interface{}, key string) *float64 {
	if v, ok := m[key].(float64); ok {
		return &v
	}
	return nil
}

func mcpGetFloat(m map[string]interface{}, key string) float64 {
	if v, ok := m[key].(float64); ok {
		return v
	}
	return 0
}

func mcpGetBool(m map[string]interface{}, key string) bool {
	// Delegates to mcpCoerceBool, which already tolerates the string and
	// numeric spellings some LLM clients emit instead of a JSON bool.
	//
	// That helper was written because "silently ignoring a stringified bool
	// would be a footgun" — and this function, used for saveRevision,
	// highlight and lines, had exactly that footgun. An agent sending
	// "lines": "true" got false and no indication why (TEST-002).
	val, _ := mcpCoerceBool(m[key])
	return val
}

// mcpCoerceBool interprets a JSON value as a boolean, tolerating the string
// ("true"/"false"/"yes"/"no"/"1"/"0") and numeric (1/0) forms that some LLM
// clients emit instead of a real JSON bool. Returns the parsed value and
// whether the input was recognized as a boolean at all. Used for token-control
// flags (e.g. include_content) where silently ignoring a stringified bool would
// be a footgun.
func mcpCoerceBool(v interface{}) (val bool, ok bool) {
	switch t := v.(type) {
	case bool:
		return t, true
	case string:
		switch strings.ToLower(strings.TrimSpace(t)) {
		case "true", "1", "yes":
			return true, true
		case "false", "0", "no":
			return false, true
		}
	case float64:
		return t != 0, true
	}
	return false, false
}

// mcpGetStringSlice reads a JSON array of strings into a []string. It also
// accepts a single string (wrapped into a one-element slice) and a native
// []string (as produced by YAML custom-tool defaults). Returns nil when the
// key is absent or holds no strings.
func mcpGetStringSlice(m map[string]interface{}, key string) []string {
	switch v := m[key].(type) {
	case []string:
		return v
	case []interface{}:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		if len(out) == 0 {
			return nil
		}
		return out
	case string:
		if v == "" {
			return nil
		}
		return []string{v}
	}
	return nil
}

func mcpGetMetaMap(m map[string]interface{}, key string) map[string][]string {
	result := make(map[string][]string)
	meta, _ := m[key].(map[string]interface{})
	for k, v := range meta {
		switch val := v.(type) {
		case string:
			result[k] = []string{val}
		case []interface{}:
			result[k] = mcpStringsOf(val)
		}
	}
	return result
}

// mcpStringsOf keeps the strings of a JSON array. Non-strings are skipped
// rather than left as empty entries: an empty metadata value is indexed and
// searchable, so blanking one invents a value the caller never wrote
// (TEST-002).
func mcpStringsOf(items []interface{}) []string {
	strs := make([]string, 0, len(items))
	for _, item := range items {
		if s, ok := item.(string); ok {
			strs = append(strs, s)
		}
	}
	return strs
}

// mcpGetFilter reads the operator filter (SRCH-017) from a tool argument.
// It goes through the same decoder as the REST body, so an unknown operator
// is the same error on both surfaces.
func mcpGetFilter(m map[string]interface{}) (MetaFilter, error) {
	raw, ok := m["filter"]
	if !ok || raw == nil {
		return nil, nil
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("filter: %w", err)
	}
	var f MetaFilter
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	return f, nil
}

// mcpGetGroupBy reads group_by (SRCH-016): {"key": "...", "per_group": n}.
// perGroup is accepted too, so an agent copying the REST shape is not wrong.
func mcpGetGroupBy(m map[string]interface{}) (*GroupBy, error) {
	raw, ok := m["group_by"].(map[string]interface{})
	if !ok {
		return nil, nil
	}
	g := &GroupBy{Key: mcpGetString(raw, "key"), PerGroup: mcpGetInt(raw, "per_group")}
	if g.PerGroup == 0 {
		g.PerGroup = mcpGetInt(raw, "perGroup")
	}
	return g, g.Validate()
}

// mcpGetIndexWait reads read_level, wait_for_index and wait_for_keys (GO-042).
func mcpGetIndexWait(m map[string]interface{}) IndexWait {
	w := IndexWait{ReadLevel: mcpGetString(m, "read_level"), WaitForIndex: mcpGetInt(m, "wait_for_index")}
	if keys, ok := m["wait_for_keys"].([]interface{}); ok {
		for _, k := range keys {
			if s, ok := k.(string); ok {
				w.WaitForKeys = append(w.WaitForKeys, s)
			}
		}
	}
	return w
}

// mcpGetFloat64Map reads a JSON object of numeric values into a float64 map.
// Returns nil when the key is absent so downstream callers can treat empty
// and "not provided" identically.
func mcpGetFloat64Map(m map[string]interface{}, key string) map[string]float64 {
	raw, ok := m[key].(map[string]interface{})
	if !ok {
		return nil
	}
	result := make(map[string]float64, len(raw))
	for k, v := range raw {
		if f, ok := v.(float64); ok {
			result[k] = f
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}
