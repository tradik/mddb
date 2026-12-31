package main

// grpcAccessRules classifies every gRPC method by its short name, for the
// services in mddb.proto (SEC-019). The collection is read from the request
// message: collection, source_collection, collections and
// target_collections, as alias resolution reads them.
//
// TestEveryGRPCMethodIsClassified walks the service descriptors and fails on a
// method missing here.
var grpcAccessRules = map[string]accessRule{
	// Documents.
	"/mddb.MDDB/Add":              ruleWrite,
	"/mddb.MDDB/AddBatch":         ruleWrite,
	"/mddb.MDDB/UpdateBatch":      ruleWrite,
	"/mddb.MDDB/DeleteBatch":      ruleWrite,
	"/mddb.MDDB/Ingest":           ruleWrite,
	"/mddb.MDDB/UpdateDocument":   ruleWrite,
	"/mddb.MDDB/DeleteDocument":   ruleWrite,
	"/mddb.MDDB/DeleteCollection": ruleWrite,
	"/mddb.MDDB/Truncate":         ruleWrite,
	"/mddb.MDDB/ImportURL":        ruleWrite,
	"/mddb.MDDB/SetTTL":           ruleWrite,
	"/mddb.MDDB/RestoreRevision":  ruleWrite,
	"/mddb.MDDB/Get":              ruleRead,
	"/mddb.MDDB/Search":           ruleRead,
	"/mddb.MDDB/Export":           ruleRead,
	"/mddb.MDDB/GetDocumentMeta":  ruleRead,
	"/mddb.MDDB/GetMetaKeys":      ruleRead,
	"/mddb.MDDB/GetChecksum":      ruleRead,
	"/mddb.MDDB/ListRevisions":    ruleRead,
	"/mddb.MDDB/ValidateDocument": ruleRead,
	// Need write unless dry_run; the method raises the gate's read.
	"/mddb.MDDB/DeleteWhere": ruleRead,
	"/mddb.MDDB/UpdateWhere": ruleRead,
	"/mddb.MDDB/SetTTLWhere": ruleRead,

	// Search.
	"/mddb.MDDB/VectorSearch":      ruleRead,
	"/mddb.MDDB/HybridSearch":      ruleRead,
	"/mddb.MDDB/FTS":               ruleRead,
	"/mddb.MDDB/CrossSearch":       ruleCross,
	"/mddb.MDDB/FindDuplicates":    ruleRead,
	"/mddb.MDDB/GeoSearch":         ruleRead,
	"/mddb.MDDB/GeoWithin":         ruleRead,
	"/mddb.MDDB/Classify":          ruleRead,
	"/mddb.MDDB/SearchAdvisor":     ruleRead, // the method also needs write to apply
	"/mddb.MDDB/GetIndexingStatus": ruleRead,
	"/mddb.MDDB/CodeSymbol":        ruleRead,
	"/mddb.MDDB/RunEval":           ruleRead,
	"/mddb.MDDB/ListEvalQueries":   ruleRead,
	"/mddb.MDDB/TemporalQuery":     ruleRead,
	"/mddb.MDDB/TemporalHot":       ruleRead,
	"/mddb.MDDB/SpellSuggest":      ruleRead,
	"/mddb.MDDB/SpellCleanup":      ruleRead,
	"/mddb.MDDB/AddEvalQuery":      ruleWrite,
	"/mddb.MDDB/DeleteEvalQuery":   ruleWrite,

	// Collection settings.
	"/mddb.MDDB/VectorReindex":       ruleWrite,
	"/mddb.MDDB/FTSReindex":          ruleWrite,
	"/mddb.MDDB/GeoReindex":          ruleWrite,
	"/mddb.MDDB/SetSchema":           ruleWrite,
	"/mddb.MDDB/DeleteSchema":        ruleWrite,
	"/mddb.MDDB/GetSchema":           ruleRead,
	"/mddb.MDDB/ListSynonyms":        ruleRead,
	"/mddb.MDDB/AddSynonym":          ruleWrite,
	"/mddb.MDDB/DeleteSynonym":       ruleWrite,
	"/mddb.MDDB/ListStopwords":       ruleRead,
	"/mddb.MDDB/AddStopwords":        ruleWrite,
	"/mddb.MDDB/DeleteStopwords":     ruleWrite,
	"/mddb.MDDB/GetCollectionConfig": ruleRead,
	"/mddb.MDDB/SetCollectionConfig": ruleWrite,
	"/mddb.MDDB/RegisterWebhook":     ruleWrite, // its collection, "*" when none
	"/mddb.MDDB/ListCurationRules":   ruleRead,  // none named: every rule

	// A curation rule is looked up by id; the method checks its collection.
	"/mddb.MDDB/CreateCurationRule": ruleHandler,
	"/mddb.MDDB/UpdateCurationRule": ruleHandler,
	"/mddb.MDDB/DeleteCurationRule": ruleHandler,

	// Every collection at once.
	"/mddb.MDDB/ListSchemas":           ruleAllListing,
	"/mddb.MDDB/ListCollectionConfigs": ruleAllListing,
	"/mddb.MDDB/ListCorpusPacks":       ruleAllListing, // as GET /v1/corpus
	"/mddb.MDDB/GeoStats":              ruleAllRead,
	"/mddb.MDDB/GetGain":               ruleAllRead,
	"/mddb.MDDB/DeleteWebhook":         ruleAllWrite,

	// No collection data.
	"/mddb.MDDB/FTSLanguages": ruleAuthenticated,
	"/mddb.MDDB/GeoEncode":    ruleAuthenticated,
	"/mddb.MDDB/GeoDecode":    ruleAuthenticated,
	// Chat scenarios (#403): the list is filtered to what the caller may
	// read, and a read by name checks the scenario's collections itself.
	"/mddb.MDDB/ListChatScenarios":     ruleAuthenticated,
	"/mddb.MDDB/GetChatScenario":       ruleHandler,
	"/mddb.MDDB/GetChatScenarioPrompt": ruleHandler,
	"/mddb.MDDB/ListFeatures":          ruleAuthenticated, // GO-049: as GET /v1/features
	"/mddb.MDDB/CallChatMcpTool":       ruleAuthenticated, // MCP-005: the scenario's collections, checked when it is read

	// Global administration.
	"/mddb.MDDB/Backup":            ruleAdmin,
	"/mddb.MDDB/Restore":           ruleAdmin,
	"/mddb.MDDB/Stats":             ruleAdmin,
	"/mddb.MDDB/VectorStats":       ruleAdmin,
	"/mddb.MDDB/ListWebhooks":      ruleAdmin,
	"/mddb.MDDB/ListAutomation":    ruleAdmin,
	"/mddb.MDDB/CreateAutomation":  ruleAdmin,
	"/mddb.MDDB/GetAutomation":     ruleAdmin,
	"/mddb.MDDB/UpdateAutomation":  ruleAdmin,
	"/mddb.MDDB/DeleteAutomation":  ruleAdmin,
	"/mddb.MDDB/TestAutomation":    ruleAdmin,
	"/mddb.MDDB/GetAutomationLogs": ruleAdmin,
	"/mddb.MDDB/RunAutomation":     ruleAdmin,
	// Corpus packs (#378), as /v1/corpus/install, /remove and /build.
	"/mddb.MDDB/InstallCorpusPack": ruleAdmin,
	"/mddb.MDDB/RemoveCorpusPack":  ruleAdmin,
	"/mddb.MDDB/BuildCorpusPack":   ruleAdmin,
	// Chat scenarios (#403), as PUT and DELETE /v1/chat/scenarios/{name}.
	"/mddb.MDDB/PutChatScenario":    ruleAdmin,
	"/mddb.MDDB/DeleteChatScenario": ruleAdmin,
	// Chat skills (#404), as /v1/chat/skills: a skill's text is part of
	// system prompts, so reads are admin too.
	"/mddb.MDDB/ListChatSkills":     ruleAdmin,
	"/mddb.MDDB/GetChatSkill":       ruleAdmin,
	"/mddb.MDDB/PutChatSkill":       ruleAdmin,
	"/mddb.MDDB/DeleteChatSkill":    ruleAdmin,
	"/mddb.MDDB/ImportChatSkill":    ruleAdmin,
	"/mddb.MDDB/UpdateChatSkill":    ruleAdmin,
	"/mddb.MDDB/GetChatSkillUsedBy": ruleAdmin,
	// GO-049, as PUT /v1/features/{name}.
	"/mddb.MDDB/SetFeature": ruleAdmin,
	// External MCP servers of the chat (MCP-005), as /v1/chat/mcp-secrets and
	// /v1/chat/mcp/inspect: the credentials are admin only.
	"/mddb.MDDB/ListChatMcpSecrets":   ruleAdmin,
	"/mddb.MDDB/PutChatMcpSecret":     ruleAdmin,
	"/mddb.MDDB/DeleteChatMcpSecret":  ruleAdmin,
	"/mddb.MDDB/InspectChatMcpServer": ruleAdmin,

	// Chat conversations (#405) authorize themselves, as /v1/chat/conversations:
	// the collection is the chat collection of the caller's tenant.
	"/mddb.MDDB/CreateChatConversation":         ruleHandler,
	"/mddb.MDDB/ListChatConversations":          ruleHandler,
	"/mddb.MDDB/GetChatConversation":            ruleHandler,
	"/mddb.MDDB/AppendChatMessages":             ruleHandler,
	"/mddb.MDDB/EndChatConversation":            ruleHandler,
	"/mddb.MDDB/DeleteChatConversation":         ruleHandler,
	"/mddb.MDDB/DeleteChatConversationsForUser": ruleHandler,
	"/mddb.MDDB/ExportChatConversations":        ruleHandler,
	"/mddb.MDDB/RateChatMessage":                ruleHandler, // #406: as an append
	// The conversation log (#406): every user's turns.
	"/mddb.MDDB/ListChatLog":  ruleAdmin,
	"/mddb.MDDB/ListChatGaps": ruleAdmin,

	// Replication authorizes itself: a replication secret, a verified mTLS
	// certificate or an administrator (authorizeReplication, SEC-001).
	"/mddb.MDDBReplication/RequestSnapshot":   ruleHandler,
	"/mddb.MDDBReplication/StreamBinlog":      ruleHandler,
	"/mddb.MDDBReplication/ReplicationStatus": ruleHandler,
	"/mddb.MDDBReplication/AcknowledgeLSN":    ruleHandler,
	// Elections (GO-051), authorised the same way.
	"/mddb.MDDBReplication/RequestVote": ruleHandler,
	"/mddb.MDDBReplication/Heartbeat":   ruleHandler,
	"/mddb.MDDBReplication/StepDown":    ruleHandler,
	// GO-052: the placement between nodes, authorised like replication.
	"/mddb.MDDBReplication/GetPlacement": ruleHandler, "/mddb.MDDBReplication/PushPlacement": ruleHandler,
	"/mddb.MDDBReplication/PinCollections": ruleHandler, "/mddb.MDDBReplication/ExportKeys": ruleHandler,
	"/mddb.MDDBReplication/ImportCollection": ruleHandler, "/mddb.MDDBReplication/FenceCollection": ruleHandler,

	// Server reflection, for grpcurl: the schema, no data.
	"/grpc.reflection.v1.ServerReflection/ServerReflectionInfo":      ruleAuthenticated,
	"/grpc.reflection.v1alpha.ServerReflection/ServerReflectionInfo": ruleAuthenticated,
}
