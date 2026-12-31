package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	proto "mddb/proto"

	bolt "go.etcd.io/bbolt"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// S-01: a request that shows the gate one collection and the handler another.
// Alice may use "docs" only; every request here names "docs" where the gate
// used to look and "secret" where the handler looks.

const multipartType = "multipart/form-data; boundary=x"

// gateMethods are the methods every rule is tried with: a rule may differ by
// method, and several handlers decode a body whatever the method.
var gateMethods = []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}

// gateAnswer sends one request through the gate of pattern as who, and
// reports the status and the body the handler was given (nil: not reached).
func gateAnswer(s *Server, who *JWTClaims, method, pattern, query, contentType, body string) (int, []byte) {
	var got []byte
	h := asUser(who, s.httpGate(pattern, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		got = append([]byte{}, raw...)
	})))
	req := httptest.NewRequest(method, "/x"+query, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, got
}

// foreignBodies are bodies a handler decodes to the collection "secret".
var foreignBodies = []struct {
	name, contentType, body string
	want                    int
}{
	{"plain", jsonType, `{"collection":"secret"}`, http.StatusForbidden},
	{"multipart label", "multipart/x", `{"collection":"secret"}`, http.StatusForbidden},
	{"upper case label", "MULTIPART/FORM-DATA", `{"collection":"secret"}`, http.StatusForbidden},
	{"trailing text", jsonType, `{"collection":"secret"} x`, http.StatusBadRequest},
	{"second object", jsonType, `{"collection":"secret"}{"collection":"docs"}`, http.StatusBadRequest},
	{"trailing brace", jsonType, `{"collection":"secret"}}`, http.StatusBadRequest},
	{"trailing NUL", jsonType, `{"collection":"secret"}` + "\x00", http.StatusBadRequest},
	{"both", "multipart/x", `{"collection":"secret"} x`, http.StatusBadRequest},
	{"duplicate key, foreign last", jsonType, `{"collection":"docs","collection":"secret"}`, http.StatusForbidden},
	{"duplicate key, foreign first", jsonType, `{"collection":"secret","collection":"docs"}`, http.StatusForbidden},
	{"duplicate key, null last", jsonType, `{"collection":"secret","collection":null}`, http.StatusForbidden},
	{"capitalised", jsonType, `{"Collection":"secret"}`, http.StatusForbidden},
	{"upper case beside the right one", jsonType, `{"collection":"docs","COLLECTION":"secret"}`, http.StatusForbidden},
	{"escaped key", jsonType, `{"\u0063ollection":"secret"}`, http.StatusForbidden},
	{"mistyped field first", jsonType, `{"collections":5,"collection":"secret"}`, http.StatusForbidden},
	{"source collection", jsonType, `{"collection":"docs","SourceCollection":"secret"}`, http.StatusForbidden},
	{"list", jsonType, `{"collection":"docs","collections":["docs","secret"]}`, http.StatusForbidden},
	{"mixed list", jsonType, `{"collections":["secret",5]}`, http.StatusForbidden},
	{"duplicate lists", jsonType, `{"targetCollections":["secret"],"TARGETCOLLECTIONS":["docs"]}`, http.StatusForbidden},
	{"folded letter in a list key", jsonType, `{"collection` + "\u017f" + `":["secret"]}`, http.StatusForbidden},
	{"array around it", jsonType, `[{"collection":"secret"}]`, http.StatusBadRequest},
	{"broken after it", jsonType, `{"collection":"secret",`, http.StatusBadRequest},
}

// Every route whose permission depends on a collection, with every method and
// every variant: the handler is never reached. The admin routes refuse alice
// whatever she sends.
func TestGateReadsWhatTheHandlerReads(t *testing.T) {
	s := accessServer(t)
	collectionRoutes := 0
	for pattern, base := range httpAccessRules {
		for _, method := range gateMethods {
			rule := base.forMethod(method)
			if rule.class != accessCollection && rule.class != accessAdmin {
				continue
			}
			collectionRoutes++
			for _, tc := range foreignBodies {
				code, reached := gateAnswer(s, alice, method, pattern, "?collection=docs", tc.contentType, tc.body)
				if reached != nil {
					t.Errorf("%s %s, %s: the handler ran", method, pattern, tc.name)
				}
				if code != tc.want && code != http.StatusForbidden {
					t.Errorf("%s %s, %s: %d, want %d", method, pattern, tc.name, code, tc.want)
				}
			}
		}
	}
	if collectionRoutes < 5*len(gateMethods) {
		t.Fatalf("only %d rules walked", collectionRoutes)
	}
	for _, tc := range foreignBodies { // the exact status, on one plain rule
		if code, _ := gateAnswer(s, alice, http.MethodPost, "/v1/fts", "?collection=docs", tc.contentType, tc.body); code != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, code, tc.want)
		}
	}
}

