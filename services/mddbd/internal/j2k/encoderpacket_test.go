package j2k

import "math/bits"

// packetWriter codes the packets of a tile in the order it is asked for them.
type packetWriter struct {
	d         *tileDecoder
	plane     []int32
	stride    int
	sop, eph  bool
	precincts map[[2]int]*precinctWriter
	packets   [][]byte
}

type precinctWriter struct{ grids []gridWriter }

// gridWriter has the coded blocks of a subband in a precinct.
type gridWriter struct {
	blockGrid
	coded                 []encodedBlock
	inclusion, zeroPlanes *tagEncoder
}

// firstLayer lets some blocks begin in a later layer.
func firstLayer(block, layers int) int { return block % min(layers, 3) }

func (w *packetWriter) precinct(r, index int) *precinctWriter {
	key := [2]int{r, index}
	if p := w.precincts[key]; p != nil {
		return p
	}
	empty, err := w.d.newPrecinct(r, index)
	if err != nil {
		panic(err)
	}
	p := &precinctWriter{}
	for i, g := range empty.grids {
		band := w.d.resolutions[r].bands[i]
		out := gridWriter{blockGrid: g}
		var first, missing []int32
		for k := range g.blocks {
			b := &g.blocks[k]
			var coefficients []int32
			for y := range b.height {
				coefficients = append(coefficients, w.plane[(b.y+y)*w.stride+b.x:][:b.width]...)
			}
			c := encodeBlock(coefficients, b.width, b.height, band.planes, band.orientation, w.d.coding.style)
			b.lengthBits = 3
			out.coded = append(out.coded, c)
			missing = append(missing, int32(c.missing)) // #nosec G115 -- small numbers of a test image
			if c.passes == 0 {
				first = append(first, 1<<20) // never included
			} else {
				first = append(first, int32(firstLayer(k, w.d.coding.layers))) // #nosec G115 -- small numbers of a test image
			}
		}
		out.inclusion = newTagEncoder(g.columns, g.rows, first)
		out.zeroPlanes = newTagEncoder(g.columns, g.rows, missing)
		p.grids = append(p.grids, out)
	}
	w.precincts[key] = p
	return p
}

func (w *packetWriter) write(r, index, layer int) error {
	h := &bitWriter{}
	var body []byte
	p := w.precinct(r, index)
	some := false
	for _, g := range p.grids {
		for _, c := range g.coded {
			some = some || c.passes > 0
		}
	}
	if some {
		h.bit(1)
		for i := range p.grids {
			for k := range p.grids[i].blocks {
				body = append(body, p.grids[i].write(h, k, layer, w.d.coding.layers, w.d.coding.style)...)
			}
		}
	} else {
		h.bit(0)
	}
	var packet []byte
	if w.sop {
		packet = append(packet, 0xFF, 0x91, 0, 4, byte(len(w.packets)>>8), byte(len(w.packets))) // #nosec G115 -- small numbers of a test image
	}
	packet = append(packet, h.finish()...)
	if w.eph {
		packet = append(packet, markerEPH...)
	}
	w.packets = append(w.packets, append(packet, body...))
	return nil
}

// write codes what a block has for a layer and returns its bytes.
func (g *gridWriter) write(h *bitWriter, k, layer, layers, style int) []byte {
	b, c := &g.blocks[k], &g.coded[k]
	x, y := k%g.columns, k/g.columns
	start := firstLayer(k, layers)
	if !b.included {
		g.inclusion.below(h, x, y, int32(layer)+1) // #nosec G115 -- small numbers of a test image
		if c.passes == 0 || layer < start {
			return nil
		}
		b.included = true
		for limit := int32(1); limit <= int32(c.missing)+1; limit++ { // #nosec G115 -- small numbers of a test image
			g.zeroPlanes.below(h, x, y, limit)
		}
	}
	// The passes are spread evenly; a layer may bring none.
	upTo := c.passes * (layer + 1 - start) / (layers - start)
	passes := upTo - b.passes
	if layer == start && passes == 0 {
		passes = 1
	}
	if layer > start {
		if passes <= 0 {
			h.bit(0)
			return nil
		}
		h.bit(1)
	}
	writePassCount(h, passes)
	return g.writeLengths(h, b, c, passes, style)
}

func (g *gridWriter) writeLengths(h *bitWriter, b *codeBlock, c *encodedBlock, passes, style int) []byte {
	type piece struct{ passes, length int }
	var pieces []piece
	total := 0
	_ = b.extend(passes, style, func(i, n int) error {
		s := &b.segments[i]
		// The bytes of a segment may be cut anywhere between two layers.
		length := c.segments[i].length*s.passes/c.segments[i].passes - s.length
		s.length += length
		total += length
		pieces = append(pieces, piece{n, length})
		return nil
	})
	need := b.lengthBits
	for _, p := range pieces {
		need = max(need, bits.Len(uint(p.length))-bits.Len(uint(p.passes))+1)
	}
	for ; b.lengthBits < need; b.lengthBits++ {
		h.bit(1)
	}
	h.bit(0)
	for _, p := range pieces {
		h.bits(p.length, need+bits.Len(uint(p.passes))-1)
	}
	data := c.data[:total]
	c.data = c.data[total:]
	return data
}

// writePassCount writes the codeword of table B.4.
func writePassCount(h *bitWriter, n int) {
	n--
	for _, width := range []int{1, 1, 2, 5, 7} {
		v := min(n, 1<<width-1)
		h.bits(v, width)
		if n -= v; v < 1<<width-1 {
			return
		}
	}
}
