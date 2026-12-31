package locate

import (
	"errors"
	"fmt"
	"testing"

	"mddb/internal/phantom"
	"mddb/internal/segment"
)

// cutScans are parts of the trunk, from one height to another in mm. The liver
// begins at about 100, the heads of the thigh bones lie at about -300.
var cutScans = [][2]float64{
	{-400, 60}, {-400, -100}, {-400, -190}, {-400, -260}, {-400, -300}, {-400, -340}, {-330, 150}, {-300, 150}, {-240, 150}, {-190, 150},
	{-170, 60}, {-120, 150}, {-50, 150}, {20, 150}, {-230, -120}, {-120, -60},
}

// Wherever a scan is cut, every organ is found or refused, and one that is not in
// the scan is never found. Kidneys full of contrast agent are as dense as bone.
func TestNoCutOfAScanBreaksTheSearch(t *testing.T) {
	for _, cut := range cutScans {
		t.Run(fmt.Sprint(cut), func(t *testing.T) {
			t.Parallel()
			b := phantom.Whole()
			b.Low, b.High = cut[0], cut[1]
			b.Density[phantom.LeftKidney], b.Density[phantom.RightKidney] = 240, 240
			s := whole(b, phantom.Supine, 5, 5)
			finder, err := NewFinder(t.Context(), s)
			if refusal := (*Refusal)(nil); errors.As(err, &refusal) {
				return
			} else if err != nil {
				t.Fatal(err)
			}
			for _, organ := range Organs() {
				f, err := finder.Find(t.Context(), organ)
				if refusal := (*Refusal)(nil); errors.As(err, &refusal) {
					if refusal.Reason == "" || refusal.Message == "" {
						t.Errorf("%s: %+v", organ, refusal)
					}
					continue
				} else if err != nil {
					t.Errorf("%s: %v", organ, err)
					continue
				}
				if shape, drawn := phantom.More[string(organ)]; drawn && (shape.Centre[2]+shape.Radius[2] < cut[0] || shape.Centre[2]-shape.Radius[2] > cut[1]) {
					t.Errorf("%s is not in the scan: %+v", organ, f)
				}
				if _, _, err := segment.Grow(t.Context(), s.Dims, f.Reader, segment.Options{Seeds: f.Seeds, Min: f.Min, Max: f.Max, Within: f.Within, MaxBorderFraction: 1}); err != nil {
					t.Errorf("%s: %v", organ, err)
				}
			}
		})
	}
}

// A box beside the scan is refused, not read.
func TestFinerRefusesABoxBesideTheScan(t *testing.T) {
	b := phantom.Plain()
	b.Low, b.High = 0, 60
	series := scan(b, phantom.Supine, 5, 5)
	g, err := newGrid(t.Context(), series)
	if err != nil {
		t.Fatal(err)
	}
	for _, box := range [][2][3]int{{{0, 0, 5}, {9, 9, 2}}, {{0, 0, -9}, {9, 9, -3}}, {{0, 0, 9999}, {9, 9, 99999}}} {
		_, err := g.finer(t.Context(), series, box[0], box[1], fineMm)
		if refusal := (*Refusal)(nil); !errors.As(err, &refusal) || refusal.Reason != ReasonOutsideRange {
			t.Errorf("%v: %v", box, err)
		}
	}
}
