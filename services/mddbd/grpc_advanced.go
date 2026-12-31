package main

import (
	"context"
	"errors"
	"mddb/internal/storage"
	proto "mddb/proto"

	json "mddb/internal/jsonx"

	bolt "go.etcd.io/bbolt"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// automationNotInitialized is the error every automation call returns on a
// server started without an automation manager.
const automationNotInitialized = "automation not initialized"

// automationRuleToProto converts internal AutomationRule to proto.
func automationRuleToProto(r *AutomationRule) *proto.AutomationRuleProto {
	p := &proto.AutomationRuleProto{
		Id:               r.ID,
		Type:             r.Type,
		Name:             r.Name,
		Enabled:          r.Enabled,
		CreatedAt:        r.CreatedAt,
		UpdatedAt:        r.UpdatedAt,
		Url:              r.URL,
		Method:           r.Method,
		Headers:          r.Headers,
		Collection:       r.Collection,
		SearchType:       r.SearchType,
		Query:            r.Query,
		Threshold:        r.Threshold,
		WebhookId:        r.WebhookID,
		Events:           r.Events,
		SentimentEnabled: r.SentimentEnabled,
		SentimentMin:     r.SentimentMin,
		SentimentMax:     r.SentimentMax,
		ConditionLogic:   r.ConditionLogic,
		Schedule:         r.Schedule,
		TriggerId:        r.TriggerID,
		LastRun:          r.LastRun,
		NextRun:          r.NextRun,
		Backup:           backupActionToProto(r.Backup),
		Sync:             syncActionToProto(r.Sync),
		LastResult:       automationRunResultToProto(r.LastResult),
	}
	if r.SearchParams != nil {
		if b, err := json.Marshal(r.SearchParams); err == nil {
			p.SearchParamsJson = string(b)
		}
	}
	return p
}

// protoToAutomationRule converts proto to internal AutomationRule.
func protoToAutomationRule(p *proto.AutomationRuleProto) AutomationRule {
	r := AutomationRule{
		ID:               p.Id,
		Type:             p.Type,
		Name:             p.Name,
		Enabled:          p.Enabled,
		CreatedAt:        p.CreatedAt,
		UpdatedAt:        p.UpdatedAt,
		URL:              p.Url,
		Method:           p.Method,
		Headers:          p.Headers,
		Collection:       p.Collection,
		SearchType:       p.SearchType,
		Query:            p.Query,
		Threshold:        p.Threshold,
		WebhookID:        p.WebhookId,
		Events:           p.Events,
		SentimentEnabled: p.SentimentEnabled,
		SentimentMin:     p.SentimentMin,
		SentimentMax:     p.SentimentMax,
		ConditionLogic:   p.ConditionLogic,
		Schedule:         p.Schedule,
		TriggerID:        p.TriggerId,
		LastRun:          p.LastRun,
		NextRun:          p.NextRun,
		Backup:           backupActionFromProto(p.GetBackup()),
		Sync:             syncActionFromProto(p.GetSync()),
	}
	if p.SearchParamsJson != "" {
		var sp map[string]interface{}
		if err := json.Unmarshal([]byte(p.SearchParamsJson), &sp); err == nil {
			r.SearchParams = sp
		}
	}
	return r
}

// backupActionToProto converts a cron rule's backup action (OPS-023) for the
// wire. The rule comes from the AutomationManager already redacted, so the
// storage config carries secretKeySet and no secret; storageConfigToProto
// withholds the secret either way.
func backupActionToProto(a *BackupAction) *proto.BackupActionProto {
	if a == nil {
		return nil
	}
	return &proto.BackupActionProto{
		Target:        a.Target,
		Path:          a.Path,
		Bucket:        a.Bucket,
		Prefix:        a.Prefix,
		Keep:          clampInt32(a.Keep),
		Collections:   a.Collections,
		StorageConfig: storageConfigToProto(a.StorageConfig),
	}
}

// backupActionFromProto converts an incoming backup action. Validation and the
// defaults are BackupAction.normalize's, and an empty secret on an update is
// filled from the stored rule by carryOverBackup — both run inside the
// AutomationManager, the same code a REST write goes through.
func backupActionFromProto(p *proto.BackupActionProto) *BackupAction {
	if p == nil {
		return nil
	}
	return &BackupAction{
		Target:        p.GetTarget(),
		Path:          p.GetPath(),
		Bucket:        p.GetBucket(),
		Prefix:        p.GetPrefix(),
		Keep:          int(p.GetKeep()),
		Collections:   p.GetCollections(),
		StorageConfig: storageConfigFromProto(p.GetStorageConfig(), nil),
	}
}

// syncActionToProto converts a cron rule's sync action (INT-022) for the
// wire; like a backup's, the storage config never carries the secret.
func syncActionToProto(a *SyncAction) *proto.SyncActionProto {
	if a == nil {
		return nil
	}
	return &proto.SyncActionProto{
		Source:         a.Source,
		Collection:     a.Collection,
		Lang:           a.Lang,
		Url:            a.URL,
		Urls:           a.URLs,
		Bucket:         a.Bucket,
		Prefix:         a.Prefix,
		StorageConfig:  storageConfigToProto(a.StorageConfig),
		Prune:          a.Prune,
		MaxDocuments:   clampInt32(a.MaxDocuments),
		MaxBytes:       a.MaxBytes,
		Ref:            a.Ref,
		Include:        a.Include,
		Exclude:        a.Exclude,
		Forge:          a.Forge,
		TokenSecretRef: a.TokenSecretRef,
		HookSecretRef:  a.HookSecretRef,
		Adopt:          a.Adopt,
		State:          a.State,
		Since:          a.Since,
		Comments:       a.Comments,
		RepositoryFrom: a.RepositoryFrom,
	}
}

// syncActionFromProto converts an incoming sync action; validation, the
// defaults and the kept secret are the AutomationManager's, as for REST.
func syncActionFromProto(p *proto.SyncActionProto) *SyncAction {
	if p == nil {
		return nil
	}
	return &SyncAction{
		Source:        p.GetSource(),
		Collection:    p.GetCollection(),
		Lang:          p.GetLang(),
		URL:           p.GetUrl(),
		URLs:          p.GetUrls(),
		Bucket:        p.GetBucket(),
		Prefix:        p.GetPrefix(),
		StorageConfig: storageConfigFromProto(p.GetStorageConfig(), nil),
		Prune:         p.GetPrune(),
		MaxDocuments:  int(p.GetMaxDocuments()),
		MaxBytes:      p.GetMaxBytes(),
		GitSyncFields: GitSyncFields{Ref: p.GetRef(), Include: p.GetInclude(), Exclude: p.GetExclude(),
			Forge: p.GetForge(), TokenSecretRef: p.GetTokenSecretRef(), HookSecretRef: p.GetHookSecretRef(),
			Adopt: p.GetAdopt(), RepositoryFrom: p.GetRepositoryFrom()},
		IssuesSyncFields: IssuesSyncFields{State: p.GetState(), Since: p.GetSince(), Comments: p.Comments},
	}
}

// ListAutomation implements the ListAutomation RPC.
func (g *GRPCServer) ListAutomation(ctx context.Context, req *proto.ListAutomationRequest) (*proto.ListAutomationResponse, error) {
	if g.server.AuthManager != nil {
		if err := g.server.AuthManager.CheckPermission(ctx, "*", PermAdmin); err != nil {
			return nil, status.Error(codes.PermissionDenied, err.Error())
		}
	}
	if g.server.AutomationManager == nil {
		return nil, status.Error(codes.FailedPrecondition, automationNotInitialized)
	}
	rules := g.server.automationRules(req.GetType(), req.GetCollection())
	protoRules := make([]*proto.AutomationRuleProto, len(rules))
	for i := range rules {
		protoRules[i] = automationRuleToProto(&rules[i])
	}
	return &proto.ListAutomationResponse{Rules: protoRules, Total: safeInt32(len(protoRules))}, nil
}

// CreateAutomation implements the CreateAutomation RPC.
func (g *GRPCServer) CreateAutomation(ctx context.Context, req *proto.CreateAutomationRequest) (*proto.AutomationRuleProto, error) {
	if err := g.checkWritable(); err != nil {
		return nil, err
	}
	if g.server.AuthManager != nil {
		if err := g.server.AuthManager.CheckPermission(ctx, "*", PermAdmin); err != nil {
			return nil, status.Error(codes.PermissionDenied, err.Error())
		}
	}
	if g.server.AutomationManager == nil {
		return nil, status.Error(codes.FailedPrecondition, automationNotInitialized)
	}
	if req.Rule == nil {
		return nil, status.Error(codes.InvalidArgument, "missing rule")
	}
	rule := protoToAutomationRule(req.Rule)
	created, err := g.server.AutomationManager.Create(rule)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if created.Type == "cron" && g.server.CronScheduler != nil {
		g.server.CronScheduler.Reload()
	}
	return automationRuleToProto(created), nil
}

// GetAutomation implements the GetAutomation RPC.
func (g *GRPCServer) GetAutomation(ctx context.Context, req *proto.GetAutomationRequest) (*proto.AutomationRuleProto, error) {
	if g.server.AuthManager != nil {
		if err := g.server.AuthManager.CheckPermission(ctx, "*", PermAdmin); err != nil {
			return nil, status.Error(codes.PermissionDenied, err.Error())
		}
	}
	if g.server.AutomationManager == nil {
		return nil, status.Error(codes.FailedPrecondition, automationNotInitialized)
	}
	if req.Id == "" {
		return nil, status.Error(codes.InvalidArgument, "missing id")
	}
	rule := g.server.AutomationManager.Get(req.Id)
	if rule == nil {
		return nil, status.Error(codes.NotFound, "automation rule not found")
	}
	return automationRuleToProto(rule), nil
}

// UpdateAutomation implements the UpdateAutomation RPC.
func (g *GRPCServer) UpdateAutomation(ctx context.Context, req *proto.UpdateAutomationRequest) (*proto.AutomationRuleProto, error) {
	if err := g.checkWritable(); err != nil {
		return nil, err
	}
	if g.server.AuthManager != nil {
		if err := g.server.AuthManager.CheckPermission(ctx, "*", PermAdmin); err != nil {
			return nil, status.Error(codes.PermissionDenied, err.Error())
		}
	}
	if g.server.AutomationManager == nil {
		return nil, status.Error(codes.FailedPrecondition, automationNotInitialized)
	}
	if req.Id == "" || req.Rule == nil {
		return nil, status.Error(codes.InvalidArgument, "missing id or rule")
	}
	update := protoToAutomationRule(req.Rule)
	updated, err := g.server.AutomationManager.Update(req.Id, update)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if updated.Type == "cron" && g.server.CronScheduler != nil {
		g.server.CronScheduler.Reload()
	}
	return automationRuleToProto(updated), nil
}

// DeleteAutomation implements the DeleteAutomation RPC.
func (g *GRPCServer) DeleteAutomation(ctx context.Context, req *proto.DeleteAutomationRequest) (*proto.DeleteAutomationResponse, error) {
	if err := g.checkWritable(); err != nil {
		return nil, err
	}
	if g.server.AuthManager != nil {
		if err := g.server.AuthManager.CheckPermission(ctx, "*", PermAdmin); err != nil {
			return nil, status.Error(codes.PermissionDenied, err.Error())
		}
	}
	if g.server.AutomationManager == nil {
		return nil, status.Error(codes.FailedPrecondition, automationNotInitialized)
	}
	if req.Id == "" {
		return nil, status.Error(codes.InvalidArgument, "missing id")
	}
	// Check if cron type for scheduler reload
	existing := g.server.AutomationManager.Get(req.Id)
	if err := g.server.AutomationManager.Delete(req.Id); err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}
	if existing != nil && existing.Type == "cron" && g.server.CronScheduler != nil {
		g.server.CronScheduler.Reload()
	}
	return &proto.DeleteAutomationResponse{Status: "deleted", Id: req.Id}, nil
}

