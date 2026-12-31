package main

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"

	"mddb/internal/locate"
	"mddb/internal/novelty"
	"mddb/internal/phantom"
	"mddb/internal/register"

	bolt "go.etcd.io/bbolt"
)

var novLesion = revBall(-95, -50, 10, 17)

func novBody(hu float64) *phantom.Body {
	b := phantom.Plain()
	b.Extra = func(x, y, z float64) (float64, bool) { return hu, novLesion.Holds(x, y, z) }
	return b
}

func novAsk(t *testing.T, s *Server, key, mask, more string) *dicomNovelty {
	t.Helper()
	n := revAsk(t, s, key, mask, `,"novelty":{`+more+`}`).Novelty
	if n == nil || n.DescriptorVersion != novelty.Version || n.Cubes == 0 {
		t.Fatalf("%+v", n)
	}
	return n
}

func novSet(t *testing.T, n *dicomNovelty, name string) dicomNoveltySet {
	t.Helper()
	at := slices.IndexFunc(n.Sets, func(s dicomNoveltySet) bool { return s.Name == name })
	if at < 0 {
		t.Fatalf("no set %s in %+v", name, n.Sets)
	}
	return n.Sets[at]
}

// A part of the liver that is new at the second date is unlike the rest of it
// and unlike the first date.
func TestDicomNoveltyFindsALesion(t *testing.T) {
	s := dicomTestServer(t)
	phaStore(t, s, serKey, "2025-01-10", phantom.Plain())
	phaStore(t, s, regLater, "2025-07-10", novBody(25))
	first, later := phaOrgan(t, s, serKey, locate.Liver).Key, phaOrgan(t, s, regLater, locate.Liver).Key
	n := novAsk(t, s, regLater, later, `"similarTo":{"slice":0,"row":0,"column":0}`)
	if len(n.Regions) == 0 || register.Distance(n.Regions[0].CentreMm, novLesion.Centre) > 12 {
		t.Fatalf("%+v", n.Regions)
	}
	r := n.Regions[0]
	if !slices.Equal(r.FlaggedBy, []string{noveltySelf, noveltyPrior}) || len(r.Evidence) != 2 || r.Evidence[1].MaskKey != first ||
		r.Evidence[1].StudyDate != "2025-01-10" || r.ReferenceMm != nil || r.Bounds.Slices.End <= r.Bounds.Slices.Start || r.VolumeMl < 5 {
		t.Errorf("%+v", r)
	}
	size := n.Grid.Dimensions[0] * n.Grid.Dimensions[1] * n.Grid.Dimensions[2]
	if len(n.Grid.Scores[noveltySelf]) != size || slices.Max(n.Grid.Scores[noveltyPrior]) < 1+dicomNoveltyMinZ*novelty.ScoreSteps {
		t.Errorf("a grid of %d for %v", len(n.Grid.Scores[noveltySelf]), n.Grid.Dimensions)
	}
	if len(n.Similar) != dicomNoveltySimilar || n.Similar[0].Distance != 0 || n.Similar[0].MaskKey != later {
		t.Errorf("%+v", n.Similar)
	}
	if set := novSet(t, n, noveltyContralateral); !set.InsufficientReference || set.Reason != noveltyNoOther {
		t.Errorf("%+v", set)
	}
	if again := novAsk(t, s, regLater, later, `"similarTo":{"slice":0,"row":0,"column":0}`); revJSON(again) != revJSON(n) {
		t.Error("a second review differs")
	}
	// At the first date there is nothing earlier, and nothing unusual.
	n = novAsk(t, s, serKey, first, `"sets":["self","prior"]`)
	if set := novSet(t, n, noveltyPrior); set.Reason != noveltyNone || len(n.Sets) != 2 {
		t.Errorf("%+v", n)
	}
	for _, r := range n.Regions { // the border of the gallbladder is one
		if register.Distance(r.CentreMm, novLesion.Centre) < 25 {
			t.Errorf("%+v", r)
		}
	}
	laid := revAsk(t, s, regLater, later, `,"reference":"`+first+`","novelty":{"sets":["self"]}`).Novelty
	if laid.Regions[0].ReferenceMm == nil {
		t.Errorf("%+v", laid.Regions[0])
	}
}

func TestDicomNoveltyKeepsTheVectors(t *testing.T) {
	s := dicomTestServer(t)
	phaStore(t, s, serKey, "2025-01-10", phantom.Plain())
	key := phaOrgan(t, s, serKey, locate.Spleen).Key
	info, err := s.loadDicomMask(t.Context(), "docs", key)
	if err != nil {
		t.Fatal(err)
	}
	ref := maskRef{"docs", info.docID, info.dicomMaskInfo.bits}
	s.Mode = ModeRead
	novAsk(t, s, serKey, key, "")
	if s.storedVectors(ref, false) != nil {
		t.Error("a server that only reads has written")
	}
	s.Mode = ModeWrite
	novAsk(t, s, serKey, key, "")
	if s.storedVectors(ref, false) == nil || s.storedVectors(ref, true) != nil {
		t.Error("the vectors were not kept")
	}
	// Damaged ones are made again.
	ruin := func(value []byte) {
		if err := s.DBUpdateC("docs", func(tx *bolt.Tx) error {
			return tx.Bucket(bucketVolumes).Put(dicomVectorKey(ref, false), value)
		}); err != nil {
			t.Fatal(err)
		}
	}
	ruin([]byte("none"))
	novAsk(t, s, serKey, key, "")
	if s.storedVectors(ref, false) == nil {
		t.Error("damaged vectors stay")
	}
	if err := s.deleteDocumentInternal("docs", key, dicomDocumentLang); err != nil {
		t.Fatal(err)
	}
	if s.storedVectors(ref, false) != nil {
		t.Error("the vectors stay when the mask goes")
	}
	closeStorage(t, s, "docs")
	s.keepVectors(&dicomVectors{collection: "docs", mask: &info.dicomMaskInfo, set: &novelty.Set{}}) // only logs
}

