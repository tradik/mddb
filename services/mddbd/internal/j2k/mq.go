package j2k

// mqState is a row of the probability table with the more probable symbol: the
// index doubled, plus the symbol.
type mqState = uint8

// mqEntry is what the decoder needs of a state.
type mqEntry struct {
	qe       uint32
	afterMPS mqState
	afterLPS mqState
	_        [2]uint8
}

// mqRow is a row of table C.2.
type mqRow struct {
	qe         uint32
	nmps, nlps uint8
	flip       bool
}

var mqRows = [47]mqRow{
	{0x5601, 1, 1, true}, {0x3401, 2, 6, false}, {0x1801, 3, 9, false}, {0x0AC1, 4, 12, false},
	{0x0521, 5, 29, false}, {0x0221, 38, 33, false}, {0x5601, 7, 6, true}, {0x5401, 8, 14, false},
	{0x4801, 9, 14, false}, {0x3801, 10, 14, false}, {0x3001, 11, 17, false}, {0x2401, 12, 18, false},
	{0x1C01, 13, 20, false}, {0x1601, 29, 21, false}, {0x5601, 15, 14, true}, {0x5401, 16, 14, false},
	{0x5101, 17, 15, false}, {0x4801, 18, 16, false}, {0x3801, 19, 17, false}, {0x3401, 20, 18, false},
	{0x3001, 21, 19, false}, {0x2801, 22, 19, false}, {0x2401, 23, 20, false}, {0x2201, 24, 21, false},
	{0x1C01, 25, 22, false}, {0x1801, 26, 23, false}, {0x1601, 27, 24, false}, {0x1401, 28, 25, false},
	{0x1201, 29, 26, false}, {0x1101, 30, 27, false}, {0x0AC1, 31, 28, false}, {0x09C1, 32, 29, false},
	{0x08A1, 33, 30, false}, {0x0521, 34, 31, false}, {0x0441, 35, 32, false}, {0x02A1, 36, 33, false},
	{0x0221, 37, 34, false}, {0x0141, 38, 35, false}, {0x0111, 39, 36, false}, {0x0085, 40, 37, false},
	{0x0049, 41, 38, false}, {0x0025, 42, 39, false}, {0x0015, 43, 40, false}, {0x0009, 44, 41, false},
	{0x0005, 45, 42, false}, {0x0001, 45, 43, false}, {0x5601, 46, 46, false},
}

// mqTable is indexed by mqState. Its size makes the masked index safe without
// a check.
var mqTable = func() (t [128]mqEntry) {
	for i, r := range mqRows {
		for symbol := range uint8(2) {
			lps := symbol
			if r.flip {
				lps = 1 - symbol
			}
			t[2*i+int(symbol)] = mqEntry{qe: r.qe, afterMPS: 2*r.nmps + symbol, afterLPS: 2*r.nlps + lps}
		}
	}
	return t
}()

// mqDecoder is the arithmetic decoder of Annex C.3.
type mqDecoder struct {
	a, c  uint32
	count int
	data  []byte
	pos   int
}

// init starts a codeword segment (INITDEC, figure C.20).
func (d *mqDecoder) init(data []byte) {
	*d = mqDecoder{data: data, a: 0x8000, c: uint32(mqByte(data, 0)) << 16}
	d.byteIn()
	d.c <<= 7
	d.count -= 7
}

// mqByte reads a byte. Behind the end the decoder finds ones (Annex D.4.1).
func mqByte(data []byte, pos int) byte {
	if pos < len(data) {
		return data[pos]
	}
	return 0xFF
}

// byteIn is BYTEIN of figure C.19.
func (d *mqDecoder) byteIn() {
	next := mqByte(d.data, d.pos+1)
	switch {
	case mqByte(d.data, d.pos) != 0xFF:
		d.pos++
		d.c += uint32(next) << 8
		d.count = 8
	case next > 0x8F:
		// A marker: stay in front of it and feed ones.
		d.c += 0xFF00
		d.count = 8
	default:
		d.pos++
		d.c += uint32(next) << 9
		d.count = 7
	}
}

// decode returns the next symbol in a context (DECODE, figure C.15).
func (d *mqDecoder) decode(context *mqState) uint32 {
	state := *context & 127
	e := &mqTable[state]
	symbol := uint32(state & 1)
	d.a -= e.qe
	if d.c>>16 >= e.qe {
		d.c -= e.qe << 16
		if d.a&0x8000 != 0 {
			return symbol
		}
		// MPS_EXCHANGE, figure C.16.
		if d.a < e.qe {
			symbol ^= 1
			*context = e.afterLPS
		} else {
			*context = e.afterMPS
		}
	} else {
		// LPS_EXCHANGE, figure C.17.
		if d.a < e.qe {
			*context = e.afterMPS
		} else {
			symbol ^= 1
			*context = e.afterLPS
		}
		d.a = e.qe
	}
	// RENORMD, figure C.18.
	for {
		if d.count == 0 {
			d.byteIn()
		}
		d.a <<= 1
		d.c <<= 1
		d.count--
		if d.a&0x8000 != 0 {
			return symbol
		}
	}
}
