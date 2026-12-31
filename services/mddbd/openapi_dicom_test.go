package main

import (
	"slices"
	"testing"

	"gopkg.in/yaml.v3"
)

// dicomSpecOperation is what the guard below reads of a POST operation.
type dicomSpecOperation struct {
	RequestBody struct {
		Content map[string]struct {
			Schema struct {
				Required []string `yaml:"required"`
			} `yaml:"schema"`
		} `yaml:"content"`
	} `yaml:"requestBody"`
	Responses map[string]struct {
		Ref     string               `yaml:"$ref"`
		Headers map[string]yaml.Node `yaml:"headers"`
	} `yaml:"responses"`
}

// The two routes that import: which fields a client must send, that a refusal
// it may retry says when, and that a quota can refuse it.
func TestOpenAPIDescribesTheDicomForms(t *testing.T) {
	spec := loadOpenAPISpec(t)
	for path, required := range map[string][]string{
		"/v1/upload":     {"collection"}, // lang under a condition: TestUploadNeedsLang
		"/v1/dicom/mask": {"collection", "key", "labels", dicomMaskFilePart},
	} {
		node := spec.Paths[path]["post"]
		var op dicomSpecOperation
		if err := node.Decode(&op); err != nil {
			t.Fatal(err)
		}
		if got := op.RequestBody.Content["multipart/form-data"].Schema.Required; !slices.Equal(got, required) {
			t.Errorf("%s: required %v, want %v", path, got, required)
		}
		if _, ok := op.Responses["503"].Headers["Retry-After"]; !ok {
			t.Errorf("%s: 503 without Retry-After", path)
		}
		if op.Responses["507"].Ref != "#/components/responses/InsufficientStorage" {
			t.Errorf("%s: 507 is not described", path)
		}
	}
}

// lang can be left out only when there is nothing but DICOM to store.
func TestUploadNeedsLang(t *testing.T) {
	note := covJFile{"note.md", []byte("x")}
	for name, c := range map[string]struct {
		off   bool
		files []covJFile
		want  int
	}{
		"only DICOM":        {false, []covJFile{{"a", impFile(1)}}, 200},
		"DICOM and a note":  {false, []covJFile{{"a", impFile(1)}, note}, 400},
		"a note":            {false, []covJFile{note}, 400},
		"DICOM, module off": {true, []covJFile{{"a", impFile(1)}}, 400},
	} {
		s := impServer(t)
		if c.off {
			if err := s.Features.Set(FeatureDicom, false, "test"); err != nil {
				t.Fatal(err)
			}
		}
		rec := impPost(t, s, map[string]string{"lang": ""}, c.files...)
		if rec.Code != c.want {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
}
