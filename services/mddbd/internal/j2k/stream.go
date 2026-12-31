package j2k

import (
	"bytes"
	"encoding/binary"
)

// Markers (table A.1).
const (
	markerSOC = 0xFF4F
	markerSIZ = 0xFF51
	markerCOD = 0xFF52
	markerCOC = 0xFF53
	markerTLM = 0xFF55
	markerPLM = 0xFF57
	markerPLT = 0xFF58
	markerQCD = 0xFF5C
	markerQCC = 0xFF5D
	markerCRG = 0xFF63
	markerCOM = 0xFF64
	markerSOT = 0xFF90
	markerSOD = 0xFF93
	markerEOC = 0xFFD9
)

// stream is a parsed codestream: all headers read, packets not yet.
type stream struct {
	siz   sizParams
	tiles []tileStream
}

// tileStream is a tile with the packets of its tile-parts joined.
type tileStream struct {
	header
	parts   int
	packets []byte
}

// parser steps through the marker segments (Annex A).
type parser struct {
	data []byte
	pos  int
}

func (p *parser) marker() (int, error) {
	if len(p.data)-p.pos < 2 {
		return 0, errTruncated
	}
	m := int(binary.BigEndian.Uint16(p.data[p.pos:]))
	p.pos += 2
	return m, nil
}

// segment returns the parameters that follow a marker.
func (p *parser) segment() ([]byte, error) {
	if len(p.data)-p.pos < 2 {
		return nil, errTruncated
	}
	length := int(binary.BigEndian.Uint16(p.data[p.pos:]))
	if length < 2 {
		return nil, malformed("a marker segment without a length")
	}
	if length > len(p.data)-p.pos {
		return nil, errTruncated
	}
	b := p.data[p.pos+2 : p.pos+length]
	p.pos += length
	return b, nil
}

func parseStream(data []byte, want Format) (*stream, error) {
	p := &parser{data: data}
	if m, err := p.marker(); err != nil || m != markerSOC {
		return nil, malformed("it does not start with SOC")
	}
	if m, err := p.marker(); err != nil || m != markerSIZ {
		return nil, malformed("SIZ is not the first marker segment")
	}
	b, err := p.segment()
	if err != nil {
		return nil, err
	}
	s := &stream{}
	if s.siz, err = parseSIZ(b, want); err != nil {
		return nil, err
	}
	// Every tile takes a SOT marker segment at least.
	if s.siz.count > len(data)/sotLength {
		return nil, malformed("there are more tiles than data")
	}
	var main header
	last, err := main.read(p, markerSOT)
	if err != nil {
		return nil, err
	}
	s.tiles = make([]tileStream, s.siz.count)
	for ; last == markerSOT; last, err = p.marker() {
		if err := s.readTilePart(p, main); err != nil {
			return nil, err
		}
	}
	if err != nil {
		return nil, err
	}
	if last != markerEOC {
		return nil, malformed("unexpected marker after a tile-part")
	}
	return s, nil
}

// sotLength is the size of SOT with its marker.
const sotLength = 12

// readTilePart reads one tile-part, whose SOT marker has been taken
// (Annex A.4.2).
func (s *stream) readTilePart(p *parser, main header) error {
	start := p.pos - 2
	b, err := p.segment()
	if err != nil {
		return err
	}
	if len(b) != sotLength-4 {
		return malformed("SOT has the wrong length")
	}
	index, part := int(binary.BigEndian.Uint16(b)), int(b[6])
	if index >= len(s.tiles) || part != s.tiles[index].parts {
		return malformed("a tile-part out of order")
	}
	t := &s.tiles[index]
	if part == 0 {
		t.header = main.forTile()
	}
	t.parts++
	end := start + int(binary.BigEndian.Uint32(b[2:]))
	if end == start {
		// Length zero: the last tile-part, up to the end of the codestream.
		if end = bytes.LastIndex(p.data, []byte{markerEOC >> 8, markerEOC & 0xFF}); end < p.pos {
			return errTruncated
		}
	}
	if end > len(p.data) || end < start {
		return errTruncated
	}
	if _, err := t.read(p, markerSOD); err != nil {
		return err
	}
	if p.pos > end {
		return malformed("a tile-part is shorter than its header")
	}
	body := p.data[p.pos:end]
	p.pos = end
	if part == 0 {
		// Without spare capacity, so that a second part does not overwrite
		// the input.
		t.packets = body[:len(body):len(body)]
		return nil
	}
	t.packets = append(t.packets, body...)
	return nil
}