// TestAutomation implements the TestAutomation RPC — dry run of a trigger.
func (g *GRPCServer) TestAutomation(ctx context.Context, req *proto.TestAutomationRequest) (*proto.TestAutomationResponse, error) {
	if err := g.permit(ctx, "*", PermAdmin); err != nil {
		return nil, err
	}
	if g.server.AutomationManager == nil {
		return nil, status.Error(codes.FailedPrecondition, automationNotInitialized)
	}
	if req.Id == "" {
		return nil, status.Error(codes.InvalidArgument, "missing id")
	}
	rule := g.server.AutomationManager.Get(req.Id)
	if rule == nil {
		return nil, status.Error(codes.NotFound, "automation rule not found")
	}
	if rule.Type != "trigger" {
		return nil, status.Error(codes.InvalidArgument, "only trigger rules can be tested")
	}

	matches, err := g.server.AutomationManager.RunTrigger(rule)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	protoDocs := g.server.matchedProtoDocs(rule.Collection, matches)
	return &proto.TestAutomationResponse{
		Trigger: automationRuleToProto(rule),
		Matches: protoDocs,
		Total:   safeInt32(len(protoDocs)),
	}, nil
}

// matchedProtoDocs loads the documents a trigger matched in collection; one
// gone or unreadable is left out.
func (s *Server) matchedProtoDocs(collection string, matches []TriggerMatch) []*proto.Document {
	var protoDocs []*proto.Document
	_ = s.DBViewC(collection, func(tx *bolt.Tx) error {
		bDocs := tx.Bucket([]byte("docs"))
		if bDocs == nil {
			return nil
		}
		for _, m := range matches {
			v := bDocs.Get(storage.DocKey(m.Collection, m.DocID))
			if v == nil {
				continue
			}
			d, err := unmarshalDoc(v)
			if err != nil {
				continue
			}
			protoDocs = append(protoDocs, docToProto(d))
		}
		return nil
	})
	return protoDocs
}

