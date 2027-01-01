package j2k

// Subband orientations, in the order the subbands of a level are coded.
const (
	bandLL = iota
	bandHL // high-pass across, low-pass down
	bandLH
	bandHH
)

// band is a subband of a tile (Annex B.5).
type band struct {
	rect
	orientation int
	planes      int // magnitude bit-planes
	// left and top place it in the plane of the tile: the low-pass part of
	// every level comes first in both directions.
	left, top int
}

// resolution is a resolution level of a tile with its precincts (Annex B.6).
type resolution struct {
	rect
	bands []band
	// The precinct grid: exponents of the size, the first one, and how many.
	expX, expY     int
	firstX, firstY int
	columns, rows  int
	precincts      []*precinct // nil until a packet has something for it
}

// tileDecoder decodes tiles one after the other and keeps its buffers.
type tileDecoder struct {
	area        rect
	coding      *codingParams
	resolutions []resolution
	blocks      int // code-blocks set up so far, over all tiles
	plane       []int32
	t1          blockDecoder
	wavelet     wavelet
}

// decode returns the samples of a tile before the level shift. The slice is
// valid until the next call.
func (d *tileDecoder) decode(s *stream, index int) ([]int32, error) {
	t := &s.tiles[index]
	if t.parts == 0 {
		return nil, malformed("a tile is missing")
	}
	d.area, d.coding = s.siz.tile(index), &t.coding
	if err := d.layOut(&t.quant, len(t.packets)); err != nil {
		return nil, err
	}
	if err := d.readPackets(t.packets); err != nil {
		return nil, err
	}
	size := d.area.width() * d.area.height()
	if cap(d.plane) < size {
		d.plane = make([]int32, size)
	}
	d.plane = d.plane[:size]
	clear(d.plane)
	if err := d.decodeBlocks(); err != nil {
		return nil, err
	}
	for r := 1; r < len(d.resolutions); r++ {
		d.wavelet.inverse(d.plane, d.area.width(), d.resolutions[r].rect)
	}
	return d.plane, nil
}

// layOut computes the resolution levels, subbands and precinct grids. size is
// that of all packets.
func (d *tileDecoder) layOut(q *quantParams, size int) error {
	levels := d.coding.levels
	d.resolutions = make([]resolution, levels+1)
	packets := 0
	for r := range d.resolutions {
		res := &d.resolutions[r]
		res.rect = d.area.reduce(levels-r, 0, 0)
		res.expX, res.expY = d.coding.precinct(r)
		res.firstX, res.firstY, res.columns, res.rows = res.cells(res.expX, res.expY)
		// Every packet takes a byte at least, so the data bounds the precincts.
		if packets += res.columns * res.rows * d.coding.layers; packets > size {
			return errTruncated
		}
		res.precincts = make([]*precinct, res.columns*res.rows)
		if err := d.layOutBands(r, q); err != nil {
			return err
		}
	}
	return nil
}

func (d *tileDecoder) layOutBands(r int, q *quantParams) error {
	res := &d.resolutions[r]
	first, last := bandLL, bandLL
	level := d.coding.levels
	var below rect
	if r > 0 {
		first, last = bandHL, bandHH
		level -= r - 1
		below = d.resolutions[r-1].rect
	}
	for o := first; o <= last; o++ {
		planes, err := q.planes(max(3*(r-1), 0) + o)
		if err != nil {
			return err
		}
		b := band{orientation: o, planes: planes}
		offsetX, offsetY := 0, 0
		if o&bandHL != 0 {
			offsetX, b.left = 1<<(level-1), below.width()
		}
		if o&bandLH != 0 {
			offsetY, b.top = 1<<(level-1), below.height()
		}
		b.rect = d.area.reduce(level, offsetX, offsetY)
		res.bands = append(res.bands, b)
	}
	return nil
}

// decodeBlocks runs the entropy decoder over every code-block with data.
func (d *tileDecoder) decodeBlocks() error {
	for r := range d.resolutions {
		res := &d.resolutions[r]
		for _, p := range res.precincts {
			if p == nil {
				continue
			}
			for i := range p.grids {
				if err := d.decodeGrid(&p.grids[i], res.bands[i].orientation); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// decodeGrid decodes the code-blocks of a subband in one precinct.
func (d *tileDecoder) decodeGrid(g *blockGrid, orientation int) error {
	stride := d.area.width()
	for k := range g.blocks {
		block := &g.blocks[k]
		if block.passes == 0 {
			continue
		}
		if err := d.t1.decode(block, orientation, d.coding.style); err != nil {
			return err
		}
		d.t1.store(d.plane[block.y*stride+block.x:], stride)
	}
	return nil
}
