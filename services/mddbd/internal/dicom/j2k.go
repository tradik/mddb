package dicom

import (
	"errors"
	"fmt"

	"mddb/internal/j2k"
)

// j2kRows decodes a JPEG 2000 stream (PS3.5 section A.4.4). It has to describe
// the same image as the attributes do. Its samples are the stored bits of native
// pixels, so the rescale applies to them alike.
func (p *pixelStore) j2kRows(stream []byte) (rowReader, error) {
	l := p.layout
	codes, err := j2k.Decode(stream, j2k.Format{
		Width: l.columns, Height: l.rows, Precision: l.stored, Signed: l.signed,
	})
	if err != nil {
		// Transfer syntax .4.91 covers lossy streams as well as lossless ones;
		// which it is only shows here.
		reason := ErrPixelData
		if errors.Is(err, j2k.ErrUnsupported) {
			reason = ErrUnsupportedTransferSyntax
		}
		return nil, fmt.Errorf("%w: %w", reason, err)
	}
	return func(dst []uint16) error {
		codes = codes[copy(dst, codes):]
		return nil
	}, nil
}
