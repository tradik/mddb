package main

import (
	"reflect"
	"strings"
	"testing"

	"mddb/internal/segment"
	"mddb/internal/storage"
	"mddb/internal/volume"
)

func TestDicomMaskNames(t *testing.T) {
	long := strings.Repeat("a", 70)
	for _, c := range []struct{ label, name, wantLabel, wantSlug string }{
		{"Left kidney", "", "Left kidney", "left-kidney"},
		{"  Nerka\n lewa\x00 ", "", "Nerka lewa", "nerka-lewa"},
		{"Śledziona żółć Øß", "", "Śledziona żółć Øß", "sledziona-zolc-oss"},
		{"--a//b--", "", "--a//b--", "a-b"},
		{"腎臓", "kidney 2", "腎臓", "kidney-2"},
		{long, strings.Repeat("b", 63) + "/c", long[:dicomMaxLabel], strings.Repeat("b", 63)},
	} {
		label, slug, err := dicomMaskNames(c.label, c.name)
		if label != c.wantLabel || slug != c.wantSlug || err != nil {
			t.Errorf("%q, %q: %q %q %v", c.label, c.name, label, slug, err)
		}
	}
	for label, want := range map[string]string{"": "needs a label", " \x01": "needs a label", "腎臓": "give a name"} {
		_, _, err := dicomMaskNames(label, "")
		wantDicomRefusal(t, label, err, want)
	}
}

func TestDicomSeriesDigest(t *testing.T) {
	m := func(slices ...volume.Slice) string { return dicomSeriesDigest(&volume.Manifest{Slices: slices}) }
	a, b := volume.Slice{SopHash: "1", Digest: "x"}, volume.Slice{SopHash: "2", Digest: "y"}
	seen := map[string]bool{}
	for _, digest := range []string{m(a, b), m(b, a), m(a), m(a, volume.Slice{SopHash: "2", Digest: "z"})} {
		if seen[digest] || len(digest) != 64 {
			t.Errorf("not a digest of its own: %s", digest)
		}
		seen[digest] = true
	}
}

func TestDicomMaskDocument(t *testing.T) {
	mm3 := 96.0
	series := &storage.Doc{Key: serKey, Meta: map[string][]string{
		dicomMetaSubjectID: {"S1"}, dicomMetaStudyUID: {"2.25.1"}, dicomMetaStudyDate: {"2025-01-10"}, dicomMetaModality: {"CT"}}}
	n := &dicomNewMask{
		label: "Left kidney", slug: "left-kidney", method: dicomMaskGrown, digest: "d", bits: "b", openingRadius: 1,
		stats:  segment.Stats{Voxels: 192, VolumeMm3: &mm3, Mean: 500.25},
		report: &segment.Report{Min: 400, Max: 600}, seeds: []dicomSeed{{1, 2, 3}, {4, 5, 6}},
	}
	meta := n.meta(series, dicomImportComplete)
	want := map[string][]string{
		"kind": {"dicomMask"}, "parent": {serKey}, "subjectId": {"S1"}, "studyInstanceUid": {"2.25.1"}, "studyDate": {"2025-01-10"},
		"label": {"Left kidney"}, "method": {"regionGrow"}, "voxelCount": {"192"}, "volumeMm3": {"96"}, "meanHu": {"500.25"},
		"seriesDigest": {"d"}, "maskBits": {"b"}, "reviewStatus": {"candidate"}, "importState": {"complete"},
		"huMin": {"400"}, "huMax": {"600"}, "openingRadius": {"1"}, "seeds": {"1,2,3", "4,5,6"},
	}
	if !reflect.DeepEqual(map[string][]string(meta), want) {
		t.Errorf("metadata:\n got %v\nwant %v", meta, want)
	}
	text := n.text(meta)
	for _, part := range []string{"# Mask: Left kidney", "2025-01-10", "grown from 2 seeds over 400 to 600 HU, opening radius 1", "192", "96.0 mm³", "500.2 HU", "candidate"} {
		if !strings.Contains(text, part) {
			t.Errorf("no %q in\n%s", part, text)
		}
	}
	if strings.Contains(text, "2.25") {
		t.Errorf("a UID in the text:\n%s", text)
	}
	doc := &storage.Doc{ID: "id", Key: serKey + "/masks/left-kidney", Meta: meta}
	info := dicomMaskInfo{Key: doc.Key, SeriesKey: serKey, StudyDate: "2025-01-10", Label: "Left kidney", Method: "regionGrow", VoxelCount: 192,
		VolumeMm3: &mm3, MeanHu: 500.25, ReviewStatus: "candidate", Grown: &dicomMaskGrowth{400, 600, 1}, docID: "id", digest: "d", bits: "b", subject: "S1"}
	if got := newDicomMaskInfo(doc); !reflect.DeepEqual(got, info) {
		t.Errorf("read back:\n got %+v\nwant %+v", got, info)
	}

	n.method, n.report, n.stats.VolumeMm3 = dicomMaskImported, nil, nil
	meta = n.meta(series, dicomImportPartial)
	for _, key := range []string{dicomMetaVolumeMm3, dicomMetaHuMin, dicomMetaHuMax, dicomMetaOpeningRadius, dicomMetaSeeds} {
		if _, there := meta[key]; there {
			t.Errorf("an imported mask without a known voxel size has %s", key)
		}
	}
	if text := n.text(meta); strings.Contains(text, "mm³") || !strings.Contains(text, "imported") {
		t.Errorf("text of an imported mask:\n%s", text)
	}
	if got := newDicomMaskInfo(&storage.Doc{Meta: meta}); got.Grown != nil || got.VolumeMm3 != nil {
		t.Errorf("an imported mask: %+v", got)
	}
	if got := newDicomMaskInfo(&storage.Doc{Meta: map[string][]string{dicomMetaVoxelCount: {"many"}}}); got.VoxelCount != 0 || got.ReviewStatus != dicomReviewCandidate {
		t.Errorf("metadata that cannot be read: %+v", got)
	}
}

// The text of a mask goes to the embedding provider no more than that of its
// series.
func TestDicomMaskIsNotEmbedded(t *testing.T) {
	s := &Server{Dicom: defaultDicomConfig()}
	if s.mayEmbed(&storage.Doc{Meta: map[string][]string{metaKind: {dicomKindMask}}}) {
		t.Error("a mask may be embedded")
	}
}
