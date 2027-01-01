package vessels

import "context"

// open are the cells of a trunk that hold blood in one piece with its inside. A
// branch begins at one of them. A vessel that only runs past the trunk has the
// wall of the trunk between.
func (t *tree) open(trunkSet []bool) []bool {
	const deepMm = 4
	l := t.work.lattice
	level := (t.scale.blood + t.scale.soft) / 2
	depth := l.Distances(trunkSet, true)
	blood := make([]bool, len(trunkSet))
	for i, in := range trunkSet {
		blood[i] = in && float64(l.values[i]) >= level
	}
	out := make([]bool, len(trunkSet))
	for i := range blood {
		if !blood[i] || depth[i] < deepMm*deepMm {
			continue
		}
		for _, j := range l.Component(blood, i) {
			out[j] = true
		}
	}
	return out
}

// separate takes out of the cells of a system what belongs to a trunk of another
// one: what is connected with that trunk only, and of what is connected with both
// the part that is easier to reach from the other one. The way through a thin
// contact between two vessels counts as long. What is taken out is an obstacle
// from then on. It sets touching when there was such a contact.
func (t *tree) separate(ctx context.Context, others []bool) error {
	for i, other := range others {
		t.set[i] = t.set[i] && !other
		if other {
			t.blocked[i] = isDense
		}
	}
	f := newForest(t.work.lattice, t.set)
	own, foreign := f.contacts(t.trunkSet), f.contacts(t.open(others))
	if t.system == Venous {
		// The liver, from which the portal system is followed, holds no blood of the
		// density of a vessel.
		own = f.contacts(t.open(t.trunkSet))
	}
	done, order, err := f.spread(ctx, append(append([]int32{}, own...), foreign...))
	if err != nil {
		return err
	}
	// Cells come in the order in which they are reached, each after the one it is
	// reached from.
	belongs := make(map[int32]bool, len(order))
	for _, cell := range own {
		belongs[cell] = true
	}
	for _, cell := range order {
		if from := done[cell].from; from >= 0 {
			belongs[cell] = belongs[from]
		}
		if !belongs[cell] {
			t.set[cell], t.blocked[cell] = false, isDense
		}
	}
	t.findContact(order, belongs)
	return nil
}

// findContact sets touching when a cell that belongs to the system lies beside one
// that was reached and does not.
func (t *tree) findContact(order []int32, belongs map[int32]bool) {
	for _, cell := range order {
		if t.touching {
			return
		}
		if !belongs[cell] {
			continue
		}
		t.work.lattice.Neighbours(int(cell), func(j int) {
			in, reached := belongs[int32(j)] // #nosec G115 -- far fewer cells than 2^31
			t.touching = t.touching || reached && !in
		})
	}
}
