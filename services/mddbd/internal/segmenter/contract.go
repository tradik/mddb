// Package segmenter talks to a segmentation model that the operator runs as a
// service of its own: it sends one series as a volume and gets back which voxel
// belongs to which structure, and optionally vectors.
//
// It knows nothing about where the volume comes from. Whether pixels may leave
// the server is decided before it is called, and what is sent is only what
// Volume holds: values and geometry. docs/DICOM-API.md describes the service
// for those who write one.
package segmenter

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"mddb/internal/segment"
)

// ContractVersion is the version of the messages. A service answers with the
// one it speaks; another one is refused.
const ContractVersion = 1

// What an answer may hold at most.
const (
	// MaxResultBytes bounds a packed result, and so the memory it is kept in.
	MaxResultBytes = 128 << 20
	// MaxVectorBytes bounds the vectors of a result, MaxDimension the length of
	// one and MaxPatches how many places have one.
	MaxVectorBytes = 64 << 20
	MaxDimension   = 2048
	MaxPatches     = 1 << 16

	maxHeaderBytes = 1 << 20
	maxNameBytes   = 128
	maxNamed       = 1024 // structures in the description of a service
	maxPlaces      = 1024 // of a grid of patches, along one axis
	maxPatchMm     = 200
	// sameMm is how far two numbers of one grid may differ, for a service that
	// calculates with fewer digits.
	sameMm = 1e-3
)

// Outside is the value sent for pixels that are no part of the picture: air.
const Outside = -1024

// Grid is the place of the voxels in the patient, in mm along the axes of DICOM:
// x to the left, y to the back, z to the head.
type Grid struct {
	Slices  int `json:"slices"`
	Rows    int `json:"rows"`
	Columns int `json:"columns"`
	// OriginMm is the centre of the first voxel. The steps lead to the next
	// column, row and slice; their lengths are the size of a voxel.
	OriginMm     [3]float64 `json:"originMm"`
	ColumnStepMm [3]float64 `json:"columnStepMm"`
	RowStepMm    [3]float64 `json:"rowStepMm"`
	SliceStepMm  [3]float64 `json:"sliceStepMm"`
}

func (g *Grid) dims() segment.Dims {
	return segment.Dims{Slices: g.Slices, Rows: g.Rows, Columns: g.Columns}
}

func (g *Grid) voxels() int64 { return int64(g.Slices) * int64(g.Rows) * int64(g.Columns) }

// same reports whether both are one grid.
func (g *Grid) same(o *Grid) bool {
	near := g.dims() == o.dims()
	for _, pair := range [][2][3]float64{
		{g.OriginMm, o.OriginMm}, {g.ColumnStepMm, o.ColumnStepMm}, {g.RowStepMm, o.RowStepMm}, {g.SliceStepMm, o.SliceStepMm},
	} {
		for a := range 3 {
			near = near && math.Abs(pair[0][a]-pair[1][a]) <= sameMm // false for NaN
		}
	}
	return near
}

// Model names what made a result.
type Model struct {
	ID      string `json:"id"`
	Version string `json:"version"`
}

func (m Model) valid() bool { return validName(m.ID) && validName(m.Version) }

// Space names the vectors of a model with some length. Vectors are only
// compared within one: another version may use the numbers differently.
func (m Model) Space(dimension int) string {
	return fmt.Sprintf("%s\n%s\n%d", m.ID, m.Version, dimension)
}

// Info is what a service says about itself.
type Info struct {
	ContractVersion int   `json:"contractVersion"`
	Model           Model `json:"model"`
	// Ready: it takes jobs now.
	Ready      bool     `json:"ready"`
	Structures []string `json:"structures"`
	// EmbeddingDimension is the length of the vectors, 0 for a service without.
	EmbeddingDimension int `json:"embeddingDimension"`
}

// The states of a job at the service.
const (
	StateQueued  = "queued"
	StateRunning = "running"
	StateDone    = "done"
	StateFailed  = "failed"
)

// Progress is how far a job is.
type Progress struct {
	State string `json:"state"`
	// Fraction is 0 to 1, nil when the service does not say.
	Fraction *float64 `json:"progress,omitempty"`
}

var (
	// ErrNotConfigured: the URL is missing or not one the server may call.
	ErrNotConfigured = errors.New("the segmenter needs a usable URL")
	// ErrBusy: the service takes no job now.
	ErrBusy = errors.New("the segmenter takes no job now")
	// ErrFailed: the service gave the job up.
	ErrFailed = errors.New("the segmenter could not finish the job")
	// ErrLost: the service does not know the job any more.
	ErrLost = errors.New("the segmenter lost the job")
)

// InvalidError is an answer that breaks the contract. Its text is made here and
// quotes nothing of the answer.
type InvalidError struct{ Reason string }

func (e *InvalidError) Error() string { return "the answer of the segmenter is not valid: " + e.Reason }

func invalid(format string, args ...any) error { return &InvalidError{fmt.Sprintf(format, args...)} }

// validName accepts one line of printable text of bounded length.
func validName(name string) bool {
	return name != "" && len(name) <= maxNameBytes && utf8.ValidString(name) && strings.TrimSpace(name) == name &&
		!strings.ContainsFunc(name, func(r rune) bool { return !unicode.IsPrint(r) })
}

func (i *Info) check() error {
	switch {
	case i.ContractVersion != ContractVersion:
		return errVersion
	case !i.Model.valid():
		return errModel
	case len(i.Structures) > maxNamed:
		return invalid("it names more than %d structures", maxNamed)
	case i.EmbeddingDimension < 0 || i.EmbeddingDimension > MaxDimension:
		return errDimension
	}
	for _, name := range i.Structures {
		if !validName(name) {
			return errName
		}
	}
	return nil
}

var (
	errVersion   = invalid("it speaks another version of the contract than %d", ContractVersion)
	errModel     = invalid("it does not name its model and version")
	errDimension = invalid("the length of a vector must be at most %d", MaxDimension)
	errName      = invalid("a name must be one line of at most %d bytes", maxNameBytes)
)
