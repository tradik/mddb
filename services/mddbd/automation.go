package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"maps"
	"mddb/internal/automationlog"
	"mddb/internal/binlog"
	"mddb/internal/boltx"
	"reflect"
	"strings"
	"sync"
	"time"

	json "mddb/internal/jsonx"

	bolt "go.etcd.io/bbolt"
)

var bucketAutomation = []byte("automation")

// AutomationRule is a unified type for webhooks, triggers, and crons.
type AutomationRule struct {
	ID        string `json:"id"`
	Type      string `json:"type"` // "webhook" | "trigger" | "cron"
	Name      string `json:"name"`
	Enabled   bool   `json:"enabled"`
	CreatedAt int64  `json:"createdAt"`
	UpdatedAt int64  `json:"updatedAt"`

	// Origin is originMCP when an MCP client made the rule or chose where it
	// sends to; empty for an operator's, and for one from before 2.19.16.
	// Documents such a rule sends have no patient identifiers.
	Origin string `json:"origin,omitempty"`

	// Webhook fields (type=webhook)
	URL     string            `json:"url,omitempty"`
	Method  string            `json:"method,omitempty"` // POST (default), GET, PUT
	Headers map[string]string `json:"headers,omitempty"`

	// Trigger fields (type=trigger)
	Collection       string                 `json:"collection,omitempty"`
	SearchType       string                 `json:"searchType,omitempty"` // "fts" | "vector" | "hybrid"
	Query            string                 `json:"query,omitempty"`
	Threshold        float64                `json:"threshold,omitempty"` // 0-100
	WebhookID        string                 `json:"webhookId,omitempty"`
	SearchParams     map[string]interface{} `json:"searchParams,omitempty"`     // extra: algorithm, fuzzy, etc.
	Events           []string               `json:"events,omitempty"`           // "insert", "update", "delete" (MySQL-style)
	SentimentEnabled bool                   `json:"sentimentEnabled,omitempty"` // enable sentiment condition
	SentimentMin     float64                `json:"sentimentMin,omitempty"`     // -1.0 to 1.0
	SentimentMax     float64                `json:"sentimentMax,omitempty"`     // -1.0 to 1.0
	ConditionLogic   string                 `json:"conditionLogic,omitempty"`   // "and" | "or"

	// Cron fields (type=cron)
	Schedule  string `json:"schedule,omitempty"` // cron expression "0 9 * * *"
	TriggerID string `json:"triggerId,omitempty"`
	LastRun   int64  `json:"lastRun,omitempty"`
	NextRun   int64  `json:"nextRun,omitempty"`

	// Backup is a cron rule's other action (OPS-023): a backup instead of a
	// webhook. See automation_backup.go.
	Backup *BackupAction `json:"backup,omitempty"`
	// Sync is a cron rule's third action (INT-022): keep a collection in
	// step with a sitemap, a list of URLs or an S3 prefix. See
	// automation_sync.go.
	Sync *SyncAction `json:"sync,omitempty"`

	// LastResult is what the latest run of the sync or backup did (#377).
	// Listings fill it from the automation log; it is never stored.
	LastResult *AutomationRunResult `json:"lastResult,omitempty"`
}

// AutomationManager manages automation rules (webhooks, triggers, crons).
type AutomationManager struct {
	db       *bolt.DB
	follow   func() *bolt.DB // set by FollowDB: the server's current handle after a restore
	mu       sync.RWMutex
	rules    []AutomationRule
	binlog   *binlog.Binlog
	server   *Server
	logStore *automationlog.Store
}

// FollowDB makes it use the database src returns — the server's current
// handle — so a restore or replication snapshot does not leave it on the
// closed old one.
func (am *AutomationManager) FollowDB(src func() *bolt.DB) { am.follow = src }

func (am *AutomationManager) handle() *bolt.DB { return boltx.Current(am.db, am.follow) }

// NewAutomationManager creates a new automation manager.
func NewAutomationManager(db *bolt.DB) *AutomationManager {
	return &AutomationManager{
		db: db,
	}
}

