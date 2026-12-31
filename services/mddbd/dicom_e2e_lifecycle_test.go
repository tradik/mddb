package main

import (
	"cmp"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	bolt "go.etcd.io/bbolt"
)

// What happens to an imported study afterwards, and who gets to it.

// e2eImagePath is the request of the first image of a study.
func e2eImagePath(collection string, c e2eStudy) string {
	return "/v1/dicom/image?collection=" + collection + "&key=" + c.key()
}

// e2eVolumeKeys counts the keys of stored pixels of all collections.
func e2eVolumeKeys(t *testing.T, s *Server) int {
	t.Helper()
	n := 0
	for _, db := range s.collectionDBs() {
		n += len(bucketContent(t, db, bucketVolumes))
	}
	return n
}

func TestDicomEndToEndDeletes(t *testing.T) {
	e := e2eStart(t)
	one, two, kept := e2eHistory[0], e2eHistory[1], e2eHistory[2]
	for _, c := range []e2eStudy{one, two, kept} {
		e.imported("scans", c.files(0, 4)...)
	}
	e.imported("more", kept.files(0, 4)...)
	perSeries := e2eVolumeKeys(t, e.s) / 4

	e.want(http.StatusOK, http.MethodPost, "/v1/delete", fmt.Sprintf(`{"collection":"scans","key":%q,"lang":"en_US"}`, one.key()), nil)
	e.want(http.StatusNotFound, http.MethodGet, e2eImagePath("scans", one), "", nil)
	if n := e2eVolumeKeys(t, e.s); n != 3*perSeries {
		t.Errorf("%d keys of pixels after a series was deleted, want %d", n, 3*perSeries)
	}
	var where WhereResult
	e.want(http.StatusOK, http.MethodPost, "/v1/documents:deleteWhere",
		fmt.Sprintf(`{"collection":"scans","filterMeta":{"studyInstanceUid":[%q]}}`, two.studyUID()), &where)
	if where.Affected != 2 || len(where.Errors) != 0 {
		t.Errorf("study and series: %+v", where)
	}
	e.want(http.StatusNotFound, http.MethodGet, e2eImagePath("scans", two), "", nil)
	e.want(http.StatusOK, http.MethodGet, e2eImagePath("scans", kept), "", nil)

	// The same study in another collection stays.
	e.want(http.StatusOK, http.MethodPost, "/v1/delete-collection", `{"collection":"scans"}`, nil)
	e.want(http.StatusNotFound, http.MethodGet, e2eImagePath("scans", kept), "", nil)
	e.want(http.StatusOK, http.MethodGet, e2eImagePath("more", kept), "", nil)
	if err := e.s.DBViewC("scans", func(tx *bolt.Tx) error {
		if b := tx.Bucket(bucketVolumes); b != nil {
			if k, _ := b.Cursor().Seek([]byte("vol|scans|")); strings.HasPrefix(string(k), "vol|scans|") {
				t.Error("pixels left of the deleted collection")
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if n := e2eVolumeKeys(t, e.s); n != perSeries {
		t.Errorf("%d keys of pixels after the delete, want %d", n, perSeries)
	}
}

// A collection encrypted at rest: its images stay readable when the old key
// is gone.
func TestDicomEndToEndKeyRotation(t *testing.T) {
	e := e2eStart(t)
	c := e2eHistory[2]
	var before []byte
	path := e2eImagePath("scans", c) + "&index=3"
	job := rotateKeys(t, e.s, "", func() {
		e.imported("scans", c.files(4, 8)...)
		before = e.want(http.StatusOK, http.MethodGet, path, "", nil).body
	}, "scans")
	// Study, series, manifest and four slices at least.
	if job.Status != RotationCompleted || job.Errors != 0 || job.Reencrypted < 7 {
		t.Fatalf("rotation: %+v", job)
	}
	if after := e.want(http.StatusOK, http.MethodGet, path, "", nil).body; string(after) != string(before) {
		t.Error("the image changed")
	}
	e.want(http.StatusOK, http.MethodPost, "/v1/dicom/measure", fmt.Sprintf(`{"collection":"scans","key":%q}`, c.key()), nil)
}

// Imported studies and findings go to the embedding provider only when the
// operator says so.
func TestDicomEndToEndEmbedding(t *testing.T) {
	for _, embed := range []bool{false, true} {
		t.Run(fmt.Sprintf("embed=%t", embed), func(t *testing.T) {
			e := e2eStart(t)
			provider := &colourProvider{}
			e.s.Dicom.Embed, e.s.Embedding = embed, provider
			e.s.startEmbeddingWorker(provider)
			t.Cleanup(e.s.EmbeddingWorker.Stop)
			settled := func() int64 {
				waitFor(t, "the queue", func() bool { return e.s.IndexingStatus("scans").PendingEmbeddings == 0 })
				return provider.textCalls.Load()
			}
			e.want(http.StatusOK, http.MethodPost, "/v1/add", `{"collection":"scans","key":"note","lang":"en_US","contentMd":"red"}`, nil)
			ordinary := settled()
			if ordinary == 0 {
				t.Fatal("the provider is not in use")
			}
			c := e2eHistory[0]
			e.imported("scans", c.files(0, 2)...)
			e.want(http.StatusOK, http.MethodPost, "/v1/add", fmt.Sprintf(
				`{"collection":"scans","key":"%s/findings/x","lang":"en_US","contentMd":"red","meta":{"kind":["dicomFinding"],"parent":[%q]}}`, c.key(), c.key()), nil)
			if got := settled() - ordinary; (got >= 3) != embed || !embed && got != 0 {
				t.Errorf("%d texts of the study were sent", got)
			}
			if provider.imageCalls.Load() != 0 {
				t.Error("an image was sent")
			}
		})
	}
}

func TestDicomEndToEndAccess(t *testing.T) {
	e := e2eStart(t)
	c := e2eHistory[0]
	e.imported("scans", c.files(0, 2)...)
	refused := func(user string, status int) {
		t.Helper()
		for _, r := range dicomRoutes {
			fill := strings.NewReplacer("docs", "scans", "dicom/1/2", c.key())
			reply := e.send(user, r.method, e.rest.URL+r.path+fill.Replace(r.query), cmp.Or(r.contentType, "application/json"), strings.NewReader(fill.Replace(r.body)))
			if reply.status != status {
				t.Errorf("%q %s: %d %.200s, want %d", user, r.path, reply.status, reply.body, status)
			}
		}
	}
	refused("", http.StatusUnauthorized)
	refused("stranger", http.StatusForbidden)

	// Off, neither the routes nor the import are there.
	if reply := e.call("root", http.MethodPut, "/v1/features/dicom", `{"enabled":false}`); reply.status != http.StatusOK {
		t.Fatalf("%d %s", reply.status, reply.body)
	}
	refused("clinician", http.StatusNotFound)
	body, contentType := covJMultipart(t, map[string]string{"collection": "scans", "lang": "en_US"}, []covJFile{{"scan.dcm", c.file(0)}})
	reply := e.send("clinician", http.MethodPost, e.rest.URL+"/v1/upload", contentType, body)
	if reply.status != http.StatusBadRequest || !strings.Contains(string(reply.body), "unsupported format") {
		t.Errorf("import with the module off: %d %s", reply.status, reply.body)
	}
}

// Without authentication the module refuses to serve, reads and imports alike.
func TestDicomEndToEndWithoutAuthentication(t *testing.T) {
	s := newHandlerTestServerAt(t, filepath.Join(t.TempDir(), "open.db"))
	s.Dicom = defaultDicomConfig()
	switchModules(t, s, FeatureDicom)
	e := e2eListen(t, s, false)
	c := e2eHistory[0]
	for _, r := range dicomRoutes {
		if reply := e.call("", r.method, r.path+r.query, r.body); reply.status != http.StatusForbidden || !strings.Contains(string(reply.body), dicomAllowNoAuthEnv) {
			t.Errorf("%s: %d %s", r.path, reply.status, reply.body)
		}
	}
	upload := func(server *httptest.Server) e2eReply {
		body, contentType := covJMultipart(t, map[string]string{"collection": "scans", "subjectId": "S1"}, []covJFile{{"LEAKNAME", c.file(0)}})
		return e.send("", http.MethodPost, server.URL+"/v1/upload", contentType, body)
	}
	if reply := upload(e.rest); reply.status != http.StatusForbidden || !strings.Contains(string(reply.body), dicomAllowNoAuthEnv) {
		t.Errorf("import: %d %s", reply.status, reply.body)
	}
	s.Dicom.AllowNoAuth = true
	if reply := upload(e.rest); reply.status != http.StatusOK {
		t.Errorf("allowed: %d %s", reply.status, reply.body)
	}
	if reply := e.call("", http.MethodGet, e2eImagePath("scans", c), ""); reply.status != http.StatusOK {
		t.Errorf("allowed: %d %s", reply.status, reply.body)
	}
}
