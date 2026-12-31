package bowel

import (
	"math"
	"slices"

	"mddb/internal/bodycomp/measured"
)

// report turns what was found into the result.
func (a *analysis) report() {
	b := a.out
	b.PlacesToReview, b.StomaLike, b.Widest = []PlaceToReview{}, []Place{}, []Widest{}
	b.Warnings, b.Limits, b.Options = []string{}, limits(), a.opts
	b.Landmarks = landmarksOf(a.in.Spine, a.in.Wall)
	b.Divide, b.Gravity, b.GravityBasis = a.divide, a.down, a.gravityBasis
	b.FatHu, b.SoftTissueHu, b.SliceMm = a.tones.fat, a.tones.soft, round1(a.sliceMm)
	low, high := a.ring.corners()
	b.FromZMm, b.ToZMm = round1(low[2]), round1(high[2])
	if a.in.Wall != nil {
		b.StomaLike = append(b.StomaLike, a.in.Wall.StomaLike...)
	}
	b.Contents, b.Regions = a.contents()
	b.cells = &cellSets{geometry: a.Geometry, grid: a.grid, first: a.first}
	for i, what := range a.what {
		if what == gas {
			b.cells.gas = append(b.cells.gas, int32(i)) // #nosec G115 -- a cell of the scene
		}
	}
	a.reportFat()
	b.Segments = make([]Segment, 0, len(a.traced))
	for i, t := range a.traced {
		b.Segments = append(b.Segments, a.segmentOf(i, t))
		b.cells.segments = append(b.cells.segments, t.cells)
	}
	a.reportPouches()
	a.reportGas()
	a.reportLevels()
	a.reportWidest()
	b.Coverage = a.coverage()
}

func (a *analysis) boxAround(cells []int32) Box {
	inf := math.Inf(1)
	low, high := Vec{inf, inf, inf}, Vec{-inf, -inf, -inf}
	for _, i := range cells {
		p := a.place(int(i))
		for axis := range p {
			low[axis], high[axis] = min(low[axis], p[axis]), max(high[axis], p[axis])
		}
	}
	return boxOf(a.Geometry, low, high)
}

func (a *analysis) segmentOf(i int, t *traced) Segment {
	middle := t.line[len(t.line)/2]
	s := Segment{
		ID: i + 1, Lumen: t.part + 1, Class: t.class, ClassBasis: append([]string{}, t.basis...),
		Quadrant: a.quadrant(middle), Centre: locate(a.Geometry, middle), Box: a.boxAround(t.cells),
		// The lumen goes on for up to its radius beyond both ends of the line.
		LengthMm: measured.New(t.lengthMm, 0, measured.Even(basisVoxel, 2*a.grid.Size[0]), measured.Even(basisSlice, a.sliceMm)).NotBelow(0),
		VolumeMl: a.regionMl(t.cells),
	}
	s.Wall = a.wallOf(t)
	usable := map[int]bool{}
	for _, k := range t.usable() {
		usable[k] = true
	}
	at := lengths(t.line)
	for k := range t.sections {
		one := &t.sections[k]
		s.Centreline = append(s.Centreline, Station{
			Place: locate(a.Geometry, one.centre), AlongMm: round1(at[k]), CalibreMm: a.calibreValue(one),
			WidestMm: round1(one.widest), NarrowestMm: round1(one.narrowest), WholeLumen: usable[k], WallMm: t.wall[k],
		})
		spot := t.spots[k]
		s.CaecumRegion = s.CaecumRegion || t.class == ClassLarge && a.caecal(one.centre, spot)
	}
	if k, mm, ok := t.widestAt(); ok {
		one := t.sections[k]
		one.calibre = mm
		most := a.calibreValue(&one)
		place := locate(a.Geometry, one.centre)
		s.MaxCalibreMm, s.MaxCalibreAt = &most, &place
		_, all := t.calibres()
		slices.Sort(all)
		one.calibre = median(all)
		usual := a.calibreValue(&one)
		s.MedianCalibreMm = &usual
	}
	if _, most, ok := densest(a.around[i]); ok {
		v := a.fatValue(most)
		s.FatHu = &v
	}
	return s
}

// caecal reports whether a place lies where the caecum does.
func (a *analysis) caecal(p Vec, at spot) bool {
	return p[2] < a.divide.ZMm && at.aside <= -caecumAside
}

// caecumAside is how far to the right side the caecum lies.
const caecumAside = 0.4

// widestAt is the section with the largest calibre.
func (t *traced) widestAt() (k int, mm float64, ok bool) {
	at, all := t.calibres()
	for i, v := range all {
		if v > mm {
			k, mm, ok = at[i], v, true
		}
	}
	return k, mm, ok
}

func (a *analysis) fatValue(s surrounding) Value {
	return measured.New(s.usual(), 0, measured.Even(basisNoise, 2*s.noise()), measured.Even(basisAccuracy, densityAccuracyHu))
}

func (a *analysis) reportFat() {
	if len(a.elsewhere) >= leastFatCells {
		v := a.fatValue(a.elsewhere)
		a.out.Fat.ReferenceHu = &v
	}
}

func (a *analysis) reportWidest() {
	b := a.out
	for _, class := range classes {
		best := -1
		for i := range b.Segments {
			s := &b.Segments[i]
			if s.Class == class && s.MaxCalibreMm != nil && (best < 0 || s.MaxCalibreMm.Value > b.Segments[best].MaxCalibreMm.Value) {
				best = i
			}
		}
		if best >= 0 {
			s := &b.Segments[best]
			b.Widest = append(b.Widest, Widest{class, s.ID, *s.MaxCalibreMm, *s.MaxCalibreAt, a.quadrant(s.MaxCalibreAt.Mm)})
		}
	}
}