// What the handler's decoder takes for a collection field, the gate does too.
func TestGateFoldsKeysAsTheDecoderDoes(t *testing.T) {
	for _, key := range []string{"collection", "Collection", "COLLECTION", "cOlLeCtIoN", "collections", "collection\u017f",
		"\u017fourceCollection", "sourcecollection", "TARGETcollections", "source_collection", "target-collections", "collection ", "colection"} {
		body := map[string]any{key: "a"}
		if folded := strings.ToLower(key); strings.HasSuffix(folded, "s") || strings.HasSuffix(folded, "\u017f") {
			body[key] = []string{"a"}
		}
		raw, _ := json.Marshal(body)
		var decoded struct {
			Collection        string   `json:"collection"`
			SourceCollection  string   `json:"sourceCollection"`
			Collections       []string `json:"collections"`
			TargetCollections []string `json:"targetCollections"`
		}
		if err := json.NewDecoder(bytes.NewReader(raw)).Decode(&decoded); err != nil {
			t.Fatal(err)
		}
		seen := decoded.Collection + decoded.SourceCollection + strings.Join(decoded.Collections, "") + strings.Join(decoded.TargetCollections, "")
		named, err := readBodyCollections(raw)
		if err != nil || seen != "" && !slices.Contains(named.names, "a") {
			t.Errorf("%q: the decoder reads %q, the gate %v (%v)", key, seen, named.names, err)
		}
	}
}

// The gate accepts exactly the bodies that are nothing, null or one object.
func TestReadBodyCollectionsAcceptsOneObject(t *testing.T) {
	for body, valid := range map[string]bool{
		"": true, " \n\t": true, "null": true, " null ": true, "{}": true, ` {"a":[1,{"collection":"nested"}]} ` + "\n": true,
		"x": false, "null x": false, "[]": false, `"a"`: false, "1": false, "{": false, `{"a"}`: false, `{"a":}`: false, `{"a":1`: false,
		`{"a":1,}`: false, `{"a":1 "b":2}`: false, `{,"a":1}`: false, `{a:1}`: false, `{"collection":x}`: false, "{} {}": false, "{}{": false, "{} null": false,
		"--x\r\n\r\n{}": false, "collection=docs": false, "\ufeff{}": false,
	} {
		named, err := readBodyCollections([]byte(body))
		if (err == nil) != valid || err != nil && !errors.Is(err, errBodyNotObject) {
			t.Errorf("%q: %v, want valid=%v", body, err, valid)
		}
		if len(named.names) != 0 || named.collection {
			t.Errorf("%q named %v", body, named.names)
		}
	}
}

// An entry point that acts on the whole server when the handler sees no
// collection is not opened by a collection named where the handler does not
// look.
func TestGateServerWideWhenTheHandlerSeesNoCollection(t *testing.T) {
	s := accessServer(t)
	for _, tc := range []struct{ method, pattern, query, body string }{
		{http.MethodPost, "/v1/webhooks", "?collection=docs", `{"url":"https://example.com"}`},
		{http.MethodPost, "/v1/webhooks", "", `{"collections":["docs"]}`},
		{http.MethodPost, "/v1/webhooks", "", `{"collection":"docs","collection":""}`},
		{http.MethodPost, "/v1/spell-suggest", "?collection=docs", `{"text":"a","lang":"en"}`},
		{http.MethodPost, "/v1/spell-cleanup", "?collection=docs", `{"text":"a","lang":"en"}`},
		{http.MethodPut, "/v1/spell-dictionary", "?collection=docs", `{"words":["a"],"lang":"en"}`},
		{http.MethodDelete, "/v1/spell-dictionary", "?collection=docs", ``},
		{http.MethodGet, "/v1/spell-dictionary", "?collections=docs", ``},
		{http.MethodGet, "/v1/spell-dictionary", "", `{"collection":"docs"}`},
		{http.MethodGet, "/v1/bulk-ingest-jobs", "?collections=docs", ``},
		{http.MethodGet, "/v1/bulk-ingest-jobs", "?collection=&collection=docs", ``},
		{http.MethodGet, "/v1/storage", "?collections=docs", ``},
		{http.MethodGet, "/v1/storage", "", `{"collection":"docs"}`},
		{http.MethodGet, "/v1/indexing-status", "?collections=docs", ``},
	} {
		if code, reached := gateAnswer(s, alice, tc.method, tc.pattern, tc.query, jsonType, tc.body); code != http.StatusForbidden || reached != nil {
			t.Errorf("%s %s%s %s: %d, reached=%v", tc.method, tc.pattern, tc.query, tc.body, code, reached != nil)
		}
		if _, reached := gateAnswer(s, root, tc.method, tc.pattern, tc.query, jsonType, tc.body); reached == nil {
			t.Errorf("%s %s%s %s: the administrator was refused", tc.method, tc.pattern, tc.query, tc.body)
		}
	}
	for _, tc := range []struct{ method, pattern, query, body string }{
		{http.MethodPost, "/v1/webhooks", "", `{"collection":"docs"}`},
		{http.MethodPut, "/v1/spell-dictionary", "", `{"collection":"docs"}`},
		{http.MethodGet, "/v1/spell-dictionary", "?collection=docs", ``},
		{http.MethodGet, "/v1/bulk-ingest-jobs", "?collection=docs", ``},
		{http.MethodGet, "/v1/storage", "?collection=docs", ``},
	} {
		if code, reached := gateAnswer(s, alice, tc.method, tc.pattern, tc.query, "", tc.body); reached == nil {
			t.Errorf("%s %s%s %s on her own collection: %d", tc.method, tc.pattern, tc.query, tc.body, code)
		}
	}
}

