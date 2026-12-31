package volume

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"
)

func TestMergeDisjointParts(t *testing.T) {
	odd, even := testManifest(slicesAt(0, 1, 3, 5)...), testManifest(slicesAt(3, 0, 2, 4)...)
	odd.Statistics, even.Statistics = testStatistics(), testStatistics()
	even.Window = &Window{Center: 50, Width: 350}
	merged, err := odd.Merge(even)
	if err != nil {
		t.Fatal(err)
	}
	if merged.Totals.Slices != 6 || merged.SliceSpacing != 1 || merged.Geometry.Origin[2] != 0 {
		t.Errorf("%+v", merged)
	}
	if merged.Statistics != nil || *merged.Window != *even.Window {
		t.Errorf("statistics %v, window %v", merged.Statistics, merged.Window)
	}
	if odd.Geometry.Origin[2] != 1 || len(odd.Slices) != 3 {
		t.Error("Merge changed its input")
	}
	reversed, err := even.Merge(odd)
	if err != nil || !reflect.DeepEqual(reversed.Slices, merged.Slices) {
		t.Errorf("the order of import matters: %v", err)
	}
}

// What the source says about a slice stays with that slice, whichever part it
// came in; a manifest from before these fields says nothing.
func TestMergeKeepsWhatIsSaidAboutEachSlice(t *testing.T) {
	older, newer := testManifest(slicesAt(0, 0, 1)...), testManifest(slicesAt(1, 1, 2)...)
	older.Slices[0].BurnedIn, older.Slices[0].Hounsfield = StatedYes, true
	older.Slices[1].BurnedIn = StatedNo
	newer.Slices[0].BurnedIn = StatedYes
	merged, err := older.Merge(newer)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(merged)
	if err != nil {
		t.Fatal(err)
	}
	if merged, err = DecodeManifest(encoded); err != nil || len(merged.Slices) != 3 {
		t.Fatalf("%v %+v", err, merged.Slices)
	}
	for i, want := range []Slice{{BurnedIn: StatedYes, Hounsfield: true}, {BurnedIn: StatedYes}, {}} {
		if got := merged.Slices[i]; got.BurnedIn != want.BurnedIn || got.Hounsfield != want.Hounsfield {
			t.Errorf("slice %d: %q %t", i, got.BurnedIn, got.Hounsfield)
		}
	}
	if bytes.Count(encoded, []byte("burnedIn")) != 2 || bytes.Count(encoded, []byte("hounsfield")) != 1 {
		t.Errorf("fields nobody set are written: %s", encoded)
	}
}

func TestMergeRecognizable(t *testing.T) {
	for _, c := range [][3]string{
		{StatedYes, StatedNo, StatedYes}, {"", StatedYes, StatedYes}, {StatedNo, StatedNo, StatedNo}, {StatedNo, "", ""}, {"", "", ""},
	} {
		a, b := testManifest(testSlice(0, 0)), testManifest(testSlice(1, 1))
		a.Recognizable, b.Recognizable = c[0], c[1]
		merged, err := a.Merge(b)
		if err != nil || merged.Recognizable != c[2] {
			t.Errorf("%q and %q: %q, %v", c[0], c[1], merged.Recognizable, err)
		}
	}
}

func TestMergeKeepsADeclaration(t *testing.T) {
	for _, c := range [][3]bool{{true, false, true}, {false, true, true}, {false, false, false}} {
		a, b := testManifest(testSlice(0, 0)), testManifest(testSlice(1, 1))
		a.RecognizableDeclared, b.RecognizableDeclared = c[0], c[1]
		if merged, err := a.Merge(b); err != nil || merged.RecognizableDeclared != c[2] {
			t.Errorf("%v: %v %v", c, merged.RecognizableDeclared, err)
		}
	}
}

func TestMergeMeasuresIssuesAgain(t *testing.T) {
	outer := testManifest(slicesAt(0, 0, 1, 2, 5, 6, 7)...)
	outer.GeometryIssues = append(outer.GeometryIssues, "gantryTilt")
	inner := testManifest(slicesAt(10, 3, 4)...)
	merged, err := outer.Merge(inner)
	if err != nil || !slices.Equal(merged.GeometryIssues, []string{"gantryTilt"}) {
		t.Errorf("closed gap: %v, %v", merged.GeometryIssues, err)
	}
	far, err := testManifest(slicesAt(0, 0, 1, 2)...).Merge(testManifest(slicesAt(10, 8, 9)...))
	if err != nil || !slices.Equal(far.GeometryIssues, []string{IssueSliceGap}) {
		t.Errorf("new gap: %v, %v", far.GeometryIssues, err)
	}
}

