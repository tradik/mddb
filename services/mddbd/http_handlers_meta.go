package main

import (
	"encoding/json"
	"errors"
	"mddb/internal/storage"
	"net/http"
	"os"
	"time"

	bolt "go.etcd.io/bbolt"
)

func (s *Server) handleUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPatch {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	// Raw JSON, so that which fields are present decides what changes.
	var raw map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		bad(w, err)
		return
	}
	collection, key, lang, patch, err := updateRequest(raw)
	if err != nil {
		bad(w, err)
		return
	}

	if s.AuthManager != nil {
		if err := s.AuthManager.CheckPermission(r.Context(), collection, PermWrite); err != nil {
			http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
			return
		}
	}

	patch.actor = s.dicomActor(r.Context())
	saved, err := s.updateDocument(collection, key, lang, patch)
	if err != nil {
		writeDocWriteError(w, err)
		return
	}
	ok(w, docResponse(saved, nil))
}

// updateRequest reads a PATCH /v1/update body. A field that is present is
// changed; one that is absent is left alone.
func updateRequest(raw map[string]json.RawMessage) (collection, key, lang string, patch DocPatch, err error) {
	rawField(raw, "collection", &collection)
	rawField(raw, "key", &key)
	rawField(raw, "lang", &lang)
	if collection == "" || key == "" || lang == "" {
		return "", "", "", DocPatch{}, errors.New("missing required fields: collection, key, lang")
	}
	var content string
	var ttl int64
	patch.HasMeta = rawField(raw, "meta", &patch.Meta)
	hasContent := rawField(raw, "contentMd", &content)
	hasTTL := rawField(raw, "ttl", &ttl)
	if !patch.HasMeta && !hasContent && !hasTTL {
		return "", "", "", DocPatch{}, errors.New("no fields to update")
	}
	rawField(raw, "expectedRevision", &patch.ExpectedRevision)
	if hasContent {
		patch.Content = &content
	}
	if hasTTL {
		patch.TTL = &ttl
	}
	return collection, key, lang, patch, nil
}

// rawField decodes raw[name] into dst when the field is present and reports
// whether it was. A value that does not decode leaves dst at its zero value,
// as the handler always treated it.
func rawField(raw map[string]json.RawMessage, name string, dst any) bool {
	v, present := raw[name]
	if present {
		_ = json.Unmarshal(v, dst)
	}
	return present
}

func (s *Server) handleDocMeta(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	collection := r.URL.Query().Get("collection")
	key := r.URL.Query().Get("key")
	lang := r.URL.Query().Get("lang")
	if lang == "" {
		lang = "en"
	}

	if collection == "" || key == "" {
		http.Error(w, `{"error":"collection and key are required"}`, http.StatusBadRequest)
		return
	}

	if s.AuthManager != nil {
		if err := s.AuthManager.CheckPermission(r.Context(), collection, PermRead); err != nil {
			http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
			return
		}
	}

	doc, err := s.liveDocByKey(collection, key, lang)
	if err != nil {
		bad(w, err)
		return
	}

	// Return metadata only (no contentMd)
	resp := map[string]interface{}{
		"key":       doc.Key,
		"lang":      doc.Lang,
		"meta":      doc.Meta,
		"addedAt":   doc.AddedAt,
		"updatedAt": doc.UpdatedAt,
	}
	if doc.ExpiresAt > 0 {
		resp["expiresAt"] = doc.ExpiresAt
	}

	if s.Metrics != nil {
		s.Metrics.IncOp("doc_meta")
	}

	ok(w, resp)
}