// SetBinlog sets the binlog for replication logging.
func (am *AutomationManager) SetBinlog(bl *binlog.Binlog) {
	am.binlog = bl
}

// SetServer sets the server reference for trigger evaluation.
func (am *AutomationManager) SetServer(s *Server) {
	am.server = s
}

// SetLogStore sets the automation log store for recording webhook executions.
func (am *AutomationManager) SetLogStore(ls *automationlog.Store) {
	am.logStore = ls
}

// EnsureBucket creates the automation bucket if it doesn't exist.
func (am *AutomationManager) EnsureBucket() error {
	return boltx.EnsureBuckets(am.handle(), bucketAutomation)
}

// LoadAll loads all automation rules from BoltDB into memory.
func (am *AutomationManager) LoadAll() error {
	var rules []AutomationRule
	err := am.handle().View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketAutomation)
		if b == nil {
			return nil
		}
		return b.ForEach(func(k, v []byte) error {
			var rule AutomationRule
			if err := json.Unmarshal(v, &rule); err != nil {
				return nil // skip corrupt entries
			}
			rules = append(rules, rule)
			return nil
		})
	})
	if err != nil {
		return err
	}
	am.mu.Lock()
	am.rules = rules
	am.mu.Unlock()
	return nil
}

// Create adds a new automation rule.
func (am *AutomationManager) Create(rule AutomationRule) (*AutomationRule, error) {
	if err := am.validateRule(&rule); err != nil {
		return nil, err
	}

	now := time.Now().Unix()
	rule.ID = generateAutoID()
	rule.CreatedAt = now
	rule.UpdatedAt = now

	if rule.Type == "webhook" && rule.Method == "" {
		rule.Method = "POST"
	}

	data, err := json.Marshal(rule)
	if err != nil {
		return nil, err
	}

	key := autoKey(rule.ID)
	if err := binlog.Logged(am.handle().Update, am.binlog, func(tx *bolt.Tx, bo *binlog.BinlogOps) error {
		bo.Put("automation", key, data)
		b := tx.Bucket(bucketAutomation)
		return b.Put(key, data)
	}); err != nil {
		return nil, err
	}

	am.mu.Lock()
	am.rules = append(am.rules, rule)
	am.mu.Unlock()

	out := rule.redacted()
	return &out, nil
}

// Update modifies an existing automation rule.
func (am *AutomationManager) Update(id string, update AutomationRule) (*AutomationRule, error) {
	am.mu.RLock()
	var existing *AutomationRule
	for i := range am.rules {
		if am.rules[i].ID == id {
			existing = &am.rules[i]
			break
		}
	}
	am.mu.RUnlock()

	if existing == nil {
		return nil, fmt.Errorf("rule not found: %s", id)
	}

	// Preserve immutable fields
	update.ID = id
	update.Type = existing.Type
	update.CreatedAt = existing.CreatedAt
	update.UpdatedAt = time.Now().Unix()

	// Preserve lastRun/nextRun for crons, and what a client of the backup
	// or sync action could not send back.
	if update.Type == "cron" {
		carryOverAction(&update, existing)
		if update.LastRun == 0 {
			update.LastRun = existing.LastRun
		}
		if update.NextRun == 0 {
			update.NextRun = existing.NextRun
		}
	}

	if err := am.validateRule(&update); err != nil {
		return nil, err
	}

	update.Origin = updatedOrigin(existing, &update)

	if update.Type == "webhook" && update.Method == "" {
		update.Method = "POST"
	}

	data, err := json.Marshal(update)
	if err != nil {
		return nil, err
	}

	key := autoKey(id)
	if err := binlog.Logged(am.handle().Update, am.binlog, func(tx *bolt.Tx, bo *binlog.BinlogOps) error {
		bo.Put("automation", key, data)
		b := tx.Bucket(bucketAutomation)
		return b.Put(key, data)
	}); err != nil {
		return nil, err
	}

	am.mu.Lock()
	for i := range am.rules {
		if am.rules[i].ID == id {
			am.rules[i] = update
			break
		}
	}
	am.mu.Unlock()

	out := update.redacted()
	return &out, nil
}

