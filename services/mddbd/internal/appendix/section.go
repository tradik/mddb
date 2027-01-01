package appendix

import (
	"math"

	"mddb/internal/bodycomp/measured"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/closeup"
)

const (
	// rays run from the middle of a cross-section, sampled every sampleMm.
	rays     = 32
	sampleMm = 0.25
	// stationMm is the distance of the cross-sections, smoothMm the length over which
	// the middle line is smoothed, and tangentMm that over which its direction is
	// taken.
	stationMm, smoothMm, tangentMm = 2.0, 4.0, 4.0
	// beyondMm is where fat must follow behind the outer edge.
	beyondMm = 1.5
	// leastEdge is the part of the circumference with an edge from which a diameter
	// is given.
	leastEdge = 0.5
	// leastStepHu is by how much wall and content must differ to be told apart.
	leastStepHu = 50
	// leastWallPixels is how many pixels wide a wall must be. A thinner one always
	// looks about that wide.
	leastWallPixels = 2
	// contentMm is the radius around the middle whose value is that of the content.
	contentMm = 1.0
	// gasContentHu is the value below which the content is gas, and fluidHigh the one
	// up to which it is fluid.
	gasContentHu = -200
	fluidLow     = -15
	fluidHigh    = 25
)

// What the sources of error stand for.
const (
	basisVoxel    = "voxel size and slice thickness"
	basisOblique  = "obliquity and form of the cross-section"
	basisOpen     = "parts of the circumference without an edge"
	basisSpread   = "spread between the cross-sections"
	basisNoise    = "noise of the scan"
	basisAccuracy = "evenness of the densities over the scan"
	basisPartial  = "voxels that hold a part of the wall or of vessels"
	basisEnds     = "where the tube leaves the caecum and where it ends"
	basisBorder   = "border of the region moved by half a voxel"
)

// ray is what lies in one direction.
type ray struct {
	outer float64
	// closed: fat follows behind the outer edge.
	closed bool
	// peak is the largest value on the way, and at where it lies.
	peak, at float64
}

// cast follows a direction to the outer edge of the tube.
func (s *scene) cast(from, d Vec, reach float64) ray {
	value := func(r float64) float64 {
		hu, _ := s.At(trunk.Along(from, d, r))
		return hu
	}
	r := 0.0
	for value(r) < gasContentHu { // through the gas to the wall
		if r += sampleMm; r > reach {
			return ray{outer: reach}
		}
	}
	out := ray{peak: math.Inf(-1)}
	before := math.Inf(-1)
	for ; r <= reach; r += sampleMm {
		hu := value(r)
		if hu > out.peak {
			out.peak, out.at = hu, r
		}
		// The wall counts and not dense content, whose blur would move the edge.
		edge := (min(out.peak, s.soft) + s.fat) / 2
		if hu < edge && out.peak > s.fat+0.35*(s.soft-s.fat) {
			out.outer = r
			if before > edge {
				out.outer = r - sampleMm*(edge-hu)/(before-hu)
			}
			out.closed = value(r+beyondMm) < s.middle
			return out
		}
		before = hu
	}
	out.outer = reach
	return out
}

// inner is where the content ends in a direction, ok false when it does not differ
// from the wall.
func (s *scene) inner(from, d Vec, r ray, content float64) (mm float64, ok bool) {
	if r.peak-content < max(leastStepHu, 4*s.noise) {
		return 0, false
	}
	edge, before := (r.peak+content)/2, content
	for mm = sampleMm; mm <= r.at; mm += sampleMm {
		hu, _ := s.At(trunk.Along(from, d, mm))
		if hu >= edge {
			return mm - sampleMm*(hu-edge)/max(1, hu-before), true
		}
		before = hu
	}
	return r.at, true
}

// centred moves a place towards the middle between the edges around it.
func (s *scene) centred(centre Vec, ways *[rays]Vec, reach float64) Vec {
	var found [rays]ray
	for range 2 {
		move := Vec{}
		for k, d := range ways {
			found[k] = s.cast(centre, d, reach)
		}
		for k := range rays / 2 {
			if a, b := found[k], found[k+rays/2]; a.closed && b.closed {
				move = trunk.Along(move, ways[k], (a.outer-b.outer)/2/(rays/4))
			}
		}
		if far := trunk.Length(move); far > 1 { // one step at a time
			move = trunk.Along(Vec{}, move, 1/far)
		}
		centre = trunk.Along(centre, move, 0.5)
	}
	return centre
}

