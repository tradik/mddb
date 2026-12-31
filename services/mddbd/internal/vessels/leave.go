package vessels

import "math"

const (
	// Marrow, bowel and organs hold another density than the blood before them. In a
	// vessel this much wider than the smallest that can be measured, where the
	// density is that of the blood itself, a step of this part of the enhancement
	// means that the line has left the vessel.
	foreignWide, foreignStep = 1.5, 0.25
	// foreignBefore is over how many stations before and behind the step the density
	// is taken.
	foreignBefore = 4
)

// leave cuts a course off where the density steps to another one and stays there up
// to the end. Behind a filling defect it comes back. In veins blood with and
// without contrast agent mixes, so this holds for arteries only.
func (c *course) leave(s *scale, wide float64) {
	least := foreignStep * (s.blood - s.soft)
	first, foreign := len(c.stations), []float64{}
	for i := len(c.stations) - 1; i >= 0; i-- {
		x := &c.stations[i]
		if x.equivalent < wide {
			continue // too thin to tell
		}
		if math.Abs(x.lumen-s.blood) < least {
			break
		}
		first, foreign = i, append(foreign, x.lumen)
	}
	if len(foreign) < flatRun {
		return
	}
	var before []float64
	for i := max(0, first-foreignBefore); i < first; i++ {
		if c.stations[i].equivalent >= wide {
			before = append(before, c.stations[i].lumen)
		}
	}
	// Blood that loses its density little by little is still blood.
	if len(before) > 0 && math.Abs(quantile(foreign[max(0, len(foreign)-foreignBefore):], 0.5)-quantile(before, 0.5)) < least {
		return
	}
	c.stations, c.cut = c.stations[:first], true
	c.dead = len(c.stations) < 3
}
