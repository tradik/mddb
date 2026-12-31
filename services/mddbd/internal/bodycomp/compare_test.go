package bodycomp

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"mddb/internal/bodycomp/bodyphantom"
	"mddb/internal/segment"
)

func difference(t *testing.T, list []Difference, name string) Difference {
	t.Helper()
	for _, d := range list {
		if d.Measure == name {
			return d
		}
	}
	t.Fatalf("no %s", name)
	return Difference{}
}

func has(c *Comparison, kind string) bool { return c.has(kind) }

// abdomen has its third lumbar vertebra at z.
func abdomen(t *testing.T, change func(*bodyphantom.Body), how bodyphantom.Lying, z float64) *Body {
	t.Helper()
	p := bodyphantom.New()
	change(p)
	in := scan(p, how)
	in.Spine = bodyphantom.Levels(z, "L2", "L3", "L4")
	return analysed(t, in)
}

// Less fat under the skin shows in the areas and volumes, at the level of the
// same vertebra although that lies elsewhere in the second scan.
func TestCompare(t *testing.T) {
	before := abdomen(t, func(*bodyphantom.Body) {}, bodyphantom.Supine, 0)
	after := abdomen(t, func(p *bodyphantom.Body) { // thinner by 10 mm all around
		p.HalfWide, p.HalfDeep, p.FatMm = 150, 100, 10
	}, bodyphantom.Supine, 5)
	c, err := Compare(before, after)
	if err != nil {
		t.Fatal(err)
	}
	if c.MatchedBy != MatchedByVertebrae || c.LevelZMm != [2]float64{0, 5} || len(c.Notes) != 0 {
		t.Errorf("%s at %v, %v", c.MatchedBy, c.LevelZMm, c.Notes)
	}
	for _, name := range []string{"bodyAreaCm2", "circumferenceMm", "anteroposteriorMm", "transverseMm", "subcutaneousFatCm2"} {
		if d := difference(t, c.AtLevel, name); !d.BeyondMeasurementError || d.Change.Change >= 0 {
			t.Errorf("%s: %+v", name, d.Change)
		}
	}
	for _, name := range []string{"visceralFatCm2", "muscleCm2", "muscleHu", "intermuscularFatCm2"} {
		if d := difference(t, c.AtLevel, name); d.BeyondMeasurementError || d.NotJudged != "" {
			t.Errorf("%s: %+v", name, d.Change)
		}
	}
	if d := difference(t, c.OverRange, "subcutaneousFatMl"); !d.BeyondMeasurementError {
		t.Errorf("%+v", d.Change)
	}
	if d := difference(t, c.OverRange, "visceralFatMl"); d.BeyondMeasurementError {
		t.Errorf("%+v", d.Change)
	}
	if c.RangeZMm[1][0]-c.RangeZMm[0][0] != 5 {
		t.Errorf("ranges %v", c.RangeZMm)
	}
	if _, err := json.Marshal(c); err != nil {
		t.Error(err)
	}

	kg := func(v float64) *float64 { return &v }
	day := func(y int) time.Time { return time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC) }
	side := Together(Stated{day(2001), kg(90), kg(180)}, Stated{day(2002), kg(80), kg(0)}, c)
	if side.Days != 365 || side.Dates[0] != "2001-01-01" || len(side.Notes) != 2 || len(side.Rows) != 3+len(c.AtLevel)+len(c.OverRange) {
		t.Errorf("%+v", side)
	}
	weight, index, area := side.Rows[0], side.Rows[2], side.Rows[3]
	if *weight.Change != -10 || weight.BeyondMeasurementError != nil || *index.Before != 27.8 || index.After != nil || index.Change != nil || !*area.BeyondMeasurementError {
		t.Errorf("%+v %+v %+v", weight, index, area)
	}
}

func TestCompareLimits(t *testing.T) {
	yes := true
	before := abdomen(t, func(p *bodyphantom.Body) { p.Low, p.High = -40, 40 }, bodyphantom.Supine, 0)
	p := bodyphantom.New()
	p.Low, p.High, p.Arms, p.MuscleHu = -20, 5, true, 70
	in := Input{
		Series: p.Scan(bodyphantom.Scanner{
			Lying: bodyphantom.Prone, Spacing: segment.Spacing{Slice: 6, Row: 2, Column: 2},
			From: Vec{-240, -130, -8}, To: Vec{155, 130, 10},
		}),
		Spine: bodyphantom.Levels(0, "L2", "L3", "L4"), ContrastAgent: &yes,
	}
	after := analysed(t, in)
	c, err := Compare(before, after)
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{NotePosition, NoteArms, NoteOutline, NoteField, NoteContrast, NoteLevel, NoteRange} {
		if !has(c, kind) {
			t.Errorf("no note about %s", kind)
		}
	}
	for _, name := range []string{"bodyAreaCm2", "circumferenceMm", "muscleHu"} {
		if d := difference(t, c.AtLevel, name); d.NotJudged == "" || d.BeyondMeasurementError {
			t.Errorf("%s is judged", name)
		}
	}
	if len(c.OverRange) != 0 {
		t.Error("ranges with little in common are compared")
	}
	side := Together(Stated{}, Stated{}, c)
	if side.Rows[0].Before != nil || side.Rows[3].BeyondMeasurementError != nil {
		t.Errorf("%+v", side.Rows[:4])
	}
}

func TestCompareByRule(t *testing.T) {
	a := abdomen(t, func(*bodyphantom.Body) {}, bodyphantom.Supine, 0)
	if _, err := Compare(a, a); err != nil {
		t.Error(err)
	}
	rule := func(basis string) *Body {
		b := *a
		b.spine, b.Reference.Basis = nil, basis
		return &b
	}
	c, err := Compare(rule(BasisIliacCrest), rule(BasisIliacCrest))
	if err != nil {
		t.Fatal(err)
	}
	if c.MatchedBy != MatchedByRule || !has(c, NoteLevel) || c.AtLevel[0].NotJudged == "" {
		t.Errorf("%+v", c)
	}
	for _, pair := range [][2]*Body{{rule(BasisMiddle), rule(BasisMiddle)}, {rule(BasisIliacCrest), rule(BasisKidneyPoles)}, {a, rule(BasisMiddle)}} {
		if _, err := Compare(pair[0], pair[1]); !errors.Is(err, ErrNoMatch) {
			t.Error(err)
		}
	}
	h := heights{{40, 50}, {0, 0}}
	for z, want := range map[float64]float64{60: 70, 40: 50, 20: 25, -10: -10} {
		if got := h.to(z); got != want {
			t.Errorf("%g is %g, want %g", z, got, want)
		}
	}
}
