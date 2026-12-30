package dicom

import (
	"encoding/binary"
	"fmt"
)

const (
	// rleHeaderSize: the segment count and 15 offsets, 32 bits each (PS3.5
	// section G.5).
	rleHeaderSize = 64
	// rleMaxGain is the best PackBits can do: 128 bytes from two.
	rleMaxGain = 64
)

var errRLE = fmt.Errorf("%w: broken RLE segment", ErrPixelData)

// rleRows decodes a fragment row by row. Each byte of the cell is a segment of
// its own, the most significant first (PS3.5 section G.2).
func (p *pixelStore) rleRows(fragment []byte) (rowReader, error) {
	segments, err := rleSegments(fragment, p.layout)
	if err != nil {
		return nil, err
	}
	l := p.layout
	plane := make([]byte, l.columns)
	return func(dst []uint16) error {
		clear(dst)
		for i := range segments {
			if err := segments[i].read(plane); err != nil {
				return err
			}
			for x, b := range plane {
				dst[x] = dst[x]<<8 | uint16(b)
			}
		}
		for x, cell := range dst {
			dst[x] = l.code(cell)
		}
		return nil
	}, nil
}

func rleSegments(fragment []byte, l layout) ([]rleSegment, error) {
	if len(fragment) < rleHeaderSize {
		return nil, errRLE
	}
	count := l.allocated / 8
	if int64(binary.LittleEndian.Uint32(fragment)) != int64(count) {
		return nil, fmt.Errorf("%w: unexpected number of RLE segments", ErrPixelData)
	}
	segments := make([]rleSegment, count)
	end := int64(len(fragment))
	for i := count - 1; i >= 0; i-- {
		start := int64(binary.LittleEndian.Uint32(fragment[4+4*i:]))
		// A segment too short to hold its plane is refused here, before
		// anything the size of a frame is allocated.
		if start < rleHeaderSize || start > end || (end-start)*rleMaxGain < int64(l.framePixels()) {
			return nil, errRLE
		}
		segments[i].data = fragment[start:end]
		end = start
	}
	return segments, nil
}

// rleSegment is a PackBits stream (PS3.5 section G.3). A run may be left half
// used at the end of a row; encoders that run across rows exist.
type rleSegment struct {
	data    []byte
	pending int
	repeat  bool
}

// read fills dst with the next decoded bytes.
func (s *rleSegment) read(dst []byte) error {
	for len(dst) > 0 {
		if len(s.data) == 0 {
			return errRLE
		}
		if s.pending == 0 {
			s.control(int(s.data[0]))
			s.data = s.data[1:]
			continue
		}
		n := min(s.pending, len(dst))
		if s.repeat {
			for i := range n {
				dst[i] = s.data[0]
			}
		} else if copy(dst[:n], s.data) < n {
			return errRLE
		}
		s.advance(n)
		dst = dst[n:]
	}
	return nil
}

// control starts a run: up to 127 is a literal of one byte more, above 128 a
// byte repeated 257 minus the control byte times, 128 itself does nothing.
func (s *rleSegment) control(c int) {
	s.repeat = c > 128
	switch {
	case s.repeat:
		s.pending = 257 - c
	case c < 128:
		s.pending = c + 1
	}
}

func (s *rleSegment) advance(n int) {
	s.pending -= n
	switch {
	case !s.repeat:
		s.data = s.data[n:]
	case s.pending == 0:
		s.data = s.data[1:]
	}
}
