package webhooks

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"mddb/internal/binlog"
	"mddb/internal/boltx"
	"mddb/internal/httpclient"
	json "mddb/internal/jsonx"
	"mddb/internal/metrics"
	"mddb/internal/storage"
	"net/http"
	"sync"
	"time"

	bolt "go.etcd.io/bbolt"
)

var bucketWebhooks = []byte("webhooks")

// Webhook represents a registered webhook subscription.
type Webhook struct {
	ID         string   `json:"id"`
	URL        string   `json:"url"`
	Events     []string `json:"events"`               // "doc.added", "doc.updated", "doc.deleted"
	Collection string   `json:"collection,omitempty"` // empty = all collections
	CreatedAt  int64    `json:"createdAt"`
	// Origin is OriginMCP for a webhook registered over MCP, empty for one an
	// operator registered or from before 2.19.16, which did not record it.
	Origin string `json:"origin,omitempty"`
}

// OriginMCP marks a webhook an MCP client registered: its documents are the
// ones FireDocument is given for MCP.
const OriginMCP = "mcp"

// WebhookPayload is the payload sent to webhook endpoints.
type WebhookPayload struct {
	Event      string                 `json:"event"`
	Collection string                 `json:"collection"`
	Key        string                 `json:"key"`
	Lang       string                 `json:"lang"`
	Timestamp  int64                  `json:"timestamp"`
	Document   *storage.Doc           `json:"document,omitempty"`
	Detail     map[string]interface{} `json:"detail,omitempty"` // incident events (security.*, ops.*)
}

// WebhookManager manages webhook registrations and delivery.
type WebhookManager struct {
	db      *bolt.DB
	mu      sync.RWMutex
	hooks   []Webhook
	binlog  *binlog.Binlog
	metrics *metrics.Metrics
}

// SetBinlog sets the binlog for replication logging.
func (wm *WebhookManager) SetBinlog(bl *binlog.Binlog) {
	wm.binlog = bl
}

// NewWebhookManager creates a new webhook manager.
func NewWebhookManager(db *bolt.DB) *WebhookManager {
	return &WebhookManager{db: db}
}

// SetMetrics wires the metrics collector used to count fired webhooks.
func (wm *WebhookManager) SetMetrics(m *metrics.Metrics) { wm.metrics = m }

// Reload re-points the manager at a freshly restored database and reloads its
// in-memory hooks (GO-004). Keeping the same *WebhookManager (rather than
// swapping Server.WebhookManager) avoids racing the field with readers; the db
// handle is updated under the manager's own lock.
func (wm *WebhookManager) Reload(db *bolt.DB) error {
	wm.mu.Lock()
	wm.db = db
	wm.mu.Unlock()
	if err := wm.EnsureBucket(); err != nil {
		return err
	}
	return wm.LoadAll()
}

// EnsureBucket creates the webhooks bucket.
func (wm *WebhookManager) EnsureBucket() error {
	return boltx.EnsureBuckets(wm.db, bucketWebhooks)
}

// LoadAll loads all webhooks from the database into memory.
func (wm *WebhookManager) LoadAll() error {
	var hooks []Webhook
	err := wm.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketWebhooks)
		if b == nil {
			return nil
		}
		return b.ForEach(func(k, v []byte) error {
			var wh Webhook
			if err := json.Unmarshal(v, &wh); err != nil {
				return nil // skip corrupt entries
			}
			hooks = append(hooks, wh)
			return nil
		})
	})
	if err != nil {
		return err
	}
	wm.mu.Lock()
	wm.hooks = hooks
	wm.mu.Unlock()
	return nil
}

// Register creates a new webhook subscription of an operator.
func (wm *WebhookManager) Register(url string, events []string, collection string) (*Webhook, error) {
	return wm.RegisterFrom("", url, events, collection)
}

// RegisterFrom is Register with the origin of the webhook.
func (wm *WebhookManager) RegisterFrom(origin, url string, events []string, collection string) (*Webhook, error) {
	if url == "" {
		return nil, errors.New("url is required")
	}
	if len(events) == 0 {
		return nil, errors.New("at least one event is required")
	}

	// Validate events. Document-lifecycle events coexist with the
	// ISO 27001 / SOC 2 incident channel (security.* + ops.*) so a
	// single webhook can subscribe to whatever subset it cares about.
	validEvents := map[string]bool{
		"doc.added":             true,
		"doc.updated":           true,
		"doc.deleted":           true,
		EventAuthFailureBurst:   true,
		EventRateLimitExceeded:  true,
		EventReplicationLagHigh: true,
		EventPanicRecovered:     true,
		EventDiskUsageHigh:      true,
		EventBackupFailed:       true,
		EventQuotaExceeded:      true,
		EventSourceSynced:       true,
	}
	for _, e := range events {
		if !validEvents[e] {
			return nil, fmt.Errorf("invalid event: %s", e)
		}
	}

	wh := Webhook{
		ID:         generateWebhookID(),
		URL:        url,
		Events:     events,
		Collection: collection,
		CreatedAt:  time.Now().Unix(),
		Origin:     origin,
	}

	data, _ := json.Marshal(wh)
	whKey := []byte("wh|" + wh.ID)
	if err := binlog.Logged(wm.db.Update, wm.binlog, func(tx *bolt.Tx, bo *binlog.BinlogOps) error {
		bo.Put("webhooks", whKey, data)
		b := tx.Bucket(bucketWebhooks)
		return b.Put(whKey, data)
	}); err != nil {
		return nil, err
	}

	wm.mu.Lock()
	wm.hooks = append(wm.hooks, wh)
	wm.mu.Unlock()

	return &wh, nil
}

