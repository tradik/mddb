package vessels

import (
	"fmt"

	"mddb/internal/bodycomp/measured"
)

// variants states how many vessels lead to each kidney.
func (v *Vessels) variants(system string, kidneys map[string]int, w *work) {
	what := "arteries"
	if system == Venous {
		what = "veins"
	}
	for _, k := range []struct {
		side, word string
		mask       []bool
	}{{left, "left", w.leftKidney}, {right, "right", w.rightKidney}} {
		if n := kidneys[k.side]; k.mask != nil && n > 0 {
			v.Variants = append(v.Variants, fmt.Sprintf("Number of %s found between the trunk and the %s kidney: %d.", what, k.word, n))
		}
	}
}

// pairs compares the vessels that both sides have.
func (v *Vessels) pairs(list []Vessel) {
	byName := map[string]*Vessel{}
	for i := range list {
		if _, ok := byName[list[i].Name]; !ok {
			byName[list[i].Name] = &list[i]
		}
	}
	for _, name := range []string{NameRenalArtery, NameCommonIliac, NameIliac, NameExternalIliac, NameInternalIliac, NameCommonFemoral, NameRenalVein, NameCommonIliacVein, NameIliacVein, NameExternalVein, NameInternalVein} {
		a, b := byName[name+left], byName[name+right]
		if a == nil || b == nil || a.TypicalMm == nil || b.TypicalMm == nil {
			continue
		}
		v.Pairs = append(v.Pairs, Pair{Name: name, LeftMm: *a.TypicalMm, RightMm: *b.TypicalMm, Difference: measured.Between(*b.TypicalMm, *a.TypicalMm, 1, measured.DefaultFactor)})
	}
}