// storedDocs counts the documents stored in a collection.
func storedDocs(t *testing.T, s *Server, collection string) int {
	t.Helper()
	n := 0
	if err := s.DBViewC(collection, func(tx *bolt.Tx) error {
		c := tx.Bucket([]byte("docs")).Cursor()
		prefix := []byte("doc|" + collection + "|")
		for k, _ := c.Seek(prefix); bytes.HasPrefix(k, prefix); k, _ = c.Next() {
			n++
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return n
}

// The same through the registered routes, by effect: nothing of the other
// collection is answered and nothing is written to it.
func TestForeignBodiesHaveNoEffect(t *testing.T) {
	s, h := aliasGateServer(t)
	before := storedDocs(t, s, "secret")
	if before == 0 {
		t.Fatal("the count finds no document")
	}
	const doc = `"documents":[{"key":"planted","lang":"en","contentMd":"planted"}]`
	for _, route := range []struct{ path, rest string }{
		{"/v1/search", `"limit":5`},
		{"/v1/export", `"format":"ndjson"`},
		{"/v1/get", `"key":"a","lang":"en"`},
		{"/v1/fts", `"query":"private"`},
		{"/v1/ingest", doc},
		{"/v1/add-batch", doc},
	} {
		for _, tc := range foreignBodies {
			if !strings.HasPrefix(tc.body, "{") {
				continue
			}
			body := "{" + route.rest + "," + tc.body[1:]
			rec := postBody(h, route.path+"?collection=docs", tc.contentType, body)
			if rec.Code != tc.want {
				t.Errorf("%s, %s: %d %s, want %d", route.path, tc.name, rec.Code, rec.Body.String(), tc.want)
			}
			if strings.Contains(rec.Body.String(), "private") {
				t.Errorf("%s, %s: answered another collection's document", route.path, tc.name)
			}
		}
	}
	if n := storedDocs(t, s, "secret"); n != before {
		t.Errorf("%d documents in the other collection, want %d", n, before)
	}
}

// Requests honest clients send keep working.
func TestHonestBodiesPassTheGate(t *testing.T) {
	s, h := aliasGateServer(t)
	for _, contentType := range []string{jsonType, "application/json; charset=utf-8", formType, "text/plain", ""} {
		for _, body := range []string{`{"collection":"docs","query":"release"}`, "\n {\"collection\":\"mine\",\"query\":\"release\"} \r\n"} {
			if rec := postBody(h, "/v1/fts", contentType, body); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "release notes") {
				t.Errorf("%q as %q: %d %s", body, contentType, rec.Code, rec.Body.String())
			}
		}
	}
	batch := `{"collection":"mine","documents":[{"key":"b1","lang":"en","contentMd":"one","meta":{"collection":["secret"]}},{"key":"b2","lang":"en","contentMd":"{} x"}]}`
	before := storedDocs(t, s, "docs")
	if rec := postBody(h, "/v1/add-batch", jsonType, batch); rec.Code != http.StatusOK || storedDocs(t, s, "docs") != before+2 {
		t.Errorf("a batch: %d %s", rec.Code, rec.Body.String())
	}
	for _, body := range []string{"", "null", " "} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/checksum?collection=docs", strings.NewReader(body)))
		if rec.Code != http.StatusOK {
			t.Errorf("a query with the body %q: %d %s", body, rec.Code, rec.Body.String())
		}
	}
	body := `{"collection":"docs","pad":"` + strings.Repeat("x", 9000) + `"}`
	if _, got := gateAnswer(s, alice, http.MethodPost, "/v1/fts", "", jsonType, body); string(got) != body {
		t.Errorf("the handler was given %d bytes of %d", len(got), len(body))
	}
	if code, _ := gateAnswer(s, alice, http.MethodPost, "/v1/fts", "?collection=secret", jsonType, `{"collection":"docs"}`); code != http.StatusForbidden {
		t.Errorf("another collection in the query: %d", code)
	}
}

// multipartForm is a multipart body with one file and the fields.
func multipartForm(t *testing.T, filename, content string, fields map[string]string) (contentType, body string) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	part, err := w.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = part.Write([]byte(content))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return w.FormDataContentType(), buf.String()
}