// updatedOrigin is the origin of a rule after an update, whose own says who
// asked for it. Where an MCP client chose stays marked; an operator's rule
// becomes the client's only when the update sends to another place.
func updatedOrigin(existing, update *AutomationRule) string {
	if existing.Origin != "" || existing.URL == update.URL && existing.WebhookID == update.WebhookID &&
		maps.Equal(existing.Headers, update.Headers) && reflect.DeepEqual(existing.Backup, update.Backup) {
		return existing.Origin
	}
	return update.Origin
}

// Delete removes an automation rule by ID.
func (am *AutomationManager) Delete(id string) error {
	key := autoKey(id)
	if err := binlog.Logged(am.handle().Update, am.binlog, func(tx *bolt.Tx, bo *binlog.BinlogOps) error {
		bo.Delete("automation", key)
		b := tx.Bucket(bucketAutomation)
		return b.Delete(key)
	}); err != nil {
		return err
	}

	am.mu.Lock()
	for i, r := range am.rules {
		if r.ID == id {
			am.rules = append(am.rules[:i], am.rules[i+1:]...)
			break
		}
	}
	am.mu.Unlock()
	return nil
}

// Get returns a single rule by ID, its secrets blanked (see redacted).
func (am *AutomationManager) Get(id string) *AutomationRule {
	rule := am.stored(id)
	if rule == nil {
		return nil
	}
	out := rule.redacted()
	return &out
}

// stored returns a copy of a rule as stored, secrets included — for the
// server's own use (running a scheduled backup), never for a client.
func (am *AutomationManager) stored(id string) *AutomationRule {
	am.mu.RLock()
	defer am.mu.RUnlock()
	for i := range am.rules {
		if am.rules[i].ID == id {
			cp := am.rules[i]
			return &cp
		}
	}
	return nil
}

// List returns all rules, optionally filtered by type.
func (am *AutomationManager) List(filterType string) []AutomationRule {
	am.mu.RLock()
	defer am.mu.RUnlock()

	result := make([]AutomationRule, 0, len(am.rules))
	for _, r := range am.rules {
		if filterType == "" || r.Type == filterType {
			result = append(result, r.redacted())
		}
	}
	return result
}

// GetWebhook returns a webhook rule by ID (for trigger→webhook resolution).
func (am *AutomationManager) GetWebhook(id string) *AutomationRule {
	am.mu.RLock()
	defer am.mu.RUnlock()
	for i := range am.rules {
		if am.rules[i].ID == id && am.rules[i].Type == "webhook" {
			cp := am.rules[i]
			return &cp
		}
	}
	return nil
}

// GetTrigger returns a trigger rule by ID (for cron→trigger resolution).
func (am *AutomationManager) GetTrigger(id string) *AutomationRule {
	am.mu.RLock()
	defer am.mu.RUnlock()
	for i := range am.rules {
		if am.rules[i].ID == id && am.rules[i].Type == "trigger" {
			cp := am.rules[i]
			return &cp
		}
	}
	return nil
}

// EnabledTriggersForEvent returns all enabled triggers watching a given collection and event.
func (am *AutomationManager) EnabledTriggersForEvent(collection, event string) []AutomationRule {
	am.mu.RLock()
	defer am.mu.RUnlock()

	var result []AutomationRule
	for _, r := range am.rules {
		if r.Type != "trigger" || !r.Enabled || r.Collection != collection {
			continue
		}
		// Check event match: empty events defaults to insert+update
		events := r.Events
		if len(events) == 0 {
			events = []string{"insert", "update"}
		}
		for _, ev := range events {
			if ev == event {
				result = append(result, r)
				break
			}
		}
	}
	return result
}

// UpdateLastRun updates the lastRun timestamp for a cron rule.
func (am *AutomationManager) UpdateLastRun(id string, ts int64) {
	am.mu.Lock()
	for i := range am.rules {
		if am.rules[i].ID == id {
			am.rules[i].LastRun = ts
			am.rules[i].UpdatedAt = ts
			// Persist async (best-effort)
			go func(rule AutomationRule) {
				data, _ := json.Marshal(rule)
				key := autoKey(rule.ID)
				_ = am.handle().Update(func(tx *bolt.Tx) error {
					b := tx.Bucket(bucketAutomation)
					return b.Put(key, data)
				})
			}(am.rules[i])
			break
		}
	}
	am.mu.Unlock()
}

