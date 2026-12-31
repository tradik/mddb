package bodycomp

import (
	"math"

	"mddb/internal/bodycomp/trunk"
)

// The classes of a cell.
const (
	outside = iota
	subcutaneous
	visceral
	intermuscular
	muscle
	bone
	other
)

var classNames = map[uint8]string{
	subcutaneous: ClassSubcutaneous, visceral: ClassVisceral, intermuscular: ClassIntermuscular, muscle: ClassMuscle, bone: ClassBone, other: ClassOther,
}

const (
	// backMm is half the width of the muscles beside the spine at the back, and
	// psoasMm how far the psoas reaches from the middle.
	backMm, psoasMm = 55, 60
	// flankMm is how far to the side the muscles beside those reach, and flankDeep
	// how far they reach inwards.
	flankMm, flankDeep = 95, 45
	// canalWide and canalDeep are half the width and the depth of the spinal
	// canal.
	canalWide, canalDeep = 12, 18
	// boneGapMm closes the marrow of small bones.
	boneGapMm = 3
	// besideMm is the margin around the vertebral body.
	besideMm = 2
)

// parts are the classes of a plane and what decides on them.
type parts struct {
	class []uint8
	// compartment is the class fat has in a place, and tissue the one muscle has.
	compartment, tissue []uint8
	// nearWall are cells at the inner border of the wall.
	nearWall []bool
	// blurred are cells next to air or gas, whose edge has the density of fat.
	blurred []bool
	inside  []bool
}

// classify gives every cell of a plane its class.
func classify(p *trunk.Planes, z int, c column, o *Options) *parts {
	g := p.Layer()
	body, values := p.Grid.Layer(p.Body, z), p.LayerOf(z)
	n := len(body)
	out := &parts{
		class: make([]uint8, n), compartment: make([]uint8, n), tissue: make([]uint8, n), nearWall: make([]bool, n), blurred: make([]bool, n),
		inside: inside(&g, body, values, *o.FatHu),
	}
	depth := g.Distances(out.inside, true)
	w := newWall(p, out.inside, depth, values, *o.FatHu)
	bones := make([]bool, n)
	for i, in := range body {
		bones[i] = in && float64(values[i]) >= o.BoneHu
	}
	bones = g.Close(bones, boneGapMm)
	for i, in := range body {
		if !in {
			continue
		}
		x, y := p.Cell(i)
		fat, tissue := uint8(subcutaneous), uint8(other)
		if out.inside[i] {
			deep := math.Sqrt(float64(depth[i]))
			from := deep - w.thickness[w.sector(x, y)]
			out.nearWall[i] = math.Abs(from) <= p.Grid.Size[0]
			fat, tissue = place(x-c.x, y, deep, from <= 0, c)
		}
		out.blurred[i] = blurred(p, body, values, i, o.FatHu.Min)
		switch hu := float64(values[i]); {
		case fat == bone || out.inside[i] && bones[i]:
			out.class[i], fat, tissue = bone, bone, bone
		case o.FatHu.Holds(hu) && !out.blurred[i]:
			out.class[i] = fat
		case o.MuscleHu.Holds(hu):
			out.class[i] = tissue
		default:
			out.class[i] = other
		}
		out.compartment[i], out.tissue[i] = fat, tissue
	}
	return out
}

// place says what fat and what tissue of the density of muscle are at a place
// deep mm inside the muscles of the trunk; dx is measured from the middle of the
// spine.
func place(dx, y, deep float64, inWall bool, c column) (fat, tissue uint8) {
	aside := math.Abs(dx)
	switch {
	case c.known && aside <= c.half+besideMm && y >= c.front-besideMm && y <= c.back+besideMm:
		return bone, bone
	case c.known && aside <= canalWide && y > c.back && y <= c.back+canalDeep:
		return other, other
	case inWall || c.known && y > c.back && aside <= backMm:
		return intermuscular, muscle
	case c.known && y >= c.front && y <= c.back && aside <= psoasMm,
		c.known && y > c.back && aside <= flankMm && deep <= flankDeep:
		return visceral, muscle
	}
	return visceral, other
}

// blurred reports whether a cell or one beside it is air or gas.
func blurred(p *trunk.Planes, body []bool, values []int16, i int, fatMin float64) bool {
	x, y := i%p.Grid.NX, i/p.Grid.NX
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			if x+dx < 0 || y+dy < 0 || x+dx >= p.Grid.NX || y+dy >= p.Grid.NY {
				continue
			}
			if at := i + dy*p.Grid.NX + dx; !body[at] || float64(values[at]) < fatMin {
				return true
			}
		}
	}
	return false
}
