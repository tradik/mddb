package main

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"mddb/internal/automationlog"
	json "mddb/internal/jsonx"
	"mddb/internal/storage"

	bolt "go.etcd.io/bbolt"
)

// outServer is s3Identified with automations.
func outServer(t *testing.T) *e2eEnv {
	t.Helper()
	t.Setenv("MDDB_BACKUP_DIR", t.TempDir())
	t.Setenv("MDDB_TRIGGERS", "true")
	e := s3Identified(t)
	am := NewAutomationManager(e.s.DB)
	am.FollowDB(func() *bolt.DB { return e.s.DB })
	am.SetServer(e.s)
	e.s.AutomationManager, e.s.AutomationLogStore = am, automationlog.NewStore(e.s.DB, time.Hour)
	for _, step := range []func() error{am.EnsureBucket, e.s.AutomationLogStore.EnsureBucket} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	// The routes of automations are there when the manager is.
	keys := e.keys
	e = e2eListen(t, e.s, true)
	e.keys = keys
	return e
}

// outRule makes a rule over REST or with an MCP tool and
// returns it as stored.
func outRule(t *testing.T, e *e2eEnv, overMCP bool, rule AutomationRule) AutomationRule {
	t.Helper()
	rule.Origin = "operator" // no client says where a rule comes from
	client := NewDirectClient(e.s)
	if overMCP {
		made, err := client.CreateAutomation(t.Context(), rule)
		if err != nil {
			t.Fatal(err)
		}
		return *made
	}
	var made AutomationRule
	data, _ := json.Marshal(rule)
	r := e.call("root", http.MethodPost, "/v1/automation", string(data))
	if r.status != http.StatusOK && r.status != http.StatusCreated || json.Unmarshal(r.body, &made) != nil {
		t.Fatalf("%d %s", r.status, r.body)
	}
	return made
}

// A trigger that sends to an address an MCP client chose, in the webhook or by
// choosing the webhook, sends no identifiers, in the body or in the variables
// of the address and headers.
func TestAutomationWithholdsIdentifiers(t *testing.T) {
	for name, tc := range map[string]struct {
		webhookMCP, triggerMCP, allowed, shown bool
	}{
		"both by an operator":   {false, false, false, true},
		"the webhook over MCP":  {true, false, false, false},
		"the trigger over MCP":  {false, true, false, false},
		"both, with the switch": {true, true, true, true},
	} {
		t.Run(name, func(t *testing.T) {
			url, bodies := ownHook(t)
			e := outServer(t)
			e.s.Dicom.McpIdentifiers = tc.allowed
			hook := outRule(t, e, tc.webhookMCP, AutomationRule{Type: "webhook", Name: "h", Enabled: true, URL: url + "/{{doc.meta.patientName}}",
				Headers: map[string]string{"X-Who": "{{doc.meta.patientId}}"}})
			if want := map[bool]string{true: originMCP}[tc.webhookMCP]; hook.Origin != want {
				t.Errorf("origin %q, want %q", hook.Origin, want)
			}
			outRule(t, e, tc.triggerMCP, AutomationRule{Type: "trigger", Name: "t", Enabled: true, Collection: "scans", WebhookID: hook.ID, Events: []string{"update"}})
			e.want(http.StatusOK, http.MethodPost, "/v1/documents:updateWhere", `{"collection":"scans","filterMeta":{"kind":["dicomStudy"]},"meta":{"seen":["1"]}}`, nil)
			sent := ownNext(t, bodies, e2eHistory[0].studyKey())
			if tc.shown {
				allOf(t, "the request", sent, "%20PHANTOM", " SECRET-4711 ", "1970-01-02")
				return
			}
			noneOf(t, "the request", sent, append(s3Private, `"patientId"`)...)
			allOf(t, "the request", sent, "subjectId")
		})
	}
}

