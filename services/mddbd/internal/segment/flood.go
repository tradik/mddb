package segment

import (
	"context"
	"math/bits"
)

const (
	// visitWords is what one visit of a word looks at: the word and the 6 next
	// to it.
	visitWords = 7
	// visitsPerCheck is how many visits pass between two looks at the context,
	// far less than a millisecond of work.
	visitsPerCheck = 1 << 12
)

// flood fills connected components of a set. It works on words of 64 voxels of
// a row: a visit fills the runs of one word at once and passes them on to the
// 6 words next to it. Only a word that got new voxels is visited, so there are
// at most as many visits as voxels in the region, whatever its shape and the
// size of the volume, and each takes the same time. A compact region needs far
// fewer, about one or two for every word it covers.
//
// A slice is filled before the next one is taken up, so that a region that is
// not bounded reaches the limit before all slices are read.
type flood struct {
	set  *planeSet
	mask *Mask
	// voxels is the number of voxels in mask. Filling stops soon after limit,
	// less than one word later.
	voxels, limit int64
	// visits counts visited words. Filling stops when the words they looked at
	// would exceed maxWork; exhausted then says that some were left.
	visits, maxWork int64
	exhausted       bool

	// waiting has the words to visit in every slice, slices those slices.
	waiting []worklist
	slices  worklist
}

func newFlood(set *planeSet, dims Dims, limit, maxWork int64) *flood {
	return &flood{
		set: set, mask: newMask(dims), limit: limit, maxWork: maxWork,
		waiting: make([]worklist, dims.Slices),
		slices:  newWorklist(dims.Slices),
	}
}

// isStopped reports whether filling ended before the components did.
func (f *flood) isStopped() bool { return f.exhausted || f.voxels >= f.limit }

// add fills the component of a voxel that is in the set and reports whether it
// was new.
func (f *flood) add(ctx context.Context, v Voxel) (bool, error) {
	if f.mask.At(v.Slice, v.Row, v.Column) {
		return false, nil
	}
	if _, err := f.set.plane(ctx, v.Slice); err != nil {
		return false, err
	}
	f.gain(v.Slice, v.Row*f.mask.words+v.Column/wordBits, 1<<(v.Column%wordBits))
	for !f.isStopped() {
		slice, ok := f.slices.pop()
		if !ok {
			break
		}
		if err := f.settle(ctx, slice); err != nil {
			return true, err
		}
	}
	return true, nil
}

// settle visits the waiting words of a slice until none is left or filling
// stops.
func (f *flood) settle(ctx context.Context, slice int) error {
	// gain needs the slices next to this one.
	for next := slice - 1; next <= slice+1; next++ {
		if _, err := f.set.plane(ctx, next); err != nil {
			return err
		}
	}
	open, own := f.set.planes[slice], f.mask.planes[slice]
	for !f.isStopped() {
		i, ok := f.waiting[slice].pop()
		if !ok {
			return nil
		}
		if f.exhausted = (f.visits+1)*visitWords > f.maxWork; f.exhausted {
			return nil
		}
		if f.visits%visitsPerCheck == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		f.visits++
		found := fillWord(own[i], open[i])
		f.voxels += int64(bits.OnesCount64(found &^ own[i]))
		own[i] = found
		f.pass(slice, i, found)
	}
	return nil
}

// pass hands the voxels found in a word on to the 6 words next to it.
func (f *flood) pass(slice, i int, found uint64) {
	words := f.mask.words
	if i%words > 0 {
		f.gain(slice, i-1, found<<(wordBits-1))
	}
	if i%words < words-1 {
		f.gain(slice, i+1, found>>(wordBits-1))
	}
	f.gain(slice, i-words, found)
	f.gain(slice, i+words, found)
	f.gain(slice-1, i, found)
	f.gain(slice+1, i, found)
}

// gain adds those of the voxels touched in a word that are in the set and not
// in the mask yet, and lets the word be visited. A word outside the volume has
// none. The slice must have been asked for before.
func (f *flood) gain(slice, i int, touched uint64) {
	if touched == 0 || slice < 0 || slice >= len(f.waiting) {
		return
	}
	open := f.set.planes[slice]
	if i < 0 || i >= len(open) || touched&open[i] == 0 || f.isStopped() {
		return
	}
	if f.mask.planes[slice] == nil {
		f.mask.planes[slice] = f.mask.newPlane()
		f.waiting[slice] = newWorklist(len(open))
	}
	own := f.mask.planes[slice]
	found := touched & open[i] &^ own[i]
	if found == 0 {
		return
	}
	own[i] |= found
	f.voxels += int64(bits.OnesCount64(found))
	f.waiting[slice].push(i)
	f.slices.push(slice)
}

// worklist holds indices still to be visited, each at most once.
type worklist struct {
	pending []uint32
	queued  []bool
}

func newWorklist(size int) worklist { return worklist{queued: make([]bool, size)} }

// push adds an index; one that is already waiting is ignored.
func (w *worklist) push(index int) {
	if w.queued[index] {
		return
	}
	w.queued[index] = true
	w.pending = append(w.pending, uint32(index)) // #nosec G115 -- below 2^26, the words of the largest slice
}

func (w *worklist) pop() (int, bool) {
	last := len(w.pending) - 1
	if last < 0 {
		return 0, false
	}
	index := int(w.pending[last])
	w.pending, w.queued[index] = w.pending[:last], false
	return index, true
}
