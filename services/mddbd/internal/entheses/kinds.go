package entheses

import (
	"fmt"

	"mddb/internal/bodycomp/trunk"
)

const (
	// leastSeparate is the confidence from which a focus is taken for separate.
	leastSeparate = 0.35
	// besideVesselMm is how far from the wall of a known vessel calcium of it lies.
	besideVesselMm = 4
	// besideTendonMm is how close to the course of the iliopsoas tendon a focus lies
	// that is more likely in it than in the vessels beside it.
	besideTendonMm = 8
	// longMm and elongated are the length, and its ratio to the width, of a piece of
	// the wall of a vessel.
	longMm, elongated = 10, 2.5
	// veinStoneMm and roundRatio are the size and form of a vein stone.
	veinStoneMm, roundRatio = 12, 1.6
	// fatShell is the value below which the focus lies in fat.
	fatShell = -40
	// mostConfidence is that of a focus that meets every rule.
	mostConfidence = 0.9
)

// The large vessels of the groin lie inside of the iliopsoas and in front of the hip
// joint, and the veins of the true pelvis inside and behind it; the ways are from
// the femoral head: outwards, to the back and upwards.
var (
	groinVessels = region{out: [2]float64{-55, -3}, back: [2]float64{-90, -20}, up: [2]float64{-80, 95}}
	pelvicVeins  = region{out: [2]float64{-120, -30}, back: [2]float64{-20, 80}, up: [2]float64{-50, 70}}
)

func (s *scene) in(r *region, p Vec) bool {
	out, back, up := s.from(p)
	return out >= r.out[0] && out <= r.out[1] && back >= r.back[0] && back <= r.back[1] && up >= r.up[0] && up <= r.up[1]
}

// byVessel reports whether a place lies at a known vessel.
func (s *scene) byVessel(p Vec) bool {
	for _, v := range s.vessels {
		if trunk.Length(trunk.Minus(p, v.Mm)) <= v.RadiusMm+besideVesselMm {
			return true
		}
	}
	return false
}

// toTendon is the distance of a place from the course of the iliopsoas tendon.
func toTendon(sites []Site, p Vec) float64 {
	for i := range sites {
		if sites[i].Name == SiteIliopsoasTendon {
			_, mm := nearest(sites[i:i+1], p)
			return mm
		}
	}
	return shellMm + besideTendonMm
}

// name says what a focus may be, with the rules it met.
func (s *scene) name(f *Focus, sites []Site, shell float64) {
	long, second := f.DiametersMm[0].Value, max(s.mm, f.DiametersMm[1].Value)
	p := f.Centre.Mm
	stretched := long >= longMm && long >= elongated*second
	certain := 1.0
	say := func(factor float64, format string, args ...any) {
		certain, f.Reasons = certain*factor, append(f.Reasons, fmt.Sprintf(format, args...))
	}
	say(1, "it is %.0f HU dense on average, in tissue of about %.0f HU", f.MeanHu.Value, shell)
	switch {
	case f.SeparateConfidence < leastSeparate:
		f.Kind = KindAtBone
		say(0.7, "it lies so close to the bone that it cannot be told from an outgrowth")
	case s.byVessel(p):
		f.Kind = KindVascular
		say(1, "it lies at the wall of a vessel that was followed")
	case s.in(&groinVessels, p) && (stretched || toTendon(sites, p) > besideTendonMm):
		f.Kind = KindVascular
		say(0.7, "it lies where the large vessels of the groin run")
	case s.in(&pelvicVeins, p) && long <= veinStoneMm && long <= roundRatio*second:
		f.Kind = KindPhlebolith
		say(0.7, "it is small and round and lies among the veins of the pelvis")
	default:
		f.Kind = KindCalcification
		say(1, "it lies %.0f mm from the attachment site and %.0f mm from the bone", f.SiteDistanceMm, f.DistanceToBoneMm.Value)
	}
	if f.Kind == KindCalcification {
		certain *= 0.5 + f.SeparateConfidence/2
		if shell < fatShell {
			say(0.5, "it lies in fat and not in muscle or tendon")
		}
		if stretched {
			say(0.8, "it is elongated, as calcium in the wall of a small vessel is, too")
		}
	}
	if long < 2*s.SliceMm {
		say(0.7, "it is less than two slices long")
	}
	f.Confidence = round2(mostConfidence * certain)
}
