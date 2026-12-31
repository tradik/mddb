package j2k

import (
	"bytes"
	"math/bits"
)

// In-bit-stream markers around a packet header (Annex A.8).
var (
	markerSOP = []byte{0xFF, 0x91}
	markerEPH = []byte{0xFF, 0x92}
)

const sopLength = 6

// maxPasses is the largest number of passes a packet can add (table B.4).
const maxPasses = 164

// packetReader takes one packet after the other from the data of a tile.
type packetReader struct {
	*tileDecoder
	data []byte
	body []contribution // reused
}

// contribution is what a packet body adds to a code-block.
type contribution struct {
	block  *codeBlock
	length int
}

func (d *tileDecoder) readPackets(data []byte) error {
	r := &packetReader{tileDecoder: d, data: data}
	return d.eachPacket(r.read)
}

// read takes a packet: header, then body (Annexes B.9 and B.10).
func (r *packetReader) read(res, index, layer int) error {
	if r.coding.sop && len(r.data) >= sopLength && bytes.HasPrefix(r.data, markerSOP) {
		r.data = r.data[sopLength:]
	}
	header := &bitReader{data: r.data}
	r.body = r.body[:0]
	present, err := header.bit()
	if err == nil && present == 1 {
		err = r.readHeader(header, res, index, layer)
	}
	if err != nil {
		return err
	}
	end, err := header.finish()
	if err != nil {
		return err
	}
	r.data = r.data[end:]
	if r.coding.eph {
		if !bytes.HasPrefix(r.data, markerEPH) {
			return malformed("a packet header without an end mark")
		}
		r.data = r.data[len(markerEPH):]
	}
	for _, c := range r.body {
		if c.length > len(r.data) {
			return errTruncated
		}
		if c.block.data == nil {
			c.block.data = r.data[:c.length:c.length]
		} else {
			c.block.data = append(c.block.data, r.data[:c.length]...)
		}
		r.data = r.data[c.length:]
	}
	return nil
}

func (r *packetReader) readHeader(h *bitReader, res, index, layer int) error {
	p := r.resolutions[res].precincts[index]
	if p == nil {
		var err error
		if p, err = r.newPrecinct(res, index); err != nil {
			return err
		}
		r.resolutions[res].precincts[index] = p
	}
	for i := range p.grids {
		g := &p.grids[i]
		for k := range g.blocks {
			included, err := g.included(h, k, layer)
			if err == nil && included {
				err = r.readPasses(h, &g.blocks[k])
			}
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// included reads whether the packet has data for a code-block, and on its first
// time how many bit-planes are missing (Annexes B.10.4 and B.10.5).
func (g *blockGrid) included(h *bitReader, k, layer int) (bool, error) {
	b := &g.blocks[k]
	if b.included {
		bit, err := h.bit()
		return bit == 1, err
	}
	x, y := k%g.columns, k/g.columns
	in, err := g.inclusion.below(h, x, y, int32(layer)+1) // #nosec G115 -- at most 65535 layers
	if err != nil || !in {
		return false, err
	}
	b.included, b.lengthBits = true, 3
	for missing := int32(0); ; missing++ {
		known, err := g.zeroPlanes.below(h, x, y, missing+1)
		if err != nil || known {
			b.planes -= int(missing)
			return true, err
		}
		if int(missing) >= b.planes {
			return false, malformed("a code-block misses too many bit-planes")
		}
	}
}

// readPasses reads the number of new passes and the length of their data
// (Annexes B.10.6 and B.10.7).
func (r *packetReader) readPasses(h *bitReader, b *codeBlock) error {
	passes, err := passCount(h)
	if err != nil {
		return err
	}
	// The first bit-plane has only a cleanup pass.
	if b.passes+passes > max(3*b.planes-2, 0) {
		return malformed("too many coding passes")
	}
	for {
		more, err := h.bit()
		if err != nil {
			return err
		}
		if more == 0 {
			break
		}
		b.lengthBits++
	}
	total := 0
	err = b.extend(passes, r.coding.style, func(i, n int) error {
		width := b.lengthBits + bits.Len(uint(n)) - 1 // #nosec G115 -- n is positive
		if width > 32 {
			return malformed("a code-block is too long")
		}
		length, err := h.bits(width)
		b.segments[i].length += length
		total += length
		return err
	})
	r.body = append(r.body, contribution{b, total})
	return err
}

// passCount reads the codeword of table B.4.
func passCount(h *bitReader) (int, error) {
	count := 1
	// Each step adds a longer number; all ones in it lead to the next.
	for _, width := range []int{1, 1, 2, 5, 7} {
		n, err := h.bits(width)
		if err != nil {
			return 0, err
		}
		count += n
		if n != 1<<width-1 {
			break
		}
	}
	return count, nil
}
