package reference

import "fmt"

func (r *Result) note(format string, args ...any) {
	r.Notes = append(r.Notes, fmt.Sprintf(format, args...))
}

// agreementOf compares what several studies say of a value. Cut-offs take no
// part: they were made for a purpose and do not describe a group.
func agreementOf(results []Result) *Agreement {
	var out *Agreement
	studies, sides := map[string]bool{}, map[string]bool{}
	for i := range results {
		r := &results[i]
		if r.Percentile == nil {
			continue
		}
		at := r.Percentile.Value
		if out == nil {
			out = &Agreement{Lowest: at, Highest: at}
		}
		if at.order() < out.Lowest.order() {
			out.Lowest = at
		}
		if at.order() > out.Highest.order() {
			out.Highest = at
		}
		studies[r.Study.ID], sides[r.Range.Side] = true, true
	}
	if len(studies) < 2 {
		return nil
	}
	out.Studies, out.Differ = len(studies), len(sides) > 1
	return out
}

// order sorts "below the 5th" before the 5th percentile.
func (r Rank) order() float64 {
	const beside = 0.01
	switch r.Edge {
	case SideBelow:
		return r.Percent - beside
	case SideAbove:
		return r.Percent + beside
	}
	return r.Percent
}
