package wall

import (
	"math"

	"mddb/internal/stats"
)

// The names of the standard places. The distances from the umbilicus are those at
// which Beer et al. measured the linea alba (Clinical Anatomy 2009). They say
// where to measure and are no limits of what is normal.
const (
	PlaceAboveUmbilicus = "aboveUmbilicus"
	PlaceAtUmbilicus    = "atUmbilicus"
	PlaceBelowUmbilicus = "belowUmbilicus"

	aboveNavelMm, belowNavelMm = 30.0, -20.0
)

// The reasons for a missing name of a height.
const (
	levelNoSpine   = "the vertebral column was not measured"
	levelUncertain = "the names of the vertebrae are not certain"
	levelNone      = "no vertebra was measured at this height"
)

const (
	reasonOutside = "it lies outside the heights that were looked at"
	reasonNoEdge  = "an edge of the rectus muscles does not show there"
)

// MidlineLocation says where in the patient the rectus muscles are farthest
// apart.
type MidlineLocation struct {
	ZMm float64 `json:"zMm"`
	// Slice is the closest slice of an axial series.
	Slice int    `json:"slice"`
	Level string `json:"level,omitempty"`
	// LevelUnknown says why there is no Level.
	LevelUnknown string `json:"levelUnknown,omitempty"`
	// FromUmbilicusMm and FromXiphoidMm are the heights over the landmarks:
	// positive towards the head.
	FromUmbilicusMm LandmarkDistance `json:"fromUmbilicusMm"`
	FromXiphoidMm   LandmarkDistance `json:"fromXiphoidMm"`
	// NearCostalMargin: a rib lies within 10 mm of the space between the muscles.
	// Young cartilage can be as dense as muscle, so false does not rule that out.
	NearCostalMargin bool `json:"nearCostalMargin"`
	// CostalMarginMm is the distance to the nearest rib, nil when none shows within
	// 40 mm.
	CostalMarginMm *float64 `json:"costalMarginMm"`
}

// LandmarkDistance is a height over a landmark.
type LandmarkDistance struct {
	// Value is nil without the landmark, and Reason says why.
	Value       *float64           `json:"value"`
	Uncertainty *stats.Uncertainty `json:"uncertainty"`
	// Certain is false without the landmark, or when it is doubtful.
	Certain bool   `json:"certain"`
	Reason  string `json:"reason,omitempty"`
}

// StandardPlace is the distance between the rectus muscles at a fixed height over
// the umbilicus.
type StandardPlace struct {
	Place string `json:"place"`
	// FromUmbilicusMm is positive towards the head.
	FromUmbilicusMm float64 `json:"fromUmbilicusMm"`
	// ZMm is nil without the umbilicus.
	ZMm     *float64 `json:"zMm"`
	Level   string   `json:"level,omitempty"`
	WidthMm *Value   `json:"widthMm"`
	// Certain is false without WidthMm, or when the umbilicus is doubtful.
	Certain bool   `json:"certain"`
	Reason  string `json:"reason,omitempty"`
}

// levelOrReason is the name of a height, or why there is none.
func (a *analysis) levelOrReason(z float64) (name, reason string) {
	switch name = a.level(z); {
	case name != "":
	case a.opts.Spine == nil:
		reason = levelNoSpine
	case !a.opts.Spine.LabelsCertain:
		reason = levelUncertain
	default:
		reason = levelNone
	}
	return name, reason
}

func (p *separation) location(row int, at Place) *MidlineLocation {
	w := p.wall
	l := &MidlineLocation{ZMm: at.Mm[2], Slice: max(0, min(p.Dims.Slices-1, int(math.Round(at.Voxel.Slice))))}
	l.Level, l.LevelUnknown = p.levelOrReason(at.Mm[2])
	l.FromUmbilicusMm = LandmarkDistance{Reason: w.UmbilicusReason}
	if u := w.Umbilicus; u != nil {
		l.FromUmbilicusMm = p.over(at.Mm[2], u.Centre.Mm[2], navelErrorMm, u.Certain)
	}
	l.FromXiphoidMm = LandmarkDistance{Reason: w.XiphoidReason}
	if x := w.Xiphoid; x != nil {
		l.FromXiphoidMm = p.over(at.Mm[2], x.Tip.Mm[2], xiphoidErrorMm, x.Certain)
	}
	l.CostalMarginMm = p.costalMargin(row)
	l.NearCostalMargin = l.CostalMarginMm != nil && *l.CostalMarginMm <= costalNearMm
	return l
}