func (s *Server) handleMetaKeys(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	collection := r.URL.Query().Get("collection")
	if collection == "" {
		http.Error(w, `{"error":"collection is required"}`, http.StatusBadRequest)
		return
	}

	if s.AuthManager != nil {
		if err := s.AuthManager.CheckPermission(r.Context(), collection, PermRead); err != nil {
			http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
			return
		}
	}

	meta := s.metaKeys(collection)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"meta": meta})
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	type CollectionStats struct {
		Name           string `json:"name"`
		DocumentCount  int    `json:"documentCount"`
		RevisionCount  int    `json:"revisionCount"`
		MetaIndexCount int    `json:"metaIndexCount"`
		Checksum       string `json:"checksum"`
		Type           string `json:"type,omitempty"`
		Description    string `json:"description,omitempty"`
		Icon           string `json:"icon,omitempty"`
		Color          string `json:"color,omitempty"`
		// #466: listed live; its counts are not in the snapshot yet.
		CountsPending bool `json:"countsPending,omitempty"`
	}

	// Check read permission (database-wide stats)
	if s.AuthManager != nil {
		if err := s.AuthManager.CheckPermission(r.Context(), "*", PermRead); err != nil {
			http.Error(w, `{"error":"forbidden"}`, http.StatusForbidden)
			return
		}
	}

	// IndexQueueStats surfaces async meta-indexing health (GO-010): how many
	// jobs were processed, failed, or had to be indexed synchronously because
	// the queue was full (fallbacks), plus the current queue depth.
	type IndexQueueStats struct {
		Processed uint64 `json:"processed"`
		Failed    uint64 `json:"failed"`
		Fallbacks uint64 `json:"fallbacks"`
		QueueLen  int    `json:"queueLen"`
	}

	type Stats struct {
		DatabasePath     string            `json:"databasePath"`
		DatabaseSize     int64             `json:"databaseSize"`
		Mode             string            `json:"mode"`
		Collections      []CollectionStats `json:"collections"`
		TotalDocuments   int               `json:"totalDocuments"`
		TotalRevisions   int               `json:"totalRevisions"`
		TotalMetaIndices int               `json:"totalMetaIndices"`
		IndexQueue       *IndexQueueStats  `json:"indexQueue,omitempty"`
		Uptime           string            `json:"uptime"`
		// #349: the counts come from a snapshot computed in the background.
		StatsComputedAt string `json:"statsComputedAt,omitempty"`
		StatsAgeSeconds int    `json:"statsAgeSeconds"`
		StatsPending    bool   `json:"statsPending,omitempty"` // no snapshot yet; ask again shortly
		// Indexing is queued embedding and metadata work across the server
		// (GO-042). Omitted for tenant users: it counts every collection.
		Indexing *IndexingStatus `json:"indexing,omitempty"`
	}

	stats := Stats{
		DatabasePath: s.Path,
		Mode:         string(s.Mode),
		Collections:  []CollectionStats{},
	}
	if info, err := os.Stat(s.Path); err == nil {
		stats.DatabaseSize = info.Size()
	}

	// Tenant users only see (and count) collections inside their namespace.
	tenant := TenantFromContext(r.Context())
	view := s.dbStatsView(statsWait())
	stats.StatsPending = view.Pending
	if !view.Pending {
		stats.StatsComputedAt = view.ComputedAt.UTC().Format(time.RFC3339)
		stats.StatsAgeSeconds = int(time.Since(view.ComputedAt).Seconds())
	}
	for _, line := range view.Collections {
		if !CollectionInTenant(tenant, line.Name) {
			continue
		}
		cc := line.Counts
		cs := CollectionStats{Name: line.Name, DocumentCount: cc.Documents, RevisionCount: cc.Revisions,
			MetaIndexCount: cc.MetaIndices, Checksum: cc.Checksum, CountsPending: line.Pending}
		if s.CollectionManager != nil {
			if cfg, ok := s.CollectionManager.Get(line.Name); ok {
				cs.Type, cs.Description, cs.Icon, cs.Color = cfg.Type, cfg.Description, cfg.Icon, cfg.Color
			}
		}
		stats.Collections = append(stats.Collections, cs)
		stats.TotalDocuments += cc.Documents
		stats.TotalRevisions += cc.Revisions
		stats.TotalMetaIndices += cc.MetaIndices
	}

	// Async meta-indexing queue health
	if s.IndexQueue != nil {
		processed, failed, fallbacks, queueLen := s.IndexQueue.Stats()
		stats.IndexQueue = &IndexQueueStats{
			Processed: processed,
			Failed:    failed,
			Fallbacks: fallbacks,
			QueueLen:  queueLen,
		}
	}
	if tenant == "" {
		ix := s.IndexingStatus("")
		stats.Indexing = &ix
	}

	ok(w, stats)
}

// liveDocByKey loads one document by collection, key and language, as the
// metadata endpoints read it (REST and gRPC share it): errDocNotFound when
// the key is unknown, its document is gone, or it is past its TTL.
func (s *Server) liveDocByKey(collection, key, lang string) (storage.Doc, error) {
	var doc storage.Doc
	err := s.DBViewC(collection, func(tx *bolt.Tx) error {
		docID := tx.Bucket([]byte("bykey")).Get(storage.ByKeyKey(collection, key, lang))
		if docID == nil {
			return errDocNotFound
		}
		v := tx.Bucket([]byte("docs")).Get(storage.DocKey(collection, string(docID)))
		if v == nil {
			return errDocNotFound
		}
		d, err := loadDoc(v)
		if err != nil {
			return err
		}
		doc = *d
		return nil
	})
	if err != nil {
		return storage.Doc{}, err
	}
	if doc.ExpiresAt > 0 && doc.ExpiresAt < time.Now().Unix() {
		return storage.Doc{}, errDocNotFound
	}
	return doc, nil
}