// List returns all registered webhooks.
func (wm *WebhookManager) List() []Webhook {
	wm.mu.RLock()
	defer wm.mu.RUnlock()
	result := make([]Webhook, len(wm.hooks))
	copy(result, wm.hooks)
	return result
}

// Delete removes a webhook by ID.
func (wm *WebhookManager) Delete(id string) error {
	whKey := []byte("wh|" + id)
	if err := binlog.Logged(wm.db.Update, wm.binlog, func(tx *bolt.Tx, bo *binlog.BinlogOps) error {
		bo.Delete("webhooks", whKey)
		b := tx.Bucket(bucketWebhooks)
		return b.Delete(whKey)
	}); err != nil {
		return err
	}

	wm.mu.Lock()
	for i, h := range wm.hooks {
		if h.ID == id {
			wm.hooks = append(wm.hooks[:i], wm.hooks[i+1:]...)
			break
		}
	}
	wm.mu.Unlock()
	return nil
}

// Fire sends webhook notifications for a given event.
func (wm *WebhookManager) Fire(event, collection, key, lang string, doc *storage.Doc) {
	wm.fire(event, WebhookPayload{Collection: collection, Key: key, Lang: lang, Document: doc}, doc)
}

// FireDocument is Fire for a written document of which webhooks registered over
// MCP get another version, forMCP.
func (wm *WebhookManager) FireDocument(event, collection string, doc, forMCP *storage.Doc) {
	wm.fire(event, WebhookPayload{Collection: collection, Key: doc.Key, Lang: doc.Lang, Document: doc}, forMCP)
}

// FireEvent dispatches a typed incident event carrying a free-form
// detail map (sent to subscribers as JSON). Used by the security and
// ops incident detectors where the event body is not a storage.Doc.
func (wm *WebhookManager) FireEvent(event string, detail map[string]interface{}) {
	wm.fire(event, WebhookPayload{Detail: detail}, nil)
}

// FireCollectionEvent is FireEvent for an event about one collection, so a
// webhook registered for that collection receives it.
func (wm *WebhookManager) FireCollectionEvent(event, collection string, detail map[string]interface{}) {
	wm.fire(event, WebhookPayload{Collection: collection, Detail: detail}, nil)
}

// fire sends payload to the webhooks subscribed to the event, with the document
// forMCP to those registered over MCP.
func (wm *WebhookManager) fire(event string, payload WebhookPayload, forMCP *storage.Doc) {
	wm.mu.RLock()
	defer wm.mu.RUnlock()

	payload.Event, payload.Timestamp = event, time.Now().Unix()

	for _, hook := range wm.hooks {
		if !hookMatches(hook, event, payload.Collection) {
			continue
		}
		if wm.metrics != nil {
			wm.metrics.IncOp("webhook_fire", event)
		}
		sent := payload
		if hook.Origin == OriginMCP {
			sent.Document = forMCP
		}
		go fireWebhook(hook, sent)
	}
}

func hookMatches(hook Webhook, event, collection string) bool {
	// Check event match
	eventMatch := false
	for _, e := range hook.Events {
		if e == event {
			eventMatch = true
			break
		}
	}
	if !eventMatch {
		return false
	}
	// Check collection filter
	if hook.Collection != "" && hook.Collection != collection {
		return false
	}
	return true
}

// retryBackoffs is the delay before each delivery attempt; the first is
// immediate. A variable rather than a literal so a test of the retry
// behaviour can shorten it: the schedule is what makes that test take six
// real seconds, and six seconds of sleeping proves nothing the same test
// cannot prove in milliseconds (TEST-004).
var retryBackoffs = []time.Duration{0, 1 * time.Second, 5 * time.Second, 15 * time.Second}

func fireWebhook(hook Webhook, payload WebhookPayload) {
	data, _ := json.Marshal(payload)

	backoffs := retryBackoffs
	for attempt, backoff := range backoffs {
		if backoff > 0 {
			time.Sleep(backoff)
		}

		req, err := http.NewRequest("POST", hook.URL, bytes.NewReader(data))
		if err != nil {
			slog.Warn("webhook request error", "iD", hook.ID, "err", err)
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-MDDB-Event", payload.Event)
		req.Header.Set("X-MDDB-Webhook-ID", hook.ID)

		resp, err := httpclient.NewPooledClientWithTimeout(10 * time.Second).Do(req)
		if err != nil {
			slog.Warn("webhook attempt failed", "iD", hook.ID, "attempt", attempt+1, "err", err)
			continue
		}
		httpclient.DrainAndClose(resp.Body)

		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return // success
		}
		slog.Info("webhook attempt returned an error status", "iD", hook.ID, "attempt", attempt+1, "statusCode", resp.StatusCode)
	}
	slog.Info("webhook retries exhausted", "iD", hook.ID, "event", payload.Event)
}

func generateWebhookID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
