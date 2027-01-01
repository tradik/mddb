package wall

import (
	"context"
	"math"
)

const (
	// joinMm joins what lies this close on the sheet into one place.
	joinMm = 2.5
	// leastTallCm2 is the least area on which something tall stands on the layer.
	leastTallCm2 = 0.5
	// ringFrom and ringTo enclose the surroundings of an opening in mm.
	ringFrom, ringTo = 4, 16
	// leastGasMl of gas beyond the layer comes from bowel; small bubbles are left
	// by injections.
	leastGasMl = 0.3
	// navelNear is how far from the umbilicus a place belongs to it.
	navelNear = 22
	// unclearSoftMl is the least soft tissue on the layer that is mentioned.
	unclearSoftMl = 5
	// bowelWallMm is about the thickness of the wall of a bowel.
	bowelWallMm = 3
	// leastFatShare of a protrusion without gas is fat. Less is a muscle that
	// bulges, as over the iliac crest, in most cases.
	leastFatShare = 0.35
	// passMm is how much thicker than around it the wall is where bowel passes.
	passMm = 8
)

const (
	unclearBorder = "The layer cannot be followed at its expected place, and the fat beyond has no complete border. A thin part of the layer, or one that bulges, looks the same."
	unclearSoft   = "Soft tissue lies on the outside of the layer, and no way through the layer is visible."
)

// openings suggests the places where something passes through the layer.
func (a *analysis) openings(ctx context.Context) error {
	s := a.sheet
	barriers, err := s.barriers(ctx)
	if err != nil {
		return err
	}
	open := below(barriers, a.tones.at(openPart))
	a.stomas()
	for _, c := range a.candidates(open) {
		if err := ctx.Err(); err != nil {
			return err
		}
		a.judge(c, barriers)
	}
	return nil
}

// judge measures a candidate and lists it when it reaches the limits.
func (a *analysis) judge(c candidate, barriers []float32) {
	s, o := a.sheet, &a.opts
	layerHu := a.tones.at(layerPart)
	hole := s.sized(c.open)
	ring := s.aroundRing(c.all, ringFrom, ringTo)
	thick := s.thicknessAround(ring, layerHu)
	through := a.wideEnough(hole) && s.reachesCavity(hole, thick, layerHu)
	var starts []int32
	if through {
		starts = c.open
	}
	p := s.beyond(c.all, starts, a.tones, a.membraneHu())
	shape := p.measure(a.tones, a.voxelMm)
	atNavel := a.nearNavel(c.all)
	gas := shape.gasMl >= leastGasMl
	byGas := !through && gas && !atNavel
	if byGas {
		hole = s.sized(s.passing(c.all, thick, layerHu))
		through = a.wideEnough(hole)
	}
	if !through {
		if !atNavel && shape.ml >= unclearSoftMl && shape.height >= o.MinProtrusionMm {
			a.unclear(s.sized(c.all), unclearSoft)
		}
		return
	}
	if shape.ml < o.MinProtrusionMl || shape.height < o.MinProtrusionMm {
		if p.leaked {
			a.unclear(hole, unclearBorder)
		}
		return
	}
	if !gas && shape.contents.Fat < leastFatShare {
		a.unclear(s.sized(c.all), unclearSoft)
		return
	}
	if !atNavel {
		a.dropNavelUnder(p)
	}
	a.suggest(found{p: p, shape: shape, hole: hole, ring: ring, barriers: barriers, atNavel: atNavel, gas: gas, byGas: byGas})
}

// wideEnough reports whether an opening reaches the least size in both directions.
func (a *analysis) wideEnough(hole opening) bool {
	return hole.width >= a.opts.MinOpeningMm && hole.length >= a.opts.MinOpeningMm
}

// dropNavelUnder takes the umbilicus back when a protrusion covers it: its rim was
// taken for the umbilicus.
func (a *analysis) dropNavelUnder(p *protrusion) {
	if a.navel.found && p.covers(a.navel.x, a.navel.z) {
		a.sheet.hollow = nil
		a.navel.found, a.wall.Umbilicus, a.wall.UmbilicusReason = false, nil, reasonNoNavel
	}
}

// membraneHu is the value from which fat has a border, out of reach of the noise
// of the subcutaneous fat.
func (a *analysis) membraneHu() float64 { return a.tones.at(membranePart) }

// unclear lists a place once, with the larger of the sizes found for it.
func (a *analysis) unclear(o opening, reason string) {
	x, z := middleOfPlaces(o.places)
	at := a.sheet.place(x, a.sheet.edge[a.sheet.at(x, z)], z)
	place := UnclearPlace{
		Centre: locate(a.Geometry, at), Level: a.level(at[2]), Clock: clock(x), WidthMm: round1(o.width), LengthMm: round1(o.length), Reason: reason,
	}
	for i := range a.wall.UnclearPlaces {
		u := &a.wall.UnclearPlaces[i]
		aside, up := math.Hypot(at[0]-u.Centre.Mm[0], at[1]-u.Centre.Mm[1]), math.Abs(at[2]-u.Centre.Mm[2])
		if aside <= max(o.width, u.WidthMm)/2 && up <= max(o.length, u.LengthMm)/2 {
			if o.width*o.length > u.WidthMm*u.LengthMm {
				*u = place
			}
			return
		}
	}
	a.wall.UnclearPlaces = append(a.wall.UnclearPlaces, place)
}

func middleOfPlaces(places []int32) (x, z int) {
	for _, i := range places {
		x, z = x+int(i)%across, z+int(i)/across
	}
	n := max(1, len(places))
	return x / n, z / n
}

func (a *analysis) nearNavel(places []int32) bool {
	if !a.navel.found {
		return false
	}
	x, z := middleOfPlaces(places)
	g := a.sheet.grid.Size
	return math.Hypot(float64(x-a.navel.x)*g[0], float64(z-a.navel.z)*g[2]) <= navelNear
}

// found is a place that reached the limits.
type found struct {
	p        *protrusion
	shape    shape
	hole     opening
	ring     []int32
	barriers []float32
	atNavel  bool
	gas      bool
	// byGas: the way through is seen by the gas in it.
	byGas bool
}

// suggest lists a place with its measurements.
func (a *analysis) suggest(f found) {
	s := a.sheet
	size, spread := a.sizes(&f)
	x, z := middleOfPlaces(f.hole.places)
	at := s.place(x, s.edge[s.at(x, z)], z)
	place := PlaceToReview{Kind: KindWallOpening, Level: a.level(at[2]), Clock: clock(x), Centre: locate(s.Geometry, at), Measurements: size, Contents: &f.shape.contents}
	place.Location, place.Side = a.location(x, z, f.atNavel)
	place.Mask, place.Box = f.p.mask(f.shape)
	place.Reasons = a.reasons(f)
	around, fat, complete := a.surroundings(f)
	place.Checks = []Check{
		{"layerSeenAround", around >= 0.85}, {"borderSeen", f.p.bounded}, {"gasBeyondLayer", f.gas},
		{"fatOverLayer", fat >= skinDeep+2*thinMm}, {"openingStable", spread <= 0.4},
		{"thinSlices", a.sliceMm <= thinSliceMm}, {"fieldComplete", complete},
	}
	place.Confidence = confidenceOf(place.Checks)
	a.wall.PlacesToReview = append(a.wall.PlacesToReview, place)
}
