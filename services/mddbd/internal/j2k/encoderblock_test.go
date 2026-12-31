package j2k

// blockEncoder codes the bit-planes of a code-block. It shares the flags and
// context tables with the decoder; testdata has streams of another encoder, so
// that an error in those does not cancel out.
type blockEncoder struct {
	blockDecoder
	mqOut  *mqEncoder
	rawOut *bitWriter // set while passes bypass the arithmetic coder
	orient int
}

// encodedBlock is a coded block: as in codeBlock, but not split into layers.
type encodedBlock struct {
	missing, passes int
	segments        []segment
	data            []byte
}

func encodeBlock(coefficients []int32, width, height, planes, orientation, style int) encodedBlock {
	e := &blockEncoder{orient: orientation}
	e.reset(width, height)
	e.causal, e.contexts = style&styleCausal != 0, contextStart
	used := 0
	for i, v := range coefficients {
		if e.samples[i] = uint32(max(v, -v)); v < 0 { // #nosec G115 -- small numbers of a test image
			e.samples[i] |= signBit
		}
		for max(v, -v)>>used != 0 {
			used++
		}
	}
	out := encodedBlock{missing: planes - used, passes: max(3*used-2, 0)}
	for pass, room := 0, 0; pass < out.passes; pass++ {
		if room == 0 {
			room = maxPassesIn(style, pass)
			out.segments = append(out.segments, segment{})
			e.mqOut, e.rawOut = newMQEncoder(), nil
			if isRaw(style, pass) {
				e.rawOut = &bitWriter{}
			}
		}
		e.pass(pass%3, used-1-(pass+2)/3)
		if pass%3 == 0 && style&styleSymbols != 0 {
			for _, b := range []uint32{1, 0, 1, 0} {
				e.code(contextPlain, b)
			}
		}
		if style&styleReset != 0 {
			e.contexts = contextStart
		}
		last := &out.segments[len(out.segments)-1]
		last.passes++
		if room--; room == 0 || pass == out.passes-1 {
			data := e.flush()
			last.length = len(data)
			out.data = append(out.data, data...)
		}
	}
	return out
}

func (e *blockEncoder) flush() []byte {
	if e.rawOut == nil {
		return e.mqOut.flush()
	}
	// A last byte of 0xFF may go: the decoder reads ones behind the end.
	if n := len(e.rawOut.out); n > 0 && e.rawOut.out[n-1] == 0xFF {
		return e.rawOut.out[:n-1]
	}
	return e.rawOut.out
}

func (e *blockEncoder) code(context int, bit uint32) {
	if e.rawOut != nil {
		e.rawOut.bit(int(bit))
		return
	}
	e.mqOut.encode(&e.contexts[context], bit)
}

// pass codes one pass: 0 cleanup, 1 significance propagation, 2 refinement.
func (e *blockEncoder) pass(kind, plane int) {
	for top := 0; top < e.height; top += stripeHeight {
		for x := range e.width {
			run := kind == 0 && top+stripeHeight <= e.height && e.quietColumn((top+1)*e.stride+x+1, top)
			for y := top; y < min(top+stripeHeight, e.height); y++ {
				if run && y == top {
					first := 0
					for first < 4 && e.samples[(top+first)*e.width+x]>>plane&1 == 0 {
						first++
					}
					if first == 4 {
						e.code(contextRun, 0)
						break
					}
					e.code(contextRun, 1)
					e.code(contextPlain, uint32(first>>1))
					e.code(contextPlain, uint32(first&1))
					y += first
					e.sign(x, y)
					continue
				}
				e.sample(kind, plane, x, y)
			}
		}
	}
}

func (e *blockEncoder) sample(kind, plane, x, y int) {
	at := (y+1)*e.stride + x + 1
	flags := e.flags[at] & e.mask(y)
	bit := e.samples[y*e.width+x] >> plane & 1
	significant, visited := flags&flagSignificant != 0, flags&flagVisited != 0
	switch {
	case kind == 2 && significant && !visited:
		e.code(refineContext(flags), bit)
		e.flags[at] |= flagRefined
	case kind == 1 && !significant && flags&flagNeighbours != 0, kind == 0 && !significant && !visited:
		e.code(int(zeroContexts[e.orient][flags&flagNeighbours]), bit)
		if bit == 1 {
			e.sign(x, y)
		}
		if kind == 1 {
			e.flags[at] |= flagVisited
		}
	case kind == 0:
		e.flags[at] &^= flagVisited
	}
}

func (e *blockEncoder) sign(x, y int) {
	at, sample := (y+1)*e.stride+x+1, y*e.width+x
	value := e.samples[sample]
	c := signContexts[signIndex(e.flags[at]&e.mask(y))]
	if e.rawOut != nil {
		c = 0
	}
	e.code(int(c&^signInverted), value>>31^uint32(c>>7))
	e.setSignificant(at, sample, value>>31)
	e.samples[sample] = value
}