// An MCP client that points an operator's rule elsewhere makes it its own; one
// that changes anything else does not, and no update takes the mark away.
func TestUpdatedOrigin(t *testing.T) {
	base := AutomationRule{URL: "u", WebhookID: "w", Headers: map[string]string{"a": "b"}, Backup: &BackupAction{Bucket: "b"}}
	for name, tc := range map[string]struct {
		had, by string
		change  func(r *AutomationRule)
		want    string
	}{
		"a name":          {"", originMCP, func(r *AutomationRule) { r.Name = "n" }, ""},
		"an address":      {"", originMCP, func(r *AutomationRule) { r.URL = "v" }, originMCP},
		"a webhook":       {"", originMCP, func(r *AutomationRule) { r.WebhookID = "v" }, originMCP},
		"headers":         {"", originMCP, func(r *AutomationRule) { r.Headers = nil }, originMCP},
		"a bucket":        {"", originMCP, func(r *AutomationRule) { r.Backup = &BackupAction{Bucket: "c"} }, originMCP},
		"by the operator": {"", "", func(r *AutomationRule) { r.URL = "v" }, ""},
		"of a client":     {originMCP, "", func(r *AutomationRule) { r.URL = "v" }, originMCP},
	} {
		existing, update := base, base
		existing.Origin, update.Origin = tc.had, tc.by
		tc.change(&update)
		if got := updatedOrigin(&existing, &update); got != tc.want {
			t.Errorf("%s: %q", name, got)
		}
	}
	// Over the wire: REST cannot claim or clear it.
	url, _ := ownHook(t)
	e := outServer(t)
	rule := outRule(t, e, true, AutomationRule{Type: "webhook", Name: "h", Enabled: true, URL: url})
	rule.Origin, rule.Name = "operator", "renamed"
	data, _ := json.Marshal(rule)
	if r := e.call("root", http.MethodPut, "/v1/automation/"+rule.ID, string(data)); r.status != http.StatusOK || !strings.Contains(string(r.body), `"origin":"mcp"`) {
		t.Errorf("%d %s", r.status, r.body)
	}
	mine := outRule(t, e, false, AutomationRule{Type: "webhook", Name: "o", Enabled: true, URL: url})
	mine.URL += "/elsewhere"
	if got, err := NewDirectClient(e.s).UpdateAutomation(t.Context(), mine.ID, mine); err != nil || got.Origin != originMCP {
		t.Errorf("%+v %v", got, err)
	}
}

// A backup rule made over MCP does not send identifiers to its bucket.
func TestMCPBackupKeepsIdentifiersHere(t *testing.T) {
	e, f := outServer(t), newFakeS3(t)
	made := outRule(t, e, true, AutomationRule{Type: "cron", Name: "b", Enabled: true, Schedule: "0 3 * * *", Backup: fakeS3Action(f, "n-", 0)})
	run := func(change func(r *AutomationRule)) error {
		rule := *e.s.AutomationManager.Get(made.ID)
		action := *rule.Backup
		rule.Backup = &action
		change(&rule)
		_, err := e.s.runScheduledBackup(rule, time.Now())
		return err
	}
	if err := run(func(*AutomationRule) {}); err == nil || !strings.Contains(err.Error(), dicomMcpIdentifiersEnv) || len(f.keys("backups")) != 0 {
		t.Errorf("%v, stored %v", err, f.keys("backups"))
	}
	noneOf(t, "the refusal", errMCPBackupIdentifiers.Error(), "scans", "PHANTOM")
	check := func(origin, target string, collections ...string) error {
		return e.s.checkMCPBackup(&AutomationRule{Origin: origin, Backup: &BackupAction{Target: target, Collections: collections}})
	}
	for name, err := range map[string]error{
		"an operator's":      check("", BackupTargetS3, "*"),
		"to a local folder":  check(originMCP, BackupTargetLocal, "*"),
		"other collections":  check(originMCP, BackupTargetS3, "more"),
		"an empty selection": check(originMCP, BackupTargetS3, "missing"),
	} {
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := check(originMCP, BackupTargetS3, "more", "scans"); err != errMCPBackupIdentifiers {
		t.Errorf("a selection: %v", err)
	}
	e.s.Dicom.McpIdentifiers = true
	if err := check(originMCP, BackupTargetS3, "*"); err != nil {
		t.Errorf("allowed: %v", err)
	}
	e.s.Dicom.McpIdentifiers = false

	// An identifier only an old revision holds is in the backup as well.
	finding := func(meta map[string][]string) {
		meta[metaKind] = []string{dicomKindFinding}
		addTestDoc(t, e.s, "own", "f", "en_US", "x", meta)
	}
	finding(map[string][]string{})
	if held, err := e.s.holdsIdentifiers("own"); held || err != nil {
		t.Errorf("%v %v", held, err)
	}
	finding(map[string][]string{"patientId": {"SECRET-4711"}})
	stored := time.Now().Unix()
	waitFor(t, "another second", func() bool { return time.Now().Unix() > stored })
	finding(map[string][]string{})
	if held, err := e.s.holdsIdentifiers("own"); !held || err != nil {
		t.Errorf("a revision: %v %v", held, err)
	}

	// Nor does one that cannot be read, or a document a write would replace.
	revisionKey := storage.RevPrefix("own", "a")
	if err := e.s.DBUpdateC("own", func(tx *bolt.Tx) error { return tx.Bucket(e.s.BucketNames.Rev).Put(revisionKey, []byte("{")) }); err != nil {
		t.Fatal(err)
	}
	finding(map[string][]string{})
	if held, err := e.s.holdsIdentifiers("own"); err == nil {
		t.Errorf("a revision that cannot be read: %v", held)
	}

	closeStorage(t, e.s, "scans")
	if check(originMCP, BackupTargetS3, "scans") == nil || check(originMCP, BackupTargetS3, "*") == nil {
		t.Error("a store that cannot be read holds nothing")
	}
}
