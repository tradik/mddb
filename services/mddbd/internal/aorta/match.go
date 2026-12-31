package aorta

import (
	"errors"
	"math"
	"slices"
)

// ErrNoMatch: the two series do not show enough of the same part of the aorta.
var ErrNoMatch = errors.New("aorta: the two series do not show enough of the same part of the vessel")

// The values of Comparison.MatchedBy.
const (
	MatchedByBifurcation = "bifurcation"
	MatchedByVertebrae   = "vertebrae"
	MatchedByShape       = "shape"
)

// overlapLeast is the number of stations both series have to show: 40 mm.
const overlapLeast = 8

// matched says how many mm farther along the centreline a place of the first
// series lies in the second one, and what that is off by.
type matched struct {
	shift  float64
	by     string
	errors []Term
}

const (
	// levelWithin is the error in mm of the middle of a vertebra along the vessel,
	// shapeWithin that of a match by the diameters alone.
	levelWithin, shapeWithin = 5, 15
)

func match(before, after *Aorta) (*matched, error) {
	m := &matched{by: MatchedByShape, errors: []Term{{Source: SourceMatching, PlusMinus: shapeWithin}}}
	b, a := before.Bifurcation, after.Bifurcation
	switch shifts := levelShifts(before, after); {
	case b != nil && a != nil && b.Certain && a.Certain:
		m.shift, m.by = a.DistanceMm-b.DistanceMm, MatchedByBifurcation
		m.errors = []Term{{Source: SourceBefore, PlusMinus: b.Uncertainty.PlusMinus}, {Source: SourceAfter, PlusMinus: a.Uncertainty.PlusMinus}}
	case len(shifts) > 0:
		m.shift, m.by = median(shifts), MatchedByVertebrae
		m.errors = []Term{{Source: SourceMatching, PlusMinus: max(levelWithin, (slices.Max(shifts)-slices.Min(shifts))/2)}}
	default:
		m.shift = shapeShift(before.Stations, after.Stations)
	}
	if n, _ := misfit(before.Stations, after.Stations, m.shift); n < overlapLeast {
		return nil, ErrNoMatch
	}
	return m, nil
}

// levelShifts compares the places of the vertebrae named in both series.
func levelShifts(before, after *Aorta) (shifts []float64) {
	if !before.ZonesCertain || !after.ZonesCertain {
		return nil
	}
	places := levelPlaces(after.Stations)
	for name, d := range levelPlaces(before.Stations) {
		if e, ok := places[name]; ok {
			shifts = append(shifts, e-d)
		}
	}
	return shifts
}

// levelPlaces are the distances to the middle of the vertebrae. One at an end of
// the vessel may show in part and is left out.
func levelPlaces(stations []Station) map[string]float64 {
	places := map[string][]float64{}
	for _, s := range stations {
		if s.Level != "" && s.Level != stations[0].Level && s.Level != stations[len(stations)-1].Level {
			places[s.Level] = append(places[s.Level], s.DistanceMm)
		}
	}
	out := make(map[string]float64, len(places))
	for name, d := range places {
		out[name] = (d[0] + d[len(d)-1]) / 2
	}
	return out
}

// shapeShift is the shift at which the diameters run most alike.
func shapeShift(before, after []Station) float64 {
	best, least := 0.0, math.Inf(1)
	reach, shorter := max(len(before), len(after)), min(len(before), len(after))
	for step := -reach; step <= reach; step++ {
		shift := float64(step) * stationMm
		n, off := misfit(before, after, shift)
		if n < overlapLeast {
			continue
		}
		// Of places that fit alike the one with the longer overlap is right.
		if off += overlapCost * (1 - float64(n)/float64(shorter)); off < least {
			best, least = shift, off
		}
	}
	return best
}

const (
	overlapCost = 1.5 // mm
	// mostGrowth is how many times a widening may have grown between the series.
	mostGrowth = 2.5
)

// misfit is the number of stations both show, and by how many mm the diameters
// lie beside a straight line of one against the other. So a vessel that has
// grown, all over or where it was wide, still fits.
func misfit(before, after []Station, shift float64) (count int, off float64) {
	var n, x, y, xx, xy float64
	var pairs [][2]float64
	for i := range before {
		if j := nearest(after, before[i].DistanceMm+shift); j >= 0 {
			a, b := before[i].EquivalentMm, after[j].EquivalentMm
			pairs = append(pairs, [2]float64{a, b})
			n, x, y, xx, xy = n+1, x+a, y+b, xx+a*a, xy+a*b
		}
	}
	slope := 1.0
	if det := n*xx - x*x; det > n*n/100 { // else all of the vessel is as wide
		slope = clamped((n*xy-x*y)/det, 1/mostGrowth, mostGrowth)
	}
	for _, p := range pairs {
		off += math.Abs(p[1]-y/n-slope*(p[0]-x/n)) / n
	}
	return len(pairs), off
}

// nearest is the station at a distance along the centreline, -1 without one.
func nearest(stations []Station, distance float64) int {
	best, least := -1, 0.51*stationMm
	for i := range stations {
		if d := math.Abs(stations[i].DistanceMm - distance); d <= least {
			best, least = i, d
		}
	}
	return best
}
