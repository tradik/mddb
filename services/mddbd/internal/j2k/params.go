package j2k

import (
	"encoding/binary"
	"math"
)

// sizParams is the SIZ marker segment (Annex A.5.1): the image and tile grid.
type sizParams struct {
	image     rect
	tiles     rect // the first tile, not clipped to the image
	columns   int  // tiles per row
	count     int
	precision int
}

// grid32 reads a coordinate of the reference grid.
func grid32(b []byte) int { return int(binary.BigEndian.Uint32(b)) }

func parseSIZ(b []byte, want Format) (sizParams, error) {
	if len(b) < 36 {
		return sizParams{}, malformed("SIZ is too short")
	}
	// The two highest bits announce extensions of Part 2 and of Part 15.
	if b[0]&0xC0 != 0 {
		return sizParams{}, unsupported("extended capabilities")
	}
	if binary.BigEndian.Uint16(b[34:]) != 1 || len(b) != 39 {
		return sizParams{}, unsupported("more than one component")
	}
	if b[37] != 1 || b[38] != 1 {
		return sizParams{}, unsupported("a subsampled component")
	}
	s := sizParams{
		image:     rect{grid32(b[10:]), grid32(b[14:]), grid32(b[2:]), grid32(b[6:])},
		precision: int(b[36]&0x7F) + 1,
	}
	if s.image.width() != want.Width || s.image.height() != want.Height || s.image.empty() {
		return sizParams{}, mismatch("size")
	}
	if s.precision != want.Precision || s.precision > maxPrecision {
		return sizParams{}, mismatch("precision")
	}
	if (b[36]&0x80 != 0) != want.Signed {
		return sizParams{}, mismatch("signedness")
	}
	width, height := grid32(b[18:]), grid32(b[22:])
	x0, y0 := grid32(b[26:]), grid32(b[30:])
	s.tiles = rect{x0, y0, x0 + width, y0 + height}
	// The first tile holds the first pixel (equations B-3 and B-4).
	if s.tiles.intersect(rect{s.image.x0, s.image.y0, math.MaxInt, math.MaxInt}).empty() ||
		x0 > s.image.x0 || y0 > s.image.y0 {
		return sizParams{}, malformed("the tiles miss the image")
	}
	s.columns = (s.image.x1 - x0 + width - 1) / width
	s.count = s.columns * ((s.image.y1 - y0 + height - 1) / height)
	return s, nil
}

// tile is the area of a tile on the reference grid (equations B-7 to B-10).
func (s *sizParams) tile(index int) rect {
	x := index % s.columns * s.tiles.width()
	y := index / s.columns * s.tiles.height()
	return rect{s.tiles.x0 + x, s.tiles.y0 + y, s.tiles.x1 + x, s.tiles.y1 + y}.intersect(s.image)
}

// Code-block styles (table A.19).
const (
	styleBypass  = 1 << iota // later passes are stored as raw bits
	styleReset               // contexts start anew with every pass
	styleTermAll             // every pass is a codeword segment of its own
	styleCausal              // no context reaches into the next stripe
	stylePredict             // predictable termination; decodes as usual
	styleSymbols             // a check symbol follows every cleanup pass
	styleUnknown             // from here on: not defined by Part 1
)

const (
	maxLevels    = 32
	maxBlockSide = 10 // exponents: a side of 4 to 1024 samples,
	maxBlockArea = 12 // and an area of up to 4096
	fullPrecinct = 15
)

// codingParams is what COD and COC set (Annexes A.6.1 and A.6.2).
type codingParams struct {
	sop, eph    bool
	progression int
	layers      int

	levels               int
	blockX, blockY       int // exponents of the code-block size
	style                int
	precinctX, precinctY []int // exponents per resolution level, nil for the maximum
}

func (c *codingParams) parseCOD(b []byte) error {
	if len(b) < 10 {
		return malformed("COD is too short")
	}
	c.sop, c.eph = b[0]&2 != 0, b[0]&4 != 0
	c.progression = int(b[1])
	c.layers = int(binary.BigEndian.Uint16(b[2:]))
	if c.progression > progressionCPRL || c.layers == 0 {
		return malformed("COD holds an invalid value")
	}
	// b[4], the component transform, means nothing for a single component.
	return nil
}

// parseStyle reads the part COD and COC have in common (table A.20).
func (c *codingParams) parseStyle(b []byte, precincts bool) error {
	if len(b) < 5 {
		return malformed("the coding style is too short")
	}
	c.levels = int(b[0])
	c.blockX, c.blockY = int(b[1])+2, int(b[2])+2
	c.style = int(b[3])
	if c.levels > maxLevels || c.blockX > maxBlockSide || c.blockY > maxBlockSide || c.blockX+c.blockY > maxBlockArea {
		return malformed("the coding style holds an invalid value")
	}
	if c.style >= styleUnknown {
		return unsupported("a code-block style")
	}
	if b[4] != 1 {
		return unsupported("the irreversible wavelet")
	}
	c.precinctX, c.precinctY = nil, nil
	if !precincts {
		return nil
	}
	sizes := b[5:]
	if len(sizes) != c.levels+1 {
		return malformed("wrong number of precinct sizes")
	}
	for r, size := range sizes {
		x, y := int(size&15), int(size>>4)
		// Above the lowest level a precinct is halved to give its subbands'.
		if r > 0 && (x == 0 || y == 0) {
			return malformed("a precinct is too small")
		}
		c.precinctX, c.precinctY = append(c.precinctX, x), append(c.precinctY, y)
	}
	return nil
}

// precinct returns the exponents of the precinct size of a resolution level.
func (c *codingParams) precinct(resolution int) (x, y int) {
	if c.precinctX == nil {
		return fullPrecinct, fullPrecinct
	}
	return c.precinctX[resolution], c.precinctY[resolution]
}

// quantParams is what QCD and QCC set for a reversible transform: the exponent
// of every subband (Annex A.6.4, table A.29).
type quantParams struct {
	guard     int
	exponents []byte
}

func parseQuant(b []byte) (quantParams, error) {
	if len(b) < 2 {
		return quantParams{}, malformed("the quantization is too short")
	}
	if b[0]&0x1F != 0 {
		return quantParams{}, unsupported("quantized coefficients")
	}
	return quantParams{guard: int(b[0] >> 5), exponents: b[1:]}, nil
}

// maxPlanes leaves one bit of a 32-bit coefficient for the sign.
const maxPlanes = 31

// planes is the number of magnitude bit-planes of a subband (equation E-2).
func (q *quantParams) planes(subband int) (int, error) {
	if subband >= len(q.exponents) {
		return 0, malformed("a subband has no exponent")
	}
	n := q.guard + int(q.exponents[subband]>>3) - 1
	if n > maxPlanes {
		return 0, unsupported("more than 31 bit-planes")
	}
	return max(n, 0), nil
}
