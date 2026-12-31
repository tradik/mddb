package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	bolt "go.etcd.io/bbolt"

	"mddb/internal/storage"
)

// colStudy stores a study document, as an import does.
func colStudy(t *testing.T, s *Server, collection, key string) {
	t.Helper()
	addTestDoc(t, s, collection, key, dicomDocumentLang, "A study.", map[string][]string{metaKind: {dicomKindStudy}, dicomMetaSubjectID: {"S1"}})
}

// colServer holds studies in docs (two), secret, sealed (read-only) and a
// tenant's own collection, and one collection without any.
func colServer(t *testing.T) *Server {
	t.Helper()
	s := dicomTestServer(t)
	for _, c := range [][2]string{{"docs", "dicom/1"}, {"docs", "dicom/2"}, {"secret", "dicom/3"}, {"sealed", "dicom/4"}, {"t1/scans", "dicom/5"}} {
		colStudy(t, s, c[0], c[1])
	}
	addTestDoc(t, s, "notes", "n", "en", "A note.", nil)
	s.CollectionManager = NewCollectionManager(s.DB)
	if err := s.CollectionManager.EnsureBucket(); err != nil {
		t.Fatal(err)
	}
	if err := s.CollectionManager.put("sealed", &CollectionConfig{ReadOnly: true}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []Permission{{Username: "rhea", Collection: "docs", Read: true}, {Username: "nora", Collection: "notes", Read: true}} {
		if _, err := s.AuthManager.CreateUser(p.Username, "password-123"); err != nil {
			t.Fatal(err)
		}
		if err := s.AuthManager.SetPermission(&p); err != nil {
			t.Fatal(err)
		}
	}
	return s
}

func colList(s *Server, c *JWTClaims) *httptest.ResponseRecorder {
	return owuiCall(s, c, http.MethodGet, "/v1/dicom/collections", strings.NewReader(""), nil)
}

// Each user is told of the collections it may read that hold studies, and
// nothing in the answer hints at another.
func TestDicomCollectionsPerUser(t *testing.T) {
	s := colServer(t)
	for user, want := range map[string]string{
		"root": `[{"name":"docs","studies":2,"canWrite":true},{"name":"sealed","studies":1,"canWrite":false},` +
			`{"name":"secret","studies":1,"canWrite":true},{"name":"t1/scans","studies":1,"canWrite":true}]`,
		"alice": `[{"name":"docs","studies":2,"canWrite":true}]`,
		"rhea":  `[{"name":"docs","studies":2,"canWrite":false}]`,
		"nora":  `[]`,
	} {
		if rec := colList(s, &JWTClaims{Username: user}); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != want {
			t.Errorf("%s: %d %s, want %s", user, rec.Code, rec.Body.String(), want)
		}
	}
	if rec := colList(s, nil); rec.Code != http.StatusUnauthorized && rec.Code != http.StatusForbidden {
		t.Errorf("without credentials: %d %s", rec.Code, rec.Body.String())
	}
	s.Mode = ModeRead
	if rec := colList(s, &JWTClaims{Username: "alice"}); strings.TrimSpace(rec.Body.String()) != `[{"name":"docs","studies":2,"canWrite":false}]` {
		t.Errorf("a read-only server: %s", rec.Body.String())
	}
}

// A tenant's member sees the tenant's own.
func TestDicomCollectionsOfATenant(t *testing.T) {
	s := colServer(t)
	names := func(ctx context.Context) string {
		found, err := s.dicomCollections(ctx, &dicomCollectionsRequest{})
		if err != nil {
			t.Fatal(err)
		}
		var list []string
		for _, c := range found {
			list = append(list, c.Name)
		}
		return strings.Join(list, " ")
	}
	tina := context.WithValue(context.Background(), authContextKey, &JWTClaims{Username: "tina", Tenant: "t1"})
	if got := names(tina); got != "t1/scans" {
		t.Errorf("a tenant's member: %q", got)
	}
}

// Without authentication the route follows the module's own switch.
func TestDicomCollectionsWithoutAuthentication(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	switchModules(t, s, FeatureDicom)
	colStudy(t, s, "scans", "dicom/1")
	if rec := colList(s, nil); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "needs authentication") {
		t.Errorf("not allowed by the operator: %d %s", rec.Code, rec.Body.String())
	}
	s.Dicom.AllowNoAuth = true
	if rec := colList(s, nil); strings.TrimSpace(rec.Body.String()) != `[{"name":"scans","studies":1,"canWrite":true}]` {
		t.Errorf("allowed: %d %s", rec.Code, rec.Body.String())
	}
}

func TestDicomCollectionsStorageErrors(t *testing.T) {
	s := colServer(t)
	root := context.WithValue(context.Background(), authContextKey, &JWTClaims{Username: "root"})
	if err := s.DBUpdateC("docs", func(tx *bolt.Tx) error {
		return tx.Bucket([]byte("docs")).Put(storage.DocKey("docs", genID("docs", "dicom/1", dicomDocumentLang)), []byte("{"))
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.dicomCollections(root, &dicomCollectionsRequest{}); err == nil {
		t.Error("a damaged study document was counted")
	}
	closeStorage(t, s)
	if _, err := s.dicomCollections(root, &dicomCollectionsRequest{}); err == nil {
		t.Error("a closed database gave a list")
	}
}