// GetAutomationLogs implements the GetAutomationLogs RPC.
func (g *GRPCServer) GetAutomationLogs(ctx context.Context, req *proto.GetAutomationLogsRequest) (*proto.GetAutomationLogsResponse, error) {
	if g.server.AuthManager != nil {
		if err := g.server.AuthManager.CheckPermission(ctx, "*", PermAdmin); err != nil {
			return nil, status.Error(codes.PermissionDenied, err.Error())
		}
	}
	if g.server.AutomationLogStore == nil {
		return nil, status.Error(codes.FailedPrecondition, "automation logs not initialized")
	}

	limit := int(req.Limit)
	if limit <= 0 {
		limit = 50
	}

	logs, nextCursor, err := g.server.AutomationLogStore.List(limit, req.Cursor, req.RuleId, req.Status)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	total, _ := g.server.AutomationLogStore.Count(req.RuleId, req.Status)

	protoLogs := make([]*proto.AutomationLogEntryProto, len(logs))
	for i, l := range logs {
		protoLogs[i] = &proto.AutomationLogEntryProto{
			Id:         l.ID,
			Timestamp:  l.Timestamp,
			RuleId:     l.RuleID,
			RuleName:   l.RuleName,
			RuleType:   l.RuleType,
			WebhookId:  l.WebhookID,
			WebhookUrl: l.WebhookURL,
			Status:     l.Status,
			HttpStatus: safeInt32(l.HTTPStatus),
			DurationMs: l.DurationMs,
			Error:      l.Error,
			Attempt:    safeInt32(l.Attempt),
		}
	}

	return &proto.GetAutomationLogsResponse{
		Logs:       protoLogs,
		Total:      safeInt32(total),
		NextCursor: nextCursor,
		HasMore:    nextCursor != "",
	}, nil
}

