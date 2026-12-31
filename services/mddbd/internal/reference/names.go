package reference

// The measurements, named as in the answers of this module.
const (
	VolumeMl           = "volumeMl"
	MeanHu             = "meanHu"
	LiverMinusSpleenHu = "liverMinusSpleenHu"
	TrabecularHu       = "trabecularHu"
	EquivalentMm       = "equivalentMm"
	VisceralFatCm2     = "visceralFatCm2"
	SubcutaneousFatCm2 = "subcutaneousFatCm2"
	MuscleCm2          = "muscleCm2"
	MuscleHu           = "muscleHu"
	AnteriorMm         = "anteriorMm"
	MiddleMm           = "middleMm"
	PosteriorMm        = "posteriorMm"
)

// The places a measurement is taken of. Vertebrae and discs have their labels:
// "L1", "L1/L2".
const (
	Liver  = "liver"
	Spleen = "spleen"
	// Kidney is one kidney of either side.
	Kidney = "kidney"

	// The cross-sections of the aorta. The caller picks the station at the place;
	// the largest diameter of a zone belongs to none of them.

	// AortaDescending is the descending aorta at the height of the right
	// pulmonary artery.
	AortaDescending = "descendingAortaAtPulmonaryArtery"
	// AortaAboveCeliac is 5 mm above the origin of the coeliac trunk.
	AortaAboveCeliac = "aortaAboveCeliacTrunk"
	// AortaBelowRenal is 5 mm below the lower renal artery.
	AortaBelowRenal = "aortaBelowRenalArteries"
	// AortaAboveBifurcation5cm is 50 mm above the bifurcation.
	AortaAboveBifurcation5cm = "aorta5cmAboveBifurcation"
	// AortaAtBifurcation is just above the bifurcation.
	AortaAtBifurcation = "aortaAboveBifurcation"

	// LevelL3 is the cross-section at the middle of the 3rd lumbar vertebra.
	LevelL3 = "L3"
)
