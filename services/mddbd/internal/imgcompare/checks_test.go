package imgcompare

import (
	"math"
	"slices"
	"testing"
)

func checkOf(t *testing.T, checks []Check, code string) Check {
	t.Helper()
	i := slices.IndexFunc(checks, func(c Check) bool { return c.Code == code })
	if i < 0 {
		t.Fatalf("no check %s", code)
	}
	return checks[i]
}

func tilted(degrees float64) [6]float64 {
	r := degrees * math.Pi / 180
	return [6]float64{1, 0, 0, 0, math.Cos(r), math.Sin(r)}
}

// diagonalTilt tilts the slice about its diagonal, which moves the row and the
// column by less than the perpendicular.
func diagonalTilt(degrees float64) [6]float64 {
	r := degrees * math.Pi / 180
	c, s, h := math.Cos(r), math.Sin(r)/math.Sqrt2, (1-math.Cos(r))/2
	return [6]float64{c + h, h, -s, h, c + h, s}
}

func TestComparable(t *testing.T) {
	tests := []struct {
		name   string
		change func(a, b *Series)
		code   string
		want   Outcome
	}{
		{"same modality", func(_, b *Series) { b.Modality = " ct " }, CheckModality, OutcomePass},
		{"other modality", func(_, b *Series) { b.Modality = "MR" }, CheckModality, OutcomeBlocks},
		{"modality missing once", func(_, b *Series) { b.Modality = "" }, CheckModality, OutcomeBlocks},
		{"other body part", func(_, b *Series) { b.BodyPart = "PART-B" }, CheckBodyPart, OutcomeBlocks},
		{"body part in other case", func(_, b *Series) { b.BodyPart = "part-a" }, CheckBodyPart, OutcomePass},
		{"body part missing twice", func(a, b *Series) { a.BodyPart, b.BodyPart = "", " " }, CheckBodyPart, OutcomeNote},
		{"calibrated", func(_, _ *Series) {}, CheckCalibration, OutcomePass},
		{"uncalibrated value", func(_, b *Series) { b.Calibrated = false }, CheckCalibration, OutcomeBlocks},
		{"uncalibrated reference", func(a, _ *Series) { a.Calibrated = false }, CheckCalibration, OutcomeBlocks},
		{"projection marked calibrated", func(a, b *Series) { a.Modality, b.Modality = "DX", "DX" }, CheckCalibration, OutcomeBlocks},
		{"no gaps", func(_, _ *Series) {}, CheckSliceGaps, OutcomePass},
		{"gap", func(_, b *Series) { b.GeometryIssues = []string{IssueGap} }, CheckSliceGaps, OutcomeBlocks},
		{"gap in reference", func(a, _ *Series) { a.GeometryIssues = []string{"sliceGaps"} }, CheckSliceGaps, OutcomeBlocks},
		{"same kernel", func(_, b *Series) { b.Kernel = "k40" }, CheckKernel, OutcomePass},
		{"other kernel", func(_, b *Series) { b.Kernel = "K70" }, CheckKernel, OutcomeSuppresses},
		{"kernel missing once", func(a, _ *Series) { a.Kernel = "" }, CheckKernel, OutcomeSuppresses},
		{"kernel missing twice", func(a, b *Series) { a.Kernel, b.Kernel = "", "" }, CheckKernel, OutcomeNote},
		{"same contrast", func(_, b *Series) { b.Contrast = "NO" }, CheckContrast, OutcomePass},
		{"other contrast", func(_, b *Series) { b.Contrast = ContrastYes }, CheckContrast, OutcomeSuppresses},
		{"contrast unknown once", func(_, b *Series) { b.Contrast = ContrastUnknown }, CheckContrast, OutcomeSuppresses},
		{"contrast unknown twice", func(a, b *Series) { a.Contrast, b.Contrast = "", "maybe" }, CheckContrast, OutcomeNote},
		{"thickness at limit", func(_, b *Series) { b.SliceThickness = 1.25 }, CheckSliceThickness, OutcomePass},
		{"thickness over limit", func(_, b *Series) { b.SliceThickness = 1.251 }, CheckSliceThickness, OutcomeSuppresses},
		{"thinner at limit", func(_, b *Series) { b.SliceThickness = 0.75 }, CheckSliceThickness, OutcomePass},
		{"thinner over limit", func(_, b *Series) { b.SliceThickness = 0.749 }, CheckSliceThickness, OutcomeSuppresses},
		{"thickness NaN", func(_, b *Series) { b.SliceThickness = math.NaN() }, CheckSliceThickness, OutcomeSuppresses},
		{"thickness missing twice", func(a, b *Series) { a.SliceThickness, b.SliceThickness = 0, -1 }, CheckSliceThickness, OutcomeNote},
		{"spacing at limit", func(_, b *Series) { b.PixelSpacing = [2]float64{1, 1} }, CheckPixelSpacing, OutcomePass},
		{"spacing over limit in one direction", func(_, b *Series) { b.PixelSpacing[1] = 1.01 }, CheckPixelSpacing, OutcomeSuppresses},
		{"coverage at limit", func(a, b *Series) { a.CoverageMm, b.CoverageMm = 0.7, 0.77 }, CheckCoverage, OutcomePass},
		{"coverage over limit", func(_, b *Series) { b.CoverageMm = 269 }, CheckCoverage, OutcomeSuppresses},
		{"orientation inside", func(_, b *Series) { b.Orientation = tilted(4.99) }, CheckOrientation, OutcomePass},
		{"orientation outside", func(_, b *Series) { b.Orientation = tilted(-5.01) }, CheckOrientation, OutcomeSuppresses},
		{"diagonal tilt inside", func(_, b *Series) { b.Orientation = diagonalTilt(4.99) }, CheckOrientation, OutcomePass},
		{"diagonal tilt outside", func(_, b *Series) { b.Orientation = diagonalTilt(5.01) }, CheckOrientation, OutcomeSuppresses},
		{"orientation missing once", func(_, b *Series) { b.Orientation = [6]float64{} }, CheckOrientation, OutcomeSuppresses},
		{"orientation without a plane", func(a, b *Series) {
			a.Orientation = [6]float64{1, 0, 0, 1, 0, 0}
			b.Orientation = [6]float64{math.NaN(), 0, 0, 0, 1, 0}
		}, CheckOrientation, OutcomeNote},
		{"no other issue", func(_, _ *Series) {}, CheckGeometry, OutcomePass},
		{"other issue", func(_, b *Series) { b.GeometryIssues = []string{"tilt", "spacing", "tilt"} }, CheckGeometry, OutcomeNote},
		{"other frame", func(_, _ *Series) {}, CheckFrameOfReference, OutcomeNote},
		{"same frame", func(a, b *Series) { b.FrameOfReferenceUID = a.FrameOfReferenceUID }, CheckFrameOfReference, OutcomePass},
		{"frame missing", func(a, b *Series) { a.FrameOfReferenceUID, b.FrameOfReferenceUID = "", "" }, CheckFrameOfReference, OutcomeNote},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a, b := ct("2025-01-01", 0.2), ct("2025-02-01", 0.2)
			tt.change(&a, &b)
			checks := Comparable(a, b)
			got := checkOf(t, checks, tt.code)
			if got.Outcome != tt.want {
				t.Errorf("outcome %s, want %s: %+v", got.Outcome, tt.want, got)
			}
			for _, c := range checks {
				if c.Statement == "" || c.Reference == "" || c.Value == "" {
					t.Errorf("incomplete check %+v", c)
				}
			}
			marshal(t, checks)
		})
	}
}

func TestCheckCarriesNumbers(t *testing.T) {
	a, b := ct("2025-01-01", 0.2), ct("2025-02-01", 0.2)
	b.SliceThickness = 3
	b.GeometryIssues = []string{"tilt", "spacing", "tilt"}
	checks := Comparable(a, b)
	got := checkOf(t, checks, CheckSliceThickness)
	if got.Reference != "1 mm" || got.Value != "3 mm" || *got.Difference != 200 || *got.Limit != 25 || got.Unit != "%" {
		t.Errorf("unexpected check %+v", got)
	}
	if want := "The slice thickness differs by 200 %, more than the limit of 25 %."; got.Statement != want {
		t.Errorf("statement %q, want %q", got.Statement, want)
	}
	if got := checkOf(t, checks, CheckGeometry).Value; got != "spacing, tilt" {
		t.Errorf("issues %q", got)
	}
	if got := checkOf(t, checks, CheckPixelSpacing).Value; got != "0.8 x 0.8 mm" {
		t.Errorf("spacing %q", got)
	}
}