// GetCollectionConfig implements the GetCollectionConfig RPC.
func (g *GRPCServer) GetCollectionConfig(ctx context.Context, req *proto.GetCollectionConfigRequest) (*proto.GetCollectionConfigResponse, error) {
	if req.Collection == "" {
		return nil, status.Error(codes.InvalidArgument, "missing collection")
	}
	if g.server.AuthManager != nil {
		if err := g.server.AuthManager.CheckPermission(ctx, req.Collection, PermRead); err != nil {
			return nil, status.Error(codes.PermissionDenied, err.Error())
		}
	}
	if g.server.CollectionManager == nil {
		return nil, status.Error(codes.FailedPrecondition, "collection manager not initialized")
	}
	cfg, found := g.server.CollectionManager.Get(req.Collection)
	resp := &proto.GetCollectionConfigResponse{
		Collection: req.Collection,
		Configured: found,
	}
	if found && cfg != nil {
		// GO-035: every field, secrets masked. See grpc_collection_config.go.
		resp.Config = collectionConfigToProto(cfg)
		resp.Usage = quotaUsageToProto(g.server.quotaUsageReport(req.Collection, cfg.Quota))
	}
	return resp, nil
}

// SetCollectionConfig implements the SetCollectionConfig RPC.
func (g *GRPCServer) SetCollectionConfig(ctx context.Context, req *proto.SetCollectionConfigRequest) (*proto.SetCollectionConfigResponse, error) {
	if err := g.checkWritable(); err != nil {
		return nil, err
	}
	if req.Collection == "" {
		return nil, status.Error(codes.InvalidArgument, "missing collection")
	}
	if err := g.permit(ctx, req.Collection, PermWrite); err != nil {
		return nil, err
	}
	if g.server.CollectionManager == nil {
		return nil, status.Error(codes.FailedPrecondition, "collection manager not initialized")
	}
	if req.MaxRevisions < 0 {
		return nil, status.Error(codes.InvalidArgument, "max_revisions must be >= 0")
	}
	// Merge into the stored config rather than replacing it.
	//
	// CollectionManager.Set writes whatever struct it is handed. Building a
	// fresh struct here erased everything the request did not mention — a
	// client updating an icon silently cleared storageBackend, quantization
	// and, worst of all, Encrypted, whose false value is pushed straight into
	// the encryptor, so the next document in an encrypted collection was
	// written as plaintext.
	//
	// GO-035 closed the proto gap, and the merge stays: a client that omits a
	// field means "leave it alone", not "clear it". That is also why the new
	// booleans carry proto3 presence — without it, closing the gap would have
	// reintroduced the bug through the fields that were just added.
	cfg := &CollectionConfig{}
	if existing, found := g.server.CollectionManager.Get(req.Collection); found && existing != nil {
		*cfg = *existing
	}
	cfg.Type = req.Type
	cfg.Description = req.Description
	cfg.Icon = req.Icon
	cfg.Color = req.Color
	cfg.CustomMeta = req.CustomMeta
	cfg.MaxRevisions = int(req.MaxRevisions)

	// RAG-002: proto3 cannot tell an omitted string from an empty one, so a
	// gRPC client clearing the prompt and one not mentioning it look
	// identical. Treated as "set it", which matches the REST PUT semantics
	// this RPC mirrors — the merge above exists for fields gRPC cannot
	// express at all, not for fields a client chose to leave blank.
	cfg.ResponsePrompt = req.ResponsePrompt
	if err := ValidateResponsePrompt(cfg.ResponsePrompt); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	// GO-035: the fields the proto gained in v2.12.0, each with the same
	// "omitted means leave it alone" rule.
	applyCollectionConfigRequest(cfg, req)
	if err := validateChunking(cfg.Embedding); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if err := cfg.Code.Validate(); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if err := g.applyQuota(ctx, req, cfg); err != nil {
		return nil, err
	}
	if err := g.server.applyRepositoryProto(cfg, req.Repository); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	if err := applyRetrievalProto(cfg, req.Retrieval); err != nil {
		return nil, err
	}

	if err := g.server.CollectionManager.Set(req.Collection, cfg); err != nil {
		return nil, grpcError(codes.Internal, err) // INVALID_ARGUMENT for a reserved name
	}
	return &proto.SetCollectionConfigResponse{Status: "ok", Collection: req.Collection}, nil
}

