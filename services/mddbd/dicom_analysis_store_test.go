package main

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

// The masks of an analysis are masks like the others.
func TestDicomAnalysisStoresMasks(t *testing.T) {
	s := trunkServer(t)
	key := `"key":"` + trunkAfter + `"`
	spine := anaAsk[dicomSpineAnswer](t, s, "spine", key+`,"storeMasks":true`)
	if len(spine.Masks) != len(spine.Spine.Vertebrae) {
		t.Fatalf("%d masks of %d vertebrae", len(spine.Masks), len(spine.Spine.Vertebrae))
	}
	stored := map[string][2]string{} // by key, the part and the level
	for i, m := range spine.Masks {
		if v := spine.Spine.Vertebrae[i]; m.Label != v.Label || m.Level != v.Level {
			t.Errorf("%+v for %s", m, v.Label)
		}
		stored[m.Key] = [2]string{"vertebra", m.Label}
	}
	aorta := anaAsk[dicomAortaAnswer](t, s, "aorta", key+`,"storeMasks":true`)
	if aorta.Masks == nil || aorta.Masks.Vessel != trunkAfter+"/masks/analysis-aorta-vessel" || aorta.Masks.Calcium != trunkAfter+"/masks/analysis-aorta-calcium" {
		t.Fatalf("%+v", aorta.Masks)
	}
	stored[aorta.Masks.Vessel], stored[aorta.Masks.Calcium] = [2]string{dicomPartVessel, ""}, [2]string{dicomPartCalcium, ""}
	body := anaAsk[dicomBodyAnswer](t, s, "body", key+`,"storeMasks":true`)
	if len(body.Masks) != len(dicomTissues) {
		t.Errorf("%v", body.Masks)
	}
	for part, at := range body.Masks {
		stored[at] = [2]string{part, body.Body.Reference.Level}
	}
	masks, err := s.dicomMasksOf("docs", trunkAfter)
	if err != nil || len(masks) != len(stored) {
		t.Fatalf("%d masks stored, want %d: %v", len(masks), len(stored), err)
	}
	for at, want := range stored {
		doc, err := s.loadDocByRef("docs", at, dicomDocumentLang)
		if err != nil {
			t.Fatal(err)
		}
		m := dicomMeta(doc.Meta)
		if m.text(dicomMetaAnalysisPart) != want[0] || m.text(dicomMetaAnalysisLevel) != want[1] || !strings.HasSuffix(m.text(dicomMetaMethod), "Analysis") ||
			!strings.Contains(string(doc.ContentMD), "outlined by the server in an analysis") {
			t.Errorf("%s: %v\n%s", at, doc.Meta, doc.ContentMD)
		}
	}
	// They can be measured and shown, and a second run replaces them.
	if rec := mskCall(t, s, "/v1/dicom/measure", "application/json", `{"collection":"docs",`+key+`,"mask":"`+aorta.Masks.Vessel+`"}`); rec.Code != http.StatusOK {
		t.Errorf("measuring: %d %s", rec.Code, rec.Body)
	}
	if rec := owuiCall(s, &JWTClaims{Username: "alice"}, http.MethodGet, "/v1/dicom/surface?collection=docs&key="+trunkAfter+"&mask="+aorta.Masks.Vessel, nil, nil); rec.Code != http.StatusOK {
		t.Errorf("the surface: %d %s", rec.Code, rec.Body)
	}
	anaAsk[dicomBodyAnswer](t, s, "body", key+`,"storeMasks":true`)
	if again, _ := s.dicomMasksOf("docs", trunkAfter); len(again) != len(masks) {
		t.Errorf("%d masks after a second run, before %d", len(again), len(masks))
	}
	// No client may say that a mask came from an analysis.
	rec := mskCall(t, s, "/v1/add", "application/json", `{"collection":"docs","key":"x","lang":"en","contentMd":"x","meta":{"analysisPart":["vertebra"],"kind":["dicomMask"]}}`)
	if rec.Code < http.StatusBadRequest {
		t.Errorf("a client wrote the metadata of an analysis: %d", rec.Code)
	}
}

// An aorta without calcium has one mask.
func TestDicomAortaMasksWithoutCalcium(t *testing.T) {
	s := trunkServer(t)
	rec := anaCall(t, s, "aorta", `"key":"`+trunkBefore+`","storeMasks":true`)
	if got := mskDecode[dicomAortaAnswer](t, rec, http.StatusOK); got.Masks.Vessel == "" || got.Masks.Calcium != "" || strings.Contains(rec.Body.String(), `"calcium":""`) {
		t.Errorf("%+v", got.Masks)
	}
}