// The routes that take a file: their rule is ruleHandler and the handler
// authorizes the collection it stores into, whatever the query says.
func TestFileRoutesAuthorizeInTheHandler(t *testing.T) {
	s, h := aliasGateServer(t)
	const wiki = `<mediawiki><page><title>Planted</title><ns>0</ns><id>1</id><revision><id>1</id><text>planted</text></revision></page></mediawiki>`
	for _, tc := range []struct{ path, file, content string }{
		{"/v1/upload", "a.md", "# planted"},
		{"/v1/import-wiki", "dump.xml", wiki},
	} {
		if httpAccessRules[tc.path].class != accessHandler {
			t.Errorf("%s is not listed as authorized in its handler", tc.path)
		}
		for collection, want := range map[string]int{"secret": http.StatusForbidden, "theirs": http.StatusForbidden, "docs": http.StatusOK, "mine": http.StatusOK} {
			theirs := storedDocs(t, s, "secret")
			contentType, body := multipartForm(t, tc.file, tc.content, map[string]string{"collection": collection, "lang": "en", "key": "up-" + collection})
			if rec := postBody(h, tc.path, contentType, body); rec.Code != want {
				t.Errorf("%s to %s: %d %s, want %d", tc.path, collection, rec.Code, rec.Body.String(), want)
			}
			// With both given, the handler checks and stores into the same one.
			_ = postBody(h, tc.path+"?collection=docs", contentType, body)
			if rec := postBody(h, tc.path+"?collection=secret", contentType, body); rec.Code != http.StatusForbidden {
				t.Errorf("%s to %s, another collection in the query: %d", tc.path, collection, rec.Code)
			}
			if storedDocs(t, s, "secret") != theirs {
				t.Errorf("%s to %s wrote into the other collection", tc.path, collection)
			}
		}
	}
	// The raw form of the wiki import takes the collection from the query.
	for collection, want := range map[string]int{"secret": http.StatusForbidden, "docs": http.StatusOK} {
		if rec := postBody(h, "/v1/import-wiki?lang=en&collection="+collection, "application/octet-stream", wiki); rec.Code != want {
			t.Errorf("raw wiki dump to %s: %d %s, want %d", collection, rec.Code, rec.Body.String(), want)
		}
	}
}

// The other routes authorized in their handler that take a JSON body.
func TestHandlerRoutesIgnoreTheQuery(t *testing.T) {
	_, h := aliasGateServer(t)
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodPost, "/v1/curation?collection=docs", `{"collection":"secret","query":"x"}`},
		{http.MethodPut, "/v1/aliases/new?collection=docs", `{"collection":"secret"}`},
	} {
		for _, label := range []string{jsonType, multipartType} {
			for _, tail := range []string{"", " x"} {
				req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body+tail))
				req.Header.Set("Content-Type", label)
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				if rec.Code != http.StatusForbidden && rec.Code != http.StatusBadRequest {
					t.Errorf("%s %s as %s%s: %d %s", tc.method, tc.path, label, tail, rec.Code, rec.Body.String())
				}
			}
		}
	}
}

