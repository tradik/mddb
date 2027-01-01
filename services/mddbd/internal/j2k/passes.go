package j2k

const stripeHeight = 4

// mask hides the next stripe from the last row of one in the vertically causal
// style (Annex D.7).
func (d *blockDecoder) mask(y int) uint16 {
	if d.causal && y%stripeHeight == stripeHeight-1 {
		return ^uint16(flagBelow)
	}
	return ^uint16(0)
}

// significancePass decodes the insignificant samples that have a significant
// neighbour (Annex D.3.1).
func (d *blockDecoder) significancePass(raw bool) {
	for top := 0; top < d.height; top += stripeHeight {
		bottom := min(top+stripeHeight, d.height)
		for x := range d.width {
			d.significanceColumn(x, top, bottom, raw)
		}
	}
}

// significanceColumn is the significance pass over one column of a stripe.
func (d *blockDecoder) significanceColumn(x, top, bottom int, raw bool) {
	flags := d.flags
	at := (top+1)*d.stride + x + 1
	for y := top; y < bottom; y, at = y+1, at+d.stride {
		f := flags[at]
		if f&flagSignificant != 0 || f&flagNeighbours == 0 {
			continue
		}
		f &= d.mask(y)
		if f&flagNeighbours == 0 {
			continue
		}
		if raw {
			if d.raw.bit() == 1 {
				d.setSignificant(at, y*d.width+x, d.raw.bit())
			}
		} else if d.mq.decode(&d.contexts[d.zero[f&flagNeighbours]]) == 1 {
			d.decodeSign(at, y*d.width+x, f)
		}
		flags[at] |= flagVisited
	}
}

// refinementPass decodes one more bit of the samples that were significant
// before this bit-plane (Annex D.3.3).
func (d *blockDecoder) refinementPass(raw bool) {
	for top := 0; top < d.height; top += stripeHeight {
		bottom := min(top+stripeHeight, d.height)
		for x := range d.width {
			d.refinementColumn(x, top, bottom, raw)
		}
	}
}

// refinementColumn is the refinement pass over one column of a stripe.
func (d *blockDecoder) refinementColumn(x, top, bottom int, raw bool) {
	flags := d.flags
	at := (top+1)*d.stride + x + 1
	for y := top; y < bottom; y, at = y+1, at+d.stride {
		f := flags[at]
		if f&(flagSignificant|flagVisited) != flagSignificant {
			continue
		}
		var bit uint32
		if raw {
			bit = d.raw.bit()
		} else {
			bit = d.mq.decode(&d.contexts[refineContext(f&d.mask(y))])
		}
		if bit == 1 {
			d.samples[y*d.width+x] |= d.bit
		}
		flags[at] = f | flagRefined
	}
}

// refineContext is table D.4.
func refineContext(f uint16) int {
	switch {
	case f&flagRefined != 0:
		return contextRefine + 2
	case f&flagNeighbours != 0:
		return contextRefine + 1
	default:
		return contextRefine
	}
}

// cleanupPass decodes everything the other two left out, whole columns of a
// stripe at once where nothing is near (Annex D.3.4).
func (d *blockDecoder) cleanupPass() {
	for top := 0; top < d.height; top += stripeHeight {
		bottom := min(top+stripeHeight, d.height)
		for x := range d.width {
			d.cleanupColumn(x, top, bottom)
		}
	}
}

// cleanupColumn is the cleanup pass over one column of a stripe.
func (d *blockDecoder) cleanupColumn(x, top, bottom int) {
	flags := d.flags
	at := (top+1)*d.stride + x + 1
	y := top
	if bottom-top == stripeHeight && d.quietColumn(at, top) {
		if d.mq.decode(&d.contexts[contextRun]) == 0 {
			return
		}
		run := d.mq.decode(&d.contexts[contextPlain])
		run = run<<1 | d.mq.decode(&d.contexts[contextPlain])
		y += int(run)
		at += int(run) * d.stride
		d.decodeSign(at, y*d.width+x, flags[at]&d.mask(y))
		y, at = y+1, at+d.stride
	}
	for ; y < bottom; y, at = y+1, at+d.stride {
		f := flags[at]
		if f&(flagSignificant|flagVisited) != 0 {
			flags[at] = f &^ flagVisited
			continue
		}
		f &= d.mask(y)
		if d.mq.decode(&d.contexts[d.zero[f&flagNeighbours]]) == 1 {
			d.decodeSign(at, y*d.width+x, f)
		}
	}
}

// quietColumn says whether four samples are insignificant, not coded yet, and
// without a significant neighbour.
func (d *blockDecoder) quietColumn(at, top int) bool {
	s := d.stride
	const busy = flagNeighbours | flagSignificant | flagVisited
	last := d.flags[at+3*s] & d.mask(top+3)
	return (d.flags[at]|d.flags[at+s]|d.flags[at+2*s]|last)&busy == 0
}

// decodeSign decodes the sign of a sample that has just become significant
// (Annex D.3.2).
func (d *blockDecoder) decodeSign(at, sample int, f uint16) {
	c := signContexts[signIndex(f)]
	negative := d.mq.decode(&d.contexts[c&^signInverted]) ^ uint32(c>>7)
	d.setSignificant(at, sample, negative)
}

// setSignificant sets the first bit of a sample and tells its neighbours.
func (d *blockDecoder) setSignificant(at, sample int, negative uint32) {
	d.samples[sample] = d.bit | negative<<31
	n := uint16(negative) // #nosec G115 -- zero or one
	flags, s := d.flags, d.stride
	flags[at] |= flagSignificant
	flags[at-1] |= flagE | flagNegE*n
	flags[at+1] |= flagW | flagNegW*n
	flags[at-s] |= flagS | flagNegS*n
	flags[at+s] |= flagN | flagNegN*n
	flags[at-s-1] |= flagSE
	flags[at-s+1] |= flagSW
	flags[at+s-1] |= flagNE
	flags[at+s+1] |= flagNW
}