func TestDicomAnalysisPermissions(t *testing.T) {
	s := trunkServer(t)
	if err := s.AuthManager.SetPermission(&Permission{Username: "nobby", Collection: "docs", Read: true}); err != nil {
		t.Fatal(err)
	}
	if err := s.AuthManager.SetPermission(&Permission{Username: "nobby", Collection: "*"}); err != nil {
		t.Fatal(err)
	}
	as := func(user *JWTClaims, path, fields string) int {
		return owuiCall(s, user, http.MethodPost, "/v1/dicom/"+path, strings.NewReader(`{"collection":"docs",`+fields+`}`),
			map[string]string{"Content-Type": "application/json"}).Code
	}
	reader := &JWTClaims{Username: "nobby"}
	for _, path := range []string{"spine", "aorta", "body"} {
		key := `"key":"` + trunkBefore + `"`
		for _, c := range []struct {
			user   *JWTClaims
			path   string
			fields string
			want   int
		}{
			{reader, path, key, http.StatusOK},
			{reader, path + "/compare", trunkPair, http.StatusOK},
			{reader, path, key + `,"storeMasks":true`, http.StatusForbidden},
			{&JWTClaims{Username: "stranger"}, path, key, http.StatusForbidden},
			{&JWTClaims{Username: "stranger"}, path + "/compare", trunkPair, http.StatusForbidden},
		} {
			if got := as(c.user, c.path, c.fields); got != c.want {
				t.Errorf("%s %s as %s: %d, want %d", c.path, c.fields, c.user.Username, got, c.want)
			}
		}
		if got := as(nil, path, key); got != http.StatusUnauthorized && got != http.StatusForbidden {
			t.Errorf("%s without a login: %d", path, got)
		}
	}
	if masks, _ := s.dicomMasksOf("docs", trunkBefore); len(masks) != 0 {
		t.Errorf("a reader stored %d masks", len(masks))
	}
	s.Mode = ModeRead
	alice := &JWTClaims{Username: "alice"}
	if got := as(alice, "spine", `"key":"`+trunkBefore+`","storeMasks":true`); got != http.StatusForbidden {
		t.Errorf("a read-only server: %d", got)
	}
	if got := as(alice, "spine", `"key":"`+trunkBefore+`"`); got != http.StatusOK {
		t.Errorf("a read-only server measures: %d", got)
	}
}

func TestDicomStorageBlocked(t *testing.T) {
	for _, c := range []struct {
		err   error
		text  string
		retry int
	}{{&notLeaderError{LeaderID: "n2"}, "the leader", 0}, {errors.New("no disk"), "no disk", dicomSegmentRetrySeconds}} {
		got := &dicomError{}
		if !errors.As(dicomStorageBlocked(c.err), &got) || got.status != http.StatusServiceUnavailable || !strings.Contains(got.message, c.text) || got.retryAfter != c.retry {
			t.Errorf("%v: %+v", c.err, got)
		}
	}
	s := trunkServer(t)
	s.freelistLoad = &backgroundFreelist{clock: newStartupClock(), err: errors.New("bad page")}
	s.freelistLoad.done.Store(true)
	if rec := anaCall(t, s, "spine", `"key":"`+trunkBefore+`","storeMasks":true`); rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") == "" {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}

func TestDicomAnalysisStoreFails(t *testing.T) {
	s := trunkServer(t)
	free := segFill(t, dicomSegmentPlaces, dicomMaxSegments)
	free()
	n := newDicomPart(dicomMaskOfBody, "x", "x", nil, dicomAnalysedPart{Part: "x"})
	if parts, err := (&dicomSeries{}).measureParts(t.Context(), []*dicomNewMask{n}); err != nil || parts != nil {
		t.Errorf("an empty mask: %v %v", parts, err)
	}
	closed := trunkServer(t)
	masks := func() []*dicomNewMask {
		var out []*dicomNewMask
		err := s.readDicomSeries(t.Context(), "docs", trunkBefore, func(d *dicomSeries) (err error) {
			out, err = d.measureParts(t.Context(), []*dicomNewMask{newDicomPart(dicomMaskOfBody, "x", "x",
				mskOf(t, dicomDims(d.manifest), func(slice, _, _ int) bool { return slice == 0 }), dicomAnalysedPart{Part: "x"})})
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}()
	closeStorage(t, closed, "docs")
	if _, err := closed.storeDicomParts(t.Context(), "docs", trunkBefore, masks); err == nil {
		t.Error("stored in a closed database")
	}
}
