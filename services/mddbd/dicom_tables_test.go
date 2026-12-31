package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mddb/internal/reference"
)

// A table of the operator replaces the published one, and one that cannot be used
// stops the start.
func TestDicomTablesOfTheOperator(t *testing.T) {
	file := func(name, from, old, replaced string) string {
		t.Helper()
		data, err := os.ReadFile(from) //nolint:gosec // G304: a file of the repository
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, []byte(strings.ReplaceAll(string(data), old, replaced)), 0o600); err != nil { //nolint:gosec // G703: a temporary directory of the test
			t.Fatal(err)
		}
		return path
	}
	models := file("models.json", "internal/stonefacts/models.json", `"tripleD2015"`, `"ofOurHospital"`)
	entries := file("entries.json", "internal/reference/entries.json", `"gao2011KidneyVolume"`, `"ofOurHospital"`)
	c, err := parseDicomConfig(dicomEnv(map[string]string{dicomStoneModelsEnv: models, dicomReferenceTableEnv: entries}))
	if err != nil {
		t.Fatal(err)
	}
	if c.stoneModels()[0].ID != "ofOurHospital" || len(c.referenceEntries()) != len(reference.Entries()) {
		t.Errorf("%+v", c.stoneModels()[0])
	}
	s := &Server{Dicom: c}
	if s.checkReferences(&dicomReferenceChoice{only: []string{"ofOurHospital"}}) != nil || s.checkReferences(&dicomReferenceChoice{only: []string{"gao2011KidneyVolume"}}) == nil {
		t.Error("the ids are not those of the table of the operator")
	}
	for name, path := range map[string]string{
		dicomStoneModelsEnv: file("bad.json", "internal/stonefacts/models.json", `"doi"`, `"nothing"`), dicomReferenceTableEnv: filepath.Join(t.TempDir(), "missing.json"),
	} {
		if _, err := parseDicomConfig(dicomEnv(map[string]string{name: path})); err == nil || !strings.Contains(err.Error(), name+": ") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestDicomReferencesList(t *testing.T) {
	s := dicomTestServer(t)
	list := hisGet[dicomReferenceList](t, s, "references", "", http.StatusOK)
	if len(list.Entries) != len(reference.Entries()) || list.Statement != reference.Statement || list.Entries[0].Study.Citation.DOI == "" {
		t.Errorf("%d entries, %s", len(list.Entries), list.Statement)
	}
	if rec := owuiCall(s, nil, http.MethodGet, "/v1/dicom/references", nil, nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("without a login: %d", rec.Code)
	}
}
