package reference

import "slices"

// Need is a fact that is not known and the entries that wait for it.
type Need struct {
	// Fact is one of the Fact constants.
	Fact string `json:"fact"`
	// OfScan: the fact is about the scan, not about the patient.
	OfScan   bool     `json:"ofScan"`
	Entries  []string `json:"entries"`
	Together []string `json:"together"`
}

// Needed lists the facts that would let more entries apply to the measurements.
// Entries that would not apply with them either are left out. Together has the
// facts that some of the entries lack beside this one.
func Needed(measurements []Measurement, s Subject, o Options) []Need {
	if o.Table == nil {
		o.Table = Entries()
	}
	out := []Need{}
	for _, fact := range []string{FactSex, FactAge, FactHeight, FactWeight, FactContrast, FactKVp} {
		n := Need{Fact: fact, OfScan: fact == FactContrast || fact == FactKVp, Entries: []string{}, Together: []string{}}
		for _, m := range measurements {
			for _, r := range Assess(m, s, o).Results {
				n.add(&r)
			}
		}
		if len(n.Entries) > 0 {
			out = append(out, n)
		}
	}
	return out
}

// add takes up a result that waits for the fact.
func (n *Need) add(r *Result) {
	if r.final || !slices.Contains(r.MissingFacts, n.Fact) {
		return
	}
	n.Entries = withNew(n.Entries, r.EntryID)
	for _, other := range r.MissingFacts {
		if other != n.Fact {
			n.Together = withNew(n.Together, other)
		}
	}
}

func withNew(list []string, item string) []string {
	if slices.Contains(list, item) {
		return list
	}
	return append(list, item)
}
