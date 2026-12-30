package dicom

import (
	"encoding/binary"
	"fmt"
	"math"
)

// tag is a data element tag: the group in the high 16 bits, the element in the
// low ones.
type tag uint32

func (t tag) group() uint32  { return uint32(t) >> 16 }
func (t tag) String() string { return fmt.Sprintf("(%04X,%04X)", t.group(), uint32(t)&0xFFFF) }

const (
	tagTransferSyntax   tag = 0x00020010
	tagCharacterSet     tag = 0x00080005
	tagContrastSequence tag = 0x00180012
	tagVOILUTSequence   tag = 0x00283010
	tagFunctionalGroups tag = 0x52009229
	tagPixelData        tag = 0x7FE00010
	tagItem             tag = 0xFFFEE000
	tagItemEnd          tag = 0xFFFEE00D
	tagSequenceEnd      tag = 0xFFFEE0DD

	delimiterGroup = 0xFFFE
)

// vr is a value representation code; zero in Implicit VR data, which has none.
type vr uint16

const (
	vrOB vr = 'O'<<8 | 'B'
	vrOW vr = 'O'<<8 | 'W'
	vrSQ vr = 'S'<<8 | 'Q'
	vrUN vr = 'U'<<8 | 'N'
)

// shortVRs have a 16-bit length field. All others, those of future editions
// included, have two reserved bytes and a 32-bit one (PS3.5 section 7.1.2).
var shortVRs = func() map[vr]bool {
	const codes = "AEASATCSDADSDTFDFLISLOLTPNSHSLSSSTTMUIULUS"
	m := make(map[vr]bool, len(codes)/2)
	for i := 0; i < len(codes); i += 2 {
		m[makeVR(codes[i], codes[i+1])] = true
	}
	return m
}()

func makeVR(a, b byte) vr { return vr(a)<<8 | vr(b) }

func isUpper(b byte) bool { return b >= 'A' && b <= 'Z' }

// encoding is how data elements are laid out.
type encoding struct {
	explicit bool
	order    binary.ByteOrder
}

var (
	implicitLE = encoding{order: binary.LittleEndian}
	explicitLE = encoding{explicit: true, order: binary.LittleEndian}
	explicitBE = encoding{explicit: true, order: binary.BigEndian}
)

const (
	undefinedLength = math.MaxUint32
	// noEnd is the end of a container whose length is not known.
	noEnd = math.MaxInt64
)

// element is a data element header.
type element struct {
	tag    tag
	vr     vr
	length uint32
	offset int64
}

func (e element) open() bool { return e.length == undefinedLength }

// readHeader reads an element header and checks that the value it announces
// stays inside the container that ends at end.
func (d *decoder) readHeader(enc encoding, end int64) (element, error) {
	el := element{offset: d.src.pos}
	b := d.scratch[:4]
	if err := d.src.read(b); err != nil {
		return el, d.fail(0, el.offset, err)
	}
	el.tag = tag(uint32(enc.order.Uint16(b))<<16 | uint32(enc.order.Uint16(b[2:])))
	if err := d.readLength(&el, enc); err != nil {
		return el, d.fail(el.tag, el.offset, err)
	}
	if el.open() {
		return el, nil
	}
	if el.length%2 != 0 {
		// PS3.5 section 7.1.1: a value length is even.
		return el, d.fail(el.tag, el.offset, malformed("odd value length"))
	}
	if int64(el.length) > end-d.src.pos {
		return el, d.fail(el.tag, el.offset, malformed("the value runs past its sequence or item"))
	}
	return el, nil
}

// readLength reads what follows the tag. Items and delimiters have no VR in any
// encoding (PS3.5 section 7.5).
func (d *decoder) readLength(el *element, enc encoding) error {
	b := d.scratch[:4]
	if err := d.src.read(b); err != nil {
		return err
	}
	if !enc.explicit || el.tag.group() == delimiterGroup {
		el.length = enc.order.Uint32(b)
		return nil
	}
	if !isUpper(b[0]) || !isUpper(b[1]) {
		return malformed("invalid value representation")
	}
	el.vr = makeVR(b[0], b[1])
	if shortVRs[el.vr] {
		el.length = uint32(enc.order.Uint16(b[2:]))
		return nil
	}
	if err := d.src.read(b); err != nil {
		return err
	}
	el.length = enc.order.Uint32(b)
	return nil
}
