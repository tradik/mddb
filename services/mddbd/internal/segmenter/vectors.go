package segmenter

import (
	"encoding/binary"
	"io"
	"math"
)

// embeddings says in the first line which vectors follow the labels.
type embeddings struct {
	Dimension int `json:"dimension"`
	// Structures are the labels with a vector of their own, in the order the
	// vectors follow.
	Structures []uint8       `json:"structures,omitempty"`
	Patches    *patchesTable `json:"patches,omitempty"`
}

// patchesTable describes places on a regular grid along the axes of the patient.
type patchesTable struct {
	// OriginMm is the centre of the place 0,0,0; StepMm the distance to the next
	// one along each axis; SizeMm the side of the cube a vector describes.
	OriginMm [3]float64 `json:"originMm"`
	StepMm   float64    `json:"stepMm"`
	SizeMm   float64    `json:"sizeMm"`
	// Dimensions is the size of the grid along x, y and z, Count how many of
	// its places have a vector.
	Dimensions [3]int `json:"dimensions"`
	Count      int    `json:"count"`
}

// Patches are vectors of places.
type Patches struct {
	OriginMm       [3]float64
	StepMm, SizeMm float64
	Dimensions     [3]int
	List           []Patch
}

// Patch is one place, At along x, y and z of the grid.
type Patch struct {
	At     [3]int
	Vector []float32
}

func (e *embeddings) check(labels map[uint8]bool) error {
	if e == nil {
		return nil
	}
	if e.Dimension < 1 || e.Dimension > MaxDimension {
		return errDimension
	}
	seen := map[uint8]bool{0: true}
	for _, label := range e.Structures {
		if seen[label] || !labels[label] {
			return invalid("a vector belongs to no label of the table, or two to one")
		}
		seen[label] = true
	}
	vectors := len(e.Structures)
	if p := e.Patches; p != nil {
		if err := p.check(); err != nil {
			return err
		}
		vectors += p.Count
	}
	if int64(vectors)*int64(e.Dimension)*4 > MaxVectorBytes {
		return invalid("its vectors take more than %d MiB", MaxVectorBytes>>20)
	}
	return nil
}

func (p *patchesTable) check() error {
	places := 1
	for _, n := range p.Dimensions {
		if n < 1 || n > maxPlaces {
			return invalid("the grid of the patches must have 1 to %d places along each axis", maxPlaces)
		}
		places *= n
	}
	switch {
	case p.Count < 1 || p.Count > MaxPatches || p.Count > places:
		return invalid("it must have 1 to %d patches, and no more than places", MaxPatches)
	case !(p.StepMm >= 1 && p.StepMm <= maxPatchMm && p.SizeMm >= 1 && p.SizeMm <= maxPatchMm):
		return invalid("the step and the size of the patches must be 1 to %d mm", maxPatchMm)
	}
	return nil
}

func (r *Result) readVectors(source io.Reader, e *embeddings) error {
	if e == nil {
		return nil
	}
	r.Dimension = e.Dimension
	byLabel := map[uint8][]float32{}
	for _, label := range e.Structures {
		v, err := readVector(source, e.Dimension)
		if err != nil {
			return err
		}
		byLabel[label] = v
	}
	for i := range r.Structures {
		r.Structures[i].Vector = byLabel[r.Structures[i].Label]
	}
	if e.Patches == nil {
		return nil
	}
	t := e.Patches
	r.Patches = &Patches{OriginMm: t.OriginMm, StepMm: t.StepMm, SizeMm: t.SizeMm, Dimensions: t.Dimensions}
	seen := map[[3]uint16]bool{}
	for range t.Count {
		var at [3]uint16
		if err := binary.Read(source, binary.LittleEndian, &at); err != nil {
			return cutOff(err)
		}
		p := Patch{At: [3]int{int(at[0]), int(at[1]), int(at[2])}}
		if seen[at] || p.At[0] >= t.Dimensions[0] || p.At[1] >= t.Dimensions[1] || p.At[2] >= t.Dimensions[2] {
			return invalid("a patch lies outside its grid, or two in one place")
		}
		seen[at] = true
		var err error
		if p.Vector, err = readVector(source, e.Dimension); err != nil {
			return err
		}
		r.Patches.List = append(r.Patches.List, p)
	}
	return nil
}

func readVector(source io.Reader, dimension int) ([]float32, error) {
	data := make([]byte, 4*dimension)
	if _, err := io.ReadFull(source, data); err != nil {
		return nil, cutOff(err)
	}
	v := make([]float32, dimension)
	for i := range v {
		v[i] = math.Float32frombits(binary.LittleEndian.Uint32(data[4*i:]))
		if f := float64(v[i]); math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, invalid("a number is not finite")
		}
	}
	return v, nil
}
