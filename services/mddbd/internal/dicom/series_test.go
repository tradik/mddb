package dicom

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// stack makes headers of one series at the given positions along z.
func stack(t testing.TB, positions ...float64) []*Instance {
	t.Helper()
	list := make([]*Instance, len(positions))
	for i, z := range positions {
		d := ctSlice(explicitLE).
			with(0x00080018, "UI", "2.25.5"+string(rune('0'+i))).
			with(0x00200013, "IS", string(rune('9'-i))).
			with(0x00200032, "DS", ds(-10, -20, z))
		list[i] = mustParse(t, d.file(uidExplicit), loadPixels)
	}
	return list
}

func heights(s Series) []float64 {
	var out []float64
	for _, in := range s.Instances {
		out = append(out, in.Tech.ImagePositionPatient[2])
	}
	return out
}

func approx(t testing.TB, what string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-6 {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

func setOrientation(list []*Instance, o [6]float64) {
	for _, in := range list {
		in.Tech.ImageOrientationPatient = &o
	}
}

func TestOrderShuffledSeries(t *testing.T) {
	list := stack(t, 0, 2.5, 5, 7.5, 10)
	r := rand.New(rand.NewPCG(1, 2)) // #nosec G404 -- a fixed shuffle for a test
	r.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
	before := slices.Clone(list)
	s := OrderSeries(list)
	checkSlice(t, "order", heights(s), 0, 2.5, 5, 7.5, 10)
	checkSlice(t, "input unchanged", list, before...)
	g := s.Geometry
	check(t, "slices", g.SliceCount, 5)
	check(t, "by position", g.OrderedByPosition, true)
	approx(t, "spacing", g.Spacing, 2.5)
	approx(t, "coverage", g.Coverage, 12.5)
	approx(t, "tilt", g.GantryTilt, 0)
	checkSlice(t, "problems", g.Problems())

	// Mirrored rows turn the normal around, and the order with it.
	setOrientation(list, [6]float64{-1, 0, 0, 0, 1, 0})
	s = OrderSeries(list)
	checkSlice(t, "reversed", heights(s), 10, 7.5, 5, 2.5, 0)
	approx(t, "spacing", s.Geometry.Spacing, 2.5)
}

func TestSpacingFindings(t *testing.T) {
	g := OrderSeries(stack(t, 0, 1, 2, 4, 5)).Geometry
	checkSlice(t, "gaps", g.Gaps, Gap{After: 2, Distance: 2, Missing: 1})
	checkSlice(t, "problems", g.Problems(), "missing slices")

	g = OrderSeries(stack(t, 0, 1, 1, 2)).Geometry
	checkSlice(t, "duplicates", g.Duplicates, 2)
	approx(t, "spacing", g.Spacing, 1)
	checkSlice(t, "problems", g.Problems(), "duplicate slice positions")

	g = OrderSeries(stack(t, 0, 1, 2, 3.5, 4.1)).Geometry
	check(t, "irregular", g.IrregularSpacing, true)
	check(t, "gaps", len(g.Gaps), 0)

	g = OrderSeries(stack(t, 0, 0.62, 1.25, 1.87, 2.5)).Geometry
	checkSlice(t, "rounded positions are regular", g.Problems())

	g = OrderSeries(stack(t, 3, 3)).Geometry
	approx(t, "no spacing", g.Spacing, 0)
	checkSlice(t, "problems", g.Problems(), "duplicate slice positions")
}

func TestSmallSeries(t *testing.T) {
	check(t, "empty", OrderSeries(nil).Geometry.SliceCount, 0)
	g := OrderSeries(stack(t, 3)).Geometry
	check(t, "by position", g.OrderedByPosition, true)
	checkSlice(t, "problems", g.Problems(), "fewer than two slices")
}

func TestFallbackToInstanceNumber(t *testing.T) {
	for want, change := range map[string]func(*Technical){
		"mixed orientation":                      func(t *Technical) { t.ImageOrientationPatient = &[6]float64{0, 1, 0, 0, 0, 1} },
		"mixed frames of reference":              func(t *Technical) { t.FrameOfReferenceUID = "2.25.99" },
		"slices without position or orientation": func(t *Technical) { t.ImagePositionPatient = nil },
	} {
		list := stack(t, 0, 1, 2)
		change(&list[1].Tech)
		list[2].Tech.InstanceNumber = nil
		s := OrderSeries(list)
		check(t, "by position", s.Geometry.OrderedByPosition, false)
		checkSlice(t, "problems", s.Geometry.Problems(), want)
		// Numbers 9, 8, none.
		checkSlice(t, want, s.Instances, list[1], list[0], list[2])
	}
}

func TestUnusablePlanes(t *testing.T) {
	for name, change := range map[string]func(*Technical){
		"position out of range": func(t *Technical) { t.ImagePositionPatient = &[3]float64{0, 1e9, 0} },
		"zero directions":       func(t *Technical) { t.ImageOrientationPatient = &[6]float64{} },
		"parallel directions":   func(t *Technical) { t.ImageOrientationPatient = &[6]float64{1, 0, 0, 1, 0, 0} },
	} {
		in := stack(t, 0)[0]
		change(&in.Tech)
		check(t, name, OrderSeries([]*Instance{in}).Geometry.MissingPlanes, 1)
	}
}

func TestOtherMixes(t *testing.T) {
	three := 3
	for want, change := range map[string]func(*Technical){
		"mixed rows or columns": func(t *Technical) { t.Rows = &three },
		"mixed pixel spacing":   func(t *Technical) { t.PixelSpacing = nil },
		"multi-frame instances": func(t *Technical) { t.NumberOfFrames = &three },
	} {
		list := stack(t, 0, 1, 2)
		change(&list[1].Tech)
		g := OrderSeries(list).Geometry
		check(t, "by position", g.OrderedByPosition, true)
		checkSlice(t, "problems", g.Problems(), want)
	}
}

// With a tilted gantry the table still moves along z, but the slices lean.
func TestGantryTilt(t *testing.T) {
	const angle = 15 * math.Pi / 180
	list := stack(t, 0, 2, 4, 6)
	setOrientation(list, [6]float64{1, 0, 0, 0, math.Cos(angle), math.Sin(angle)})
	s := OrderSeries(list)
	approx(t, "tilt", s.Geometry.GantryTilt, 15)
	approx(t, "spacing along the normal", s.Geometry.Spacing, 2*math.Cos(angle))
	checkSlice(t, "problems", s.Geometry.Problems())
	v, err := NewVolume(s)
	check(t, "error", err, nil)
	approx(t, "step x", v.SliceStep[0], 0)
	approx(t, "step y", v.SliceStep[1], 0)
	approx(t, "step z", v.SliceStep[2], 2)

	list[1].Tech.ImagePositionPatient[0] += 5
	checkSlice(t, "shifted slice", OrderSeries(list).Geometry.Problems(), "slices shifted unevenly")
}
