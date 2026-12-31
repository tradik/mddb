package main

// httpAccessRules classifies every HTTP route pattern the server registers,
// on the API listener and the MCP listener (SEC-019). The gate applies the
// rule before the handler runs; the collection is read from the query string
// (collection, collections) and from the JSON body (collection,
// sourceCollection, collections, targetCollections), all of them checked. On
// a collection rule the body is a single JSON object whatever its
// Content-Type says; a route that takes a file or another format is
// ruleHandler and authorizes the collection itself.
//
// TestEveryHTTPRouteIsClassified fails when a registered pattern is missing
// here, and a missing pattern is refused at run time while auth is on.
var httpAccessRules = map[string]accessRule{
	// Probes and login.
	"/health":                        rulePublic,
	"/v1/health":                     rulePublic,
	"/v1/auth/login":                 rulePublic,
	"/metrics":                       ruleAuthenticated, // public only with MDDB_METRICS_PUBLIC=true (the auth middleware's list)
	"/v1/endpoints":                  ruleAuthenticated,
	"/v1/system/info":                ruleAuthenticated,
	"/v1/config":                     ruleAuthenticated,
	"/v1/mcp/config":                 ruleAuthenticated,
	"/v1/compliance-status":          ruleAuthenticated,
	"/v1/replication/status":         ruleAuthenticated,
	"/v1/fts-languages":              ruleAuthenticated,
	"/v1/chat/scenarios":             ruleAuthenticated, // #403: the list is filtered to what the caller may read
	"/v1/dicom/collections":          ruleAuthenticated, // the list is filtered to what the caller may read
	"/v1/dicom/hypotheses/scenarios": ruleAuthenticated, // the same for everybody
	"/v1/dicom/references":           ruleAuthenticated, // the same for everybody
	"/v1/vector_stores":              ruleAuthenticated, // #446: the list is filtered to what the caller may read
	"/v1/chat/mcp/call":              ruleAuthenticated, // MCP-005: the scenario's collections, checked when it is read
	"/v1/code-languages":             ruleAuthenticated,
	"/v1/features":                   ruleAuthenticated, // GO-049: the module switches
	"/v1/geo-encode":                 ruleAuthenticated, // arithmetic on the request, no collection
	"/v1/geo-decode":                 ruleAuthenticated,
	"/v1/auth/me":                    ruleAuthenticated, // the caller's own account
	"/v1/auth/api-key":               ruleAuthenticated,
	"/v1/auth/api-keys":              ruleAuthenticated,
	"/v1/auth/api-keys/":             ruleAuthenticated, // the handler refuses another user's key
	"/playground":                    ruleAuthenticated,
	// #450, #451: the request carries its own texts or file and no
	// collection is read or written, like /v1/geo-encode.
	"/v1/rerank":          ruleAuthenticated,
	"/v1/extract/process": ruleAuthenticated,

	// Documents.
	"/v1/add":               ruleWrite,
	"/v1/add-batch":         ruleWrite,
	"/v1/ingest":            ruleWrite,
	"/v1/bulk-ingest-job":   ruleWrite,
	"/v1/update":            ruleWrite,
	"/v1/set-ttl":           ruleWrite,
	"/v1/import-url":        ruleWrite,
	"/v1/delete":            ruleWrite,
	"/v1/delete-batch":      ruleWrite,
	"/v1/delete-collection": ruleWrite,
	"/v1/truncate":          ruleWrite,
	"/v1/revisions/restore": ruleWrite,
	"/v1/get":               ruleRead,
	"/v1/search":            ruleRead,
	"/v1/export":            ruleRead,
	"/v1/doc-meta":          ruleRead,
	"/v1/checksum":          ruleRead,
	"/v1/meta-keys":         ruleRead,
	"/v1/revisions":         ruleRead,
	"/v1/image":             ruleRead,
	"/v1/validate":          ruleRead,
	// The where operations need write unless dryRun; the handler raises the
	// gate's read to write for a real run.
	"/v1/documents:deleteWhere": ruleRead,
	"/v1/documents:updateWhere": ruleRead,
	"/v1/documents:setTTLWhere": ruleRead,

	// Search.
	"/v1/fts":                ruleRead,
	"/v1/vector-search":      ruleRead,
	"/v1/hybrid-search":      ruleRead,
	"/v1/cross-search":       ruleCross, // sourceCollection and every target
	"/v1/autocomplete":       ruleRead,
	"/v1/code-graph":         ruleRead,
	"/v1/symbol":             ruleRead,
	"/v1/classify":           ruleRead,
	"/v1/find-duplicates":    ruleRead,
	"/v1/aggregate":          ruleRead,
	"/v1/vector-projection":  ruleRead,
	"/v1/geo-search":         ruleRead,
	"/v1/geo-within":         ruleRead,
	"/v1/geo-polygon":        ruleRead,
	"/v1/search-advisor":     ruleRead, // the handler also needs write for apply=true
	"/v1/eval":               ruleRead,
	"/v1/temporal/query":     ruleRead,
	"/v1/temporal/hot":       ruleRead,
	"/v1/temporal/histogram": ruleRead,
	"/v1/spell-suggest":      {class: accessCollection, op: PermRead, serverWide: collectionInBody}, // none named: the shared dictionary
	"/v1/spell-cleanup":      {class: accessCollection, op: PermRead, serverWide: collectionInBody},

	// Medical imaging (module dicom): the collection is in the query string
	// of a GET and in the body of a POST.
	"/v1/dicom/timeline": ruleRead,
	"/v1/dicom/image":    ruleRead,
	"/v1/dicom/region":   ruleRead,
	"/v1/dicom/review":   ruleRead,
	"/v1/dicom/report":   ruleRead,
	// With storeMasks these need write permission too (mayStoreDicom).
	"/v1/dicom/spine": ruleRead, "/v1/dicom/aorta": ruleRead, "/v1/dicom/body": ruleRead,
	"/v1/dicom/spine/compare": ruleRead, "/v1/dicom/aorta/compare": ruleRead, "/v1/dicom/body/compare": ruleRead,
	"/v1/dicom/wall": ruleRead, "/v1/dicom/wall/compare": ruleRead, "/v1/dicom/bowel": ruleRead, "/v1/dicom/bowel/compare": ruleRead,
	"/v1/dicom/vessels": ruleRead, "/v1/dicom/vessels/compare": ruleRead,
	"/v1/dicom/appendix": ruleRead, "/v1/dicom/appendix/compare": ruleRead, "/v1/dicom/entheses": ruleRead, "/v1/dicom/entheses/compare": ruleRead,
	"/v1/dicom/measure":   ruleRead,
	"/v1/dicom/compare":   ruleRead,
	"/v1/dicom/surface":   ruleRead,
	"/v1/dicom/segment":   ruleWrite,
	"/v1/dicom/organs":    ruleWrite,
	"/v1/dicom/segmenter": ruleRead, "/v1/dicom/segmenter/job": ruleRead, "/v1/dicom/segmenter/run": ruleWrite, "/v1/dicom/segmenter/cancel": ruleWrite,
	"/v1/dicom/mask/current": ruleWrite,
	"/v1/dicom/describe":     ruleWrite, "/v1/dicom/explain": ruleWrite, "/v1/dicom/explain/approve": ruleWrite,
	"/v1/dicom/explanations": ruleRead,
	"/v1/dicom/facts":        ruleRead, "/v1/dicom/facts/needed": ruleRead, "/v1/dicom/facts/set": ruleWrite, "/v1/dicom/facts/delete": ruleWrite,
	"/v1/dicom/events": ruleRead, "/v1/dicom/events/add": ruleWrite, "/v1/dicom/events/update": ruleWrite, "/v1/dicom/events/delete": ruleWrite,
	"/v1/dicom/history":     ruleRead,
	"/v1/dicom/card":        ruleRead,
	"/v1/dicom/attachments": ruleRead, "/v1/dicom/attachments/delete": ruleWrite,
	// Storing a calculation is a field of the request; the handler checks the
	// permission for it.
	"/v1/dicom/hypotheses": ruleRead, "/v1/dicom/hypotheses/stored": ruleRead,

	// Collection settings: GET reads, the other methods write.
	"/v1/synonyms":  ruleReadWrite,
	"/v1/stopwords": ruleReadWrite,
	"/v1/spell-dictionary": {class: accessCollection, op: PermWrite, serverWide: collectionInBody,
		methods: map[string]accessRule{"GET": {class: accessCollection, op: PermRead, serverWide: collectionInQuery}}},
	"/v1/collection-config": ruleReadWrite,
	// INT-023: refreshes the sync rules writing to the collection named in
	// the body, never another rule.
	"/v1/sync/refresh":   ruleWrite,
	"/v1/eval-queries":   ruleReadWrite,
	"/v1/schema/set":     ruleWrite,
	"/v1/schema/delete":  ruleWrite,
	"/v1/schema/get":     ruleRead,
	"/v1/vector-reindex": ruleWrite,
	"/v1/vector-compact": ruleWrite,
	"/v1/fts-reindex":    ruleWrite,

	// Every collection at once.
	"/v1/stats":              ruleAllListing,
	"/v1/vector-stats":       ruleAllListing,
	"/v1/collection-configs": ruleAllListing,
	"/v1/corpus":             ruleAllListing,
	"/v1/storage": {class: accessCollection, op: PermRead, tenantFiltered: true,
		serverWide: collectionInQuery}, // ?collection narrows it
	"/v1/indexing-status":  {class: accessCollection, op: PermRead, serverWide: collectionInQuery}, // no collection: the server's queue
	"/v1/bulk-ingest-jobs": {class: accessCollection, op: PermRead, serverWide: collectionInQuery}, // no collection: every job
	"/v1/geo-stats":        ruleAllRead,
	"/v1/schema/list":      ruleAllRead,
	"/v1/gain":             ruleAllRead,
	"/v1/webhooks": {class: accessCollection, op: PermWrite, serverWide: collectionInBody, // POST registers on its collection ("*" when none)
		methods: map[string]accessRule{"GET": ruleAdmin}}, // the list shows every hook's URL
	"/v1/webhooks/delete": ruleAllWrite,

	// The memory store: three fixed collections shared by every session.
	"/v1/memory/session":   memoryRule(PermWrite),
	"/v1/memory/message":   memoryRule(PermWrite),
	"/v1/memory/summarize": memoryRule(PermWrite),
	"/v1/memory/recall":    memoryRule(PermRead),
	"/v1/memory/sessions":  memoryRule(PermRead),
	"/v1/memory/history":   memoryRule(PermRead),

	// Authorized in the handler, which alone knows the collection.
	"/v1/upload":                ruleHandler, // multipart form field
	"/v1/import-wiki":           ruleHandler, // multipart form field
	"/v1/dicom/mask":            ruleHandler, // multipart form field
	"/v1/dicom/attachments/add": ruleHandler, // multipart form field
	"/v1/bulk-ingest-job/":      ruleHandler, // the job's collection
	"/v1/vector-reindex/jobs":   ruleHandler, // the jobs' collections
	"/v1/vector-reindex/jobs/":  ruleHandler,
	"/v1/curation":              ruleHandler, // a rule looked up by id
	"/v1/aliases":               ruleHandler, // the alias's old and new collection
	"/v1/aliases/":              ruleHandler,
	"/v1/chat/scenarios/":       ruleHandler, // #403: admin to write, the scenario's collections to read; /access is admin (#441)
	"/v1/features/":             ruleHandler, // GO-049: PUT needs admin, checked in the handler
	"/v1/tenants/":              ruleHandler, // GO-054: a global admin, or for reads the tenant's own admin
	"/v1/chat/conversations":    ruleHandler, // the chat collection of the caller's tenant (#405)
	"/v1/chat/conversations/":   ruleHandler,
	"/v1/web-search":            ruleHandler, // #449: every collection the caller may read, or the URL's, checked one by one
	"/v1/events":                ruleHandler, // each event is filtered by permission
	"/events":                   ruleHandler,
	"/graphql":                  ruleHandler, // per field: graphqlAccessRules
	"/es":                       ruleHandler, // the index in the path (INT-019)
	"/es/":                      ruleHandler,
	"/v1/vector_stores/":        ruleHandler, // #446: the collection is the {id} in the path
	"/qdrant":                   ruleHandler, // the collection in the path (#447)
	"/qdrant/":                  ruleHandler,
	"/tools/call":               ruleHandler, // per tool: mcpToolAccessRules
	"/resources/read":           ruleHandler, // per resource: mcpResourceRule
	"/sse":                      ruleHandler, // JSON-RPC, per tool and resource
	"/message":                  ruleHandler,
	"/mcp":                      ruleHandler,
	"/tools":                    ruleAuthenticated,
	"/resources":                ruleAuthenticated,

	// Global administration.
	"/v1/backup":                        ruleAdmin,
	"/v1/tenants":                       ruleAdmin, // GO-054: every tenant's limits and usage
	"/v1/replication/promote":           ruleAdmin, // GO-051
	"/v1/replication/demote":            ruleAdmin,
	"/v1/placement":                     ruleAdmin, // GO-052: the map names every collection
	"/v1/placement/move":                ruleAdmin,
	"/v1/restore":                       ruleAdmin,
	"/v1/backups":                       ruleAdmin, // FE-024: the backup files and their downloads
	"/v1/backups/":                      ruleAdmin,
	"/v1/geo-reindex":                   ruleAdmin,
	"/v1/embedding-configs":             ruleAdmin,
	"/v1/chat/skills":                   ruleAdmin, // #404: a skill's text is part of system prompts, so reads are admin too
	"/v1/chat/skills/":                  ruleAdmin,
	"/v1/chat/mcp-secrets":              ruleAdmin, // MCP-005: write-only credentials of external MCP servers
	"/v1/forge-tokens":                  ruleAdmin, // INT-023: host → the stored secret a sync reads with
	"/v1/chat/mcp-secrets/":             ruleAdmin,
	"/v1/chat/mcp/inspect":              ruleAdmin,
	"/v1/chat/log":                      ruleAdmin, // #406: every user's turns
	"/v1/chat/log/export":               ruleAdmin,
	"/v1/chat/gaps":                     ruleAdmin,
	"/v1/embedding-configs/":            ruleAdmin,
	"/v1/embedding-configs/set-default": ruleAdmin,
	"/v1/audit":                         ruleAdmin,
	"/v1/audit/exporters":               ruleAdmin,
	"/v1/encryption/status":             ruleAdmin,
	"/v1/encryption/rotate":             ruleAdmin,
	"/v1/encryption/jobs":               ruleAdmin,
	"/v1/encryption/jobs/":              ruleAdmin,
	"/v1/automation":                    ruleAdmin,
	"/v1/automation/":                   ruleAdmin,
	"/v1/automation-logs":               ruleAdmin,
	"/v1/corpus/build":                  ruleAdmin,
	"/v1/corpus/install":                ruleAdmin,
	"/v1/corpus/inspect":                ruleAdmin, // FE-022
	"/v1/corpus/remove":                 ruleAdmin,
	"/v1/training/profiles":             ruleAdmin, // a run starts a process on the server
	"/v1/training/datasets":             ruleAdmin,
	"/v1/training/datasets/":            ruleAdmin,
	"/v1/training/jobs":                 ruleAdmin,
	"/v1/training/jobs/":                ruleAdmin,
	"/v1/mcp/keys":                      ruleAdmin,
	"/v1/mcp/keys/disable":              ruleAdmin,
	"/v1/admin/diagnose":                ruleAdmin, // OPS-025
	"/v1/auth/register":                 ruleAdmin,
	"/v1/auth/permissions":              ruleAdmin,
	"/v1/auth/users":                    ruleAdmin,
	"/v1/auth/users/":                   ruleAdmin,
	"/v1/auth/groups":                   ruleAdmin,
	"/v1/auth/groups/":                  ruleAdmin,
	"/v1/auth/group-permissions":        ruleAdmin,
	"/debug/pprof/":                     ruleAdmin,
	"/debug/pprof/cmdline":              ruleAdmin,
	"/debug/pprof/profile":              ruleAdmin,
	"/debug/pprof/symbol":               ruleAdmin,
	"/debug/pprof/trace":                ruleAdmin,
}

// memoryCollections are the collections the memory store keeps.
var memoryCollections = []string{memorySessionsCollection, memoryMessagesCollection, memorySummariesCollection}

// memoryRule needs op on every memory collection: a session's messages and
// summaries are read and written together, and recall searches all of them.
func memoryRule(op PermissionType) accessRule {
	return accessRule{class: accessCollection, op: op, fixed: memoryCollections}
}