func TestMergeReplacesTheSameSlice(t *testing.T) {
	older := testManifest(slicesAt(0, 0, 1)...)
	older.Statistics = testStatistics()
	newer := testManifest(slicesAt(1, 1, 2)...)
	newer.Window = nil
	newer.Slices[0].StoredBytes = 50
	newer.Finalize()
	merged, err := older.Merge(newer)
	if err != nil {
		t.Fatal(err)
	}
	if len(merged.Slices) != 3 || merged.Slices[1].StoredBytes != 50 || merged.Totals.StoredBytes != 130 {
		t.Errorf("%+v", merged.Slices)
	}
	if merged.Window != older.Window || merged.Statistics != nil {
		t.Errorf("window %v, statistics %v", merged.Window, merged.Statistics)
	}
}

func TestMergeOfARepeatedImportKeepsStatistics(t *testing.T) {
	whole := testManifest(slicesAt(0, 0, 1, 2)...)
	whole.Statistics = testStatistics()
	part := testManifest(slicesAt(1, 1)...)
	for name, pair := range map[string][2]Manifest{
		"the same again": {whole, whole}, "a part again": {whole, part}, "the whole after a part": {part, whole},
	} {
		merged, err := pair[0].Merge(pair[1])
		if err != nil || !reflect.DeepEqual(merged, whole) {
			t.Errorf("%s: %v\n%+v", name, err, merged)
		}
	}
}

func TestMergeRefusesAnotherSeries(t *testing.T) {
	for name, change := range map[string]func(m *Manifest){
		"series":        func(m *Manifest) { m.SeriesDocId = "docs|other|en" },
		"subject":       func(m *Manifest) { m.SubjectId = "S2" },
		"modality":      func(m *Manifest) { m.Modality = "CR" },
		"slice size":    func(m *Manifest) { m.Rows, m.Cols = 2, 8; m.BandRows = 2 },
		"band size":     func(m *Manifest) { m.BandRows = 2; m.Slices[0].Bands = 2 },
		"value format":  func(m *Manifest) { m.Signed = true },
		"no spacing":    func(m *Manifest) { m.PixelSpacing = nil },
		"other spacing": func(m *Manifest) { m.PixelSpacing = &PixelSpacing{Row: 0.7, Col: 0.71, Anatomical: true} },
		"spacing kind":  func(m *Manifest) { m.PixelSpacing = &PixelSpacing{Row: 0.7, Col: 0.7} },
		"reference":     func(m *Manifest) { m.FrameOfReferenceUid = "1.2.3.5" },
		"no geometry":   func(m *Manifest) { m.Geometry = nil },
		"other geometry": func(m *Manifest) {
			m.Geometry.RowDirection, m.Geometry.ColDirection = Vector{0, 1, 0}, Vector{-1, 0, 0}
		},
	} {
		other := testManifest(testSlice(9, 0))
		change(&other)
		other.Slices[0].StoredBytes = 60
		other.Finalize()
		if err := other.Validate(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if _, err := testManifest(testSlice(0, 0)).Merge(other); !errors.Is(err, ErrMergeMismatch) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestMergeKeepsAKnownPaddingValue(t *testing.T) {
	merge := func(older, newer *int) (*int, error) {
		a, b := testManifest(testSlice(0, 0)), testManifest(testSlice(1, 1))
		a.PaddingValue, b.PaddingValue = older, newer
		merged, err := a.Merge(b)
		return merged.PaddingValue, err
	}
	for name, pair := range map[string][2]*int{
		"both": {new(-2000), new(-2000)}, "only the older": {new(-2000), nil}, "only the newer": {nil, new(-2000)},
	} {
		if got, err := merge(pair[0], pair[1]); err != nil || got == nil || *got != -2000 {
			t.Errorf("%s: %v, %v", name, got, err)
		}
	}
	if got, err := merge(nil, nil); err != nil || got != nil {
		t.Errorf("none: %v, %v", got, err)
	}
	if _, err := merge(new(-2000), new(0)); !errors.Is(err, ErrMergeMismatch) {
		t.Errorf("two different values: %v", err)
	}
}

func TestMergeAcceptsRounding(t *testing.T) {
	a, b := testManifest(testSlice(0, 0)), testManifest(testSlice(1, 1))
	b.PixelSpacing = &PixelSpacing{Row: 0.70001, Col: 0.69999, Anatomical: true}
	b.Geometry.RowDirection[1] = 1e-6
	if _, err := a.Merge(b); err != nil {
		t.Error(err)
	}
	a.Geometry, b.Geometry, a.PixelSpacing, b.PixelSpacing = nil, nil, nil, nil
	if _, err := a.Merge(b); err != nil {
		t.Error(err)
	}
}

func TestMergeRefusesInvalidParts(t *testing.T) {
	valid := testManifest(testSlice(0, 0))
	if _, err := valid.Merge(Manifest{FormatVersion: ManifestVersion}); !errors.Is(err, ErrInvalidManifest) {
		t.Error(err)
	}
	many := make([]Slice, MaxSlices)
	for i := range many {
		many[i] = testSlice(i+1, float64(i+1))
	}
	if _, err := valid.Merge(testManifest(many...)); !errors.Is(err, ErrInvalidManifest) {
		t.Errorf("too many slices: %v", err)
	}
}
