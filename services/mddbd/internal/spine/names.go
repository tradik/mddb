package spine

import (
	"fmt"
)

// names are the labels of the vertebrae from the incomplete one above the first
// disc to the one below the last.
type names struct {
	basis string
	all   []string
}

func (n names) certain() bool { return n.basis != BasisNone && n.basis != BasisConflict }

// disc is the label of the disc below vertebra i.
func (n names) disc(i int) string { return n.all[i] + "/" + n.all[i+1] }

// columnNames lists the vertebrae from the 3rd cervical one to the sacrum.
func columnNames() []string {
	var out []string
	for _, part := range []struct {
		letter   string
		from, to int
	}{{"C", 3, 7}, {"T", 1, 12}, {"L", 1, 5}, {"S", 1, 1}} {
		for i := part.from; i <= part.to; i++ {
			out = append(out, fmt.Sprint(part.letter, i))
		}
	}
	return out
}

const firstSacral, lastThoracic = 22, 16 // in columnNames

// nameLevels names the vertebrae above, between and below a number of discs. ribs
// is the index of the body with the lowest ribs, sacrum that of the disc above
// the sacrum, -1 where it is not known.
func nameLevels(ribs, sacrum, discs int) names {
	// first is the place in columnNames of the vertebra above the first disc;
	// body i is the vertebra i+1 after it.
	first, basis := 0, BasisNone
	fromRibs, fromSacrum := lastThoracic-ribs-1, firstSacral-sacrum-1
	switch {
	case ribs >= 0 && sacrum >= 0 && fromRibs != fromSacrum:
		basis = BasisConflict
	case ribs >= 0 && sacrum >= 0:
		first, basis = fromRibs, BasisRibsAndSacrum
	case ribs >= 0:
		first, basis = fromRibs, BasisRibs
	case sacrum >= 0:
		first, basis = fromSacrum, BasisSacrum
	}
	known := columnNames()
	if first < 0 || first+discs >= len(known) {
		basis = BasisConflict // more vertebrae than a column has
	}
	out := names{basis: basis}
	if out.certain() {
		out.all = known[first : first+discs+1]
		return out
	}
	out.all = append(out.all, "above level 1")
	for i := 1; i < discs; i++ {
		out.all = append(out.all, fmt.Sprint("level ", i))
	}
	out.all = append(out.all, fmt.Sprint("below level ", discs-1))
	return out
}
