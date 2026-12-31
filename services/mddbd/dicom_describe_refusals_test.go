package main

import (
	"net/http"
	"strings"
	"testing"
)

func TestDescribeIsOffByDefault(t *testing.T) {
	s, m := dscServer(t)
	available := func(want bool) {
		t.Helper()
		if got := s.FeaturesList().DicomDescribe; got != want {
			t.Errorf("GET /v1/features says %t", got)
		}
		rec := owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/features", nil, nil)
		if strings.Contains(rec.Body.String(), `"dicomDescribe":true`) != want {
			t.Errorf("%s", rec.Body)
		}
	}
	available(true)
	if defaultDicomConfig().Describe {
		t.Error("on by default")
	}
	s.Dicom.Describe = false
	dscRefused(t, "off", m, dscCall(t, s, ""), http.StatusForbidden, "off", dicomDescribeEnv)
	available(false)
	s.Dicom.Describe = true

	for _, name := range []string{"MDDB_DESCRIBE_API_URL", "MDDB_DESCRIBE_API_KEY", "MDDB_DESCRIBE_MODEL"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, "")
			dscRefused(t, "without", m, dscCall(t, s, ""), http.StatusConflict, "notConfigured", name)
			available(false)
		})
	}
	if err := s.Features.Set(FeatureDicom, false, "test"); err != nil {
		t.Fatal(err)
	}
	available(false)
	if rec := dscCall(t, s, ""); rec.Code != http.StatusNotFound || len(m.bodies) != 0 {
		t.Errorf("module off: %d", rec.Code)
	}
}

func TestDescribeNeedsAuthentication(t *testing.T) {
	_, m := dscServer(t)
	s, cleanup := newHandlerTestServer(t)
	defer cleanup()
	s.Dicom = defaultDicomConfig()
	s.Dicom.Describe, s.Dicom.AllowNoAuth = true, true
	switchModules(t, s, FeatureDicom)
	dscSeries(nil).store(t, s, "docs", serKey)
	dscRefused(t, "without authentication", m, owuiCall(s, nil, http.MethodPost, "/v1/dicom/describe", strings.NewReader(`{"collection":"docs","key":"`+serKey+`"}`), nil),
		http.StatusForbidden, "noAuth", "MDDB_AUTH_ENABLED")
	if s.FeaturesList().DicomDescribe {
		t.Error("offered without authentication")
	}
}

func TestDescribeRefusesPrivateImages(t *testing.T) {
	s, m := dscServer(t)
	for name, c := range map[string]struct {
		policy         dicomBurnedInPolicy
		change         func(*serSeries)
		fields, reason string
	}{
		"burned in":             {dicomBurnedInFlagged, func(c *serSeries) { c.meta[dicomMetaBurnedIn] = "yes" }, "", "burnedIn"},
		"burned in, allowed":    {dicomBurnedInAllow, func(c *serSeries) { c.meta[dicomMetaBurnedIn] = "yes" }, `,"allowRecognizable":true`, "burnedIn"},
		"not stated, strict":    {dicomBurnedInStrict, func(c *serSeries) { c.meta[dicomMetaBurnedIn] = "unknown" }, "", "burnedIn"},
		"recognizable":          {dicomBurnedInAllow, func(c *serSeries) { c.header.Recognizable = "yes" }, "", "recognizable"},
		"a head":                {dicomBurnedInFlagged, func(c *serSeries) { c.meta[dicomMetaBodyPart] = "HEAD" }, "", "recognizable"},
		"recognizable declared": {dicomBurnedInFlagged, func(c *serSeries) { c.header.Recognizable, c.header.RecognizableDeclared = "yes", true }, "", "recognizable"},
	} {
		s.Dicom.BurnedIn = c.policy
		key := "dicom/2.25.1/" + strings.ReplaceAll(name, " ", "-")
		dscSeries(c.change).store(t, s, "docs", key)
		dscRefused(t, name, m, dscCallKey(s, key, c.fields), http.StatusConflict, c.reason, "")
	}
	s.Dicom.BurnedIn = dicomBurnedInFlagged
	for key, want := range map[string]string{"a-head": "", "recognizable": "", "not-stated,-strict": dicomBurnedInUnknownWarning} {
		made := mskDecode[dicomDescribeResponse](t, dscCallKey(s, "dicom/2.25.1/"+key, `,"allowRecognizable":true`), http.StatusOK)
		if made.Description.Warning != want {
			t.Errorf("%s: warning %q", key, made.Description.Warning)
		}
	}
}

func TestDescribeChecksTheRequest(t *testing.T) {
	s, m := dscServer(t)
	for fields, text := range map[string]string{
		`,"slices":[]`: "1 to 16", `,"slices":[1,1]`: "different", `,"slices":[-1]`: "slices must be", `,"slices":[99999]`: "slices must be",
		`,"slices":[1],"count":2`: "either", `,"slices":[1],"mask":"x"`: "either", `,"count":17`: "count", `,"count":-1`: "count",
		`,"slices":[6]`: "no slice", `,"window":{"center":1}`: "window", `,"window":{"center":1,"width":0}`: "width",
		`,"window":"lung"`: "valid JSON", `,"language":"no language"`: "BCP 47", `,"language":"en-x-phantom"`: "BCP 47", `,"language":"en-u-co-phonebk"`: "BCP 47",
		`,"focus":"` + strings.Repeat("ż", 501) + `"`: "500 characters", `,"focus":"` + strings.Repeat("x", dicomDescribeMaxBody) + `"`: "valid JSON",
	} {
		dscRefused(t, fields[:min(40, len(fields))], m, dscCall(t, s, fields), http.StatusBadRequest, "", text)
	}
	dscRefused(t, "no key", m, mskServe(s, dscRequest(`{"collection":"docs"}`)), http.StatusBadRequest, "", "key")
	dscRefused(t, "another series", m, mskServe(s, dscRequest(`{"collection":"docs","key":"x"}`)), http.StatusNotFound, "", "no such series")
	dscRefused(t, "another mask", m, dscCall(t, s, `,"mask":"x"`), http.StatusNotFound, "", "no such mask")
	if made := dscMade(t, s, `,"focus":"`+strings.Repeat("ż", 500)+`","language":"pt-br"`); made.Language != "pt-BR" {
		t.Errorf("%+v", made)
	}
}

func TestDescribeNeedsWritePermission(t *testing.T) {
	s, m := dscServer(t)
	for name, claims := range map[string]*JWTClaims{"nobody": nil, "a stranger": {Username: "mallory"}} {
		rec := owuiCall(s, claims, http.MethodPost, "/v1/dicom/describe", strings.NewReader(`{"collection":"docs","key":"`+serKey+`"}`), nil)
		if rec.Code != http.StatusForbidden && rec.Code != http.StatusUnauthorized || len(m.bodies) != 0 {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
}
