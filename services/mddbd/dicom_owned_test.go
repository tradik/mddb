package main

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	bolt "go.etcd.io/bbolt"
)

// ownStudy is a document with every owned key.
func ownStudy() map[string][]string {
	meta := map[string][]string{"label": {"left"}}
	for _, key := range dicomOwnedMeta {
		meta[key] = []string{"stored-" + key}
	}
	meta[metaKind] = []string{dicomKindSeries}
	return meta
}

// Every key of the table: another value, a second one or none is refused, the
// stored one and leaving it out are not, and neither changes what is stored.
func TestOwnedMetaKeys(t *testing.T) {
	for _, key := range dicomOwnedMeta {
		stored := ownStudy()
		for _, values := range [][]string{{"other"}, {}, {stored[key][0], "second"}} {
			_, err := ownedMeta(stored, map[string][]string{key: values})
			if refused := asOwnedError(err); refused == nil || !strings.Contains(err.Error(), "meta."+key+" ") || strings.Contains(err.Error(), "stored-") {
				t.Errorf("%s=%q: %v", key, values, err)
			}
		}
		for _, sent := range []map[string][]string{{}, nil, {key: stored[key]}, {"label": {"right"}, "mine": {"x"}}} {
			before := maps.Clone(sent)
			kept, err := ownedMeta(stored, sent)
			want := ownStudy()
			delete(want, "label")
			maps.Copy(want, sent)
			if err != nil || !reflect.DeepEqual(kept, want) || !reflect.DeepEqual(sent, before) {
				t.Errorf("%v: %v %v", sent, kept, err)
			}
		}
		// Adding one the document does not have is a change too.
		delete(stored, key)
		if _, err := ownedMeta(stored, map[string][]string{key: {"new"}}); key != metaKind && asOwnedError(err) == nil {
			t.Errorf("%s was added", key)
		}
	}
	for _, key := range []string{"label", "description", "bodyPart", "reviewStatus", "sliceIndex", "source"} {
		if slices.Contains(dicomOwnedMeta, key) {
			t.Errorf("%s is for people to edit", key)
		}
	}
	for _, key := range append(slices.Clone(dicomIdentifierKeys), metaKind, dicomMetaSubjectID) {
		if !slices.Contains(dicomOwnedMeta, key) {
			t.Errorf("%s is not owned", key)
		}
	}
}

func TestOwnedMetaKinds(t *testing.T) {
	kind := func(kinds ...string) map[string][]string { return map[string][]string{metaKind: kinds} }
	for name, tc := range map[string]struct {
		stored, meta map[string][]string
		want         error
	}{
		"a new study":         {nil, kind(dicomKindStudy), errOwnedNewKind},
		"a new description":   {nil, kind(dicomKindDescription), errOwnedNewKind},
		"a second kind":       {nil, kind("note", dicomKindMask), errOwnedNewKind},
		"a note to a series":  {kind("note"), kind(dicomKindSeries), errOwnedNewKind},
		"a finding to a mask": {kind(dicomKindFinding), kind(dicomKindMask), errOwnedNewKind},
		"a finding to a note": {kind(dicomKindFinding), kind("note"), errOwnedKind},
		"a file to nothing":   {kind(dicomKindFile), nil, errOwnedKind},
		"a finding to a file": {kind(dicomKindFinding), kind(dicomKindFile), errOwnedKind},
		"a new finding":       {nil, kind(dicomKindFinding), nil},
		"a note to a finding": {kind("note"), kind(dicomKindFinding), nil},
		"a finding":           {kind(dicomKindFinding), map[string][]string{metaKind: {dicomKindFinding}, "subjectId": {"x"}}, nil},
		"a note":              {map[string][]string{metaKind: {"note"}, "subjectId": {"a"}}, map[string][]string{"subjectId": {"b"}}, nil},
		"nothing":             {nil, nil, nil},
	} {
		meta, err := ownedMeta(tc.stored, tc.meta)
		if !errors.Is(err, tc.want) || err == nil && !reflect.DeepEqual(meta, tc.meta) {
			t.Errorf("%s: %v %v", name, meta, err)
		}
	}
}

// Nothing a client sends sets the exemption: only the module's own store of a
// document does.
func TestOwnedExemptionIsInternal(t *testing.T) {
	sources := os.DirFS(".")
	names, err := fs.Glob(sources, "*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		source, err := fs.ReadFile(sources, name)
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(name, "_test.go") || name == "dicom_docs.go" {
			continue
		}
		if strings.Contains(string(source), "dicomModule:") && name != "document_ops.go" || strings.Contains(string(source), "dicomModule =") {
			t.Errorf("%s sets the exemption", name)
		}
	}
	field, _ := reflect.TypeFor[docWrite]().FieldByName("dicomModule")
	if field.IsExported() || field.Tag != "" {
		t.Error("the exemption could be decoded from a request")
	}
	// Under every name it might have in a body, a query or a header.
	e := s4Server(t, false)
	s4Doc(t, e.s, "study", s4Study())
	r := e.call("root", "POST", "/v1/add?dicomModule=true&internal=true", `{"collection":"scans","key":"study","lang":"en_US","contentMd":"x",`+
		`"dicomModule":true,"DicomModule":true,"origin":"module","meta":{"subjectId":["S2"],"dicomModule":["true"]}}`)
	if r.status != 409 {
		t.Errorf("%d %s", r.status, r.body)
	}
}

