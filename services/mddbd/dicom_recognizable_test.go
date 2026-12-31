package main

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// s3Said is what a file declares about recognizable features.
func s3Said(value string) dicomElement { return dicomElement{0x0028, 0x0302, "CS", value} }

// s3Head imports a head whose files declare value.
func s3Head(t *testing.T, s *Server, value string) {
	t.Helper()
	part, clean := dicomElement{0x0018, 0x0015, "CS", "HEAD"}, dicomElement{0x0028, 0x0301, "CS", "NO"}
	impWant(t, impUpload(t, s, nil, impFile(1, s3Said(value), clean, part), impFile(2, s3Said(value), clean, part)), http.StatusOK)
}

func TestDicomPicturesOfAHeadCarryAWarning(t *testing.T) {
	s := impServer(t)
	s3Head(t, s, "")
	key := url.QueryEscape(impSeriesKey)
	get := func(path string) http.Header {
		t.Helper()
		rec := owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, path, nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		return rec.Header()
	}
	want := map[string]string{"X-Dicom-Recognizable": "yes", "X-Dicom-Warning": dicomRecognizableWarning}
	serHeaders(t, "image", get("/v1/dicom/image?collection=docs&key="+key), want)
	h := get("/v1/dicom/surface?collection=docs&huMin=-2000&huMax=3000&key=" + key)
	serHeaders(t, "surface", h, want)
	for name := range want {
		if !strings.Contains(strings.Join(h.Values("Access-Control-Expose-Headers"), ","), name) {
			t.Errorf("%s is not exposed", name)
		}
	}
	req := &dicomSurfaceRequest{Collection: "docs", Key: impSeriesKey, HuMin: new(-2000), HuMax: new(3000), MaxTriangles: 10_000}
	if res, err := s.dicomSurface(t.Context(), req); err != nil || res.Meta.Recognizable != "yes" {
		t.Errorf("the file does not say it: %v", err)
	}
}

func TestDicomWarningsAreJoined(t *testing.T) {
	h := http.Header{}
	setDicomPrivacyHeaders(h, "yes", dicomBurnedInYesWarning)
	if got := h.Get("X-Dicom-Warning"); got != dicomBurnedInYesWarning+" "+dicomRecognizableWarning {
		t.Error(got)
	}
	for _, r := range h.Get("X-Dicom-Warning") {
		if r < ' ' || r > '~' {
			t.Errorf("%q in a header", r)
		}
	}
	h = http.Header{}
	if setDicomPrivacyHeaders(h, "unknown", ""); h.Get("X-Dicom-Recognizable") != "unknown" || h["X-Dicom-Warning"] != nil {
		t.Errorf("%v", h)
	}
}

// Only what a file declares keeps a picture from an MCP client; a head by its
// body part is served with the warning.
func TestDicomDeclaredFacesAreKeptFromMCP(t *testing.T) {
	for _, c := range []struct {
		said    string
		policy  dicomBurnedInPolicy
		refused bool
	}{
		{"YES", dicomBurnedInFlagged, true}, {"YES", dicomBurnedInStrict, true}, {"YES", dicomBurnedInAllow, false},
		{"", dicomBurnedInFlagged, false}, {"", dicomBurnedInStrict, false},
	} {
		s := impServer(t)
		s.Dicom.BurnedIn = c.policy
		s3Head(t, s, c.said)
		res, err := s.dicomImage(t.Context(), &dicomImageRequest{Collection: "docs", Key: impSeriesKey, MaxSize: 64})
		if err != nil {
			t.Fatal(err)
		}
		ctx, _ := withMCPImages(t.Context())
		text, err := s.attachDicomImage(ctx, res)
		if c.refused {
			serWant(t, c.said+" "+string(c.policy), err, http.StatusForbidden, dicomBurnedInEnv)
			if !strings.Contains(err.Error(), "can be recognized") {
				t.Errorf("why: %v", err)
			}
			continue
		}
		if err != nil || !strings.Contains(text, dicomRecognizableWarning) || !strings.Contains(text, `"recognizable":"yes"`) {
			t.Errorf("%q %s: %v %s", c.said, c.policy, err, text)
		}
	}
}