// applyQuota sets the request's quota on cfg (GO-043): nil leaves the stored
// quota alone; a change needs a global admin.
func (g *GRPCServer) applyQuota(ctx context.Context, req *proto.SetCollectionConfigRequest, cfg *CollectionConfig) error {
	quota := quotaFromProto(req.Quota)
	if quota == nil {
		return nil
	}
	if err := g.server.checkQuotaChange(ctx, req.Collection, quota); err != nil {
		if errors.Is(err, errQuotaAdminOnly) {
			return status.Error(codes.PermissionDenied, err.Error())
		}
		return status.Error(codes.InvalidArgument, err.Error())
	}
	cfg.Quota = quota
	return nil
}

// applyRetrievalProto sets a retrieval profile sent over gRPC on cfg
// (RAG-001): nil means "not sent", which leaves any profile configured over
// REST in place.
func applyRetrievalProto(cfg *CollectionConfig, p *proto.RetrievalProfileProto) error {
	if p == nil {
		return nil
	}
	profile := retrievalProfileFromProto(p)
	if err := profile.Validate(); err != nil {
		return status.Error(codes.InvalidArgument, err.Error())
	}
	cfg.Retrieval = profile
	return nil
}

// ListCollectionConfigs implements the ListCollectionConfigs RPC.
func (g *GRPCServer) ListCollectionConfigs(ctx context.Context, req *proto.ListCollectionConfigsRequest) (*proto.ListCollectionConfigsResponse, error) {
	if g.server.AuthManager != nil {
		if err := g.server.AuthManager.CheckPermission(ctx, "*", PermRead); err != nil {
			return nil, status.Error(codes.PermissionDenied, err.Error())
		}
	}
	if g.server.CollectionManager == nil {
		return nil, status.Error(codes.FailedPrecondition, "collection manager not initialized")
	}
	all := g.server.CollectionManager.ListAll()
	tenant := TenantFromContext(ctx)
	entries := make([]*proto.CollectionConfigEntry, 0, len(all))
	for coll, cfg := range all {
		if !CollectionInTenant(tenant, coll) {
			continue
		}
		entries = append(entries, &proto.CollectionConfigEntry{
			Collection: coll,
			// GO-035: same full, secret-masked rendering as the single-config
			// read. A listing that showed fewer fields than a Get would be its
			// own kind of drift.
			Config: collectionConfigToProto(cfg),
		})
	}
	return &proto.ListCollectionConfigsResponse{Configs: entries, Total: safeInt32(len(entries))}, nil
}