// ownView runs f in a read transaction of collection "docs".
func ownView(t *testing.T, s *Server, f func(c *ownedCheck)) {
	t.Helper()
	if err := s.DBViewC("docs", func(tx *bolt.Tx) error {
		f(newOwnedCheck(tx, s.BucketNames.IdxMeta, "docs"))
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

// What a batch prepared is compared again with what is stored when it commits.
func TestOwnedCheckInTheTransaction(t *testing.T) {
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	addTestDoc(t, s, "docs", "note", "en", "x", nil)
	ownView(t, s, func(c *ownedCheck) {
		if err := c.check("any", ownStudy()); err != nil || !c.holdsDicom {
			t.Errorf("the first of its kind: %v", err)
		}
	})
	study := addTestDoc(t, s, "docs", "k", "en", "x", ownStudy())
	ownView(t, s, func(c *ownedCheck) {
		if err := c.check(study.ID, ownStudy()); err != nil {
			t.Errorf("as stored: %v", err)
		}
		if err := c.check("new", nil); err != nil {
			t.Errorf("a new document: %v", err)
		}
		// Prepared before the import stored the study.
		if err := c.check(study.ID, map[string][]string{"label": {"x"}}); !errors.Is(err, errOwnedRace) {
			t.Errorf("keys are missing: %v", err)
		}
		if err := c.check(study.ID, map[string][]string{metaKind: {"note"}}); asOwnedError(err) == nil {
			t.Errorf("another kind: %v", err)
		}
	})
	cmpBreakDoc(t, s, "k", "en")
	ownView(t, s, func(c *ownedCheck) {
		if err := c.check(study.ID, nil); err == nil {
			t.Error("an unreadable document is replaced")
		}
	})
	if indexHoldsDicom(nil, "c") {
		t.Error("no index holds something")
	}
}

// A document twice in one batch: the finding stored first keeps its kind.
func TestOwnedTwiceInABatch(t *testing.T) {
	for _, extreme := range []bool{false, true} {
		e := s4Server(t, extreme)
		body := `{"collection":"scans","documents":[{"key":"twice","lang":"en_US","contentMd":"x","meta":{"kind":["dicomFinding"]}},` +
			`{"key":"twice","lang":"en_US","contentMd":"y","meta":{"kind":["note"]}}]}`
		r := e.call("clinician", "POST", "/v1/add-batch", body)
		if kind := first(s4Meta(t, e.s, "twice")[metaKind]); kind != dicomKindFinding {
			t.Errorf("extreme %v: %s after %d %s", extreme, kind, r.status, r.body)
		}
	}
}

// A schema sees the owned keys a write leaves out, and its message, which quotes
// values, is not passed on for them.
func TestOwnedKeysAndSchemas(t *testing.T) {
	e := s4Server(t, false)
	if err := e.s.SchemaManager.Set("scans", `{"required":["subjectId"],"properties":{"color":{"type":"string","enum":["red"]},"patientId":{"type":"string","enum":["SECRET-4711"]}}}`); err != nil {
		t.Fatal(err)
	}
	s4Doc(t, e.s, "study", s4Study())
	addTestDoc(t, e.s, "scans", "finding", "en_US", "x", map[string][]string{metaKind: {dicomKindFinding}, "subjectId": {"S1"}})
	write := func(key, meta string) e2eReply {
		return e.call("clinician", "POST", "/v1/add", `{"collection":"scans","key":"`+key+`","lang":"en_US","contentMd":"x","meta":{`+meta+`}}`)
	}
	for name, tc := range map[string]struct {
		key, meta string
		status    int
		says      string
	}{
		"left out":           {"study", `"color":["red"]`, 200, ""},
		"changed":            {"study", `"patientId":["X"]`, 409, "meta.patientId"},
		"another key wrong":  {"study", `"color":["blue"]`, 400, errOwnedSchema.Error()},
		"a finding without":  {"finding", `"kind":["dicomFinding"]`, 400, errOwnedSchema.Error()},
		"a new one without":  {"new", `"color":["red"]`, 400, "subjectId"},
		"a new one with all": {"new", `"subjectId":["maths"]`, 200, ""},
	} {
		if r := write(tc.key, tc.meta); r.status != tc.status || !strings.Contains(string(r.body), tc.says) {
			t.Errorf("%s: %d %s", name, r.status, r.body)
		}
	}
	s := &Server{}
	if err := s.checkMetaSchema("c", "k", "en", nil); err != nil {
		t.Error(err)
	}
	if err := s.checkKeptMeta("c", nil, nil); err != nil {
		t.Error(err)
	}
}