// validateRule validates an automation rule based on its type.
func (am *AutomationManager) validateRule(rule *AutomationRule) error {
	rule.Name = strings.TrimSpace(rule.Name)
	if rule.Name == "" {
		return fmt.Errorf("name is required")
	}

	if rule.Backup != nil && rule.Type != "cron" {
		return fmt.Errorf("backup is an action of a cron rule, not of a %s", rule.Type)
	}
	if rule.Sync != nil && rule.Type != "cron" {
		return fmt.Errorf("sync is an action of a cron rule, not of a %s", rule.Type)
	}

	switch rule.Type {
	case "webhook":
		rule.URL = strings.TrimSpace(rule.URL)
		if rule.URL == "" {
			return fmt.Errorf("url is required for webhook")
		}
	case "trigger":
		rule.Collection = strings.TrimSpace(rule.Collection)
		rule.Query = strings.TrimSpace(rule.Query)
		rule.WebhookID = strings.TrimSpace(rule.WebhookID)
		if rule.Collection == "" {
			return fmt.Errorf("collection is required for trigger")
		}
		// searchType is only required when a query is specified
		if rule.Query != "" {
			if rule.SearchType == "" {
				return fmt.Errorf("searchType is required when query is set (fts, vector, hybrid)")
			}
			validSearch := map[string]bool{"fts": true, "vector": true, "hybrid": true}
			if !validSearch[rule.SearchType] {
				return fmt.Errorf("invalid searchType: %s (valid: fts, vector, hybrid)", rule.SearchType)
			}
		}
		if rule.Threshold < 0 || rule.Threshold > 100 {
			return fmt.Errorf("threshold must be between 0 and 100")
		}
		if rule.WebhookID == "" {
			return fmt.Errorf("webhookId is required for trigger")
		}
		// Verify webhook exists
		if am.GetWebhook(rule.WebhookID) == nil {
			return fmt.Errorf("webhook not found: %s", rule.WebhookID)
		}
		// Validate events; default to insert+update if empty
		if len(rule.Events) == 0 {
			rule.Events = []string{"insert", "update"}
		}
		validEvents := map[string]bool{"insert": true, "update": true, "delete": true}
		for _, ev := range rule.Events {
			if !validEvents[ev] {
				return fmt.Errorf("invalid event: %s (valid: insert, update, delete)", ev)
			}
		}
		// Validate sentiment fields
		if rule.SentimentEnabled {
			if rule.SentimentMin < -1.0 || rule.SentimentMin > 1.0 {
				return fmt.Errorf("sentimentMin must be between -1.0 and 1.0")
			}
			if rule.SentimentMax < -1.0 || rule.SentimentMax > 1.0 {
				return fmt.Errorf("sentimentMax must be between -1.0 and 1.0")
			}
			if rule.SentimentMin > rule.SentimentMax {
				return fmt.Errorf("sentimentMin must be <= sentimentMax")
			}
		}
		// Validate condition logic
		if rule.ConditionLogic == "" {
			rule.ConditionLogic = "and"
		} else if rule.ConditionLogic != "and" && rule.ConditionLogic != "or" {
			return fmt.Errorf("conditionLogic must be 'and' or 'or'")
		}
	case "cron":
		rule.Schedule = strings.TrimSpace(rule.Schedule)
		rule.WebhookID = strings.TrimSpace(rule.WebhookID)
		if rule.Schedule == "" {
			return fmt.Errorf("schedule is required for cron")
		}
		if _, err := cronParser.Parse(rule.Schedule); err != nil {
			return fmt.Errorf("invalid schedule %q: %w", rule.Schedule, err)
		}
		return am.validateCronAction(rule)
	default:
		return fmt.Errorf("invalid type: %s (valid: webhook, trigger, cron)", rule.Type)
	}
	return nil
}

func autoKey(id string) []byte {
	return []byte("auto|" + id)
}

func generateAutoID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
