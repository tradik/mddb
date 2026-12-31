package dicom

import (
	"bytes"
	"encoding/binary"
)

// maxExtraFragments caps how many more fragments than frames are kept. Without
// it a file of empty fragments would cost more memory than its own size.
const maxExtraFragments = 1 << 16

// fragment is one item of encapsulated pixel data. start is its place in the
// file, counted from the header of the item.
type fragment struct {
	start int64
	data  []byte
}

// loadFrames reads encapsulated pixel data in which a frame may be split over
// several fragments (PS3.5 section A.4), and joins them to one stream per frame.
func (d *decoder) loadFrames(enc encoding) error {
	store := &d.inst.pixels
	frames := store.layout.frames
	var offsets []byte
	var parts []fragment
	first := true
	err := d.walkFragments(enc, container{end: noEnd}, func(item element) error {
		size := int64(item.length)
		if first {
			// The Basic Offset Table holds 32 bits per frame, or nothing.
			first = false
			if size != 4*int64(frames) {
				return d.src.skip(size)
			}
			var err error
			offsets, err = d.src.take(size)
			return err
		}
		if len(parts) >= frames+maxExtraFragments {
			store.err = errFragments
			return d.src.skip(size)
		}
		data, err := d.src.take(size)
		parts = append(parts, fragment{item.offset, data})
		return err
	})
	if err != nil || store.err != nil {
		return err
	}
	if store.fragments = joinFragments(parts, offsets, frames); store.fragments == nil {
		store.err = errFragments
	}
	return nil
}

// joinFragments returns the stream of every frame, nil when the fragments
// cannot be told apart.
func joinFragments(parts []fragment, offsets []byte, frames int) [][]byte {
	if len(parts) < frames {
		return nil
	}
	starts := frameStarts(parts, offsets, frames)
	if len(starts) != frames || starts[0] != 0 {
		return nil
	}
	out := make([][]byte, frames)
	for i, from := range starts {
		to := len(parts)
		if i+1 < frames {
			to = starts[i+1]
		}
		if to == from+1 {
			out[i] = parts[from].data
			continue
		}
		pieces := make([][]byte, 0, to-from)
		for _, p := range parts[from:to] {
			pieces = append(pieces, p.data)
		}
		out[i] = bytes.Join(pieces, nil)
	}
	return out
}

// frameStarts returns the index of the first fragment of each frame. A single
// frame owns them all and equal numbers pair up; otherwise the Basic Offset
// Table decides, and when that is empty or wrong, the start marker of a stream.
func frameStarts(parts []fragment, offsets []byte, frames int) []int {
	if frames == 1 {
		return []int{0}
	}
	if len(parts) != frames {
		if starts := startsByOffset(parts, offsets); len(starts) == frames {
			return starts
		}
	}
	var starts []int
	for i, p := range parts {
		if len(parts) == frames || startsCodestream(p.data) {
			starts = append(starts, i)
		}
	}
	return starts
}

// startsByOffset looks up the entries of the Basic Offset Table, which count
// from the first fragment on. It stops at an entry that is no fragment start or
// is not past the one before.
func startsByOffset(parts []fragment, offsets []byte) []int {
	var starts []int
	next := 0
	for ; len(offsets) >= 4; offsets = offsets[4:] {
		want := parts[0].start + int64(binary.LittleEndian.Uint32(offsets))
		for next < len(parts) && parts[next].start < want {
			next++
		}
		if next == len(parts) || parts[next].start != want {
			return nil
		}
		starts = append(starts, next)
		next++
	}
	return starts
}

// startsCodestream recognizes the first marker of JPEG (SOI) and of JPEG 2000
// (SOC). Neither can occur inside compressed data.
func startsCodestream(data []byte) bool {
	return bytes.HasPrefix(data, []byte{0xFF, 0xD8}) || bytes.HasPrefix(data, []byte{0xFF, 0x4F})
}
