package j2k

// Context labels of table D.7 in the order of the standard.
const (
	contextSign   = 9
	contextRefine = 14
	contextRun    = 17
	contextPlain  = 18 // the UNIFORM context
	contextCount  = 19
)

// Flags of a sample. The lower twelve describe the neighbours: which are
// significant and which of the four nearest are negative.
const (
	flagW = 1 << iota
	flagE
	flagN
	flagS
	flagNW
	flagNE
	flagSW
	flagSE
	flagNegW
	flagNegE
	flagNegN
	flagNegS
	flagSignificant
	flagVisited // coded in the significance propagation pass of this plane
	flagRefined // refined at least once
)

const (
	flagNeighbours = 0xFF
	// flagBelow are the neighbours in the next stripe, unseen in the
	// vertically causal style.
	flagBelow = flagS | flagSW | flagSE | flagNegS
)

// contextStart holds the states a codeword segment begins with (table D.7).
var contextStart = func() (c [contextCount]mqState) {
	c[0], c[contextRun], c[contextPlain] = 2*4, 2*3, 2*46
	return c
}()

// zeroContexts gives the zero coding context by orientation and neighbours.
var zeroContexts = func() (t [4][256]uint8) {
	for o := range t {
		for f := range t[o] {
			t[o][f] = zeroContext(o, f)
		}
	}
	return t
}()

func count(flags int, of ...int) int {
	n := 0
	for _, f := range of {
		if flags&f != 0 {
			n++
		}
	}
	return n
}

// zeroContext is table D.1.
func zeroContext(orientation, flags int) uint8 {
	h, v := count(flags, flagW, flagE), count(flags, flagN, flagS)
	d := count(flags, flagNW, flagNE, flagSW, flagSE)
	switch orientation {
	case bandHH:
		return diagonalContext(h+v, d)
	case bandHL:
		h, v = v, h
	}
	switch {
	case h == 2:
		return 8
	case h == 1 && v > 0:
		return 7
	case h == 1 && d > 0:
		return 6
	case h == 1:
		return 5
	case v > 0:
		return uint8(2 + v) // #nosec G115 -- v is at most 2
	default:
		return uint8(min(d, 2)) // #nosec G115 -- at most 2
	}
}

// diagonalContext is the column of table D.1 for the HH subband.
func diagonalContext(near, d int) uint8 {
	switch d {
	case 0:
		return uint8(min(near, 2)) // #nosec G115 -- at most 2
	case 1:
		return uint8(3 + min(near, 2)) // #nosec G115 -- at most 5
	case 2:
		return uint8(6 + min(near, 1)) // #nosec G115 -- at most 7
	default:
		return 8
	}
}

// signContexts gives, for the flags of the four nearest neighbours, the sign
// coding context, and in the highest bit whether the symbol is inverted.
// signIndex computes the index.
var signContexts = func() (t [256]uint8) {
	for i := range t {
		t[i] = signContext(i&15 | i>>4<<8)
	}
	return t
}()

const signInverted = 0x80

func signIndex(flags uint16) uint8 { return uint8(flags&15 | flags>>4&0xF0) } // #nosec G115 -- eight bits

// signContext is tables D.2 and D.3.
func signContext(flags int) uint8 {
	contribution := func(a, negA, b, negB int) int {
		sum := 0
		for _, n := range [][2]int{{a, negA}, {b, negB}} {
			switch {
			case flags&n[0] == 0:
			case flags&n[1] != 0:
				sum--
			default:
				sum++
			}
		}
		return min(max(sum, -1), 1)
	}
	h := contribution(flagW, flagNegW, flagE, flagNegE)
	v := contribution(flagN, flagNegN, flagS, flagNegS)
	// The table is symmetric: the opposite neighbours give the opposite sign.
	inverted := uint8(0)
	if h < 0 || h == 0 && v < 0 {
		h, v, inverted = -h, -v, signInverted
	}
	return uint8(contextSign+3*h+v) | inverted // #nosec G115 -- 9 to 13
}