func TestDicomNoveltyOfKidneysAndOfOthers(t *testing.T) {
	s := dicomTestServer(t)
	phaStore(t, s, serKey, "2025-01-10", phantom.Plain())
	left := phaOrgan(t, s, serKey, locate.LeftKidney).Key
	if set := novSet(t, novAsk(t, s, serKey, left, ""), noveltyContralateral); set.Reason != noveltyNone {
		t.Errorf("%+v", set)
	}
	right := phaOrgan(t, s, serKey, locate.RightKidney).Key
	n := novAsk(t, s, serKey, left, `"referenceCollection":"docs"`)
	if set := novSet(t, n, noveltyContralateral); set.InsufficientReference || !slices.Equal(set.Masks, []string{right}) {
		t.Errorf("%+v", set)
	}
	if set := novSet(t, n, noveltyReference); set.Reason != noveltyNoSubjects {
		t.Errorf("%+v", set)
	}
	other := phaCT(phantom.Plain(), phantom.Supine)
	other.meta[dicomMetaStudyDate], other.meta[dicomMetaSubjectID], other.meta[metaParent] = "2025-03-03", "S2", "dicom/s2"
	other.store(t, s, "docs", regLater)
	theirs := phaOrgan(t, s, regLater, locate.LeftKidney).Key
	n = novAsk(t, s, serKey, left, `"sets":["reference"],"referenceCollection":"docs"`)
	if set := novSet(t, n, noveltyReference); set.InsufficientReference || !slices.Equal(set.Masks, []string{theirs}) || len(n.Sets) != 1 {
		t.Errorf("%+v", set)
	}
	// Two cubes are no reference.
	mask, err := s.loadDicomMask(t.Context(), "docs", theirs)
	if err != nil {
		t.Fatal(err)
	}
	small := &novelty.Set{Count: [3]int{2, 1, 1}, Patches: slices.Repeat([]novelty.Patch{{Vector: make([]float32, novelty.Dims)}}, 2)}
	if err := s.DBUpdateC("docs", func(tx *bolt.Tx) error {
		return tx.Bucket(bucketVolumes).Put(dicomVectorKey(maskRef{"docs", mask.docID, mask.dicomMaskInfo.bits}, true), small.Encode())
	}); err != nil {
		t.Fatal(err)
	}
	if set := novSet(t, novAsk(t, s, serKey, left, `"referenceCollection":"docs"`), noveltyReference); set.Reason != noveltySmall || set.ReferenceSize != 2 {
		t.Errorf("%+v", set)
	}
}

func TestDicomNoveltyRefusals(t *testing.T) {
	s := dicomTestServer(t)
	phaStore(t, s, serKey, "2025-01-10", phantom.Plain())
	key := phaOrgan(t, s, serKey, locate.Spleen).Key
	for more, c := range map[string]struct {
		code int
		want string
	}{
		`"sets":["all"]`:                  {http.StatusBadRequest, "novelty.sets"},
		`"sets":["reference"]`:            {http.StatusBadRequest, "referenceCollection"},
		`"minZ":1`:                        {http.StatusBadRequest, "novelty.minZ"},
		`"referenceCollection":"payroll"`: {http.StatusForbidden, "no permission"},
	} {
		rec := mskCall(t, s, "/v1/dicom/review", "application/json", `{"collection":"docs","key":"`+serKey+`","mask":"`+key+`","novelty":{`+more+`}}`)
		if rec.Code != c.code || !strings.Contains(rec.Body.String(), c.want) {
			t.Errorf("%s: %d %s", more, rec.Code, rec.Body.String())
		}
	}
	q := &dicomReviewRequest{Collection: "docs", Key: serKey, Mask: key, Novelty: &dicomNoveltyRequest{}}
	if err := q.validate(); err != nil {
		t.Fatal(err)
	}
	stopped, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.maskVectors(stopped, "docs", key, false, revMemory(t)); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
	if err := s.addMask(t.Context(), &noveltyGroup{}, &dicomVectors{}, "docs", key+"x", novelty.Reference{}, revMemory(t)); err != nil {
		t.Errorf("an unknown mask is left out: %v", err)
	}
	if err := s.addMask(stopped, &noveltyGroup{}, &dicomVectors{}, "docs", key, novelty.Reference{}, revMemory(t)); !errors.Is(err, context.Canceled) {
		t.Errorf("%v", err)
	}
}
