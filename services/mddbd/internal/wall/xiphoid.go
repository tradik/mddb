package wall

import "math"

const (
	// sternumOver is by how much bone is denser than muscle in HU, in the mean over
	// a cell.
	sternumOver = 70
	// sternumDeep and sternumOut are how far inside and outside the course of the
	// layer the sternum lies. The heart, with contrast agent, lies deeper.
	sternumDeep, sternumOut = 18, 6
	// sternumBeside is how far to the side of its last place the bone is followed.
	// The cartilage of the ribs leaves it to the sides.
	sternumBeside = 14
	// sternumCells is the least number of cells of bone in a plane.
	sternumCells = 4
	// sternumLeastMm and sternumClearMm are the heights over which the bone must be
	// followed at all, and for a certain result.
	sternumLeastMm, sternumClearMm = 20, 40
	// sternumMissed planes in a row may lack bone.
	sternumMissed = 1
	// tipWideMm is how wide the end of a xiphoid process is at most, over tipMm.
	tipWideMm, tipMm = 22, 10
	// overNavelMm is the least height of the xiphoid process over the umbilicus.
	overNavelMm = 70
)

const (
	reasonNoSternum  = "the lower end of the sternum does not show"
	reasonSternumEnd = "the sternum goes on to the end of the scan"
)

// sternumPart is the bone of the sternum in a plane.
type sternumPart struct {
	z          int
	x, y, wide float64
}

// xiphoid follows the sternum from the top of the scan to its lower end.
func (a *analysis) xiphoid() {
	w := a.wall
	top := chest(a.Planes, a.lung)
	if top == a.Grid.NZ {
		w.XiphoidReason = reasonNoChest
		return
	}
	w.XiphoidReason = reasonNoSternum
	parts, open := a.followSternum(top)
	step := a.Grid.Size[2]
	if float64(len(parts))*step < sternumLeastMm {
		return
	}
	if open {
		w.XiphoidReason = reasonSternumEnd
		return
	}
	end := parts[len(parts)-1]
	wide, middle := 0.0, a.base.centre[end.z][0]
	for _, p := range parts[len(parts)-max(1, int(tipMm/step)):] {
		wide = max(wide, p.wide)
	}
	z := a.Height(end.z) - step/2
	checks := []Check{
		{checkLong, float64(len(parts))*step >= sternumClearMm},
		{checkNarrows, wide <= tipWideMm},
		{checkMiddle, math.Abs(end.x-middle) <= besideMiddle},
	}
	checks = a.atUsualLevel(checks, z, xiphoidLevels)
	if u := w.Umbilicus; u != nil {
		checks = append(checks, Check{checkAbove, z-u.Centre.Mm[2] >= overNavelMm})
	}
	w.XiphoidReason = ""
	w.Xiphoid = &Xiphoid{Tip: locate(a.Geometry, Vec{end.x, end.y, z}), Checks: checks}
	w.Xiphoid.Certain, w.Xiphoid.Confidence = judged(checks)
}

// followSternum lists the planes with the sternum from the head to the feet. open
// says that it reaches the end of the scan. It begins in the chest, whose lowest
// plane is top: the pubic bones lie at the front, too.
func (a *analysis) followSternum(top int) (parts []sternumPart, open bool) {
	missed := 0
	for z := a.Grid.NZ - 1; z >= 0 && (z >= top || len(parts) > 0); z-- {
		if !a.base.valid[z] {
			continue
		}
		x := a.base.centre[z][0]
		if len(parts) > 0 {
			x = parts[len(parts)-1].x
		}
		p, ok := a.sternumAt(z, x)
		switch {
		case ok:
			parts, missed = append(parts, p), 0
		case len(parts) > 0 && missed < sternumMissed:
			missed++
		case float64(len(parts))*a.Grid.Size[2] >= sternumLeastMm:
			return parts, false
		default: // a speck of calcium above the sternum, or nothing yet
			parts, missed = nil, 0
		}
	}
	return parts, len(parts) > 0
}

// sternumAt looks for bone near x at the front of a plane.
func (a *analysis) sternumAt(z int, x float64) (p sternumPart, ok bool) {
	centre, low, high, n := a.base.centre[z], math.Inf(1), math.Inf(-1), 0
	least := a.tones.muscle + sternumOver
	layer := a.LayerOf(z)
	for i, v := range layer {
		cx, cy := a.Cell(i)
		if float64(v) < least || math.Abs(cx-x) > sternumBeside || cy >= centre[1] {
			continue
		}
		ray := int(math.Round(math.Atan2(cx-centre[0], centre[1]-cy)/(2*math.Pi)*rays)+rays) % rays
		off := math.Hypot(cx-centre[0], cy-centre[1]) - a.base.outer[z][ray]
		if off < -sternumDeep || off > sternumOut {
			continue
		}
		p.x, p.y, n = p.x+cx, p.y+cy, n+1
		low, high = min(low, cx), max(high, cx)
	}
	if n < sternumCells {
		return p, false
	}
	return sternumPart{z, p.x / float64(n), p.y / float64(n), high - low + a.Grid.Size[0]}, true
}
