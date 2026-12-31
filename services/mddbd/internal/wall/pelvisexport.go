package wall

import "mddb/internal/bodycomp/trunk"

// Pelvis are bony landmarks of the pelvis, for packages that look for structures
// around the hips. Sides have the right one first.
type Pelvis struct {
	// Heads are the middles of the femoral heads.
	Heads [2]Vec
	// Middle is the x halfway between them, and PubisTop the height of the upper
	// border of the pubic bones there.
	Middle, PubisTop float64
	// Spines are the foremost points of the iliac wings.
	Spines [2]Vec
	// FatHu and MuscleHu are the values of the tissues in the scan.
	FatHu, MuscleHu float64
}

// FindPelvis finds the landmarks. ok is false when the planes do not show the
// pelvis from the pubic bones to the iliac spines, or when a femoral head is no
// ball of bone, as with a joint of metal.
func FindPelvis(p *trunk.Planes) (out *Pelvis, ok bool) {
	t, ok := newTones(p)
	if !ok {
		return nil, false
	}
	b, ok := findPelvis(p, t)
	if !ok {
		return nil, false
	}
	return &Pelvis{Heads: b.heads, Middle: b.middle, PubisTop: b.top, Spines: b.spines, FatHu: t.fat, MuscleHu: t.muscle}, true
}
