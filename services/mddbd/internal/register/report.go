package register

// The values of Report.Status.
const (
	// StatusIdentity: nothing was moved.
	StatusIdentity = "identity"
	// StatusRegistered: the outlines match.
	StatusRegistered = "registered"
	// StatusUnreliable: they do not match well enough to compare places.
	StatusUnreliable = "unreliable"
)

// Report says how an organ was laid on that of a reference.
type Report struct {
	Status string `json:"status"`
	// MeanMm and P95Mm are what is left between the two surfaces.
	MeanMm float64 `json:"meanMm"`
	P95Mm  float64 `json:"p95Mm"`
	// RotationDegrees and TranslationMm are how far the organ was turned and
	// its centre moved, from its own scan to the reference.
	RotationDegrees float64 `json:"rotationDegrees"`
	TranslationMm   Vec     `json:"translationMm"`
}

// ReportOf describes a fit of moving.
func ReportOf(fit Fit, moving *Shape) Report {
	r := Report{
		Status: StatusUnreliable, MeanMm: rounded(fit.MeanMm, 2), P95Mm: rounded(fit.P95Mm, 2),
		RotationDegrees: rounded(fit.ToReference.Degrees(), 1), TranslationMm: sub(fit.ToReference.Apply(moving.centre), moving.centre),
	}
	if fit.Reliable {
		r.Status = StatusRegistered
	}
	for a := range 3 {
		r.TranslationMm[a] = rounded(r.TranslationMm[a], 1)
	}
	return r
}