// The dicom handlers check the collection they decoded themselves, so a gap
// in the gate alone does not open them.
func TestDicomHandlersAuthorizeWithoutTheGate(t *testing.T) {
	s := dicomTestServer(t)
	serCT().store(t, s, "secret", serKey)
	serCT().store(t, s, "docs", serKey)
	body := `{"collection":"%s","key":"` + serKey + `","series":["` + serKey + `"],"subjectId":"x"}`
	query := "?collection=%s&subjectId=x&key=" + serKey
	for path, tc := range map[string]struct {
		handler http.HandlerFunc
		method  string
	}{
		"/v1/dicom/measure":  {s.handleDicomMeasure, http.MethodPost},
		"/v1/dicom/compare":  {s.handleDicomCompare, http.MethodPost},
		"/v1/dicom/timeline": {s.handleDicomTimeline, http.MethodGet},
		"/v1/dicom/image":    {s.handleDicomImage, http.MethodGet},
		"/v1/dicom/surface":  {s.handleDicomSurface, http.MethodGet},
	} {
		for collection, forbidden := range map[string]bool{"secret": true, "docs": false} {
			req := httptest.NewRequest(tc.method, path+fmt.Sprintf(query, collection), strings.NewReader(fmt.Sprintf(body, collection)))
			rec := httptest.NewRecorder()
			asUser(alice, tc.handler).ServeHTTP(rec, req)
			if (rec.Code == http.StatusForbidden) != forbidden {
				t.Errorf("%s on %s: %d %.200s", path, collection, rec.Code, rec.Body.String())
			}
		}
	}
}

// An MCP tool's arguments: a field the tool's decoder folds to "collection"
// is checked, and a tool that acts on everything when it finds no collection
// is not opened by one named in a field it does not read.
func TestToolGateReadsWhatTheToolReads(t *testing.T) {
	s := dicomTestServer(t)
	serCT().store(t, s, "secret", serKey)
	for name, args := range map[string]map[string]any{
		"dicom_measure":          {"Collection": "secret", "collections": []any{"docs"}, "key": serKey},
		"dicom_image":            {"COLLECTION": "secret", "source_collection": "docs", "key": serKey},
		"register_webhook":       {"collections": []any{"docs"}, "url": "https://example.com"},
		"bulk_ingest_list":       {"source_collection": "docs"},
		"list_curation_rules":    {"collections": []any{"docs"}},
		"get_indexing_status":    {"collections": []any{"docs"}},
		"reference_search":       {"collection": "docs", "query": "x"},
		"reference_symbol":       {"collection": "docs", "name": "x"},
		"reference_examples":     {"collections": []any{}, "collection": "docs"},
		"reference_dependencies": {"collections": "docs", "file": "x"},
	} {
		if res := mcpCallAs(s, alice, name, args); !mcpDenied(res) {
			t.Errorf("%s %v: %.300v", name, args, res)
		}
	}
	for name, args := range map[string]map[string]any{
		"get_indexing_status": {"collection": "docs"},
		"reference_search":    {"collections": []any{"docs"}, "query": "x"},
	} {
		if res := mcpCallAs(s, alice, name, args); mcpDenied(res) {
			t.Errorf("%s on her own collection: %v", name, res)
		}
	}
}

// The gRPC gate reads a request's fields and the messages directly in it, not
// those in a list or map: no request may name a collection there.
func TestNoRequestNamesACollectionInAList(t *testing.T) {
	seen := map[protoreflect.FullName]bool{}
	var walk func(path string, m protoreflect.MessageDescriptor, inList bool)
	walk = func(path string, m protoreflect.MessageDescriptor, inList bool) {
		if inList {
			if seen[m.FullName()] {
				return
			}
			seen[m.FullName()] = true
		}
		for i := 0; i < m.Fields().Len(); i++ {
			f := m.Fields().Get(i)
			if inList && (aliasProtoStringFields[f.Name()] || aliasProtoListFields[f.Name()]) {
				t.Errorf("%s.%s is not checked by the gate", path, f.Name())
			}
			if f.Message() != nil {
				walk(path+"."+string(f.Name()), f.Message(), inList || f.IsList() || f.IsMap())
			}
		}
	}
	services := proto.File_mddb_proto.Services()
	for i := 0; i < services.Len(); i++ {
		methods := services.Get(i).Methods()
		for j := 0; j < methods.Len(); j++ {
			if m := methods.Get(j); grpcAccessRules["/"+string(services.Get(i).FullName())+"/"+string(m.Name())].class == accessCollection {
				walk(string(m.Name()), m.Input(), false)
			}
		}
	}
	if len(seen) == 0 {
		t.Error("no message in a list was walked")
	}
}
