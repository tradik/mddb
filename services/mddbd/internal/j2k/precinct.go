package j2k

// precinct holds the code-blocks whose data a packet brings, per subband
// (Annex B.7).
type precinct struct{ grids []blockGrid }

// blockGrid is the part of a subband in a precinct.
type blockGrid struct {
	columns, rows int
	blocks        []codeBlock
	inclusion     tagTree // the layer in which a block first appears
	zeroPlanes    tagTree // how many of its bit-planes are missing
}

// codeBlock gathers the coded data of a block over the layers.
type codeBlock struct {
	x, y          int // place in the plane of the tile
	width, height int
	planes        int // bit-planes that are coded, zero until included
	included      bool
	lengthBits    int // Lblock of Annex B.10.7.1
	passes        int
	data          []byte
	segments      []segment
}

// segment is a codeword segment: passes decoded from one run of bytes.
type segment struct{ passes, length int }

// maxBlocks bounds the code-blocks of an image. At 64 by 64 samples each, the
// usual size, it allows for 4 gigapixels.
const maxBlocks = 1 << 20

// newPrecinct sets up a precinct of a resolution level, counted row by row.
func (d *tileDecoder) newPrecinct(r, index int) (*precinct, error) {
	res := &d.resolutions[r]
	x, y := res.firstX+index%res.columns, res.firstY+index/res.columns
	expX, expY := res.expX, res.expY
	if r > 0 {
		expX, expY = expX-1, expY-1
	}
	// A code-block is no larger than the precinct (equations B-17 and B-18).
	blockX, blockY := min(d.coding.blockX, expX), min(d.coding.blockY, expY)
	p := &precinct{grids: make([]blockGrid, len(res.bands))}
	for i := range res.bands {
		b := &res.bands[i]
		area := cell(x, y, expX, expY).intersect(b.rect)
		firstX, firstY, columns, rows := area.cells(blockX, blockY)
		if d.blocks += columns * rows; d.blocks > maxBlocks {
			return nil, unsupported("so many code-blocks")
		}
		g := &p.grids[i]
		g.columns, g.rows = columns, rows
		g.blocks = make([]codeBlock, 0, columns*rows)
		for k := range columns * rows {
			c := cell(firstX+k%columns, firstY+k/columns, blockX, blockY).intersect(area)
			g.blocks = append(g.blocks, codeBlock{
				x: b.left + c.x0 - b.x0, y: b.top + c.y0 - b.y0,
				width: c.width(), height: c.height(), planes: b.planes,
			})
		}
		g.inclusion, g.zeroPlanes = newTagTree(columns, rows), newTagTree(columns, rows)
	}
	return p, nil
}

// maxPassesIn returns how many more passes belong to the codeword segment that
// starts with the given pass (Annex D.4.2, table D.9). Passes count from zero,
// the cleanup pass of the first bit-plane.
func maxPassesIn(style, first int) int {
	const firstRaw = 10 // the first pass of the fifth bit-plane
	switch {
	case style&styleTermAll != 0:
		return 1
	case style&styleBypass == 0:
		return maxPasses
	case first < firstRaw:
		return firstRaw - first
	case isRaw(style, first):
		return 2
	default:
		return 1
	}
}

// isRaw says whether the selective arithmetic coding bypass applies to a pass:
// from the fifth bit-plane on to all but the cleanup pass.
func isRaw(style, pass int) bool {
	return style&styleBypass != 0 && pass >= 10 && pass%3 != 0
}

// extend adds passes to the block and reports how they fall into codeword
// segments: for each part, the segment and the number of its new passes.
func (b *codeBlock) extend(passes, style int, part func(segment, passes int) error) error {
	for passes > 0 {
		last := len(b.segments) - 1
		room := 0
		if last >= 0 {
			held := b.segments[last].passes
			room = maxPassesIn(style, b.passes-held) - held
		}
		if room == 0 {
			b.segments = append(b.segments, segment{})
			last++
			room = maxPassesIn(style, b.passes)
		}
		n := min(room, passes)
		b.segments[last].passes += n
		b.passes += n
		passes -= n
		if err := part(last, n); err != nil {
			return err
		}
	}
	return nil
}
