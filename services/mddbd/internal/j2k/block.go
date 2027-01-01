package j2k

// blockDecoder is the bit modelling decoder of Annex D. It keeps its buffers
// from one code-block to the next.
type blockDecoder struct {
	mq       mqDecoder
	raw      rawReader
	contexts [contextCount]mqState
	zero     *[256]uint8 // zero coding contexts of the subband

	width, height int
	stride        int // of flags
	// flags has a border of one sample around the block.
	flags []uint16
	// samples holds a magnitude each, with signBit on top.
	samples []uint32
	bit     uint32 // the bit-plane being decoded
	causal  bool
}

const signBit = 1 << 31

// decode decodes all passes of a code-block.
func (d *blockDecoder) decode(b *codeBlock, orientation, style int) error {
	d.reset(b.width, b.height)
	d.zero = &zeroContexts[orientation]
	d.causal = style&styleCausal != 0
	d.contexts = contextStart
	plane := b.planes - 1
	pass, offset := 0, 0
	for _, s := range b.segments {
		data := b.data[offset : offset+s.length]
		offset += s.length
		if isRaw(style, pass) {
			d.raw = rawReader{data: data}
		} else {
			d.mq.init(data)
		}
		for range s.passes {
			d.bit = 1 << plane
			if !d.codingPass(pass, style) {
				return malformed("a code-block is damaged")
			}
			if pass%3 == 0 {
				plane--
			}
			pass++
		}
	}
	return nil
}

// codingPass decodes one pass of a bit-plane. ok is false when the segmentation
// symbol after it is wrong.
func (d *blockDecoder) codingPass(pass, style int) (ok bool) {
	switch pass % 3 {
	case 0:
		d.cleanupPass()
		if style&styleSymbols != 0 && !d.checkSymbol() {
			return false
		}
	case 1:
		d.significancePass(isRaw(style, pass))
	default:
		d.refinementPass(isRaw(style, pass))
	}
	if style&styleReset != 0 {
		d.contexts = contextStart
	}
	return true
}

func (d *blockDecoder) reset(width, height int) {
	d.width, d.height, d.stride = width, height, width+2
	if need := d.stride * (height + 2); cap(d.flags) < need {
		d.flags = make([]uint16, need)
	} else {
		d.flags = d.flags[:need]
		clear(d.flags)
	}
	if need := width * height; cap(d.samples) < need {
		d.samples = make([]uint32, need)
	} else {
		d.samples = d.samples[:need]
		clear(d.samples)
	}
}

// checkSymbol reads the segmentation symbol, 1010 (Annex D.5).
func (d *blockDecoder) checkSymbol() bool {
	v := uint32(0)
	for range 4 {
		v = v<<1 | d.mq.decode(&d.contexts[contextPlain])
	}
	return v == 0b1010
}

// store writes the coefficients to dst.
func (d *blockDecoder) store(dst []int32, stride int) {
	for y := range d.height {
		row := dst[y*stride:][:d.width]
		for x, s := range d.samples[y*d.width : (y+1)*d.width] {
			v := int32(s &^ signBit) // #nosec G115 -- 31 bits
			if s&signBit != 0 {
				v = -v
			}
			row[x] = v
		}
	}
}

// rawReader reads the bits of the passes that bypass the arithmetic decoder
// (Annex D.6). They are stuffed like those of a packet header.
type rawReader struct {
	data []byte
	pos  int
	left int
}

func (r *rawReader) bit() uint32 {
	if r.left == 0 {
		r.left = 8
		if r.pos > 0 && mqByte(r.data, r.pos-1) == 0xFF {
			r.left = 7
		}
		r.pos++
	}
	r.left--
	return uint32(mqByte(r.data, r.pos-1)>>r.left) & 1
}
