package locate

import (
	"context"
	"errors"
	"fmt"
	"math"

	"mddb/internal/segment"
)

// Bones and lungs stand out by their values alone. They are not chosen among
// regions that look alike but parted from what they touch, and some of them are
// found together.

// part is one of them, as a set of cells.
type part struct {
	grid *grid // without values
	// cells may belong to it; core are those certainly inside, whatever their
	// values.
	cells, core []int32
	// ball stands for the cells when it is not nil.
	ball *ball
	// min and max are the values of the others.
	min, max   int
	volumeMl   float64
	confidence float64
	checks     []Check
	cutOff     bool
	// ends stands for the usual statement when not all of it was searched.
	ends string
	err  error
}

// group finds parts that need each other.
type group func(*Finder, context.Context) (map[Organ]*part, error)

// groups says which one finds an organ.
var groups = map[Organ]group{
	LeftLung: (*Finder).lungs, RightLung: (*Finder).lungs, LeftRibs: (*Finder).ribs, RightRibs: (*Finder).ribs,
	LeftHipBone: (*Finder).pelvis, RightHipBone: (*Finder).pelvis, Sacrum: (*Finder).pelvis,
	LeftFemoralHead: (*Finder).heads, RightFemoralHead: (*Finder).heads,
}

// part returns one of the parts of a group, from an earlier search if there was
// one.
func (f *Finder) part(ctx context.Context, organ Organ, find group) (*Found, error) {
	if f.parts[organ] == nil {
		found, err := find(f, ctx)
		if refusal := (*Refusal)(nil); errors.As(err, &refusal) {
			found = map[Organ]*part{organ: {err: err}}
		} else if err != nil {
			return nil, err
		}
		for name, p := range found {
			f.parts[name] = p
		}
	}
	p := f.parts[organ]
	if p.err != nil {
		return nil, p.err
	}
	return p.found(f.series), nil
}

// found describes the part for the extraction.
func (p *part) found(s Series) *Found {
	f := &Found{
		Min: p.min, Max: p.max, Reader: newAverager(s, p.grid.source),
		VolumeMl: p.volumeMl, Confidence: p.confidence, Checks: append([]Check(nil), p.checks...), CutOff: p.cutOff,
	}
	inside := (*segment.Mask)(nil)
	if p.ball != nil {
		f.Within = p.grid.ballVoxels(s.Dims, p.ball)
		inside = f.Within
		f.Seeds = []segment.Voxel{nearestVoxel(p.grid.point(p.ball.at))}
	} else {
		w := &window{grid: p.grid}
		inside = w.voxels(s.Dims, p.grid.SetOf(p.core))
		f.Within = w.voxels(s.Dims, p.grid.SetOf(p.cells))
		for _, piece := range p.grid.Components(p.grid.SetOf(p.core), 1) {
			f.Seeds = append(f.Seeds, p.grid.source.voxel(p.grid.Place(int(piece[0]))))
		}
	}
	f.Reader = &filledReader{SliceReader: f.Reader, inside: inside, value: int16(min(p.max, max(p.min, insideValue)))} // #nosec G115 -- between two values of an int16
	f.judgeEnds()
	if p.ends != "" {
		f.Checks[len(f.Checks)-1].Statement = p.ends
	}
	return f
}

// insideValue is the value the inside of a part gets, if its limits allow it.
const insideValue = 300

// newPart makes a part of the cells of set. volume is in ml.
func newPart(g *grid, set []bool, low, high int, volume limits) *part {
	p := &part{grid: &grid{Grid: g.Grid, source: g.source}, min: low, max: high}
	surface, cut := 0, 0
	for i, in := range set {
		if !in {
			continue
		}
		p.cells = append(p.cells, int32(i)) // #nosec G115 -- a grid of a body has far fewer cells than 2^31
		inside := true
		g.Neighbours(i, func(j int) {
			if !set[j] {
				inside = false
				surface++
			}
		})
		if inside {
			p.core = append(p.core, int32(i)) // #nosec G115 -- as above
		}
		if g.atEnd(i) {
			cut++
		}
	}
	p.volumeMl = float64(len(p.cells)) * g.CellVolume() / 1000
	p.cutOff = float64(cut) > cutSurface*float64(surface)
	p.confidence = volume.score(p.volumeMl)
	p.checks = []Check{{Name: checkNames[0], Passed: p.confidence >= passScore,
		Statement: fmt.Sprintf("The region has %.0f ml; the search accepts %.0f to %.0f ml.", p.volumeMl, volume.a, volume.d)}}
	if len(p.core) == 0 || p.confidence == 0 {
		p.err = &Refusal{Reason: ReasonNotFound, Message: "what lies in its place has not the size of it", Checks: p.checks}
	}
	return p
}

// atEnd reports whether a cell lies on the first or last slices of the scan.
func (g *grid) atEnd(i int) bool {
	_, _, z := g.Place(i)
	m := &g.source
	first := m.start[2] + z*m.factor[2]
	return first < m.factor[2] || first+2*m.factor[2] > m.dims[m.axis[2]]
}

// judge adds a check with a score from 0 to 1.
func (p *part) judge(name string, score float64, format string, args ...any) {
	p.confidence *= math.Cbrt(score)
	passed := score >= passScore
	p.checks = append(p.checks, Check{Name: name, Passed: passed, Statement: fmt.Sprintf(format, args...)})
	if !passed && p.err == nil {
		p.err = &Refusal{Reason: ReasonAmbiguous, Message: "the region most like it does not pass all checks", Confidence: rounded(p.confidence), Checks: p.checks}
	}
}

// filledReader delivers one value for the voxels of a mask.
type filledReader struct {
	segment.SliceReader

	inside *segment.Mask
	value  int16
}

// ReadSlice implements segment.SliceReader.
func (r *filledReader) ReadSlice(ctx context.Context, index int, dst []int16) error {
	if err := r.SliceReader.ReadSlice(ctx, index, dst); err != nil {
		return err
	}
	columns := r.inside.Dims().Columns
	for _, run := range r.inside.Slice(index) {
		for i := run.Row*columns + run.Start; i < run.Row*columns+run.End; i++ {
			dst[i] = r.value
		}
	}
	return nil
}

func nearestVoxel(p segment.Point) segment.Voxel {
	return segment.Voxel{Slice: int(math.Round(p.Slice)), Row: int(math.Round(p.Row)), Column: int(math.Round(p.Column))}
}