// CrossSearch implements the CrossSearch RPC — cross-collection vector search.
func (g *GRPCServer) CrossSearch(ctx context.Context, req *proto.CrossSearchRequest) (*proto.CrossSearchResponse, error) {
	if err := validateCrossSearchRequest(req); err != nil {
		return nil, err
	}
	// Permission on every collection searched, after "role:" targets expand.
	targets := g.server.expandTargets(req.TargetCollections)
	if err := g.permitCrossSearch(ctx, targets, req.SourceCollection); err != nil {
		return nil, err
	}
	// The cross-search MCP runs (2.18.8): text and hybrid search types,
	// role:reference targets, filter, groupBy, passages and waits.
	res, err := NewDirectClient(g.server).CrossSearch(ctx, &MCPCrossSearchRequest{
		SourceCollection: req.SourceCollection, SourceDocID: req.SourceDocId, Query: req.Query, QueryVector: req.QueryVector,
		TargetCollections: targets, TopK: int(req.TopK), Threshold: req.Threshold, Algorithm: req.Algorithm,
		DistanceMetric: req.DistanceMetric, FilterMeta: metaValuesFromProto(req.FilterMeta), Filter: metaFilterFromProto(req.Filter),
		IncludeContent: req.IncludeContent, GroupBy: groupByOf(req.GroupBy), SearchType: req.SearchType,
		IndexWait:       indexWait(req.WaitForIndexMs, req.WaitForKeys, req.ReadLevel),
		PassageOptions:  passageOptions(req.Format, req.PassageLines, req.PassageTokens),
		PlanOptions:     planOptions(req.Explain, req.LatencyTargetMs),
		FeedbackOptions: feedbackOptions(req.Positive, req.Negative, req.FeedbackMode, req.FeedbackWeight, req.Rocchio),
		ImageOptions:    ImageOptions{IncludeImages: req.IncludeImages},            // RAG-010
		RerankRequest:   RerankRequest{Rerank: rerankOptionsFromProto(req.Rerank)}, // RAG-011
	})
	if err != nil {
		return nil, searchStatus(err)
	}
	return crossSearchToProto(res, targets), nil
}

// validateCrossSearchRequest refuses a cross search without targets, without
// anything to search with, or with a source document but no source collection.
func validateCrossSearchRequest(req *proto.CrossSearchRequest) error {
	switch {
	case len(req.TargetCollections) == 0:
		return status.Error(codes.InvalidArgument, "missing target_collections")
	case req.Query == "" && len(req.QueryVector) == 0 && req.SourceDocId == "":
		return status.Error(codes.InvalidArgument, "one of query, query_vector, or source_doc_id is required")
	case req.SourceDocId != "" && req.SourceCollection == "":
		return status.Error(codes.InvalidArgument, "source_collection required when using source_doc_id")
	}
	return nil
}