// over is a height over a landmark. The place of the largest distance is known no
// better than half the height over which its median is taken.
func (p *separation) over(z, landmark, landmarkError float64, certain bool) LandmarkDistance {
	return LandmarkDistance{Value: new(round1(z - landmark)), Certain: certain, Uncertainty: stats.Combine(0,
		stats.Term{Source: stats.SourceVoxel, PlusMinus: p.sheet.grid.Size[2]},
		stats.Term{Source: stats.SourceMethod, PlusMinus: math.Hypot(landmarkError, overMm/2)})}
}

// standard lists the distances at the standard places.
func (p *separation) standard() []StandardPlace {
	var out []StandardPlace
	for _, at := range []struct {
		name string
		mm   float64
	}{{PlaceAboveUmbilicus, aboveNavelMm}, {PlaceAtUmbilicus, 0}, {PlaceBelowUmbilicus, belowNavelMm}} {
		place := StandardPlace{Place: at.name, FromUmbilicusMm: at.mm, Reason: p.wall.UmbilicusReason}
		if u := p.wall.Umbilicus; u != nil {
			z := u.Centre.Mm[2] + at.mm
			place.ZMm, place.Level = new(round1(z)), p.level(z)
			row := int(math.Round((z - p.sheet.low) / p.sheet.grid.Size[2]))
			switch {
			case row < 0 || row >= len(p.smooth):
				place.Reason = reasonOutside
			case math.IsNaN(p.smooth[row]):
				place.Reason = reasonNoEdge
			default:
				place.WidthMm, place.Certain = p.value(row), u.Certain
			}
		}
		out = append(out, place)
	}
	return out
}

const (
	// costalNearMm is up to where a rib counts as beside the space between the
	// muscles, and costalReachMm how far it is looked for.
	costalNearMm, costalReachMm = 10, 40
	// costalOver is by how much cartilage and bone are denser than muscle in HU.
	costalOver = 35
	// costalDeep and costalOut enclose where the outer side of a rib lies from that
	// of the layer, and costalThin and costalThick its thickness, all in mm. The
	// liver is thicker, and vessels are thinner.
	costalDeep, costalOut, costalThin, costalThick = 12, 4, 5, 20
	// costalRows is how many rows above and below are looked at.
	costalRows = 2
)

// costalMargin is the distance from the space between the muscles in a row to the
// nearest rib, nil when none shows.
func (p *separation) costalMargin(row int) *float64 {
	s, g := p.sheet, p.gaps[row]
	size := s.widthOf(arcRays, row)
	reach := int(costalReachMm / size)
	least := p.tones.muscle + costalOver
	best := math.Inf(1)
	for z := max(0, row-costalRows); z <= min(s.grid.NZ-1, row+costalRows); z++ {
		for x := max(costalBeside, g.from-reach); x <= min(across-1-costalBeside, g.to+reach); x++ {
			off := float64(max(0, g.from-x, x-g.to)) * size
			if off < best && s.ribAt(x, z, least) {
				best = off
			}
		}
	}
	if math.IsInf(best, 1) {
		return nil
	}
	return new(round1(best))
}

// costalBeside is how many places to each side go into the mean that is taken for
// a rib, against the noise.
const costalBeside = 3

// ribAt reports whether something as dense and as thick as a rib lies in the wall.
func (s *sheet) ribAt(x, z int, least float64) bool {
	edge, thick := int(math.Round(s.edge[s.at(x, z)])), 0
	for depth := min(s.grid.NY-inwards-1, edge+costalOut); depth >= -inwards; depth-- {
		sum := 0.0
		for off := -costalBeside; off <= costalBeside; off++ {
			sum += float64(s.hu[s.cell(x+off, depth, z)])
		}
		if sum/(2*costalBeside+1) >= least {
			thick++
			continue
		}
		if thick >= costalThin {
			return thick <= costalThick
		}
		if thick = 0; depth < edge-costalDeep {
			return false
		}
	}
	return false
}
