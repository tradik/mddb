package segment

import (
	"reflect"
	"testing"
)

func TestMaskAccess(t *testing.T) {
	dims := Dims{Slices: 4, Rows: 5, Columns: 130}
	m := maskOf(dims, union(
		block(Box{Range{1, 2}, Range{2, 3}, Range{60, 129}}),
		block(Box{Range{1, 2}, Range{2, 3}, Range{3, 5}}),
		block(Box{Range{3, 4}, Range{4, 5}, Range{129, 130}}),
	))
	if m.Dims() != dims || m.Count() != 72 {
		t.Errorf("dims %v, count %d", m.Dims(), m.Count())
	}
	if got, want := m.Slice(1), []Run{{2, 3, 5}, {2, 60, 129}}; !reflect.DeepEqual(got, want) {
		t.Errorf("runs %v, want %v", got, want)
	}
	box, ok := m.Bounds()
	if want := (Box{Range{1, 4}, Range{2, 5}, Range{3, 130}}); !ok || box != want {
		t.Errorf("bounds %v, want %v", box, want)
	}
	for _, v := range []Voxel{{-1, 0, 0}, {4, 0, 0}, {1, 5, 0}, {1, 2, 130}, {1, 2, -1}, {0, 2, 3}, {1, 2, 5}} {
		if m.At(v.Slice, v.Row, v.Column) {
			t.Errorf("%v is in the mask", v)
		}
	}
	for _, index := range []int{-1, 0, 4} {
		if m.Slice(index) != nil || m.Outline(index) != nil || m.EncodeSlice(index) != nil {
			t.Errorf("slice %d is not empty", index)
		}
	}
}

func TestEmptyMask(t *testing.T) {
	m, err := NewMask(Dims{2, 2, 2})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Bounds(); ok || m.Count() != 0 {
		t.Error("a new mask is not empty")
	}
	_, err = NewMask(Dims{2, 0, 2})
	wantError(t, err, ErrOptions)
}

func TestOutline(t *testing.T) {
	dims := Dims{Slices: 1, Rows: 6, Columns: 70}
	m := maskOf(dims, block(Box{Range{0, 1}, Range{1, 5}, Range{62, 67}}))
	want := []Run{{1, 62, 67}, {2, 62, 63}, {2, 66, 67}, {3, 62, 63}, {3, 66, 67}, {4, 62, 67}}
	if got := m.Outline(0); !reflect.DeepEqual(got, want) {
		t.Errorf("outline %v, want %v", got, want)
	}
	full := maskOf(Dims{1, 3, 3}, func(Voxel) bool { return true })
	want = []Run{{0, 0, 3}, {1, 0, 1}, {1, 2, 3}, {2, 0, 3}}
	if got := full.Outline(0); !reflect.DeepEqual(got, want) {
		t.Errorf("outline at the image edge %v, want %v", got, want)
	}
}
