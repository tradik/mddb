package bowel

import (
	"mddb/internal/segment"
	"mddb/internal/spine"
	"mddb/internal/wall"
)

// Input is a series with what is already known about it. Only Series is needed.
type Input struct {
	Series Series
	// PatientPosition is the DICOM attribute of that name, such as "HFS" or "FFP".
	// It gives the direction of gravity.
	PatientPosition string
	// Masks of organs, which are then not searched for bowel. All are masks of this
	// series.
	Liver, Spleen, LeftKidney, RightKidney *segment.Mask
	// Spine and Wall are results of those packages for the same series. They give
	// heights with names, the umbilicus and the layer around the abdomen.
	Spine *spine.Spine
	Wall  *wall.Wall
}

func (in *Input) organs() []*segment.Mask {
	return []*segment.Mask{in.Liver, in.Spleen, in.LeftKidney, in.RightKidney}
}
