package novelty

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
)

// ErrEncoding: the bytes are not a set of this version.
var ErrEncoding = errors.New("novelty: not a set of vectors of this version")

// header is what precedes the cubes of an encoded set.
type header struct {
	Magic   [4]byte
	Version uint16
	Dims    uint16
	Origin  [3]float64
	Count   [3]uint16
	_       uint16
	Patches uint32
}

var magic = [4]byte{'M', 'N', 'V', 'S'}

// patchBytes is the size of an encoded cube.
const patchBytes = 3*2 + 4*Dims

// Encode writes a set as bytes, little endian.
func (s *Set) Encode() []byte {
	h := header{Magic: magic, Version: Version, Dims: Dims, Origin: s.Origin, Patches: uint32(len(s.Patches))} // #nosec G115 -- a grid has less than 2^31 places
	for a, n := range s.Count {
		h.Count[a] = uint16(n) // #nosec G115 -- a scan is far shorter than 65535 times 8 mm
	}
	var b bytes.Buffer
	_ = binary.Write(&b, binary.LittleEndian, h) // a buffer takes everything
	s.writePatches(&b)
	return b.Bytes()
}

func (s *Set) writePatches(b *bytes.Buffer) {
	for i := range s.Patches {
		p := &s.Patches[i]
		_ = binary.Write(b, binary.LittleEndian, [3]uint16{uint16(p.At[0]), uint16(p.At[1]), uint16(p.At[2])}) // #nosec G115 -- a scan has far fewer places
		_ = binary.Write(b, binary.LittleEndian, p.Vector)
	}
}

// Decode reads what Encode wrote.
func Decode(data []byte) (*Set, error) {
	var h header
	r := bytes.NewReader(data)
	if binary.Read(r, binary.LittleEndian, &h) != nil || h.Magic != magic || h.Version != Version || h.Dims != Dims ||
		int64(r.Len()) != int64(h.Patches)*patchBytes {
		return nil, ErrEncoding
	}
	s := &Set{Origin: h.Origin, Count: [3]int{int(h.Count[0]), int(h.Count[1]), int(h.Count[2])}, Patches: make([]Patch, h.Patches)}
	if err := s.readPatches(r, Dims); err != nil {
		return nil, err
	}
	return s, nil
}

// readPatches fills the cubes from a reader that has all of them.
func (s *Set) readPatches(r *bytes.Reader, dims int) error {
	for i := range s.Patches {
		var at [3]uint16
		_ = binary.Read(r, binary.LittleEndian, &at) // the length was checked
		for a := range at {
			if s.Patches[i].At[a] = int(at[a]); s.Patches[i].At[a] >= s.Count[a] {
				return ErrEncoding
			}
		}
		var err error
		if s.Patches[i].Vector, err = readVector(r, dims); err != nil {
			return err
		}
	}
	return nil
}

func readVector(r *bytes.Reader, dims int) ([]float32, error) {
	v := make([]float32, dims)
	_ = binary.Read(r, binary.LittleEndian, v) // the length was checked
	for _, x := range v {
		if f := float64(x); math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, ErrEncoding
		}
	}
	return v, nil
}