// permitCrossSearch checks read permission on every target and on the source
// collection, when one is named.
func (g *GRPCServer) permitCrossSearch(ctx context.Context, targets []string, source string) error {
	if g.server.AuthManager == nil {
		return nil
	}
	for _, coll := range append(append([]string(nil), targets...), source) {
		if coll == "" {
			continue
		}
		if err := g.server.AuthManager.CheckPermission(ctx, coll, PermRead); err != nil {
			return status.Error(codes.PermissionDenied, err.Error())
		}
	}
	return nil
}

// crossSearchToProto renders a cross-search answer: passages when asked for,
// otherwise the ranked results.
func crossSearchToProto(res *MCPCrossSearchResponse, targets []string) *proto.CrossSearchResponse {
	if res.Passages != nil {
		return &proto.CrossSearchResponse{Passages: passagesOf(res.Passages), Total: safeInt32(res.Passages.Total),
			TargetCollections: targets, Indexing: indexWaitToProto(res.Passages.Indexing),
			LimitCapped: res.LimitCapped, Limit: safeInt32(res.Limit),
			Rerank: rerankReportToProto(res.Rerank), RerankSkipped: res.RerankSkipped}
	}
	resp := &proto.CrossSearchResponse{Total: safeInt32(res.Total), SourceCollection: res.SourceCollection,
		SourceDocId: res.SourceDocID, TargetCollections: res.TargetCollections, Algorithm: res.Algorithm,
		DistanceMetric: res.DistanceMetric, Indexing: indexWaitToProto(res.Indexing), Plan: planToProto(res.Plan),
		LimitCapped: res.LimitCapped, Limit: safeInt32(res.Limit),
		Rerank: rerankReportToProto(res.Rerank), RerankSkipped: res.RerankSkipped}
	for _, it := range res.Results {
		d := it.Document
		resp.Results = append(resp.Results, &proto.CrossSearchResultItem{Collection: it.Collection, Document: docToProto(&d),
			Score: it.Score, Rank: safeInt32(it.Rank), Group: it.Group, GroupRank: safeInt32(it.GroupRank),
			Images: imageRefsToProto(it.Images)})
	}
	return resp
}

// FindDuplicates implements the FindDuplicates RPC.
func (g *GRPCServer) FindDuplicates(ctx context.Context, req *proto.FindDuplicatesRequest) (*proto.FindDuplicatesResponse, error) {
	if req.Collection == "" {
		return nil, status.Error(codes.InvalidArgument, "missing collection")
	}
	if g.server.AuthManager != nil {
		if err := g.server.AuthManager.CheckPermission(ctx, req.Collection, PermRead); err != nil {
			return nil, status.Error(codes.PermissionDenied, err.Error())
		}
	}

	mode := req.Mode
	if mode == "" {
		mode = "both"
	}
	if mode != "exact" && mode != "similar" && mode != "both" {
		return nil, status.Error(codes.InvalidArgument, "mode must be 'exact', 'similar', or 'both'")
	}
	threshold := req.Threshold
	if threshold <= 0 {
		threshold = 0.9
	}
	maxDocs := int(req.MaxDocs)
	if maxDocs <= 0 {
		maxDocs = 5000
	}

	internalReq := FindDuplicatesRequest{
		Collection:     req.Collection,
		Mode:           mode,
		Threshold:      threshold,
		MaxDocs:        maxDocs,
		DistanceMetric: req.DistanceMetric,
		IncludeContent: req.IncludeContent,
	}

	// GO-053: the scan holds a search slot, as over REST and MCP.
	resp, err := limitedSearch(ctx, g.server, func(context.Context) (*FindDuplicatesResponse, error) {
		return g.server.findDuplicates(internalReq)
	})
	if err != nil {
		return nil, grpcError(codes.Internal, err)
	}

	convertGroup := func(groups []DuplicateGroup) []*proto.DuplicateGroupProto {
		result := make([]*proto.DuplicateGroupProto, len(groups))
		for i, g := range groups {
			docs := make([]*proto.DuplicateDocInfoProto, len(g.Documents))
			for j, d := range g.Documents {
				docs[j] = &proto.DuplicateDocInfoProto{
					DocId:       d.DocID,
					Key:         d.Key,
					ContentHash: d.ContentHash,
					ContentMd:   d.ContentMD,
					Score:       d.Score,
					Lang:        d.Lang,
				}
			}
			result[i] = &proto.DuplicateGroupProto{
				GroupId:   safeInt32(g.GroupID),
				Type:      g.Type,
				Documents: docs,
				Score:     g.Score,
			}
		}
		return result
	}

	return &proto.FindDuplicatesResponse{
		Collection:      resp.Collection,
		Mode:            resp.Mode,
		Threshold:       resp.Threshold,
		DistanceMetric:  resp.DistanceMetric,
		TotalDocuments:  safeInt32(resp.TotalDocuments),
		TotalEmbedded:   safeInt32(resp.TotalEmbedded),
		ExactGroups:     convertGroup(resp.ExactGroups),
		SimilarGroups:   convertGroup(resp.SimilarGroups),
		ExactDuplicates: safeInt32(resp.ExactDuplicates),
		SimilarPairs:    safeInt32(resp.SimilarPairs),
	}, nil
}

