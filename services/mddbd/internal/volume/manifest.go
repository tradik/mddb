package volume

import (
	"encoding/json"
	"fmt"
)

const (
	// ManifestVersion is the format written by this version. It rises only
	// for a change older readers must not misread; an added field does not
	// need it, because readers ignore fields they do not know.
	ManifestVersion = 1
	// MaxSlices is the largest number of slices in one series.
	MaxSlices = 4000
	// MaxManifestBytes is the largest encoded manifest DecodeManifest reads.
	// A full one of MaxSlices slices takes about half of it.
	MaxManifestBytes = 4 << 20
)

// Vector is a point or a direction in scanner coordinates, in millimetres.
type Vector [3]float64

// Manifest describes the stored pixels of one series. Fill in the fields, add
// the slices in any order, then call Finalize and Validate.
type Manifest struct {
	FormatVersion int `json:"formatVersion"`
	// SeriesDocId is the ID of the series document the pixels belong to, so
	// that a manifest under the key of another series is noticed.
	SeriesDocId string `json:"seriesDocId"`
	// SubjectId says whose images these are: the pseudonym or the ID the import
	// was given. Slices of another subject are not merged with them.
	SubjectId string `json:"subjectId"`
	Modality  string `json:"modality"`
	Rows      int    `json:"rows"`
	Cols      int    `json:"cols"`
	// BandRows is the number of rows per band the chunks were written with.
	// Readers use it instead of Plan, whose limit may change later.
	BandRows   int `json:"bandRows"`
	BitsStored int `json:"bitsStored"`
	// Signed tells whether the stored 16-bit patterns are two's complement.
	Signed                    bool   `json:"signed"`
	PhotometricInterpretation string `json:"photometricInterpretation"`
	// PaddingValue is the stored value that marks pixels outside the image,
	// before the rescale and with its sign; nil when none is known. A value no
	// pixel can have marks nothing.
	PaddingValue *int `json:"paddingValue,omitempty"`
	// PixelSpacing is nil when the source gives none.
	PixelSpacing *PixelSpacing `json:"pixelSpacing,omitempty"`
	// SliceSpacing is the median distance between neighbouring slices in
	// millimetres, measured by Finalize; 0 when it is not known.
	SliceSpacing float64 `json:"sliceSpacing"`
	// Geometry is nil for a projection image, which has no place in space.
	Geometry            *Geometry `json:"geometry,omitempty"`
	FrameOfReferenceUid string    `json:"frameOfReferenceUid,omitempty"`
	// GeometryIssues holds short machine-readable codes, sorted.
	GeometryIssues []string `json:"geometryIssues,omitempty"`
	// Recognizable is whether a person could be recognized from the images,
	// a face from a surface for one: StatedYes, StatedNo, or empty when that is
	// not known.
	Recognizable string `json:"recognizable,omitempty"`
	// RecognizableDeclared: an imported file itself says yes. Without it a yes
	// was concluded from the part of the body.
	RecognizableDeclared bool `json:"recognizableDeclared,omitempty"`
	// Slices is ordered by position, then by hash.
	Slices     []Slice     `json:"slices"`
	Totals     Totals      `json:"totals"`
	Statistics *Statistics `json:"statistics,omitempty"`
	Window     *Window     `json:"window,omitempty"`
}

// PixelSpacing is the distance between pixel centres in millimetres: Row
// between rows (vertical), Col between columns (horizontal).
type PixelSpacing struct {
	Row float64 `json:"row"`
	Col float64 `json:"col"`
	// Anatomical is false when the spacing is measured at the detector, where
	// the projection magnifies the object by an unknown factor.
	Anatomical bool `json:"anatomical"`
}

// Geometry places the slices in space.
type Geometry struct {
	// Origin is the position of the first slice, set by Finalize.
	Origin Vector `json:"origin"`
	// RowDirection points along a row (towards higher columns), ColDirection
	// along a column (towards higher rows). SliceNormal is their cross product.
	RowDirection Vector `json:"rowDirection"`
	ColDirection Vector `json:"colDirection"`
	SliceNormal  Vector `json:"sliceNormal"`
}

// Slice describes one stored slice.
type Slice struct {
	SopHash string `json:"sopHash"`
	// Position is the distance along the slice normal, computed by Finalize
	// from ImagePosition. Without a geometry it is any number the caller wants
	// the slices ordered by, such as the instance number.
	Position float64 `json:"position"`
	// ImagePosition is the centre of the first pixel.
	ImagePosition Vector `json:"imagePosition"`
	// A stored value v means RescaleSlope*v + RescaleIntercept.
	RescaleSlope     float64 `json:"rescaleSlope"`
	RescaleIntercept float64 `json:"rescaleIntercept"`
	// Hounsfield: the source defines the rescaled values as Hounsfield units.
	Hounsfield bool `json:"hounsfield,omitempty"`
	// BurnedIn is what the source says about identifying text in the picture:
	// StatedYes, StatedNo, or empty when it says nothing.
	BurnedIn string `json:"burnedIn,omitempty"`
	Bands    int    `json:"bands"`
	RawBytes int64  `json:"rawBytes"`
	// StoredBytes is the size of the encoded bands before encryption.
	StoredBytes int64 `json:"storedBytes"`
	// Digest is the SliceDigest of the stored values.
	Digest string `json:"digest"`
}

// The values of Slice.BurnedIn and Manifest.Recognizable that say something.
const (
	StatedYes = "yes"
	StatedNo  = "no"
)

func isStatement(text string) bool { return text == "" || text == StatedYes || text == StatedNo }

// Totals sums up the slices. Finalize computes it.
type Totals struct {
	Slices      int   `json:"slices"`
	RawBytes    int64 `json:"rawBytes"`
	StoredBytes int64 `json:"storedBytes"`
}

// Statistics describes the rescaled values of the whole series.
type Statistics struct {
	Min       float64    `json:"min"`
	Max       float64    `json:"max"`
	Mean      float64    `json:"mean"`
	StdDev    float64    `json:"stdDev"`
	Histogram *Histogram `json:"histogram,omitempty"`
}

// Histogram counts values in equal bins from Low up to High.
type Histogram struct {
	Low      float64 `json:"low"`
	High     float64 `json:"high"`
	BinWidth float64 `json:"binWidth"`
	Counts   []int64 `json:"counts"`
}

// Window is the display range to start with, in rescaled values.
type Window struct {
	Center float64 `json:"center"`
	Width  float64 `json:"width"`
}

// DecodeManifest reads an encoded manifest and validates it. Unknown fields
// are ignored. Encode with json.Marshal.
func DecodeManifest(data []byte) (Manifest, error) {
	if len(data) > MaxManifestBytes {
		return Manifest{}, fmt.Errorf("%w: %d bytes is over the limit of %d",
			ErrInvalidManifest, len(data), MaxManifestBytes)
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("%w: %w", ErrInvalidManifest, err)
	}
	if err := m.Validate(); err != nil {
		return Manifest{}, err
	}
	return m, nil
}
