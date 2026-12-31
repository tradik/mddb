package bowel

import (
	"math"
	"mddb/internal/bodycomp/measured"
)

// coverage compares the lumen that was followed with everything that may be
// bowel.
func (a *analysis) coverage() Coverage {
	followed, lumens, like := 0, 0, 0
	for i, what := range a.what {
		if lumen(what) {
			lumens++
			if a.owner[i] > 0 {
				followed++
			}
			continue
		}
		if what != other || a.hu[i] < fluidLow || a.hu[i] > bowelHigh {
			continue
		}
		at, ok := a.spotOf(a.place(i))
		psoas := math.Abs(at.besideMm) <= psoasMm && at.toColumnMm <= psoasFrontMm
		if ok && at.wallMm > 0 && !psoas {
			like++
		}
	}
	c := Coverage{TracedMl: round1(a.ml(followed)), BowelLikeMl: round1(a.ml(lumens + like))}
	share, most := 0.0, 0.0
	if lumens > 0 {
		share, most = float64(followed)/float64(lumens+like), float64(followed)/float64(lumens)
	}
	c.TracedShare = measured.New(share, 2, measured.Source{Basis: "soft tissue that may be bowel or another organ", Plus: most - share})
	c.Statement = "Only this part of what may be bowel was followed. Nothing is said about the rest, and an empty list of places does not mean that the bowel is normal."
	return c
}

const (
	// bowelHigh is the value up to which soft tissue may be bowel.
	bowelHigh = 100
	// psoasMm and psoasFrontMm enclose the muscles beside the column.
	psoasMm, psoasFrontMm = 70, 12
)
