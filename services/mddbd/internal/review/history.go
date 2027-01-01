package review

import (
	"cmp"
	"slices"

	"mddb/internal/register"
	"mddb/internal/stats"
)

// Seen are the foci of one date.
type Seen struct {
	// Assessed is false when nothing can be said about the foci of the date,
	// for contrast agent or because its scan does not lie on the others.
	Assessed bool
	Foci     []DenseFocus
	// Places are the centres of the foci in the frame that all dates share.
	Places []register.Vec
}

// The states of a focus at a date.
const (
	StatePresent = "present"
	StateAbsent  = "absent"
	// StateAmbiguous: something is there, too small or faint to be sure.
	StateAmbiguous   = "ambiguous"
	StateNotAssessed = "notAssessed"
)

const (
	// MatchMm is how far a focus may lie from where it was at another date: the
	// rest of the fit of two outlines, the motion of a kidney against its
	// outline, and a stone that moves within the collecting system.
	MatchMm = 8
	// sureConfidence is the confidence from which a focus counts as present.
	sureConfidence = 0.4
)

// Sighting is a focus at one date.
type Sighting struct {
	State string
	// Focus is its number in the list of the date, -1 without one.
	Focus int
	// DisplacementMm is the distance from where it was when last seen, nil when
	// it was not seen before.
	DisplacementMm *float64
}

// History is one focus over the dates.
type History struct {
	// Place is where it was when first seen.
	Place register.Vec
	Dates []Sighting
}

// Track matches the foci of several dates, the oldest first. Of all pairs of a
// focus and one known from before, the closest are matched first.
func Track(dates []Seen) []History {
	var out []History
	var last []register.Vec
	for at, seen := range dates {
		for i := range out {
			out[i].Dates = append(out[i].Dates, unseen(&seen))
		}
		if !seen.Assessed {
			continue
		}
		used := match(out, last, at, &seen)
		for i := range seen.Foci {
			if used[i] {
				continue
			}
			h := History{Place: seen.Places[i]}
			for k := range dates[:at] {
				h.Dates = append(h.Dates, unseen(&dates[k]))
			}
			h.Dates = append(h.Dates, sighting(seen.Foci, i))
			out, last = append(out, h), append(last, seen.Places[i])
		}
	}
	return out
}

// match gives the known foci those of the date at, moves their places in last there
// and tells which foci are used.
func match(out []History, last []register.Vec, at int, seen *Seen) (used []bool) {
	used = make([]bool, len(seen.Foci))
	for _, p := range pairs(last, seen.Places) {
		if s := &out[p.known].Dates[at]; !used[p.focus] && s.Focus < 0 {
			used[p.focus] = true
			*s = sighting(seen.Foci, p.focus)
			s.DisplacementMm = new(stats.Rounded(p.mm, 1))
			last[p.known] = seen.Places[p.focus]
		}
	}
	return used
}

// unseen is the entry of a date without the focus.
func unseen(date *Seen) Sighting {
	if !date.Assessed {
		return Sighting{State: StateNotAssessed, Focus: -1}
	}
	return Sighting{State: StateAbsent, Focus: -1}
}

func sighting(foci []DenseFocus, i int) Sighting {
	if foci[i].Confidence < sureConfidence {
		return Sighting{State: StateAmbiguous, Focus: i}
	}
	return Sighting{State: StatePresent, Focus: i}
}

// pair is a focus next to a known one.
type pair struct {
	known, focus int
	mm           float64
}

func pairs(known, places []register.Vec) []pair {
	var out []pair
	for k, a := range known {
		for f, b := range places {
			if mm := register.Distance(a, b); mm <= MatchMm {
				out = append(out, pair{k, f, mm})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b pair) int { return cmp.Compare(a.mm, b.mm) })
	return out
}
