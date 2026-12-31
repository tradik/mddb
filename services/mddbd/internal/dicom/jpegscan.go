package dicom

// jpegScan decodes the only scan of a lossless JPEG stream (ITU-T T.81 annex H)
// row by row. One row of samples is all it keeps.
type jpegScan struct {
	bits      jpegBits
	table     *huffmanTable
	predictor int
	// origin predicts the first sample of the image and of a restart interval:
	// half the range left by the point transform (T.81 section H.1.2.1).
	origin int
	// line is the last row decoded, before the point transform is undone.
	line []uint16
	// restartRows is the restart interval in rows, 0 for none.
	restartRows, row int
}

// jpegRows starts decoding a lossless JPEG stream. The samples stand for the
// allocated cells of native pixels: Pixel Representation decides on their sign.
func (p *pixelStore) jpegRows(stream []byte) (rowReader, error) {
	h, coded, err := readJPEGHeader(stream, p.layout)
	if err != nil {
		return nil, err
	}
	// A sample takes one bit at least; a stream too short for the frame is
	// refused before anything is decoded.
	if int64(len(coded))*8 < int64(p.layout.framePixels()) {
		return nil, errJPEG
	}
	s := &jpegScan{
		bits:        jpegBits{data: coded},
		table:       h.table,
		predictor:   h.predictor,
		origin:      1 << (h.precision - h.transform) >> 1,
		line:        make([]uint16, p.layout.columns),
		restartRows: h.interval / p.layout.columns,
	}
	return func(dst []uint16) error {
		if err := s.next(); err != nil {
			return err
		}
		// The point transform divided by a power of two (T.81 section A.4).
		for x, sample := range s.line {
			dst[x] = p.layout.code(sample << h.transform)
		}
		return nil
	}, nil
}

// next decodes a row into line. The first row, also after a restart, is
// predicted from the left only (T.81 section H.1.2.1).
func (s *jpegScan) next() error {
	first := s.row == 0
	if s.restartRows > 0 && s.row > 0 && s.row%s.restartRows == 0 {
		if err := s.bits.restart(s.row/s.restartRows - 1); err != nil {
			return err
		}
		first = true
	}
	s.row++
	if first {
		return s.decode(s.origin, 1)
	}
	return s.decode(int(s.line[0]), s.predictor)
}

// decode replaces line by the row below it. start predicts its first sample,
// the predictor all others. Sums are taken modulo 65536 (T.81 section H.2.2).
func (s *jpegScan) decode(start, predictor int) error {
	prediction, left, aboveLeft := start, 0, 0
	for x, sample := range s.line {
		above := int(sample)
		if x > 0 {
			prediction = predict(predictor, left, above, aboveLeft)
		}
		difference, err := s.bits.difference(s.table)
		if err != nil {
			return err
		}
		left, aboveLeft = (prediction+difference)&0xFFFF, above
		s.line[x] = uint16(left)
	}
	return nil
}

// predict is T.81 table H.1: a is the sample to the left, b the one above, c the
// one above to the left.
func predict(selection, a, b, c int) int {
	switch selection {
	case 1:
		return a
	case 2:
		return b
	case 3:
		return c
	case 4:
		return a + b - c
	case 5:
		return a + (b-c)>>1
	case 6:
		return b + (a-c)>>1
	default:
		return (a + b) >> 1
	}
}
