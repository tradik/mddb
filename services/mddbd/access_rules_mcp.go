package main

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// mcpToolAccessRules classifies every built-in MCP tool (SEC-019). The
// collection is read from the arguments — collection, source_collection,
// collections, target_collections — after alias resolution. A custom tool is
// gated as the built-in action it wraps.
//
// TestEveryMCPToolIsClassified walks mcpBuiltinTools and fails on a tool
// missing here.
var mcpToolAccessRules = map[string]accessRule{
	// Documents.
	"add_document":           ruleWrite,
	"add_documents_batch":    ruleWrite,
	"update_document":        ruleWrite,
	"delete_document":        ruleWrite,
	"delete_documents_batch": ruleWrite,
	"delete_collection":      ruleWrite,
	"truncate_revisions":     ruleWrite,
	"restore_revision":       ruleWrite,
	"import_url":             ruleWrite,
	"set_ttl":                ruleWrite,
	"ingest_documents":       ruleWrite,
	// INT-023: refreshes the sync rules writing to the collection, as
	// POST /v1/sync/refresh; run_automation stays admin.
	"sync_refresh":       ruleWrite,
	"upload_file":        ruleWrite,
	"bulk_ingest_submit": ruleWrite,
	"delete_where":       ruleWrite, // a dry run too: the tool has no read-only path
	"update_where":       ruleWrite,
	"set_ttl_where":      ruleWrite,
	"get_document_meta":  ruleRead,
	"get_meta_keys":      ruleRead,
	"get_checksum":       ruleRead,
	"list_revisions":     ruleRead,
	"export_documents":   ruleRead,
	"validate_document":  ruleRead,
	"wordpress_publish":  ruleRead, // publishes a document of the collection

	// Search.
	"search_documents":    ruleRead,
	"semantic_search":     ruleRead,
	"full_text_search":    ruleRead,
	"hybrid_search":       ruleRead,
	"cross_search":        ruleCross,
	"autocomplete":        ruleRead,
	"aggregate":           ruleRead,
	"classify_document":   ruleRead,
	"find_duplicates":     ruleRead,
	"code_graph":          ruleRead,
	"code_symbol":         ruleRead,
	"code_search":         ruleRead,
	"search_advisor":      ruleRead,
	"get_indexing_status": {class: accessCollection, op: PermRead, serverWide: collectionInBody}, // none named: the server's queue
	"geo_search":          ruleRead,
	"geo_within":          ruleRead,
	"geo_polygon":         ruleRead,
	"run_eval":            ruleRead,
	"add_eval_query":      ruleWrite,
	"bulk_ingest_list":    {class: accessCollection, op: PermRead, serverWide: collectionInBody}, // none named: every job
	"dicom_timeline":      ruleRead,
	"dicom_image":         ruleRead,
	"dicom_measure":       ruleRead,
	"dicom_compare":       ruleRead,
	"dicom_review":        ruleRead,
	"dicom_report":        ruleRead,
	"dicom_segment":       ruleWrite,
	"dicom_organs":        ruleWrite,
	"dicom_segmenter":     ruleRead, "dicom_segmenter_job": ruleRead,
	"dicom_segmenter_run": ruleWrite, "dicom_segmenter_cancel": ruleWrite,
	"dicom_spine":            ruleRead,
	"dicom_spine_compare":    ruleRead,
	"dicom_aorta":            ruleRead,
	"dicom_aorta_compare":    ruleRead,
	"dicom_body":             ruleRead,
	"dicom_body_compare":     ruleRead,
	"dicom_wall":             ruleRead,
	"dicom_wall_compare":     ruleRead,
	"dicom_bowel":            ruleRead,
	"dicom_bowel_compare":    ruleRead,
	"dicom_vessels":          ruleRead,
	"dicom_vessels_compare":  ruleRead,
	"dicom_appendix":         ruleRead,
	"dicom_appendix_compare": ruleRead,
	"dicom_entheses":         ruleRead,
	"dicom_entheses_compare": ruleRead,
	"dicom_history":          ruleRead,
	"dicom_hypotheses":       ruleRead,

	// Reference collections, every one of them unless some are named.
	"reference_search":       referenceRule,
	"reference_symbol":       referenceRule,
	"reference_examples":     referenceRule,
	"reference_dependencies": referenceRule,

	// Collection settings.
	"vector_reindex":        ruleWrite,
	"fts_reindex":           ruleWrite,
	"set_schema":            ruleWrite,
	"delete_schema":         ruleWrite,
	"get_schema":            ruleRead,
	"list_synonyms":         ruleRead,
	"add_synonym":           ruleWrite,
	"delete_synonym":        ruleWrite,
	"list_stopwords":        ruleRead,
	"add_stopwords":         ruleWrite,
	"delete_stopwords":      ruleWrite,
	"get_collection_config": ruleRead,
	"set_collection_config": ruleWrite,
	"register_webhook":      {class: accessCollection, op: PermWrite, serverWide: collectionInBody}, // its collection, "*" when none
	"list_curation_rules":   {class: accessCollection, op: PermRead, serverWide: collectionInBody},  // none named: every rule
	"create_curation_rule":  ruleWrite,

	// Every collection at once (none of these filters by tenant), or a job,
	// hook or rule looked up by id.
	"get_stats":               ruleAllRead,
	"vector_stats":            ruleAllRead,
	"geo_stats":               ruleAllRead,
	"list_schemas":            ruleAllRead,
	"list_collection_configs": ruleAllRead,
	"get_gain":                ruleAllRead,
	"corpus_list":             ruleAllListing, // as GET /v1/corpus: filtered to the tenant
	"bulk_ingest_status":      ruleAllRead,
	"bulk_ingest_cancel":      ruleAllWrite,
	"delete_webhook":          ruleAllWrite,
	"update_curation_rule":    ruleAllWrite,
	"delete_curation_rule":    ruleAllWrite,

	// Chat conversations (#405): authorized in the direct client, which knows
	// the chat collection of the caller's tenant.
	"chat_conversation_list": ruleHandler,
	"chat_conversation_get":  ruleHandler,

	// The memory store.
	"memory_start_session":   memoryRule(PermWrite),
	"memory_add_message":     memoryRule(PermWrite),
	"memory_summarize":       memoryRule(PermWrite),
	"memory_recall":          memoryRule(PermRead),
	"memory_list_sessions":   memoryRule(PermRead),
	"memory_session_history": memoryRule(PermRead),

	// No collection data.
	"fts_languages":        ruleAuthenticated,
	"geo_encode":           ruleAuthenticated,
	"geo_decode":           ruleAuthenticated,
	"chat_scenario_list":   ruleAuthenticated, // #403: filtered to what the caller may read
	"chat_scenario_get":    ruleHandler,       // #403: the scenario's collections, checked when it is read
	"feature_list":         ruleAuthenticated, // GO-049: as GET /v1/features
	"wordpress_set_status": ruleAuthenticated, // a post on the WordPress site, not in MDDB

	// Global administration.
	"create_backup":        ruleAdmin,
	"restore_backup":       ruleAdmin,
	"corpus_install":       ruleAdmin, // as POST /v1/corpus/install
	"corpus_remove":        ruleAdmin, // as POST /v1/corpus/remove
	"chat_scenario_put":    ruleAdmin, // #403: as PUT /v1/chat/scenarios/{name}
	"chat_scenario_delete": ruleAdmin, // #403: as DELETE /v1/chat/scenarios/{name}
	"feature_set":          ruleAdmin, // GO-049: as PUT /v1/features/{name}
	"chat_skill_list":      ruleAdmin, // #404: a skill's text is part of system prompts, so reads are admin too
	"chat_skill_get":       ruleAdmin,
	"chat_skill_put":       ruleAdmin,
	"chat_skill_delete":    ruleAdmin,
	// MCP-005: credentials of external MCP servers, names only in a listing.
	"chat_mcp_secret_list":   ruleAdmin,
	"chat_mcp_secret_put":    ruleAdmin,
	"chat_mcp_secret_delete": ruleAdmin,
	"chat_log_list":          ruleAdmin, // #406: every user's turns, as GET /v1/chat/log
	"chat_gaps":              ruleAdmin,
	"list_webhooks":          ruleAdmin,
	"list_automation":        ruleAdmin,
	"create_automation":      ruleAdmin,
	"get_automation":         ruleAdmin,
	"update_automation":      ruleAdmin,
	"delete_automation":      ruleAdmin,
	"test_automation":        ruleAdmin,
	"get_automation_logs":    ruleAdmin,
	"run_automation":         ruleAdmin,
}

