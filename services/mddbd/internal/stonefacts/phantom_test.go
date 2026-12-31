package stonefacts

import (
	"math"
	"testing"

	"mddb/internal/bodycomp/bodyphantom"
	"mddb/internal/bodycomp/measured"
	"mddb/internal/segment"
	"mddb/internal/spine"
)

type ball = bodyphantom.Ball

var spacing = segment.Spacing{Slice: 3, Row: 1, Column: 1}

func round(r float64) Vec { return Vec{r, r, r} }

// adult has a stone in the left kidney, which is short to keep the scans small.
func adult(stone ball) *bodyphantom.Body {
	b := bodyphantom.New()
	b.Low, b.High = -42, 42
	b.Kidneys = []ball{{Centre: Vec{80, 25, 0}, Radius: Vec{24, 24, 34}}, {Centre: Vec{-80, 25, 0}, Radius: Vec{24, 24, 34}}}
	b.Stones = []ball{stone}
	return b
}

func scanner(how bodyphantom.Lying, s segment.Spacing, b *bodyphantom.Body) bodyphantom.Scanner {
	return bodyphantom.Scanner{Lying: how, Spacing: s, From: Vec{-172, -120, b.Low}, To: Vec{172, 120, b.High}}
}

func grown(b ball, mm float64) ball {
	for i := range b.Radius {
		b.Radius[i] += mm
	}
	return b
}

func inBall(b ball) func(Vec) bool {
	return func(p Vec) bool {
		sum := 0.0
		for i := range p {
			off := (p[i] - b.Centre[i]) / b.Radius[i]
			sum += off * off
		}
		return sum <= 1
	}
}

// halfway are the voxels around the first stone that are denser than halfway
// between the kidney and the stone.
func halfway(b *bodyphantom.Body, s spine.Series) *segment.Mask {
	near := bodyphantom.MaskOf(s, inBall(grown(b.Stones[0], 6)))
	out, _ := segment.NewMask(s.Dims)
	values := s.Reader.(*bodyphantom.Memory).Values
	for _, v := range voxelsOf(near) {
		if float64(values[(v.Slice*s.Dims.Rows+v.Row)*s.Dims.Columns+v.Column]) >= (b.KidneyHu+b.StoneHu)/2 {
			out.Add(v.Slice, segment.Run{Row: v.Row, Start: v.Column, End: v.Column + 1})
		}
	}
	return out
}

// inputOf scans a body and marks the stone and its kidney.
func inputOf(b *bodyphantom.Body, how bodyphantom.Scanner) Input {
	s := b.Scan(how)
	kidney := b.Kidneys[0]
	if b.Stones[0].Centre[0] < 0 {
		kidney = b.Kidneys[1]
	}
	return Input{Series: s, Focus: halfway(b, s), Kidney: bodyphantom.MaskOf(s, inBall(kidney))}
}

func analysed(t *testing.T, in Input, o Options) *Facts {
	t.Helper()
	f, err := Analyse(t.Context(), in, o)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func contains(t *testing.T, name string, v *measured.Value, truth float64) {
	t.Helper()
	if v == nil {
		t.Errorf("%s was not measured", name)
	} else if truth < v.Uncertainty.Low || truth > v.Uncertainty.High {
		t.Errorf("%s is %.1f in %.1f to %.1f, which does not hold %.1f", name, v.Value, v.Uncertainty.Low, v.Uncertainty.High, truth)
	}
}

// toSkin is the true distance along a direction.
func toSkin(b *bodyphantom.Body, from, d Vec) float64 {
	mm := 0.0
	for math.Hypot((from[0]+d[0]*mm)/b.HalfWide, (from[1]+d[1]*mm)/b.HalfDeep) <= 1 {
		mm += 0.05
	}
	return mm
}
