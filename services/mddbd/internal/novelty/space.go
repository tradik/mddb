package novelty

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
)

// Space is where the vectors of a model outside the server belong. Its numbers
// mean something only to that version of that model, so they are compared with
// each other and with no others.
type Space struct {
	// Name holds the model, its version and the length of a vector.
	Name string
	// StepMm is the distance between two places, CubeMm the side of the cube a
	// vector describes.
	StepMm, CubeMm float64
	// Whole is the vector of the structure as a whole, nil for none.
	Whole []float32
}

// ErrSpace: vectors of two spaces were to be compared.
var ErrSpace = errors.New("novelty: the vectors belong to different spaces")

// StepMm is the distance between two cubes of the set, CubeMm the side of one.
func (s *Set) StepMm() float64 {
	if s.Space == nil {
		return StepMm
	}
	return s.Space.StepMm
}

// CubeMm is the side of a cube.
func (s *Set) CubeMm() float64 {
	if s.Space == nil {
		return CubeMm
	}
	return s.Space.CubeMm
}

// SameSpace reports whether the vectors of both can be compared.
func (s *Set) SameSpace(o *Set) bool {
	if s.Space == nil || o.Space == nil {
		return s.Space == o.Space
	}
	return s.Space.Name == o.Space.Name
}

// WholeDistance is the distance of the two structures as a whole; ok is false
// when one has no vector or they belong to different spaces.
func (s *Set) WholeDistance(o *Set) (distance float64, ok bool) {
	if s.Space == nil || !s.SameSpace(o) || s.Space.Whole == nil || o.Space.Whole == nil {
		return 0, false
	}
	return Distance(s.Space.Whole, o.Space.Whole, false), true
}

// spaceVersion is that of the bytes EncodeSpace writes.
const spaceVersion = 1

var spaceMagic = [4]byte{'M', 'N', 'V', 'M'}

// spaceHeader precedes the name, the vector of the whole and the cubes.
type spaceHeader struct {
	Magic          [4]byte
	Version        uint16
	NameBytes      uint16
	Dims           uint32
	Patches        uint32
	StepMm, CubeMm float64
	Origin         [3]float64
	Count          [3]uint16
	Whole          uint16 // 1 when there is one
}

// EncodeSpace writes a set of a model as bytes. All its vectors have the length
// dims.
func (s *Set) EncodeSpace(dims int) []byte {
	h := spaceHeader{
		Magic: spaceMagic, Version: spaceVersion, NameBytes: uint16(len(s.Space.Name)), Dims: uint32(dims), Patches: uint32(len(s.Patches)), // #nosec G115 -- checked where they arrive
		StepMm: s.Space.StepMm, CubeMm: s.Space.CubeMm, Origin: s.Origin,
	}
	for a, n := range s.Count {
		h.Count[a] = uint16(n) // #nosec G115 -- as above
	}
	if s.Space.Whole != nil {
		h.Whole = 1
	}
	var b bytes.Buffer
	_ = binary.Write(&b, binary.LittleEndian, h) // a buffer takes everything
	b.WriteString(s.Space.Name)
	_ = binary.Write(&b, binary.LittleEndian, s.Space.Whole)
	s.writePatches(&b)
	return b.Bytes()
}

// DecodeSpace reads what EncodeSpace wrote.
func DecodeSpace(data []byte) (*Set, error) {
	var h spaceHeader
	r := bytes.NewReader(data)
	if binary.Read(r, binary.LittleEndian, &h) != nil || h.Magic != spaceMagic || h.Version != spaceVersion || h.Whole > 1 ||
		!(h.StepMm > 0 && h.CubeMm > 0) || math.IsInf(h.StepMm+h.CubeMm, 0) {
		return nil, ErrEncoding
	}
	vector := 4 * uint64(h.Dims)
	if uint64(r.Len()) != uint64(h.NameBytes)+uint64(h.Whole)*vector+uint64(h.Patches)*(6+vector) { // #nosec G115 -- not negative
		return nil, ErrEncoding
	}
	name := make([]byte, h.NameBytes)
	_, _ = r.Read(name) // the length was checked
	s := &Set{
		Origin: h.Origin, Count: [3]int{int(h.Count[0]), int(h.Count[1]), int(h.Count[2])}, Patches: make([]Patch, h.Patches),
		Space: &Space{Name: string(name), StepMm: h.StepMm, CubeMm: h.CubeMm},
	}
	var err error
	if h.Whole == 1 {
		if s.Space.Whole, err = readVector(r, int(h.Dims)); err != nil {
			return nil, err
		}
	}
	if err := s.readPatches(r, int(h.Dims)); err != nil {
		return nil, err
	}
	return s, nil
}
