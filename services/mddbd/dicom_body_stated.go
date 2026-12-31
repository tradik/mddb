package main

import (
	"context"
	"time"

	"mddb/internal/bodycomp"
)

// The weight and the height beside the measurements of a body: those that hold for
// the study (dicom_facts_person.go), which a clinician entered or the files state.

// dicomStated are numbers somebody stated and nobody measured in the scan.
type dicomStated struct {
	WeightKg *float64 `json:"weightKg,omitempty"`
	HeightM  *float64 `json:"heightM,omitempty"`
	// Facts say where each comes from, when it was taken, and whether that is too
	// far from the study.
	Facts []dicomUsedFact `json:"facts"`
}

// dicomStatedOf returns nil when neither is known.
func (s *Server) dicomStatedOf(ctx context.Context, collection, seriesKey string) (*dicomStated, error) {
	p, err := s.personOfSeries(ctx, collection, seriesKey)
	if err != nil {
		return nil, err
	}
	out := &dicomStated{WeightKg: p.number(dicomMetaPatientWeight), HeightM: p.number(dicomMetaPatientHeight)}
	for _, f := range p.used() {
		if f.Fact == dicomMetaPatientWeight || f.Fact == dicomMetaPatientHeight {
			out.Facts = append(out.Facts, f)
		}
	}
	if len(out.Facts) == 0 {
		return nil, nil
	}
	return out, nil
}

// on are the numbers as the comparison takes them. An unknown date is taken out by
// the caller.
func (d *dicomStated) on(date string) bodycomp.Stated {
	var out bodycomp.Stated
	out.Date, _ = time.Parse(time.DateOnly, date)
	if d == nil {
		return out
	}
	if out.WeightKg = d.WeightKg; d.HeightM != nil {
		out.HeightCm = new(*d.HeightM * 100)
	}
	return out
}
