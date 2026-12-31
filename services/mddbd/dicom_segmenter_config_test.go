package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func smtSettings(set map[string]string) func(string) string {
	return func(name string) string { return set[name] }
}

func smtNames(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "names.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSegmenterSettings(t *testing.T) {
	c, err := readDicomSegmenter(smtSettings(nil))
	if err != nil || c.URL != "" || c.MaxJobs != 1 || c.Timeout != 30*time.Minute || c.AllowHTTP {
		t.Errorf("%v %+v", err, c)
	}
	c, err = readDicomSegmenter(smtSettings(map[string]string{
		dicomSegmenterURLEnv: "http://model.internal:8000/x", dicomSegmenterTokenEnv: "word", dicomSegmenterAllowHTTPEnv: "true",
		dicomSegmenterTimeoutEnv: "60000", dicomSegmenterMaxJobsEnv: "2",
		dicomSegmenterNamesEnv: smtNames(t, `{"Hepar":"liver","body-trunk":"","pancreas body":"pancreas"}`),
	}))
	if err != nil || c.URL != "http://model.internal:8000/x" || c.Token != "word" || !c.AllowHTTP || c.Timeout != time.Minute || c.MaxJobs != 2 {
		t.Errorf("%v %+v", err, c)
	}
	for name, want := range map[string]struct {
		organ string
		store bool
	}{
		"hepar": {"liver", true}, "body_trunk": {"", false}, "Kidney Left": {"leftKidney", true}, "leftKidney": {"leftKidney", true}, "liver": {"liver", true},
		"vertebra_L3": {"", true},
		// The server outlines a part of it only.
		"pancreas": {"", true}, "Pancreas_Body": {"pancreas", true},
	} {
		if organ, store := c.organ(name); organ != want.organ || store != want.store {
			t.Errorf("%s: %q %v", name, organ, store)
		}
	}
	if structureWords("Vertebra-L3") != "l3 vertebra" || structureWords("·") != "" {
		t.Errorf("%q", structureWords("Vertebra-L3"))
	}
}

func TestSegmenterSettingsThatAreWrong(t *testing.T) {
	for name, set := range map[string]map[string]string{
		dicomSegmenterURLEnv:       {dicomSegmenterURLEnv: "http://model.example"},
		dicomSegmenterAllowHTTPEnv: {dicomSegmenterAllowHTTPEnv: "maybe"},
		dicomSegmenterTimeoutEnv:   {dicomSegmenterTimeoutEnv: "10"},
		dicomSegmenterMaxJobsEnv:   {dicomSegmenterMaxJobsEnv: "many"},
	} {
		if _, err := readDicomSegmenter(smtSettings(set)); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, path := range []string{
		filepath.Join(t.TempDir(), "none"), t.TempDir(), smtNames(t, `["liver"]`), smtNames(t, `{"a":"wing"}`), smtNames(t, strings.Repeat(" ", dicomMaxNamesBytes+1)),
	} {
		if _, err := readDicomSegmenter(smtSettings(map[string]string{dicomSegmenterNamesEnv: path})); err == nil || !strings.Contains(err.Error(), dicomSegmenterNamesEnv) || strings.Contains(err.Error(), path) {
			t.Errorf("%s: %v", path, err)
		}
	}
}
