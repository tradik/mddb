package segmenter

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"io"

	json "mddb/internal/jsonx"
	"mddb/internal/segment"
)

// A result has the form of a request: a line of JSON, then numbers, all of it
// packed with gzip. The numbers are the labels, one byte for each voxel in the
// order of the volume, then the vectors of the structures and those of the
// patches (vectors.go). How many bytes follow the line is known from it, so
// unpacking stops there whatever the service packed.

// Structure is a label of a result.
type Structure struct {
	Label uint8  `json:"label"`
	Name  string `json:"name"`
	// Confidence is 0 to 1, nil when the service does not say.
	Confidence *float64 `json:"confidence,omitempty"`

	// Voxels is how many voxels have the label.
	Voxels int64 `json:"-"`
	// Vector describes the structure as a whole, nil for none.
	Vector []float32 `json:"-"`
}

type resultHeader struct {
	ContractVersion int         `json:"contractVersion"`
	JobID           string      `json:"jobId"`
	Model           Model       `json:"model"`
	Grid            Grid        `json:"grid"`
	Structures      []Structure `json:"structures"`
	Embeddings      *embeddings `json:"embeddings,omitempty"`
}

// Result is a checked result. The labels stay packed until they are split.
type Result struct {
	Model      Model
	Structures []Structure
	// Dimension is the length of the vectors, 0 for none.
	Dimension int
	// Patches are nil when there are none.
	Patches *Patches

	packed []byte
	grid   Grid
}

// open unpacks a result up to the end of its first line.
func open(packed []byte) (*bufio.Reader, []byte, error) {
	unpacked, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return nil, nil, errPacked
	}
	r := bufio.NewReaderSize(unpacked, maxHeaderBytes)
	line, err := r.ReadSlice('\n')
	if errors.Is(err, bufio.ErrBufferFull) {
		return nil, nil, invalid("its first line is longer than %d bytes", maxHeaderBytes)
	}
	if err != nil {
		return nil, nil, errPacked
	}
	return r, line, nil
}

var (
	errPacked = invalid("it cannot be unpacked")
	errShort  = invalid("it ends too early")
)

// readResult checks a result against the job it is for.
func readResult(packed []byte, jobID string, grid *Grid) (*Result, error) {
	r, line, err := open(packed)
	if err != nil {
		return nil, err
	}
	var h resultHeader
	if json.Unmarshal(line, &h) != nil {
		return nil, invalid("its first line is no JSON of the expected form")
	}
	if err := h.check(jobID, grid); err != nil {
		return nil, err
	}
	res := &Result{Model: h.Model, Structures: h.Structures, packed: packed, grid: *grid}
	if err := res.count(r); err != nil {
		return nil, err
	}
	if err := res.readVectors(r, h.Embeddings); err != nil {
		return nil, err
	}
	if _, err := r.ReadByte(); !errors.Is(err, io.EOF) {
		return nil, invalid("it holds more than its first line says")
	}
	return res, nil
}

func (h *resultHeader) check(jobID string, grid *Grid) error {
	switch {
	case h.ContractVersion != ContractVersion:
		return errVersion
	case h.JobID != jobID:
		return invalid("it belongs to another job")
	case !h.Model.valid():
		return errModel
	case !h.Grid.same(grid):
		return invalid("its grid is not that of the series")
	}
	seen := map[uint8]bool{0: true} // the background
	for _, s := range h.Structures {
		switch {
		case seen[s.Label]:
			return invalid("the labels must be different numbers from 1 to 255")
		case !validName(s.Name):
			return errName
		case s.Confidence != nil && !(*s.Confidence >= 0 && *s.Confidence <= 1):
			return invalid("a confidence must be 0 to 1")
		}
		seen[s.Label] = true
	}
	return h.Embeddings.check(seen)
}

// count reads all labels once: how many voxels each has, and that none is
// without a name.
func (r *Result) count(labels io.Reader) error {
	var voxels [256]int64
	buffer := make([]byte, 64<<10)
	for left := r.grid.voxels(); left > 0; {
		n, err := io.ReadFull(labels, buffer[:min(left, int64(len(buffer)))])
		if err != nil {
			return cutOff(err)
		}
		for _, label := range buffer[:n] {
			voxels[label]++
		}
		left -= int64(n)
	}
	for i := range r.Structures {
		s := &r.Structures[i]
		s.Voxels, voxels[s.Label] = voxels[s.Label], 0
	}
	for _, n := range voxels[1:] {
		if n > 0 {
			return invalid("some voxels have a label that is not in the table")
		}
	}
	return nil
}

func cutOff(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return errShort
	}
	return errPacked
}

// Split makes the masks of some labels. It unpacks the labels again, so that
// not all masks need to be in memory at once.
func (r *Result) Split(labels []uint8) (map[uint8]*segment.Mask, error) {
	source, _, _ := open(r.packed) // readResult opened it before
	return segment.FromLabels(r.grid.dims(), io.LimitReader(source, r.grid.voxels()), labels)
}
