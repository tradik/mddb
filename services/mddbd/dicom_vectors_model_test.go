package main

import (
	"math"
	"net/http"
	"slices"
	"testing"

	"mddb/internal/locate"
	"mddb/internal/novelty"
	"mddb/internal/phantom"
	"mddb/internal/register"
	"mddb/internal/segmenter"
	"mddb/internal/segmenter/fakeservice"

	bolt "go.etcd.io/bbolt"
)

const smtVectorSpace = `"space":"segmenter"`

// smtPlaces lets the model give a vector for a place every 8 mm of its structures,
// all much alike, and one of the whole for the first structure.
func smtPlaces(t *testing.T, s *Server, m *fakeservice.Service, key string) {
	t.Helper()
	m.Dimension = 3
	m.Table[0].Vector = []float32{1, 0, 0}
	m.Patches = &segmenter.Patches{StepMm: 8, SizeMm: 16}
	var frame *register.Frame
	err := s.readDicomSeries(t.Context(), "docs", key, func(d *dicomSeries) error {
		var err error
		if frame, err = d.dicomFrame(); err != nil {
			return err
		}
		a, b := frame.Place(0, 0, 0), frame.Place(float64(frame.Dims.Slices-1), float64(frame.Dims.Rows-1), float64(frame.Dims.Columns-1))
		for i := range a {
			m.Patches.OriginMm[i] = min(a[i], b[i])
			m.Patches.Dimensions[i] = int(math.Abs(a[i]-b[i])/8) + 1
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	n := m.Patches.Dimensions
	for x := range n[0] {
		for y := range n[1] {
			for z := range n[2] {
				place := m.Patches.OriginMm
				for a, at := range []int{x, y, z} {
					place[a] += 8 * float64(at)
				}
				if v, ok := frame.Nearest(place); !ok || m.Label(v.Slice, v.Row, v.Column, 0) == 0 {
					continue
				}
				i := float32((7*x + 5*y + 3*z) % 11)
				m.Patches.List = append(m.Patches.List, segmenter.Patch{At: [3]int{x, y, z}, Vector: []float32{1, 0.01 * i, 0.02 * (11 - i)}})
			}
		}
	}
}

// Vectors of a model are compared with those of the same version of it only, and
// those of the server stay the default.
func TestNoveltyWithVectorsOfAModel(t *testing.T) {
	s, m := smtPhantom(t)
	m.Model.Version = "1"
	outline := func(key string) string {
		t.Helper()
		smtOrgans(t, s, m, key, locate.LeftKidney, locate.RightKidney)
		smtPlaces(t, s, m, key)
		return smtModelMask(t, s, key)
	}
	first := outline(serKey)
	phaStore(t, s, regLater, "2025-07-10", phantom.Plain())
	later := outline(regLater)
	other := phaCT(phantom.Plain(), phantom.Supine)
	other.meta[dicomMetaStudyDate], other.meta[dicomMetaSubjectID], other.meta[metaParent] = "2025-03-03", "S2", "dicom/s2"
	const otherKey = "dicom/2.25.8/2.25.9"
	other.store(t, s, "docs", otherKey)
	theirs := outline(otherKey)

	n := novAsk(t, s, regLater, later, smtVectorSpace+`,"referenceCollection":"docs","similarTo":{"slice":0,"row":0,"column":0}`)
	if n.Space != (dicomVectorSpace{Source: dicomSourceSegmenter, Model: "test model", ModelVersion: "1", Dimension: 3}) || n.CubeMm != 16 || n.StepMm != 8 || len(n.Similar) == 0 {
		t.Errorf("%+v", n.Space)
	}
	for name, want := range map[string]string{noveltyPrior: first, noveltyReference: theirs} {
		set := novSet(t, n, name)
		if set.InsufficientReference || !slices.Equal(set.Masks, []string{want}) || len(set.StructureDistances) != 1 || set.StructureDistances[0].MaskKey != want {
			t.Errorf("%s: %+v", name, set)
		}
	}
	// The other kidney has places, but no vector as a whole.
	if set := novSet(t, n, noveltyContralateral); set.InsufficientReference || len(set.Masks) != 1 || len(set.StructureDistances) != 0 {
		t.Errorf("%+v", set)
	}
	// The same mask in the space of the server.
	if n := novAsk(t, s, regLater, later, ""); n.Space != (dicomVectorSpace{Source: dicomSourceBuiltin, Dimension: novelty.Dims}) || n.CubeMm != novelty.CubeMm || len(novSet(t, n, noveltySelf).StructureDistances) != 0 {
		t.Errorf("%+v", n.Space)
	}
	// The next version starts from nothing.
	m.Model.Version = "2"
	next := outline(regLater)
	n = novAsk(t, s, regLater, next, smtVectorSpace+`,"referenceCollection":"docs"`)
	if set := novSet(t, n, noveltyPrior); !set.InsufficientReference || set.Reason != noveltyNoVectors {
		t.Errorf("%+v", set)
	}
	if set := novSet(t, n, noveltyReference); set.Reason != noveltyNoSubjects {
		t.Errorf("%+v", set)
	}
}

func TestVectorsOfAModelThatAreMissing(t *testing.T) {
	s, m := smtPhantom(t)
	own := smtOrgans(t, s, m, serKey, locate.Spleen)[locate.Spleen]
	bare := smtModelMask(t, s, serKey)
	ask := func(mask, more string, status int) map[string]any {
		t.Helper()
		return smtRefused(t, s, "/v1/dicom/review", `{"collection":"docs","key":"`+serKey+`","mask":"`+mask+`","novelty":{`+more+`}}`, status)
	}
	for _, mask := range []string{own, bare} {
		if got := ask(mask, smtVectorSpace, http.StatusConflict); got["reason"] != "noModelVectors" {
			t.Errorf("%v", got)
		}
	}
	ask(own, `"space":"other"`, http.StatusBadRequest)

	// A model that describes structures only as a whole.
	m.Dimension, m.Table[0].Vector, m.Model.Version = 2, []float32{0, 1}, "2"
	whole := smtModelMask(t, s, serKey)
	n := revAsk(t, s, serKey, whole, `,"novelty":{`+smtVectorSpace+`}`).Novelty
	if n == nil || n.Space.Dimension != 2 || n.Cubes != 0 || !novSet(t, n, noveltySelf).InsufficientReference {
		t.Errorf("%+v", n)
	}
	// Places of which none lies in the structure, and no vector of the whole.
	m.Table[0].Vector, m.Model.Version = nil, "3"
	m.Patches = &segmenter.Patches{OriginMm: [3]float64{9000, 0, 0}, StepMm: 8, SizeMm: 8, Dimensions: [3]int{1, 1, 1}, List: []segmenter.Patch{{Vector: []float32{1, 1}}}}
	if got := ask(smtModelMask(t, s, serKey), smtVectorSpace, http.StatusConflict); got["reason"] != "noModelVectors" {
		t.Errorf("%v", got)
	}

	// Damaged vectors cannot be made again.
	mask, err := s.loadDicomMask(t.Context(), "docs", whole)
	if err != nil {
		t.Fatal(err)
	}
	ref := maskRef{"docs", mask.docID, mask.dicomMaskInfo.bits}
	if s.storedModelVectors(ref) == nil {
		t.Fatal("no vectors were stored")
	}
	if err := s.DBUpdateC("docs", func(tx *bolt.Tx) error {
		return tx.Bucket(bucketVolumes).Put(ref.key(dicomModelVectorSlice), []byte("none"))
	}); err != nil {
		t.Fatal(err)
	}
	if s.storedModelVectors(ref) != nil {
		t.Error("damaged vectors were read")
	}
	if _, err := s.modelVectors(t.Context(), "docs", "none"); err == nil {
		t.Error("there is no such mask")
	}
	if err := s.DBUpdateC("docs", func(tx *bolt.Tx) error { return tx.DeleteBucket(bucketVolumes) }); err != nil {
		t.Fatal(err)
	}
	if s.storedModelVectors(ref) != nil {
		t.Error("vectors out of nothing")
	}
	closeStorage(t, s, "docs")
	set := &novelty.Set{Space: &novelty.Space{Name: "x", StepMm: 1, CubeMm: 1}}
	if err := s.writeModelVectors(ref, &dicomModelled{vectors: set, dimension: 1}); err == nil {
		t.Error("written to a closed database")
	}
}
