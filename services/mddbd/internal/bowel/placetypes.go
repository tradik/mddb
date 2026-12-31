package bowel

// Coverage says how much of the bowel was followed.
type Coverage struct {
	TracedMl float64 `json:"tracedMl"`
	// BowelLikeMl is all lumen found and all soft tissue in the abdomen that may be
	// bowel. It also holds organs without a mask, vessels, the bladder and others.
	BowelLikeMl float64 `json:"bowelLikeMl"`
	// TracedShare is the part that was followed. The true share of the bowel lies
	// between it and the upper end of its interval.
	TracedShare Value  `json:"tracedShare"`
	Statement   string `json:"statement"`
}

// Mark is what a place is compared with.
type Mark struct {
	// Measurement is the key in PlaceToReview.Measurements that is compared.
	Measurement string  `json:"measurement"`
	Value       float64 `json:"value"`
	Unit        string  `json:"unit"`
	// Basis says where the value comes from.
	Basis string `json:"basis"`
}

// Check is one condition the confidence is made of.
type Check struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
}

// PlaceToReview is a suggestion for a clinician to look at.
type PlaceToReview struct {
	Kind string `json:"kind"`
	// Segment is the ID of the segment, 0 for none.
	Segment  int    `json:"segment"`
	Class    string `json:"class,omitempty"`
	Quadrant string `json:"quadrant"`
	// Location is given for gas outside bowel.
	Location string `json:"location,omitempty"`
	Centre   Place  `json:"centre"`
	Box      Box    `json:"box"`
	// Measurements are listed by name; see the constants named Measure.
	Measurements map[string]Value `json:"measurements"`
	ComparedWith Mark             `json:"comparedWith"`
	// Reasons says in words why the place is listed.
	Reasons []string `json:"reasons"`
	// Confidence, 0 to 1, is the share of the checks that were passed. It says how
	// clearly the pictures show the place and is no probability.
	Confidence float64 `json:"confidence"`
	Checks     []Check `json:"checks"`
}
