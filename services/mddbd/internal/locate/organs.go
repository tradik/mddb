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
	// pelvic: places are measured from the middle between the hips instead.
	pelvic bool
	// mixed: the content has more than one density, so regions that fit and touch
	// are parts of the same organ.
	mixed bool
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

	// beside are organs that are found first and whose cells this one cannot have;
	// needs is the one of them without which it is not searched.
	beside []Organ
	needs  Organ
	// above is how far in HU the voxels may lie above the middle, 0 for the usual.
	above float64

	// like is the least confidence of a region that is mentioned in a refusal.
	like float64

	volumeMl, centreSide, centreFront, centreHeight limits
	// length, width and depth are the axes of the ellipsoid with the same
	// moments, longest first; fill is the volume over that of the ellipsoid.
	length, width, depth, fill limits
}

// rivals are organs that lie next to each other and can be taken for each other.
var rivals = map[Organ]Organ{Liver: RightKidney, RightKidney: Liver, Spleen: LeftKidney, LeftKidney: Spleen, LeftPsoas: LeftKidney, RightPsoas: RightKidney}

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
	Pancreas: {
		beside: []Organ{Liver, Spleen, LeftKidney, Stomach}, needs: Stomach,
		left: true, side: [2]float64{0, 95}, front: [2]float64{58, 115}, height: [2]float64{-60, 60}, around: 45,
		mixed: true, cores: []float64{4, 5, 6, 8}, tolerances: []float64{10, 14, 20, 28}, values: limits{-25, -5, 60, 130},
		volumeMl: limits{10, 20, 130, 200}, centreSide: limits{10, 25, 80, 95},
		centreFront: limits{52, 62, 100, 115}, centreHeight: limits{-60, -40, 50, 70},
		length: limits{50, 70, 180, 220}, width: limits{18, 24, 70, 90}, depth: limits{9, 12, 35, 45}, fill: limits{0.2, 0.4, 1.1, 1.3},
	},
	Stomach: {
		beside: []Organ{Liver, Spleen, LeftKidney},
		left:   true, side: [2]float64{-30, 130}, front: [2]float64{0, 190}, height: [2]float64{-110, 110}, around: 60,
		mixed: true, cores: []float64{8, 10, 12, 16}, tolerances: []float64{12, 18, 25, 35}, values: limits{-15, 0, 110, 200},
		volumeMl: limits{40, 90, 1300, 2500}, centreSide: limits{0, 30, 110, 135},
		centreFront: limits{10, 40, 140, 170}, centreHeight: limits{-100, -60, 80, 110},
		length: limits{60, 90, 260, 330}, width: limits{35, 45, 150, 190}, depth: limits{22, 30, 110, 140}, fill: limits{0.2, 0.35, 1.1, 1.3},
	},
	UrinaryBladder: {
		above:  26,
		pelvic: true, side: [2]float64{-35, 35}, front: [2]float64{-40, 70}, height: [2]float64{-20, 90}, around: 40,
		cores: []float64{4, 6, 9, 13}, tolerances: []float64{8, 12, 16}, values: limits{-14, -5, 25, 38},
		volumeMl: limits{15, 40, 800, 1500}, centreSide: limits{-35, -18, 18, 35},
		centreFront: limits{-35, -15, 50, 75}, centreHeight: limits{-25, -8, 70, 110},
		length: limits{30, 45, 180, 230}, width: limits{25, 35, 130, 160}, depth: limits{12, 20, 110, 140}, fill: limits{0.5, 0.7, 1.1, 1.3},
	},
	LeftPsoas:   psoas(true),
	RightPsoas:  psoas(false),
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

func psoas(left bool) spec {
	return spec{
		left: left, side: [2]float64{25, 60}, front: [2]float64{-15, 40}, height: [2]float64{-230, -60}, around: 45,
		cores: []float64{4, 6, 8, 10}, tolerances: []float64{10, 14, 20}, values: limits{15, 30, 80, 100},
		volumeMl: limits{40, 80, 500, 800}, centreSide: limits{25, 32, 62, 75},
		centreFront: limits{-20, -5, 40, 60}, centreHeight: limits{-260, -220, -70, -40},
		length: limits{80, 110, 260, 330}, width: limits{25, 32, 80, 100}, depth: limits{15, 22, 60, 75}, fill: limits{0.4, 0.6, 1.1, 1.3},
	}
}
