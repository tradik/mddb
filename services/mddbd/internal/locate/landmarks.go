package locate

import (
	"math"
	"slices"

	"mddb/internal/cells"
)

// Values in HU that part air, fat, soft tissue and bone in every CT, with
// contrast agent or without.
const (
	airValue = -1000
	airMax   = -400
	bodyMin  = -250
	softMin  = -30
	softMax  = 400 // vessels and kidneys full of contrast agent stay below
	// pelvisBone parts the iliac wings from kidneys full of contrast agent.
	pelvisBone = 260
	spineBone  = 220
)

// Sizes in mm by which the landmarks are told apart.
const (
	lungMinMm2   = 1500  // lungs in one cross-section
	pelvisMinMm2 = 1000  // one piece of bone beside the spine: the iliac wing, no rib is as large
	bodyMinMm2   = 25000 // cross-section of an adult trunk; a head or a leg is smaller
	spineSideMm  = 45    // how far from the middle of the body the spine may lie
	pelvisSideMm = 55
)

// landmarks are what the organs are searched by.
type landmarks struct {
	body []bool
	// spineX and spineY are the middle of the spine in every cross-section, in
	// cells.
	spineX, spineY []float64
	// lungBase is the lowest cross-section with lung, nz when the scan shows
	// none and so ends below the diaphragm.
	lungBase int
	// pelvisTop is the highest cross-section with the iliac wings, -1 without.
	pelvisTop int
	// lung are the cells of the lungs.
	lung []bool
	// low is the refusal of the organs of the upper abdomen in a scan that does
	// not reach them, else nil.
	low error
}

// frame is what the places of an organ are measured from: the middle of the
// spine or of the pelvis in every cross-section, and a height, all in cells.
type frame struct {
	x, y []float64
	base float64
}

// upper is the frame of the organs of the abdomen.
func (l *landmarks) upper() *frame { return &frame{l.spineX, l.spineY, float64(l.lungBase)} }

// findLandmarks looks for the trunk, the spine, the lungs and the pelvis.
func (g *grid) findLandmarks() (*landmarks, error) {
	set := make([]bool, len(g.values))
	for i, v := range g.values {
		set[i] = v > bodyMin
	}
	l := &landmarks{body: g.SetOf(g.Largest(set)), pelvisTop: -1, lungBase: g.NZ}
	g.FillSlices(l.body)
	trunk := 0
	for z := range g.NZ {
		if float64(count(g.Layer(l.body, z)))*g.Size[0]*g.Size[1] >= bodyMinMm2 {
			trunk++
		}
	}
	if float64(trunk)*g.Size[2] < abdomenMinMm {
		return nil, refuse(ReasonNotAbdomen, "the scan does not show the trunk of an adult")
	}
	if !g.findSpine(l) {
		return nil, refuse(ReasonNotAbdomen, "no spine is found in the scan")
	}
	g.findLungs(l)
	g.findPelvis(l)
	if top, bottom := min(l.lungBase+cellsOf(lungOverlapMm, g.Size[2]), g.NZ), l.pelvisTop+1; float64(top-bottom)*g.Size[2] < abdomenMinMm {
		l.low = refuse(ReasonNotAbdomen, "the scan does not reach the upper abdomen")
	}
	return l, nil
}

const (
	// abdomenMinMm is the least part of the trunk to work with.
	abdomenMinMm = 60
	// lungOverlapMm is how far liver and spleen reach up beside the lungs.
	lungOverlapMm = 150
)

func count(set []bool) int {
	n := 0
	for _, in := range set {
		if in {
			n++
		}
	}
	return n
}

// cellsOf is a length in cells.
func cellsOf(mm, size float64) int { return int(math.Round(mm / size)) }

