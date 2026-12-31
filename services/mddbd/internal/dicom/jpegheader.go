package dicom

import (
	"encoding/binary"
	"fmt"
)

// Markers of a JPEG stream (ITU-T T.81 table B.1), without the 0xFF before them.
const (
	jpegTEM  = 0x01
	jpegSOF0 = 0xC0
	jpegSOF3 = 0xC3 // lossless, sequential, Huffman coded
	jpegDHT  = 0xC4
	jpegSOFn = 0xCF
	jpegRST0 = 0xD0
	jpegSOI  = 0xD8
	jpegEOI  = 0xD9
	jpegSOS  = 0xDA
	jpegDRI  = 0xDD
)

// maxPredictor is the last of the selection values in T.81 table H.1. Value 0
// belongs to hierarchical streams, which are not decoded.
const maxPredictor = 7

var (
	errJPEG         = fmt.Errorf("%w: broken JPEG stream", ErrPixelData)
	errJPEGMismatch = fmt.Errorf("%w: the JPEG header disagrees with the attributes", ErrPixelData)
)

// jpegHeader collects what the marker segments before the entropy-coded data say.
type jpegHeader struct {
	layout    layout
	precision int
	component byte
	// interval is the restart interval in samples, 0 for none.
	interval int
	// tables holds the four Huffman table specifications, unpacked when used.
	tables    [4]huffmanSpec
	table     *huffmanTable
	predictor int
	transform int
}

// readJPEGHeader reads up to and including the scan header (T.81 section B.2)
// and returns the entropy-coded data after it.
func readJPEGHeader(data []byte, l layout) (*jpegHeader, []byte, error) {
	if len(data) < 2 || data[0] != 0xFF || data[1] != jpegSOI {
		return nil, nil, errJPEG
	}
	h := &jpegHeader{layout: l}
	for data = data[2:]; ; {
		marker, body, rest, err := jpegSegment(data)
		if err != nil {
			return nil, nil, err
		}
		if err := h.segment(marker, body); err != nil {
			return nil, nil, err
		}
		if marker == jpegSOS {
			return h, rest, nil
		}
		data = rest
	}
}

// jpegSegment splits off the next marker segment. A marker may be preceded by
// any number of 0xFF fill bytes; the length counts itself (T.81 section B.1.1).
func jpegSegment(data []byte) (marker byte, body, rest []byte, err error) {
	at := 0
	for at < len(data) && data[at] == 0xFF {
		at++
	}
	if at == 0 || len(data)-at < 3 {
		return 0, nil, nil, errJPEG
	}
	marker = data[at]
	if marker <= jpegTEM || marker >= jpegRST0 && marker <= jpegEOI {
		return 0, nil, nil, errJPEG
	}
	data = data[at+1:]
	size := int(binary.BigEndian.Uint16(data))
	if size < 2 || size > len(data) {
		return 0, nil, nil, errJPEG
	}
	return marker, data[2:size], data[size:], nil
}

func (h *jpegHeader) segment(marker byte, body []byte) error {
	switch {
	case marker == jpegSOF3:
		return h.frame(body)
	case marker == jpegDHT:
		return h.huffman(body)
	case marker == jpegDRI:
		if len(body) != 2 {
			return errJPEG
		}
		h.interval = int(binary.BigEndian.Uint16(body))
		return nil
	case marker == jpegSOS:
		return h.scan(body)
	case marker >= jpegSOF0 && marker <= jpegSOFn:
		// Another process than the transfer syntax announces.
		return ErrUnsupportedTransferSyntax
	default:
		return nil // comments, application data
	}
}

// frame reads the frame header (T.81 section B.2.2) and holds it against the
// attributes: nothing is ever sized by the JPEG header. The precision may exceed
// Bits Stored, as some encoders code the whole allocated cell; it must cover the
// stored bits.
func (h *jpegHeader) frame(body []byte) error {
	if h.precision != 0 || len(body) < 6 || len(body) != 6+3*int(body[5]) {
		return errJPEG
	}
	if body[5] != 1 {
		return fmt.Errorf("%w: more than one JPEG component", ErrUnsupportedPixelFormat)
	}
	l := h.layout
	h.precision = int(body[0])
	h.component = body[6]
	if int(binary.BigEndian.Uint16(body[1:])) != l.rows ||
		int(binary.BigEndian.Uint16(body[3:])) != l.columns ||
		h.precision < max(2, l.stored+l.shift) || h.precision > l.allocated {
		return errJPEGMismatch
	}
	return nil
}

// huffman reads one or more table specifications (T.81 section B.2.4.2). Lossless
// coding uses table class 0 only.
func (h *jpegHeader) huffman(body []byte) error {
	for len(body) > 0 {
		id := int(body[0])
		if id >= len(h.tables) || len(body) < 1+huffmanMaxLength {
			return errJPEG
		}
		spec := huffmanSpec{counts: body[1 : 1+huffmanMaxLength]}
		codes := 0
		for _, n := range spec.counts {
			codes += int(n)
		}
		body = body[1+huffmanMaxLength:]
		if codes > len(body) {
			return errJPEG
		}
		spec.symbols, body = body[:codes], body[codes:]
		h.tables[id] = spec
	}
	return nil
}

// scan reads the scan header (T.81 section B.2.3), where lossless coding reuses
// Ss for the predictor and Al for the point transform.
func (h *jpegHeader) scan(body []byte) error {
	if h.precision == 0 || len(body) != 6 || body[0] != 1 || body[1] != h.component {
		return errJPEG
	}
	id := int(body[2] >> 4)
	h.predictor = int(body[3])
	h.transform = int(body[5] & 0x0F)
	if id >= len(h.tables) || h.predictor < 1 || h.predictor > maxPredictor || h.transform >= h.precision {
		return errJPEG
	}
	// T.81 section H.1.1: a restart interval consists of whole rows.
	if h.interval%h.layout.columns != 0 {
		return errJPEG
	}
	var err error
	h.table, err = h.tables[id].build()
	return err
}
