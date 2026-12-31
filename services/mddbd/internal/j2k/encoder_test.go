package j2k

import "encoding/binary"

// picture is a test image with the options to encode it with.
type picture struct {
	Format
	// samples are in the form Decode returns.
	samples []uint16

	x0, y0               int // place on the reference grid
	tileWidth            int // zero for a single tile
	tileHeight           int
	levels, style        int
	blockX, blockY       int // exponents, 6 when zero
	precincts            []byte
	progression, layers  int
	tileParts            int
	sop, eph             bool
	mainExtra, tileExtra []byte // marker segments to add to the headers
}

func be16(v int) []byte { return binary.BigEndian.AppendUint16(nil, uint16(v)) } // #nosec G115 -- small numbers of a test image
func be32(v int) []byte { return binary.BigEndian.AppendUint32(nil, uint32(v)) } // #nosec G115 -- small numbers of a test image

// markerSegment writes a marker with its parameters.
func markerSegment(marker int, parts ...[]byte) []byte {
	var body []byte
	for _, p := range parts {
		body = append(body, p...)
	}
	return append(append(be16(marker), be16(len(body)+2)...), body...)
}

func (p *picture) siz() []byte {
	width, height := p.tileWidth, p.tileHeight
	if width == 0 {
		width, height = p.x0+p.Width, p.y0+p.Height
	}
	depth := byte(p.Precision - 1) // #nosec G115 -- small numbers of a test image
	if p.Signed {
		depth |= 0x80
	}
	return markerSegment(markerSIZ, be16(0), be32(p.x0+p.Width), be32(p.y0+p.Height), be32(p.x0), be32(p.y0),
		be32(width), be32(height), be32(0), be32(0), be16(1), []byte{depth, 1, 1})
}

// styleBytes are the parameters COD and COC share.
func (p *picture) styleBytes() []byte {
	x, y := p.blockX, p.blockY
	if x == 0 {
		x, y = 6, 6
	}
	return append([]byte{byte(p.levels), byte(x - 2), byte(y - 2), byte(p.style), 1}, p.precincts...) // #nosec G115 -- small numbers of a test image
}

func (p *picture) cod() []byte {
	flags := byte(0)
	for i, set := range []bool{p.precincts != nil, p.sop, p.eph} {
		if set {
			flags |= 1 << i
		}
	}
	return markerSegment(markerCOD, []byte{flags, byte(p.progression)}, be16(max(p.layers, 1)), []byte{0}, p.styleBytes()) // #nosec G115 -- small numbers of a test image
}

// qcd leaves two bit-planes more than the transform can fill.
func (p *picture) qcd() []byte {
	exponents := []byte{2 << 5, byte(p.Precision+1) << 3} // #nosec G115 -- small numbers of a test image
	for range p.levels {
		exponents = append(exponents, byte(p.Precision+2)<<3, byte(p.Precision+2)<<3, byte(p.Precision+3)<<3) // #nosec G115 -- small numbers of a test image
	}
	return markerSegment(markerQCD, exponents)
}

func (p *picture) encode() []byte {
	out := append(append(append(be16(markerSOC), p.siz()...), p.cod()...), p.qcd()...)
	out = append(out, p.mainExtra...)
	// The decoder's own header parser and geometry lay out the tiles.
	s := &stream{}
	var err error
	if s.siz, err = parseSIZ(p.siz()[4:], p.Format); err != nil {
		panic(err)
	}
	var h header
	if _, err := h.read(&parser{data: append(append(p.cod(), p.qcd()...), be16(markerSOD)...)}, markerSOD); err != nil {
		panic(err)
	}
	for i := range s.siz.count {
		packets := p.encodeTile(s, &h, i)
		parts := max(p.tileParts, 1)
		for part := range parts {
			var body []byte
			for _, packet := range packets[len(packets)*part/parts : len(packets)*(part+1)/parts] {
				body = append(body, packet...)
			}
			extra := p.tileExtra
			if part > 0 {
				extra = nil
			}
			length := 12 + len(extra) + 2 + len(body)
			out = append(out, markerSegment(markerSOT, be16(i), be32(length), []byte{byte(part), byte(parts)})...) // #nosec G115 -- small numbers of a test image
			out = append(append(append(out, extra...), be16(markerSOD)...), body...)
		}
	}
	return append(out, be16(markerEOC)...)
}

// encodeTile returns the packets of a tile.
func (p *picture) encodeTile(s *stream, h *header, index int) [][]byte {
	d := &tileDecoder{area: s.siz.tile(index), coding: &h.coding}
	if err := d.layOut(&h.quant, 1<<30); err != nil {
		panic(err)
	}
	width := d.area.width()
	plane := make([]int32, width*d.area.height())
	for i := range plane {
		x, y := d.area.x0-p.x0+i%width, d.area.y0-p.y0+i/width
		plane[i] = int32(p.samples[y*p.Width+x]) - 1<<(p.Precision-1)
	}
	for r := len(d.resolutions) - 1; r > 0; r-- {
		forward(plane, width, d.resolutions[r].rect)
	}
	w := &packetWriter{d: d, plane: plane, stride: width, sop: p.sop, eph: p.eph, precincts: map[[2]int]*precinctWriter{}}
	if err := d.eachPacket(w.write); err != nil {
		panic(err)
	}
	return w.packets
}

// forward is the 5/3 analysis (Annex F.4), sample by sample.
func forward(plane []int32, stride int, area rect) {
	line := func(at, step, n, first int) {
		x := make([]int32, n)
		for i := range x {
			x[i] = plane[at+i*step]
		}
		if n == 1 {
			plane[at] <<= first
			return
		}
		for i := 1 - first; i < n; i += 2 {
			left, right := neighbours(i, n)
			x[i] -= (x[left] + x[right]) >> 1
		}
		for i := first; i < n; i += 2 {
			left, right := neighbours(i, n)
			x[i] += (x[left] + x[right] + 2) >> 2
		}
		low := (n + 1 - first) / 2
		for i, v := range x {
			if (i+first)%2 == 0 {
				plane[at+i/2*step] = v
			} else {
				plane[at+(low+i/2)*step] = v
			}
		}
	}
	for x := range area.width() {
		line(x, stride, area.height(), area.y0&1)
	}
	for y := range area.height() {
		line(y*stride, 1, area.width(), area.x0&1)
	}
}