// findSpine follows the bone near the middle of the body. A cross-section
// without gets the place of its neighbours.
func (g *grid) findSpine(l *landmarks) bool {
	xs, ys := make([]float64, g.NZ), make([]float64, g.NZ)
	found := 0
	for z := range g.NZ {
		x, y, ok := g.spineAt(l, z)
		if !ok {
			xs[z], ys[z] = math.NaN(), math.NaN()
			continue
		}
		xs[z], ys[z] = x, y
		found++
	}
	if float64(found)*g.Size[2] < abdomenMinMm {
		return false
	}
	reach := cellsOf(spineSmoothMm, g.Size[2])
	l.spineX, l.spineY = smoothLine(xs, reach), smoothLine(ys, reach)
	return true
}

// spineAt is the mean place of the bone near the middle of the body in a
// cross-section, ok false when there is too little.
func (g *grid) spineAt(l *landmarks, z int) (atX, atY float64, ok bool) {
	left, right := g.NX, -1
	for i, in := range g.Layer(l.body, z) {
		if in {
			left, right = min(left, i%g.NX), max(right, i%g.NX)
		}
	}
	middle, side := float64(left+right)/2, spineSideMm/g.Size[0]
	var sumX, sumY, n float64
	for y := range g.NY {
		for x := max(0, int(middle-side)); x <= min(g.NX-1, int(middle+side)); x++ {
			if i := g.Index(x, y, z); l.body[i] && g.values[i] >= spineBone {
				sumX, sumY, n = sumX+float64(x), sumY+float64(y), n+1
			}
		}
	}
	return sumX / n, sumY / n, n*g.Size[0]*g.Size[1] >= spineMinMm2
}

const (
	spineMinMm2   = 150
	spineSmoothMm = 40
)

// smoothLine is the running median over reach places each way; a stretch
// without values takes the nearest one.
func smoothLine(line []float64, reach int) []float64 {
	out := make([]float64, len(line))
	var near []float64
	for i := range line {
		for wide := max(1, reach); ; wide *= 2 {
			near = near[:0]
			for _, v := range line[max(0, i-wide):min(len(line), i+wide+1)] {
				if !math.IsNaN(v) {
					near = append(near, v)
				}
			}
			if len(near) > 0 {
				break
			}
		}
		slices.Sort(near)
		out[i] = near[len(near)/2]
	}
	return out
}

// findLungs takes the air inside the body that is as wide as a lung. Air in the
// bowel is smaller, and has no air above it up to the end of the scan.
func (g *grid) findLungs(l *landmarks) {
	air := make([]bool, len(g.values))
	for i, v := range g.values {
		air[i] = l.body[i] && v < airMax
	}
	l.lung = make([]bool, len(g.values))
	for _, part := range g.Components(air, cellsOf(lungMinMl*1000, g.CellVolume())) {
		highest := 0
		for _, i := range part {
			_, _, z := g.Place(int(i))
			highest = max(highest, z)
		}
		if float64(g.NZ-1-highest)*g.Size[2] > lungOverlapMm && len(part) < cellsOf(lungWholeMl*1000, g.CellVolume()) {
			continue
		}
		for _, i := range part {
			l.lung[i] = true
		}
	}
	for z := range g.NZ {
		if float64(count(g.Layer(l.lung, z)))*g.Size[0]*g.Size[1] >= lungBaseMm2 {
			l.lungBase = z
			return
		}
	}
}

const (
	lungMinMl   = 60
	lungWholeMl = 800
	lungBaseMm2 = 300
)

// findPelvis looks for the iliac wings, below the lungs.
func (g *grid) findPelvis(l *landmarks) {
	plane := &cells.Grid{NX: g.NX, NY: g.NY, NZ: 1}
	bone := make([]bool, g.NX*g.NY)
	for z := min(l.lungBase, g.NZ) - 1; z >= 0; z-- {
		for i := range bone {
			at := z*len(bone) + i
			bone[i] = l.body[at] && g.values[at] >= pelvisBone &&
				math.Abs(float64(i%g.NX)-l.spineX[z])*g.Size[0] >= pelvisSideMm
		}
		if float64(len(plane.Largest(bone)))*g.Size[0]*g.Size[1] >= pelvisMinMm2 {
			l.pelvisTop = z
			return
		}
	}
}