// ListRevisions implements the ListRevisions RPC — list revision history for a document.
func (g *GRPCServer) ListRevisions(ctx context.Context, req *proto.ListRevisionsRequest) (*proto.ListRevisionsResponse, error) {
	if req.Collection == "" || req.Key == "" || req.Lang == "" {
		return nil, status.Error(codes.InvalidArgument, "missing required fields: collection, key, lang")
	}
	if g.server.AuthManager != nil {
		if err := g.server.AuthManager.CheckPermission(ctx, req.Collection, PermRead); err != nil {
			return nil, status.Error(codes.PermissionDenied, err.Error())
		}
	}

	docID := genID(req.Collection, req.Key, req.Lang)
	revisions, err := g.server.listRevisions(req.Collection, docID)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	return &proto.ListRevisionsResponse{
		Collection: req.Collection,
		Key:        req.Key,
		Lang:       req.Lang,
		Revisions:  revisionsToProto(revisions),
		Total:      safeInt32(len(revisions)),
	}, nil
}

// revisionsToProto converts revisions, newest first as listRevisions returns
// them, to their wire form. No revisions is a nil slice, as before.
func revisionsToProto(revisions []RevisionEntry) []*proto.RevisionEntryProto {
	var out []*proto.RevisionEntryProto
	for _, r := range revisions {
		protoMeta := make(map[string]*proto.MetaValues, len(r.Meta))
		for mk, mv := range r.Meta {
			protoMeta[mk] = &proto.MetaValues{Values: mv}
		}
		out = append(out, &proto.RevisionEntryProto{
			Timestamp: r.Timestamp,
			UpdatedAt: r.UpdatedAt,
			ContentMd: r.ContentMD,
			Meta:      protoMeta,
		})
	}
	return out
}

// RestoreRevision implements the RestoreRevision RPC — restore a document from a specific revision.
func (g *GRPCServer) RestoreRevision(ctx context.Context, req *proto.RestoreRevisionRequest) (*proto.Document, error) {
	if err := g.checkWritable(); err != nil {
		return nil, err
	}
	if req.Collection == "" || req.Key == "" || req.Lang == "" || req.Timestamp == 0 {
		return nil, status.Error(codes.InvalidArgument, "missing required fields: collection, key, lang, timestamp")
	}
	if g.server.AuthManager != nil {
		if err := g.server.AuthManager.CheckPermission(ctx, req.Collection, PermWrite); err != nil {
			return nil, status.Error(codes.PermissionDenied, err.Error())
		}
	}

	doc, err := g.server.restoreRevision(ctx, req.Collection, req.Key, req.Lang, req.Timestamp)
	if errors.Is(err, errNotFound) {
		return nil, status.Error(codes.NotFound, err.Error())
	}
	if err != nil {
		return nil, grpcError(codes.Internal, err)
	}

	return docToProto(&doc), nil
}