// referenceRule reads the named collections, or every reference collection.
var referenceRule = accessRule{class: accessCollection, op: PermRead, fallback: []string{rolePrefix + CodeRoleReference},
	serverWide: collectionInList, roles: true}

// authorizeTool applies a tool's rule to its arguments. A custom tool passes
// here and is gated as the action it calls, in the same context — so under
// the same key scope. A call without the main auth's claims came in on an MCP
// API key or over stdio: an unscoped key and stdio are limited by toolsets
// only (MCP-003), a scoped key by its scope as well (#439, mcp_key_scope.go).
func (s *Server) authorizeTool(ctx context.Context, name string, args map[string]any) error {
	rule, builtin := mcpToolAccessRules[name]
	if !builtin {
		if _, known := mcpToolGroup[name]; !known {
			return nil // a custom tool, or an unknown one the dispatcher refuses
		}
	}
	return s.authorizeMCP(ctx, name, rule, rule.heldTo(toolRequestNames(args)))
}

// authorizeResource applies the rule of a resource URI: a document or a
// search reads its collection, the statistics read every collection.
func (s *Server) authorizeResource(ctx context.Context, u *url.URL) error {
	path := mcpResourcePath(u)
	switch {
	case u.Scheme == "mddb" && path == "health":
		return s.authorizeMCP(ctx, "", ruleAuthenticated, nil)
	case u.Scheme == "mddb" && path == "stats":
		return s.authorizeMCP(ctx, "", ruleAllRead, nil)
	case u.Scheme == "mddb" || u.Scheme == "mddb-search":
		return s.authorizeMCP(ctx, "", ruleRead, []string{strings.SplitN(path, "/", 2)[0]})
	}
	return nil // an unsupported scheme, refused by the reader
}

// admitTool applies the tenant's and the credential's request limits (GO-054)
// to a tool of a collection, on a server the tools run in.
func (s *MCPToolServer) admitTool(ctx context.Context, name string) (context.Context, func(), error) {
	dc, ok := s.client.(*DirectClient)
	rule := mcpToolAccessRules[name]
	if !ok || dc.server == nil || rule.class != accessCollection {
		return ctx, noRelease, nil
	}
	ctx, release, err := dc.server.admitRequest(ctx, rule.op)
	if err != nil {
		return ctx, release, fmt.Errorf("tool %q: %w", name, err)
	}
	return ctx, release, nil
}

// authorizeMCP applies a rule to an MCP call: by RBAC when it carries the
// main auth's claims, by the key's scope when it came on a scoped MCP API key,
// and not at all otherwise (see authorizeTool). tool names the built-in tool,
// "" for a resource or a handler's own check.
func (s *Server) authorizeMCP(ctx context.Context, tool string, rule accessRule, names []string) error {
	if _, ok := GetClaimsFromContext(ctx); !ok {
		return s.authorizeKeyScope(ctx, tool, rule, names)
	}
	return s.authorize(ctx, rule, names)
}
