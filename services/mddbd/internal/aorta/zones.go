package aorta

import (
	"math"
	"strconv"

	"mddb/internal/spine"
)

// zones says which part of the aorta lies at a height.
type zones struct {
	basis string
	// arch is the number of cross-sections that belong to the ascending aorta and
	// the arch.
	arch int
	// levels has the named vertebrae from the head to the feet.
	levels []level
	// lungEnd is the lowest height at which lung lies beside the vessel, and
	// renalBelow the height from which on it is below the renal arteries.
	lungEnd, renalBelow float64
}

// level is a vertebra: T1 is 1 and L1 is 13.
type level struct {
	number int
	name   string
	z      float64
}

const (
	hiatusLevel = 12.0 // the aorta passes the diaphragm in front of T12
	renalLevel  = 13.5 // the renal arteries arise in front of the disc below L1
	// infrarenalMm above the bifurcation the aorta is below the renal arteries
	// also in small persons.
	infrarenalMm = 60
	lungNear     = 5 // mm from the wall
	lungFar      = 18
	lungCells    = 4 // places with the density of lung
	archLean     = 0.5
)

func (a *analysis) findZones() zones {
	v := a.vessel
	z := zones{lungEnd: math.Inf(1), renalBelow: math.Inf(-1), basis: BasisNone}
	for i := range v.sections {
		if v.sections[i].along[2] > -archLean {
			z.arch = i + 1
		}
		if a.survey.lungBeside(&v.sections[i]) {
			z.lungEnd = min(z.lungEnd, v.sections[i].origin[2])
		}
	}
	if z.levels = namedLevels(a.opts.Spine); len(z.levels) > 1 {
		z.basis = BasisVertebrae
		return z
	}
	z.levels = nil
	if a.split != nil {
		z.renalBelow = a.split.origin[2] + infrarenalMm
	}
	switch lungs := !math.IsInf(z.lungEnd, 1); {
	case lungs && a.split != nil:
		z.basis = BasisLungsAndBifurcation
	case lungs:
		z.basis = BasisLungs
	case a.split != nil:
		z.basis = BasisBifurcation
	}
	return z
}

// lungBeside reports whether lung lies to the left of the vessel, where it
// does all along the descending aorta above the diaphragm.
func (s *survey) lungBeside(at *section) bool {
	z := int(math.Round((at.origin[2] - s.origin[2]) / s.cell[2]))
	if z < 0 || z >= s.n[2] {
		return false
	}
	plane, found, r := s.plane(z), 0, at.shape.equivalent()/2
	for _, turn := range [7]float64{-60, -40, -20, 0, 20, 40, 60} {
		front, left := math.Sincos(turn * math.Pi / 180)
		for d := r + lungNear; d <= r+lungFar; d += surveyCellMm {
			if s.at(plane, at.origin[0]+d*left, at.origin[1]-d*front) < lungValue {
				found++
			}
		}
	}
	return found >= lungCells
}

// namedLevels are the vertebrae with certain names.
func namedLevels(s *spine.Spine) []level {
	if s == nil || !s.LabelsCertain {
		return nil
	}
	var out []level
	for _, v := range s.Vertebrae {
		if len(v.Label) < 2 {
			continue
		}
		number, err := strconv.Atoi(v.Label[1:])
		if v.Label[0] == 'L' {
			number += 12
		}
		if err == nil {
			out = append(out, level{number, v.Label, v.Centre.Mm[2]})
		}
	}
	return out
}

// levelAt is the place of a height among the vertebrae, in vertebrae.
func (z *zones) levelAt(height float64) float64 {
	i := 1
	for i < len(z.levels)-1 && height < z.levels[i].z {
		i++
	}
	a, b := z.levels[i-1], z.levels[i]
	return float64(a.number) + float64(b.number-a.number)*(a.z-height)/(a.z-b.z)
}

// of is the zone and the vertebra of a cross-section.
func (z *zones) of(i int, height float64) (Zone, string) {
	name := ""
	if z.levels != nil {
		at := z.levelAt(height)
		for _, l := range z.levels {
			if math.Abs(at-float64(l.number)) <= 0.5 {
				name = l.name
			}
		}
		switch {
		case i < z.arch:
			return ZoneArch, name
		case at < hiatusLevel:
			return ZoneThoracic, name
		case at < renalLevel:
			return ZoneAboveRenal, name
		}
		return ZoneBelowRenal, name
	}
	switch {
	case i < z.arch:
		return ZoneArch, name
	case height <= z.renalBelow:
		return ZoneBelowRenal, name
	case math.IsInf(z.lungEnd, 1) && math.IsInf(z.renalBelow, -1):
		return ZoneUnknown, name
	case !math.IsInf(z.lungEnd, 1) && height >= z.lungEnd:
		return ZoneThoracic, name
	}
	return ZoneAbdominal, name
}
