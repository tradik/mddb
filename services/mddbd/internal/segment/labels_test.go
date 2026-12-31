package segment

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func TestFromLabels(t *testing.T) {
	dims := Dims{Slices: 5, Rows: 6, Columns: 70}
	kidney := block(Box{Range{1, 3}, Range{2, 4}, Range{60, 68}})
	spleen := block(Box{Range{2, 5}, Range{4, 6}, Range{0, 9}})
	var volume []byte
	each(dims, func(v Voxel) {
		switch {
		case kidney(v):
			volume = append(volume, 2)
		case spleen(v):
			volume = append(volume, 255)
		default:
			volume = append(volume, byte(v.Slice&1)) // #nosec G115 -- 0 or 1; 1 is a label nobody asks for
		}
	})
	masks, err := FromLabels(dims, iotest.HalfReader(bytes.NewReader(volume)), []uint8{2, 255, 7, 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(masks) != 3 {
		t.Fatalf("%d masks", len(masks))
	}
	sameMask(t, masks[2], maskOf(dims, kidney))
	sameMask(t, masks[255], maskOf(dims, spleen))
	sameMask(t, masks[7], newMask(dims))
}

func TestFromLabelsErrors(t *testing.T) {
	dims := Dims{Slices: 2, Rows: 3, Columns: 4}
	for size, text := range map[int]string{
		0:   "expected 24 bytes, got 0",
		12:  "expected 24 bytes, got 12",
		23:  "expected 24 bytes, got 23",
		25:  "expected 24 bytes, got at least 25",
		999: "expected 24 bytes, got at least 25",
	} {
		_, err := FromLabels(dims, bytes.NewReader(make([]byte, size)), []uint8{1})
		if wantError(t, err, ErrLabelSize); !strings.Contains(err.Error(), text) {
			t.Errorf("%d bytes: %v", size, err)
		}
	}
	broken := errors.New("broken")
	for _, size := range []int{5, 24} {
		source := io.MultiReader(bytes.NewReader(make([]byte, size)), iotest.ErrReader(broken))
		_, err := FromLabels(dims, source, []uint8{1})
		wantError(t, err, broken)
	}
	_, err := FromLabels(dims, bytes.NewReader(make([]byte, 24)), nil)
	wantError(t, err, ErrOptions)
	_, err = FromLabels(Dims{}, bytes.NewReader(nil), []uint8{1})
	wantError(t, err, ErrOptions)
}
