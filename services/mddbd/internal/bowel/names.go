package bowel

// The values of Bowel.GravityBasis.
const (
	// GravityByPosition: from the position the patient was scanned in.
	GravityByPosition = "patientPosition"
	// GravityByPictures: the lower side of the pictures is the table.
	GravityByPictures = "pictureOrientation"
	// GravityAssumed: the patient is taken to lie on the back.
	GravityAssumed = "assumedSupine"
)

// The values of Divide.Basis.
const (
	DivideByUmbilicus = "umbilicus"
	DivideByVertebrae = "betweenL3AndL4"
	// DivideByScan: neither is known, so the middle of the scanned abdomen is used.
	DivideByScan = "middleOfScan"
)

// The quadrants.
const (
	QuadrantUpperLeft  = "upperLeft"
	QuadrantUpperRight = "upperRight"
	QuadrantLowerLeft  = "lowerLeft"
	QuadrantLowerRight = "lowerRight"
)

// The values of Segment.Class.
const (
	ClassLarge        = "largeBowelLike"
	ClassSmall        = "smallBowelLike"
	ClassStomach      = "stomachLike"
	ClassRectum       = "rectumLike"
	ClassUndetermined = "undetermined"
)

// classes are all of them, in the order of the results.
var classes = [...]string{ClassSmall, ClassLarge, ClassUndetermined, ClassStomach, ClassRectum}

// The values of PlaceToReview.Location for gas outside bowel.
const (
	LocationWall            = "nonDependentWall"
	LocationDiaphragm       = "underDiaphragm"
	LocationLiver           = "aroundLiver"
	LocationRetroperitoneal = "retroperitoneum"
	LocationBowelWall       = "bowelWall"
	LocationBetween         = "betweenLoops"
)

// The values of PlaceToReview.Kind.
const (
	KindWideCalibre  = "wideCalibre"
	KindCalibre      = "calibreChange"
	KindLevels       = "gasFluidLevels"
	KindOutsideGas   = "gasOutsideBowel"
	KindOutpouchings = "outpouchings"
	KindWall         = "wallThickness"
	KindFat          = "fatDensityRaised"
)

// The keys of PlaceToReview.Measurements.
const (
	MeasureCalibre      = "calibreMm"
	MeasureRatio        = "calibreRatio"
	MeasureWide         = "widerSideMm"
	MeasureNarrow       = "narrowerSideMm"
	MeasureCount        = "count"
	MeasureWidth        = "widestLevelMm"
	MeasureVolume       = "volumeMl"
	MeasureSize         = "largestMm"
	MeasureWall         = "wallThicknessMm"
	MeasureFat          = "fatHu"
	MeasureFatElsewhere = "fatElsewhereHu"
	MeasureFatRise      = "fatRiseHu"
)

// The values of Wall.Reason.
const (
	WallNotDistended = "notDistended"
	WallNoFat        = "noFatOutside"
	// WallStool: gas and wall do not meet, because stool lies between them.
	WallStool   = "stoolBesideTheWall"
	WallTooThin = "thinnerThanTheScanResolves"
)

// The names of the parts of the abdomen beside the quadrants.
const (
	RegionUpper = "upper"
	RegionLower = "lower"
	RegionLeft  = "left"
	RegionRight = "right"
)
