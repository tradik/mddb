package spine

import (
	"encoding/json"
	"math"
	"slices"
	"testing"

	"mddb/internal/segment"
)

func labels(s *Spine) []string {
	var out []string
	for _, v := range s.Vertebrae {
		out = append(out, v.Label)
	}
	return out
}

func TestNormalColumn(t *testing.T) {
	wholeScan(t)
	s := normal(t)
	if want := []string{"T11", "T12", "L1", "L2", "L3", "L4", "L5"}; !slices.Equal(labels(s), want) {
		t.Fatalf("labels %v, want %v", labels(s), want)
	}
	if !s.LabelsCertain || s.LabelBasis != BasisRibsAndSacrum || len(s.Warnings) != 0 {
		t.Errorf("labels certain %v by %s, warnings %v", s.LabelsCertain, s.LabelBasis, s.Warnings)
	}
	onlyMarks(t, s)
	for _, v := range s.Vertebrae {
		near(t, v.Label+" anterior", v.Heights.AnteriorMm, 28, 1)
		near(t, v.Label+" middle", v.Heights.MiddleMm, 28, 1)
		near(t, v.Label+" posterior", v.Heights.PosteriorMm, 28, 1)
		near(t, v.Label+" wedge", v.WedgeRatio, 1, 0.05)
		near(t, v.Label+" density", *v.TrabecularHu, drawnCore, 5)
		near(t, v.Label+" depth", v.DepthMm, 0.94*drawnDepth, 2)
		near(t, v.Label+" width", v.WidthMm, 0.94*drawnWidth, 3)
		near(t, v.Label+" volume", v.VolumeMl, math.Pi/4*drawnWidth*drawnDepth*28*0.92/1000, 3)
		near(t, v.Label+" canal", *v.CanalMm, drawnCanal, 1.6)
		if v.Confidence < 0.9 {
			t.Errorf("%s: confidence %v", v.Label, v.Confidence)
		}
	}
	for _, d := range s.Discs {
		near(t, d.Label+" anterior", d.Heights.AnteriorMm, 9, 1)
		near(t, d.Label+" posterior", d.Heights.PosteriorMm, 9, 1)
		near(t, d.Label+" density", d.MeanHu, drawnDisc, 25)
	}
	for _, a := range s.Alignments {
		near(t, a.Label+" sagittal", a.SagittalMm, 0, 1)
		near(t, a.Label+" coronal", a.CoronalMm, 0, 1)
	}
	if first, last := s.Discs[0].Label, s.Discs[len(s.Discs)-1].Label; first != "T10/T11" || last != "L5/S1" {
		t.Errorf("discs from %s to %s", first, last)
	}
}

// The mask of a body holds its middle, and none of the canal, the arch or the
// neighbours.
func TestMasks(t *testing.T) {
	wholeScan(t)
	s := normal(t)
	in := func(v *Vertebra, p Place) bool {
		return v.Mask.At(int(math.Round(p.Voxel.Slice)), int(math.Round(p.Voxel.Row)), int(math.Round(p.Voxel.Column)))
	}
	for i := range s.Vertebrae {
		v := &s.Vertebrae[i]
		for j := range s.Vertebrae {
			if in(v, s.Vertebrae[j].Centre) != (i == j) {
				t.Errorf("mask of %s against the middle of %s", v.Label, s.Vertebrae[j].Label)
			}
		}
		for _, d := range s.Discs {
			if in(v, d.Centre) {
				t.Errorf("mask of %s holds the middle of %s", v.Label, d.Label)
			}
		}
		behind := v.Centre
		behind.Voxel.Row += drawnDepth/2 + drawnCanal/2
		if in(v, behind) {
			t.Errorf("mask of %s holds the canal", v.Label)
		}
	}
}

// The answer does not depend on how the patient lay or how the slices were cut.
func TestPositions(t *testing.T) {
	wholeScan(t)
	want := normal(t)
	for name, scan := range map[string]struct {
		directions [3]Vec
		spacing    segment.Spacing
	}{
		"prone":           {prone, millimetre},
		"on the side":     {onTheSide, millimetre},
		"sagittal slices": {sagittal, segment.Spacing{Slice: 1.6, Row: 1, Column: 1}},
		"small voxels":    {supine, segment.Spacing{Slice: 1.2, Row: 0.8, Column: 0.8}},
	} {
		t.Run(name, func(t *testing.T) {
			s := analysed(t, lumbar(), scan.directions, scan.spacing)
			if !slices.Equal(labels(s), labels(want)) {
				t.Fatalf("labels %v", labels(s))
			}
			onlyMarks(t, s)
			for i, v := range s.Vertebrae {
				w := want.Vertebrae[i]
				near(t, v.Label+" height", v.Heights.mean(), w.Heights.mean(), 1)
				near(t, v.Label+" volume", v.VolumeMl, w.VolumeMl, 2.5)
				for axis := range 3 {
					near(t, v.Label+" place", v.Centre.Mm[axis], w.Centre.Mm[axis], 1.5)
				}
			}
		})
	}
}

func TestCurvedColumn(t *testing.T) {
	wholeScan(t)
	p := lumbar()
	p.start = plane{b: math.Tan(12 * math.Pi / 180), c: -math.Tan(20 * math.Pi / 180)}
	for i := range p.blocks {
		p.blocks[i].bend, p.blocks[i].lean = 5, 3
	}
	s := analysed(t, p, supine, millimetre)
	if s.LabelBasis != BasisRibsAndSacrum || s.Vertebrae[0].Label != "T11" {
		t.Errorf("labels %v by %s", labels(s), s.LabelBasis)
	}
	onlyMarks(t, s)
	for _, c := range s.Curvatures {
		between := float64(c.ToLevel - c.FromLevel)
		near(t, c.Kind+" sagittal", c.SagittalDegrees, 5*between, 3)
		near(t, c.Kind+" coronal", math.Abs(c.CoronalDegrees), 3*between, 3)
	}
	if s.Curvatures[1].Kind != CurveLumbar || s.Curvatures[1].From != "L1" || s.Curvatures[1].To != "L5" {
		t.Errorf("second curve %+v", s.Curvatures[1])
	}
}

// Everything Analyse returns can be sent as JSON.
func TestJSON(t *testing.T) {
	wholeScan(t)
	data, err := json.Marshal(normal(t))
	if err != nil {
		t.Fatal(err)
	}
	var back map[string]any
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"levelsToReview", "warnings", "centreline", "vertebrae", "discs", "alignments", "curvatures"} {
		if _, ok := back[name].([]any); !ok {
			t.Errorf("%s is %T", name, back[name])
		}
	}
}
