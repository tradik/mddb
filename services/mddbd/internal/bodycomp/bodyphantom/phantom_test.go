package bodyphantom

import (
	"errors"
	"math"
	"testing"

	"mddb/internal/segment"
)

func TestTissues(t *testing.T) {
	b := New()
	b.Arms, b.Table, b.Gap, b.LungZ, b.CrestZ, b.LegZ = true, true, 30, 40, -30, -50
	b.Ribs = []Ball{{Vec{-150, 0, 0}, Vec{5, 5, 5}}}
	b.Stones = []Ball{{Vec{80, 25, 0}, Vec{5, 5, 5}}}
	b.Bubbles = []Ball{{Vec{0, -50, 0}, Vec{5, 5, 5}}}
	b.System = []Tube{{Vec{60, 0, 0}, Vec{60, 0, -20}, 3}}
	for _, c := range []struct {
		at   Vec
		want int
	}{
		{Vec{0, -130, 0}, Air}, {Vec{159, 0, 0}, Skin}, {Vec{145, 0, 0}, SubcutaneousFat}, {Vec{130, 0, 0}, Muscle},
		{Vec{0, -85, 0}, SubcutaneousFat}, {Vec{0, SpineY, 0}, Bone}, {Vec{-150, 0, 0}, Bone}, {Vec{-95, 20, -40}, Bone},
		{Vec{80, 25, 0}, Stone}, {Vec{80, 40, 0}, Organ}, {Vec{0, -50, 0}, Gas}, {Vec{0, -20, 0}, VisceralFat}, {Vec{60, 0, -10}, Collecting},
		{Vec{0, 0, 50}, Lung}, {Vec{0, 70, 0}, Muscle}, {Vec{85, 0, -55}, Muscle}, {Vec{0, 0, -55}, Air},
		{Vec{198, 0, 0}, Arm}, {Vec{0, 114, 0}, Table}, {Vec{0, 150, 0}, Table},
	} {
		if got := b.Tissue(c.at); got != c.want {
			t.Errorf("tissue at %v is %d, want %d", c.at, got, c.want)
		}
	}
	b.MuscleHu = 80
	if b.value(Vec{130, 0, 0}) != 80 || b.value(Vec{80, 25, 0}) != 900 || b.value(Vec{80, 40, 0}) != 32 || b.value(Vec{145, 0, 0}) != -105 {
		t.Error("the values do not follow the tissues")
	}
	if got, want := New().AreaCm2(0, Skin, SubcutaneousFat, VisceralFat, Muscle, Bone, Organ), math.Pi*160*110/100; math.Abs(got-want) > 1 {
		t.Errorf("area %.1f, want %.1f", got, want)
	}
}

func TestScan(t *testing.T) {
	b := New()
	b.Low, b.High = -10, 10
	for name, how := range map[string]Lying{"supine": Supine, "prone": Prone, "left": LeftDown, "right": RightDown, "coronal": Coronal} {
		s := b.Scan(Scanner{Lying: how, Spacing: segment.Spacing{Slice: 5, Row: 5, Column: 5}, Parts: 2, Round: 100, Filling: -2000})
		body := MaskOf(s, func(p Vec) bool { return math.Hypot(p[0], p[1]-20) <= 100 })
		raw := make([]int16, s.Dims.Rows*s.Dims.Columns)
		for slice := range s.Dims.Slices {
			if err := s.Reader.ReadSlice(t.Context(), slice, raw); err != nil {
				t.Fatal(err)
			}
			for i, v := range raw {
				if (v == -2000) == body.At(slice, i/s.Dims.Columns, i%s.Dims.Columns) {
					t.Fatalf("%s: slice %d voxel %d is %d", name, slice, i, v)
				}
			}
		}
		s.Reader.(*Memory).FailAt = 0
		if err := s.Reader.ReadSlice(t.Context(), 0, raw); !errors.Is(err, ErrRead) {
			t.Error(err)
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("a series without voxels has a mask")
		}
	}()
	MaskOf(b.Scan(Scanner{Lying: Supine, Spacing: segment.Spacing{Slice: 500, Row: 5, Column: 5}}), nil)
}

func TestLevels(t *testing.T) {
	s := Levels(5, "L2", "L3", "L4")
	if s.Vertebrae[1].Label != "L3" || s.Vertebrae[1].Centre.Mm != (Vec{0, SpineY, 5}) || s.Vertebrae[0].Centre.Mm[2] != 43 {
		t.Errorf("%+v", s.Vertebrae)
	}
}

func TestCountdown(t *testing.T) {
	c := &Countdown{Context: t.Context()}
	c.Left.Store(1)
	if c.Err() != nil || c.Err() == nil {
		t.Error("the context ends at the wrong look")
	}
}
