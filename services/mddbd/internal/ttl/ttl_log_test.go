package ttl

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"mddb/internal/boltx"
	"mddb/internal/storage"
)

// A key can name a person, so no message of the cleanup repeats one: it gives
// the collection and a reference to the key.
func TestCleanup_LogsNoKeys(t *testing.T) {
	const key = "dicom/2.25.111"
	for name, c := range map[string]struct {
		prepare func(*TTLManager, *dbReaper)
		stored  bool
		message string
		ref     string
	}{
		"expired": {func(*TTLManager, *dbReaper) {}, true, "TTL cleanup expired", "keyRef=" + storage.KeyRef(key)},
		"refused": {func(_ *TTLManager, r *dbReaper) { r.delErr = errors.New("busy") }, true,
			"TTL cleanup failed to delete", "keyRef=" + storage.KeyRef(key)},
		"stale": {func(m *TTLManager, _ *dbReaper) { m.SetRouter(readOnlyRouter{boltx.Single{DB: m.db}}) }, false,
			"stale entry", "docRef=" + storage.KeyRef("scans|"+key+"|en")},
	} {
		t.Run(name, func(t *testing.T) {
			mgr, reaper, done := newReapTTL(t)
			defer done()
			docID := "scans|" + key + "|en"
			if c.stored {
				putDoc(t, mgr.db, "scans", key, 900)
			}
			if err := mgr.Set("scans", docID, 900); err != nil {
				t.Fatal(err)
			}
			c.prepare(mgr, reaper)
			var log bytes.Buffer
			before := slog.Default()
			slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
			defer slog.SetDefault(before)

			mgr.Cleanup(1000)

			got := log.String()
			if strings.Contains(got, "2.25.111") {
				t.Errorf("the key is in the log: %s", got)
			}
			for _, want := range []string{c.message, "collection=scans", c.ref} {
				if !strings.Contains(got, want) {
					t.Errorf("%q is not in the log: %s", want, got)
				}
			}
		})
	}
}
