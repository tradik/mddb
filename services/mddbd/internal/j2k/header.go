package j2k

import "fmt"

// Precedence of the marker segments that set the same parameters: those of a
// tile win over the main header, and in each those of the component win over
// the default (Annexes A.6.1 to A.6.5).
const (
	rankDefault = iota + 1
	rankComponent
	rankTile // added to the other two
)

// header collects the parameters of the main header or of a tile.
type header struct {
	coding codingParams
	quant  quantParams
	// codingRank and quantRank say where the parameters came from, zero for
	// not yet; base is what this header adds to the ranks.
	codingRank, quantRank int
	base                  int
}

// forTile returns a copy for a tile to refine.
func (h header) forTile() header {
	h.base = rankTile
	return h
}

// read takes marker segments up to the given marker and returns that.
func (h *header) read(p *parser, until int) (int, error) {
	for {
		m, err := p.marker()
		if err != nil {
			return 0, err
		}
		if m == until {
			return m, h.complete()
		}
		b, err := p.segment()
		if err != nil {
			return 0, err
		}
		if err := h.apply(m, b); err != nil {
			return 0, err
		}
	}
}

func (h *header) complete() error {
	if h.coding.layers == 0 || h.quantRank == 0 {
		return malformed("COD or QCD is missing")
	}
	return nil
}

func (h *header) apply(marker int, b []byte) error {
	switch marker {
	case markerCOD:
		if err := h.coding.parseCOD(b); err != nil {
			return err
		}
		return h.setStyle(b[5:], b[0]&1 != 0, rankDefault)
	case markerCOC:
		if len(b) < 2 || b[0] != 0 {
			return malformed("COC for a missing component")
		}
		return h.setStyle(b[2:], b[1]&1 != 0, rankComponent)
	case markerQCD:
		return h.setQuant(b, rankDefault)
	case markerQCC:
		if len(b) < 1 || b[0] != 0 {
			return malformed("QCC for a missing component")
		}
		return h.setQuant(b[1:], rankComponent)
	case markerCOM, markerCRG, markerTLM, markerPLM, markerPLT:
		return nil // comments and lengths, not needed to decode
	default:
		// Among them RGN, POC, PPM and PPT, which change the decoding.
		return unsupported(fmt.Sprintf("marker %04X", marker))
	}
}

func (h *header) setStyle(b []byte, precincts bool, rank int) error {
	if rank += h.base; rank < h.codingRank {
		return nil
	}
	h.codingRank = rank
	return h.coding.parseStyle(b, precincts)
}

func (h *header) setQuant(b []byte, rank int) (err error) {
	if rank += h.base; rank < h.quantRank {
		return nil
	}
	h.quantRank = rank
	h.quant, err = parseQuant(b)
	return err
}