// edges casts a ray in every direction. closed are those with an edge, and walls the
// thicknesses of the wall where it differs from the content.
func (s *scene) edges(centre Vec, ways *[rays]Vec, reach, content float64) (found [rays]ray, closed int, walls []float64) {
	for k, d := range ways {
		found[k] = s.cast(centre, d, reach)
		if !found[k].closed {
			continue
		}
		closed++
		if mm, ok := s.inner(centre, d, found[k], content); ok {
			walls = append(walls, found[k].outer-mm)
		}
	}
	return found, closed, walls
}

// widths are the number, the sum and the limits of the distances between edges that
// face each other.
func widths(found *[rays]ray) (pairs, sum, least, most float64) {
	least = math.Inf(1)
	for k := range rays / 2 {
		if a, b := found[k], found[k+rays/2]; a.closed && b.closed {
			across := a.outer + b.outer
			pairs, sum = pairs+1, sum+across
			least, most = min(least, across), max(most, across)
		}
	}
	return pairs, sum, least, most
}

// cut measures the tube around a place, and moves the place into its middle.
func (s *scene) cut(centre, along Vec, reach float64) Station {
	e1, e2 := closeup.Across(along)
	var ways [rays]Vec
	for k := range ways {
		sin, cos := math.Sincos(2 * math.Pi * float64(k) / rays)
		ways[k] = trunk.Along(trunk.Along(Vec{}, e1, cos), e2, sin)
	}
	centre = s.centred(centre, &ways, reach)
	st := Station{Place: s.Where(centre), ContentHu: s.contentAt(centre, ways[:])}
	st.Content = kindOf(st.ContentHu, s.denseHu)
	found, closed, walls := s.edges(centre, &ways, reach, st.ContentHu)
	pairs, sum, least, most := widths(&found)
	st.EdgeShare = round2(float64(closed) / rays)
	if st.EdgeShare >= leastEdge && pairs >= rays/8 {
		blur := (s.Resolution(e1) + s.Resolution(e2)) / 2
		st.DiameterMm = new(measured.New(sum/pairs, 1, measured.Even(basisVoxel, blur/2),
			measured.Even(basisOblique, (most-least)/4), measured.Even(basisOpen, (1-st.EdgeShare)*sum/pairs/4)).NotBelow(0))
	}
	if 2*len(walls) >= rays {
		st.WallMm = new(measured.Rounded(median(walls), 1))
	}
	return st
}

// contentAt is the mean value around the middle.
func (s *scene) contentAt(centre Vec, ways []Vec) float64 {
	sum, _ := s.At(centre)
	n := 1.0
	for k := 0; k < len(ways); k += 4 {
		for _, mm := range [2]float64{contentMm / 2, contentMm} {
			hu, _ := s.At(trunk.Along(centre, ways[k], mm))
			sum, n = sum+hu, n+1
		}
	}
	return measured.Rounded(sum/n, 0)
}

func kindOf(hu, denseHu float64) string {
	switch {
	case hu < gasContentHu:
		return ContentGas
	case hu >= denseHu:
		return ContentDense
	case hu >= fluidLow && hu <= fluidHigh:
		return ContentFluid
	}
	return ContentSoft
}

// evenly takes the mean of a line over smoothMm and returns places every
// stationMm.
func evenly(line []Vec) []Vec {
	at := make([]float64, len(line))
	for i := 1; i < len(line); i++ {
		at[i] = at[i-1] + trunk.Length(trunk.Minus(line[i], line[i-1]))
	}
	total := at[len(at)-1]
	n := max(1, int(total/stationMm+0.5))
	var out []Vec
	for k := range n + 1 {
		here := total * float64(k) / float64(n)
		// Near the ends less is taken, on both sides alike, so that the line keeps its
		// length.
		near := max(stationMm, min(smoothMm, here, total-here))
		sum, weight := Vec{}, 0.0
		for i, p := range line {
			if w := near + 1e-6 - math.Abs(at[i]-here); w > 0 {
				sum, weight = trunk.Along(sum, p, w), weight+w
			}
		}
		if weight > 0 {
			out = append(out, trunk.Along(Vec{}, sum, 1/weight))
		}
	}
	return out
}

// direction is that of a line at one of its places.
func direction(line []Vec, k int) Vec {
	const reach = int(tangentMm / stationMm)
	d := trunk.Minus(line[min(len(line)-1, k+reach)], line[max(0, k-reach)])
	if far := trunk.Length(d); far > 0 {
		return trunk.Along(Vec{}, d, 1/far)
	}
	return Vec{0, 0, 1}
}
