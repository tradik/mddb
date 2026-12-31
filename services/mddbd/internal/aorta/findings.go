package aorta

// Bifurcation is where the aorta parts into the common iliac arteries.
type Bifurcation struct {
	Centre Place `json:"centre"`
	// DistanceMm is that of the centreline.
	DistanceMm  float64     `json:"distanceMm"`
	Uncertainty Uncertainty `json:"uncertainty"`
	// Certain: both arteries show below. Otherwise the place comes from where the
	// diameter falls.
	Certain bool `json:"certain"`
	// LeftIliac and RightIliac are measured 5 to 20 mm below, nil when they do
	// not show.
	LeftIliac  *Iliac `json:"leftIliac"`
	RightIliac *Iliac `json:"rightIliac"`
}

// Iliac is the cross-section with the middle one of the diameters of a common
// iliac artery.
type Iliac struct {
	Centre Place `json:"centre"`
	Diameters
}

// Summary describes the vessel as a whole. Only stations with a clear boundary
// count for diameters.
type Summary struct {
	// LengthMm is that of the centreline. StraightMm is the distance of the ends
	// of the part below the arch, and Tortuosity the length of that part by it.
	// Both are 0 when only the arch shows.
	LengthMm              float64     `json:"lengthMm"`
	LengthUncertainty     Uncertainty `json:"lengthUncertainty"`
	StraightMm            float64     `json:"straightMm"`
	StraightUncertainty   Uncertainty `json:"straightUncertainty"`
	Tortuosity            float64     `json:"tortuosity"`
	TortuosityUncertainty Uncertainty `json:"tortuosityUncertainty"`
	// ClearMm is the length with a clear boundary.
	ClearMm float64 `json:"clearMm"`
	// MaxMm is the largest diameter and MaxStation where it is.
	MaxMm          float64     `json:"maxMm"`
	MaxUncertainty Uncertainty `json:"maxUncertainty"`
	MaxStation     int         `json:"maxStation"`
	// MaxWideningRatio is nil when no station could be compared.
	MaxWideningRatio       *float64     `json:"maxWideningRatio"`
	MaxWideningStation     *int         `json:"maxWideningStation"`
	MaxWideningUncertainty *Uncertainty `json:"maxWideningUncertainty"`
	// TaperMmPer100Mm is how much the diameter falls on 100 mm downstream, from a
	// straight line through all stations.
	TaperMmPer100Mm  float64     `json:"taperMmPer100Mm"`
	TaperUncertainty Uncertainty `json:"taperUncertainty"`
	// Zones has the largest diameter of every zone that shows.
	Zones []ZoneSummary `json:"zones"`
}

// ZoneSummary is the largest diameter of a zone.
type ZoneSummary struct {
	Zone        Zone        `json:"zone"`
	MaxMm       float64     `json:"maxMm"`
	Uncertainty Uncertainty `json:"uncertainty"`
	MaxStation  int         `json:"maxStation"`
}

// Calcium sums up the calcium in the wall.
type Calcium struct {
	// ThresholdHu is from which value on a voxel counts.
	ThresholdHu       float64     `json:"thresholdHu"`
	VolumeMm3         float64     `json:"volumeMm3"`
	VolumeUncertainty Uncertainty `json:"volumeUncertainty"`
	// Score is an Agatston-style score, nil with the reason in NoScoreReason.
	Score            *float64     `json:"score"`
	ScoreUncertainty *Uncertainty `json:"scoreUncertainty"`
	NoScoreReason    string       `json:"noScoreReason,omitempty"`
}

// Review marks a part of the vessel for a person to look at.
type Review struct {
	// Kind is one of the Kind constants.
	Kind string `json:"kind"`
	// Station has the value that stands out most, FromStation and ToStation are
	// the ends of the part, -1 for an iliac artery.
	Station     int     `json:"station"`
	FromStation int     `json:"fromStation"`
	ToStation   int     `json:"toStation"`
	LengthMm    float64 `json:"lengthMm"`
	Zone        Zone    `json:"zone"`
	Level       string  `json:"level"`
	// Measurement names what was measured, in Unit.
	Measurement string  `json:"measurement"`
	Value       float64 `json:"value"`
	Unit        string  `json:"unit"`
	// Comparison is the value it was compared with, nil when there is only the
	// threshold.
	Comparison  *float64    `json:"comparison"`
	Threshold   float64     `json:"threshold"`
	Uncertainty Uncertainty `json:"uncertainty"`
	// BeyondMeasurementError: the value reaches the threshold also at the lower end
	// of its uncertainty.
	BeyondMeasurementError bool   `json:"beyondMeasurementError"`
	Reason                 string `json:"reason"`
	Centre                 Place  `json:"centre"`
	Box                    Box    `json:"box"`
}
