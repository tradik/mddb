package locate

// limits is a range of plausible values: full marks from b to c, none at a and
// d or beyond.
type limits struct{ a, b, c, d float64 }

// score is 1 for a value in the middle and falls to 0 at both ends.
func (l limits) score(v float64) float64 {
	switch {
	case v <= l.a || v >= l.d:
		return 0
	case v < l.b:
		return (v - l.a) / (l.b - l.a)
	case v > l.c:
		return (l.d - v) / (l.d - l.c)
	}
	return 1
}

// spec is what an organ looks like in an adult. Places are in mm from the
// middle of the spine: side towards the side of the organ, front towards the
// front of the body, and height above the lowest cross-section with lung.
type spec struct {
	// left: the organ lies on the left of the body.
	left bool
	// Where the core of the organ may lie.
	side, front, height [2]float64
	// around is how far in mm the organ may reach beyond those places.
	around float64
	// cores are the radii in mm that are tried for cutting the organ off its
	// neighbours, tolerances how far in HU its cells may be from its middle.
	cores      []float64
	tolerances []float64
	// values is the range the middle may have in HU.
	values limits

	// like is the least confidence of a region that is mentioned in a refusal.
	like float64

	volumeMl, centreSide, centreFront, centreHeight limits
	// length, width and depth are the axes of the ellipsoid with the same
	// moments, longest first; fill is the volume over that of the ellipsoid.
	length, width, depth, fill limits
}

// rivals are organs that lie next to each other and can be taken for each other.
var rivals = map[Organ]Organ{Liver: RightKidney, RightKidney: Liver, Spleen: LeftKidney, LeftKidney: Spleen}

var specs = map[Organ]spec{
	Liver: {
		side: [2]float64{0, 170}, front: [2]float64{0, 190}, height: [2]float64{-190, 140}, around: 120,
		cores: []float64{8, 11, 14, 18}, tolerances: []float64{10, 14, 20, 30}, values: limits{0, 25, 160, 220},
		volumeMl: limits{600, 1000, 2400, 3500}, centreSide: limits{5, 30, 105, 135},
		centreFront: limits{0, 25, 125, 160}, centreHeight: limits{-110, -50, 75, 110},
		length: limits{120, 160, 260, 320}, width: limits{90, 110, 200, 230}, depth: limits{50, 75, 160, 190}, fill: limits{0.45, 0.68, 1.1, 1.3},
	},
	Spleen: {
		left: true, side: [2]float64{45, 180}, front: [2]float64{-40, 120}, height: [2]float64{-120, 120}, around: 40,
		cores: []float64{5, 7, 9, 12}, tolerances: []float64{10, 14, 20, 30}, values: limits{10, 28, 180, 260},
		volumeMl: limits{50, 90, 500, 1100}, centreSide: limits{45, 75, 140, 165},
		centreFront: limits{-50, -20, 75, 110}, centreHeight: limits{-90, -45, 70, 100},
		length: limits{60, 80, 150, 210}, width: limits{35, 50, 110, 140}, depth: limits{18, 25, 70, 90}, fill: limits{0.4, 0.65, 1.1, 1.3},
	},
	Gallbladder: {
		side: [2]float64{10, 130}, front: [2]float64{20, 175}, height: [2]float64{-160, 60}, around: 30,
		cores: []float64{4, 6, 8}, tolerances: []float64{8, 12, 16, 20}, values: limits{-14, -6, 24, 32}, like: 0.5, // there often is none
		volumeMl: limits{4, 8, 100, 220}, centreSide: limits{8, 28, 105, 128},
		centreFront: limits{20, 40, 145, 175}, centreHeight: limits{-160, -120, 20, 50},
		length: limits{24, 34, 115, 150}, width: limits{14, 19, 48, 62}, depth: limits{11, 15, 44, 56}, fill: limits{0.45, 0.68, 1.15, 1.35},
	},
	LeftKidney:  kidney(true),
	RightKidney: kidney(false),
}

func kidney(left bool) spec {
	return spec{
		left: left, side: [2]float64{45, 125}, front: [2]float64{-10, 85}, height: [2]float64{-190, 70}, around: 40,
		cores: []float64{4, 6, 8}, tolerances: []float64{14, 20, 30, 50, 80}, values: limits{5, 18, 230, 350},
		volumeMl: limits{60, 100, 280, 400}, centreSide: limits{35, 50, 105, 125},
		centreFront: limits{-20, 0, 65, 90}, centreHeight: limits{-150, -110, 10, 45},
		length: limits{65, 85, 150, 180}, width: limits{35, 45, 75, 90}, depth: limits{25, 32, 65, 80}, fill: limits{0.5, 0.72, 1.1, 1.3},
	}
}
