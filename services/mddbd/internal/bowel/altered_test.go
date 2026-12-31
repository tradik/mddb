package bowel

import (
	"math"
)

// Truths of the altered phantoms.
const (
	wideRadius, narrowRadius = 22.0, 9.0
	levelRadius              = 15.0
	pocketMl                 = 4.0 / 3 * math.Pi * 30 * 5 * 22 / 1000
	behindMl                 = 4.0 / 3 * math.Pi * 9 * 3.5 * 14 / 1000
	thickWall                = 7.0
	raisedHu                 = -62.0
	pouchRadius              = 4.0
	pouchCount               = 4
)

// blocked has a wide loop that narrows at once, three gas-fluid levels, and gas
// outside bowel under the front wall and behind the abdominal cavity.
func blocked() *phantom {
	ph := normal()
	step := func(s float64) float64 {
		if s < 65 {
			return wideRadius
		}
		return narrowRadius
	}
	ph.tubes = append(ph.tubes[:3], &tube{line: []Vec{at(-58, -30, -12), at(66, -30, -12)}, radius: step, wall: 2.5, level: math.Inf(-1)})
	for _, x := range []float64{-48, 0, 48} {
		ph.tubes = append(ph.tubes, &tube{line: []Vec{at(x, -32, -86), at(x, -32, -60)}, radius: even(levelRadius), wall: 2.5, level: 34})
	}
	ph.over = []ball{ballAt(0, -85, -14, 30, 5, 22, airHu), ballAt(70, 66, -30, 9, 3.5, 14, airHu)}
	return ph
}

// addPouch draws an outpouching with a wall of its own on the inner side of the
// descending colon, beside the widest part of the lumen near its height.
func addPouch(ph *phantom, z, hu float64) {
	colon := ph.tubes[0]
	widest := 0.0
	for off := -pouchRadius; off <= pouchRadius; off++ {
		_, along := colon.near(at(104, 0, z+off))
		widest = max(widest, colon.radius(along))
	}
	x := 104 - widest - colonWall - pouchRadius
	ph.balls = append(ph.balls, ballAt(x, 0, z, pouchRadius+1.5, pouchRadius+1.5, pouchRadius+1.5, wallHu))
	ph.over = append(ph.over, ballAt(x, 0, z, pouchRadius, pouchRadius, pouchRadius, hu))
}

// openPouch joins an outpouching at a height with the lumen by a narrow neck.
func openPouch(ph *phantom, z float64) {
	addPouch(ph, z, airHu)
	pouch := ph.over[len(ph.over)-1].Centre
	ph.over = append(ph.over, ballAt(pouch[0]+pouchRadius+1, 0, z, 6, 1.7, 1.7, airHu))
}

// pouched has outpouchings on the descending colon, a loop with a thick wall, one
// with gas in its wall and denser fat around the ascending colon.
func pouched() *phantom {
	ph := fine(normal())
	for i := range pouchCount {
		hu := airHu
		if i == 1 {
			hu = 700
		}
		addPouch(ph, -10-14*float64(i), hu)
	}
	line := []Vec{at(-45, -34, -62), at(35, -34, -62)}
	ph.tubes = append(ph.tubes[:3],
		&tube{line: []Vec{at(-45, -36, -10), at(45, -36, -10)}, radius: even(12), wall: thickWall, level: math.Inf(-1)},
		&tube{line: line, radius: even(17.5), wall: 2, level: math.Inf(-1)},
		&tube{line: line, radius: even(12), wall: 3, level: math.Inf(1)},
	)
	ph.balls = append(ph.balls, ballAt(-100, 0, -28, 48, 45, 34, raisedHu))
	return ph
}

// later is the person of pouched at another date: the same outpouchings and
// another content.
func later() *phantom {
	ph := fine(normal())
	ph.voxel.Slice = 2.4 // the scans of two dates differ
	for i := range pouchCount {
		if z := -10 - 14*float64(i); i == 2 {
			openPouch(ph, z)
		} else {
			addPouch(ph, z, airHu)
		}
	}
	ph.tubes[3].level = math.Inf(1)
	ph.tubes[4].level = math.Inf(-1)
	ph.tubes[4].radius = even(12)
	return ph
}
