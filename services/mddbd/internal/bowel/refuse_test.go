package bowel

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	"mddb/internal/bodycomp/bodyphantom"
	"mddb/internal/segment"
	"mddb/internal/spine"
	"mddb/internal/wall"
)

func reasonOf(t *testing.T, err error) string {
	t.Helper()
	var refusal *Refusal
	if !errors.As(err, &refusal) {
		t.Fatalf("error %v, want a refusal", err)
	}
	return refusal.Reason
}

func TestRefusals(t *testing.T) {
	metal := coarse(normal())
	for z := -110.0; z < 110; z += 9 {
		metal.over = append(metal.over, ballAt(-60, 10, z, 7, 7, 7, 3500))
	}
	thick := coarse(normal())
	thick.voxel.Slice = 6
	low := coarse(normal())
	low.from[2], low.to[2] = -20, 20
	cut := coarse(normal())
	cut.field = 80
	air := coarse(normal())
	air.from, air.to = at(-170, -130, 0), at(-100, -100, 100)
	for reason, c := range map[string]struct {
		ph   *phantom
		opts Options
	}{
		ReasonMetal: {metal, Options{}}, ReasonThickSlices: {thick, Options{}}, ReasonNotAbdomen: {low, Options{}}, ReasonCutOff: {cut, Options{}},
		ReasonTooLarge: {coarse(normal()), Options{MaxBytes: 1 << 20}}, "nothing": {air, Options{}},
	} {
		t.Run(reason, func(t *testing.T) {
			_, err := c.ph.analysed("HFS", c.opts)
			if reason == "nothing" {
				reason = ReasonNotAbdomen
			}
			if got := reasonOf(t, err); got != reason {
				t.Errorf("refused for %s: %v", got, err)
			}
		})
	}
}

func TestNoVolume(t *testing.T) {
	ph := coarse(normal())
	s := ph.scan()
	if n := Bytes(s); n < 50<<20 || n > 2000<<20 {
		t.Errorf("%d bytes", n)
	}
	ctx := context.Background()
	other := s
	other.Modality = "MR"
	if Bytes(other) != 0 {
		t.Error("bytes for a series that is no CT")
	}
	if _, err := Analyse(ctx, Input{Series: other}, Options{}); reasonOf(t, err) != ReasonNotCT {
		t.Error(err)
	}
	mask, _ := segment.NewMask(segment.Dims{Slices: 1, Rows: 2, Columns: 3})
	if _, err := Analyse(ctx, Input{Series: s, Liver: mask}, Options{}); !errors.Is(err, ErrOptions) {
		t.Error(err)
	}
	for _, o := range []Options{{MinLevels: -1}, {MinOutpouchings: maxCount + 1}, {CalibreRatio: -2}, {MaxSliceMm: 9}, {Factor: 11}} {
		if _, err := Analyse(ctx, Input{Series: s}, o); !errors.Is(err, ErrOptions) {
			t.Errorf("%+v: %v", o, err)
		}
	}
	// The planes are read first, then the abdomen in full.
	failing := *s.Reader.(*bodyphantom.Memory)
	failing.FailAt = 40
	other = s
	other.Reader = &failing
	if _, err := Analyse(ctx, Input{Series: other}, Options{}); !errors.Is(err, bodyphantom.ErrRead) {
		t.Error(err)
	}
}

// Every step ends soon after the context does.
func TestCancelled(t *testing.T) {
	ph := rough(normal())
	ph.tubes, ph.noise = ph.tubes[1:4], 0
	s := ph.scan()
	run := func(left int64) int64 {
		ctx := &bodyphantom.Countdown{Context: context.Background()}
		ctx.Left.Store(left)
		b, err := Analyse(ctx, Input{Series: s, PatientPosition: "HFS"}, Options{})
		if used := left - ctx.Left.Load(); err == nil {
			return used
		}
		if !errors.Is(err, context.Canceled) || b != nil && left < 1<<20 && ctx.Left.Load() < -1 {
			t.Errorf("after %d looks: %v", left, err)
		}
		return 0
	}
	used := run(1 << 30)
	if used < 100 {
		t.Fatalf("the context was looked at %d times", used)
	}
	for _, left := range []int64{0, used / 3} {
		run(left)
	}
	for back := int64(1); back <= 13; back += 3 {
		run(used - back)
	}
}

func TestWarnings(t *testing.T) {
	ph := coarse(normal())
	ph.voxel.Slice = 4
	ph.field = 153
	ph.to[2] = 84 // no lung
	ph.over = append(ph.over, ballAt(60, 0, 0, 5, 5, 5, 3500), ballAt(20, -30, -105, 11, 11, 11, 420))
	ph.tubes = append(ph.tubes[:2:2], ph.tubes[3:]...)
	ph.tubes[2].line = []Vec{at(-20, -20, -140), at(-20, -20, -60)}
	s := ph.scan()
	b, err := Analyse(context.Background(), Input{Series: s}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(b.Warnings, "\n")
	for _, part := range []string{"beyond the scanned field", "metal", "thick for this", "Pixels of", "lungs are not in", "lower end", "upper end", "not stated", "Neither the umbilicus", "vessels, kidneys"} {
		if !strings.Contains(all, part) {
			t.Errorf("no warning about %q in\n%s", part, all)
		}
	}
	if len(classed(b, ClassStomach)) != 0 {
		t.Error("the stomach cannot be told without the lungs")
	}
	if b.Divide.Basis != DivideByScan || len(b.Landmarks) != 0 {
		t.Errorf("divided %+v", b.Divide)
	}
}

// The results of package wall give the outer side of the layer, the umbilicus and
// the stoma.
func TestWallAndSpine(t *testing.T) {
	ph := coarse(normal())
	s := ph.scan()
	w := &wall.Wall{Umbilicus: &wall.Umbilicus{Centre: spine.Place{Mm: at(0, -110, -20)}}, StomaLike: []Place{{Mm: at(60, -100, -10)}}}
	plain, err := Analyse(context.Background(), Input{Series: s, PatientPosition: "HFS"}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for slice := 20; slice < s.Dims.Slices; slice += 2 {
		z := s.Origin[2] + float64(slice)*s.Spacing.Slice
		ring := wall.Ring{ZMm: z, Slice: &slice}
		for ray := range 360 {
			sin, cos := math.Sincos(float64(ray) * math.Pi / 180)
			ring.Points = append(ring.Points, segment.Point{Slice: float64(slice), Row: (-100*cos - s.Origin[1]) / s.Spacing.Row, Column: (142*sin - s.Origin[0]) / s.Spacing.Row})
		}
		w.Contour = append(w.Contour, ring)
	}
	b, err := Analyse(context.Background(), Input{Series: s, PatientPosition: "HFS", Wall: w}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	wantNoPlaces(t, b)
	if b.Divide != (Divide{DivideByUmbilicus, -20}) || len(b.StomaLike) != 1 || len(b.Landmarks) != 1 {
		t.Errorf("divide %+v, stoma %v, landmarks %v", b.Divide, b.StomaLike, b.Landmarks)
	}
	if a, c := plain.Contents.GasMl.Value, b.Contents.GasMl.Value; math.Abs(a-c) > 0.02*a {
		t.Errorf("%.0f ml of gas without and %.0f with the contour", a, c)
	}
}
