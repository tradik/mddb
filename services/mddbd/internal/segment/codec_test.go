package segment

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestSliceRoundTrip(t *testing.T) {
	checker := func(v Voxel) bool { return (v.Row+v.Column)%2 == 0 }
	for _, dims := range []Dims{{1, 1, 1}, {1, 7, 64}, {1, 5, 65}, {1, 40, 700}, {1, 2, MaxDimension}} {
		for name, inside := range map[string]shape{
			"empty":   func(Voxel) bool { return false },
			"full":    func(Voxel) bool { return true },
			"checker": checker,
			"noise":   noise(dims, 5, 0.3),
			"ball":    ball(Voxel{0, dims.Rows / 2, dims.Columns / 2}, 9),
		} {
			m := maskOf(dims, inside)
			data := m.EncodeSlice(0)
			if (data == nil) != (m.Count() == 0) {
				t.Errorf("%v %s: %d bytes for %d voxels", dims, name, len(data), m.Count())
			}
			back := maskOf(dims, checker) // old content is replaced
			if err := back.DecodeSliceInto(data, 0); err != nil {
				t.Fatalf("%v %s: %v", dims, name, err)
			}
			sameMask(t, back, m)
		}
	}
}

// encoded packs raw runs with the header of a rows×columns slice.
func encoded(rows, columns uint32, size uint64, raw ...byte) []byte {
	out := append([]byte(sliceMagic), sliceVersion, 0, 0, 0)
	out = binary.LittleEndian.AppendUint32(out, rows)
	out = binary.LittleEndian.AppendUint32(out, columns)
	out = binary.LittleEndian.AppendUint64(out, size)
	return sharedEncoder().EncodeAll(raw, out)
}

func hostileSlices() map[string][]byte {
	good := encoded(2, 10, 4, 1, 2, 3, 0) // row 0: one run from 2 to 5
	changed := func(at int) []byte {
		data := bytes.Clone(good)
		data[at] ^= 0x40
		return data
	}
	return map[string][]byte{
		"short":            good[:sliceHeaderBytes-1],
		"no frame":         good[:sliceHeaderBytes],
		"cut frame":        good[:len(good)-1],
		"magic":            changed(0),
		"version":          changed(4),
		"reserved":         changed(6),
		"frame":            changed(sliceHeaderBytes + 6),
		"checksum":         changed(len(good) - 1),
		"other rows":       encoded(3, 10, 4, 1, 2, 3, 0),
		"other columns":    encoded(2, 11, 4, 1, 2, 3, 0),
		"huge size":        encoded(2, 10, 1<<62, 1, 2, 3, 0),
		"size too small":   encoded(2, 10, 3, 1, 2, 3, 0),
		"size too large":   encoded(2, 10, 5, 1, 2, 3, 0),
		"bomb":             encoded(2, 10, 20, make([]byte, 1<<20)...),
		"no run":           encoded(2, 10, 2, 0, 0),
		"empty run":        encoded(2, 10, 4, 1, 2, 0, 0),
		"touching runs":    encoded(2, 10, 6, 2, 0, 1, 0, 1, 0),
		"run beyond row":   encoded(2, 10, 4, 1, 8, 3, 0),
		"gap beyond row":   encoded(2, 10, 4, 1, 11, 1, 0),
		"too many runs":    encoded(2, 10, 4, 11, 2, 3, 0),
		"missing row":      encoded(2, 10, 3, 1, 2, 3),
		"trailing byte":    encoded(2, 10, 5, 1, 2, 3, 0, 0),
		"unfinished value": encoded(2, 10, 4, 1, 2, 3, 0x80),
	}
}

func TestDecodeRefusesHostileData(t *testing.T) {
	for name, data := range hostileSlices() {
		m := maskOf(Dims{1, 2, 10}, func(v Voxel) bool { return v.Column == 4 })
		if err := m.DecodeSliceInto(data, 0); err == nil {
			t.Errorf("%s: accepted", name)
		} else {
			wantError(t, err, ErrCorruptMask)
		}
		if m.Count() != 2 {
			t.Errorf("%s: the mask changed", name)
		}
	}
	for _, index := range []int{-1, 1} {
		m := newMask(Dims{1, 2, 10})
		wantError(t, m.DecodeSliceInto(nil, index), ErrOptions)
	}
}

func TestMustPanicsOnError(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("no panic")
		}
	}()
	must(0, ErrOptions)
}

func FuzzDecodeSlice(f *testing.F) {
	dims := Dims{1, 2, 10}
	f.Add(maskOf(dims, func(v Voxel) bool { return v.Column%3 == 1 }).EncodeSlice(0))
	f.Add([]byte(nil))
	for _, data := range hostileSlices() {
		f.Add(data)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		check := func(data []byte) {
			m := newMask(dims)
			if m.DecodeSliceInto(data, 0) != nil {
				return
			}
			again := newMask(dims)
			if err := again.DecodeSliceInto(m.EncodeSlice(0), 0); err != nil {
				t.Fatal(err)
			}
			sameMask(t, again, m)
		}
		check(data)
		// The same bytes as runs get past the checksum of the frame.
		check(encoded(2, 10, uint64(len(data)), data...))
	})
}
