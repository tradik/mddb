package dicom

import (
	"encoding/binary"
	"fmt"
)

// pixelStore keeps pixel data as the file has it; frames are decoded on demand.
type pixelStore struct {
	layout layout
	// native holds all frames, 16-bit cells in little-endian order.
	native nativePixels
	// coding says how fragments are compressed.
	coding pixelCoding
	// fragments holds one compressed stream per frame.
	fragments [][]byte
	// err is why there are no pixels to give out.
	err error
}

// nativePixels is uncompressed pixel data in chunks. Each but the last holds
// the given number of whole cells.
type nativePixels struct {
	chunks [][]byte
	cells  int
}

// rowReader yields the rows of one frame from the top, as codes. dst has the
// length of a row.
type rowReader func(dst []uint16) error

// readPixels handles the top-level Pixel Data element. Problems of the image
// itself are kept for the pixel methods; only a broken file fails.
func (d *decoder) readPixels(el element, syntax transferSyntax, mode PixelMode) error {
	d.inst.HasPixelData = el.length != 0
	store := &d.inst.pixels
	if d.inst.HasPixelData {
		store.coding = syntax.coding
		store.layout, store.err = d.pixelLayout(el, syntax)
	}
	switch {
	case mode != LoadPixels && store.err == nil:
		store.err = ErrNoPixelData
	case store.err != nil:
	case syntax.coding == codingRLE:
		return d.loadFragments(syntax.enc)
	case syntax.coding != codingNative:
		return d.loadFrames(syntax.enc)
	default:
		return d.loadNative(el, syntax.enc)
	}
	if mode == StopBeforePixels {
		return nil
	}
	return d.skipValue(el, syntax.enc, container{end: noEnd})
}

func (d *decoder) pixelLayout(el element, syntax transferSyntax) (layout, error) {
	if syntax.coding == codingUnsupported {
		return layout{}, ErrUnsupportedTransferSyntax
	}
	l, err := newLayout(&d.inst.Tech, d.limits.MaxPixels)
	if err != nil {
		return layout{}, err
	}
	if int64(l.framePixels()) > d.limits.MaxFramePixels {
		return layout{}, fmt.Errorf("%w: too many pixels in one image", ErrLimit)
	}
	if syntax.coding != codingNative {
		if syntax.coding == codingRLE && l.allocated == 12 {
			return layout{}, fmt.Errorf("%w: RLE with 12 bits allocated", ErrUnsupportedPixelFormat)
		}
		if !el.open() {
			return layout{}, fmt.Errorf("%w: compressed pixel data is not in fragments", ErrPixelData)
		}
		return l, nil
	}
	// An odd number of bytes is padded to an even one (PS3.5 section 8.1.1).
	size := l.nativeBytes()
	if el.open() || int64(el.length) != size+size%2 {
		return layout{}, errPixelLength
	}
	return l, nil
}

var errPixelLength = fmt.Errorf("%w: wrong length", ErrPixelData)

func (d *decoder) loadNative(el element, enc encoding) error {
	chunks, err := d.src.takeChunks(int64(el.length))
	if err != nil {
		return d.fail(el.tag, el.offset, err)
	}
	// Big-endian files swap the bytes of 16-bit words, also when a word holds
	// two 8-bit pixels; only OB is a plain byte stream (PS3.5 section 8.1.2).
	if enc.order == binary.BigEndian && (el.vr != vrOB || d.inst.pixels.layout.allocated > 8) {
		for _, data := range chunks {
			for i := 1; i < len(data); i += 2 {
				data[i-1], data[i] = data[i], data[i-1]
			}
		}
	}
	d.inst.pixels.native = nativePixels{chunks, chunkSize * 8 / d.inst.pixels.layout.allocated}
	return nil
}

var errFragments = fmt.Errorf("%w: the fragments do not match the frames", ErrPixelData)

// loadFragments keeps one fragment per frame: RLE does not split a frame (PS3.5
// section A.4.2).
func (d *decoder) loadFragments(enc encoding) error {
	store := &d.inst.pixels
	// PackBits at its worst spends one control byte per literal byte.
	maxFragment := rleHeaderSize + int64(store.layout.allocated/8)*2*int64(store.layout.framePixels())
	offsetTable := true
	err := d.walkFragments(enc, container{end: noEnd}, func(item element) error {
		size := int64(item.length)
		if offsetTable {
			offsetTable = false
			return d.src.skip(size)
		}
		if size > maxFragment || len(store.fragments) == store.layout.frames {
			store.err = errFragments
			return d.src.skip(size)
		}
		data, err := d.src.take(size)
		store.fragments = append(store.fragments, data)
		return err
	})
	if len(store.fragments) != store.layout.frames {
		store.err = errFragments
	}
	return err
}

// rows starts reading a frame, counted from zero.
func (p *pixelStore) rows(frame int) (rowReader, error) {
	if p.err != nil {
		return nil, p.err
	}
	if frame < 0 || frame >= p.layout.frames {
		return nil, fmt.Errorf("%w: there is no such frame", ErrInvalidOption)
	}
	switch p.coding {
	case codingRLE:
		return p.rleRows(p.fragments[frame])
	case codingJPEGLossless:
		return p.jpegRows(p.fragments[frame])
	case codingJPEG2000:
		return p.j2kRows(p.fragments[frame])
	default:
		return p.nativeRows(frame), nil
	}
}

func (p *pixelStore) nativeRows(frame int) rowReader {
	l, native := p.layout, p.native
	next := frame * l.framePixels()
	return func(dst []uint16) error {
		for len(dst) > 0 {
			data, at := native.chunks[next/native.cells], next%native.cells
			n := min(len(dst), native.cells-at)
			for i := range dst[:n] {
				dst[i] = l.code(nativeCell(data, at+i, l.allocated))
			}
			next += n
			dst = dst[n:]
		}
		return nil
	}
}

// nativeCell reads the n-th cell. Cells of 12 bits are packed without gaps, the
// first one in the low bits (PS3.5 section 8.1.1).
func nativeCell(data []byte, n, allocated int) uint16 {
	switch allocated {
	case 8:
		return uint16(data[n])
	case 16:
		return binary.LittleEndian.Uint16(data[2*n:])
	}
	at := n / 2 * 3
	if n%2 == 0 {
		return uint16(data[at]) | uint16(data[at+1]&0x0F)<<8
	}
	return uint16(data[at+1]>>4) | uint16(data[at+2])<<4
}

// eachRow calls visit with every row of a frame. The slice is reused.
func (p *pixelStore) eachRow(frame int, visit func(row int, codes []uint16) error) error {
	next, err := p.rows(frame)
	if err != nil {
		return err
	}
	codes := make([]uint16, p.layout.columns)
	for row := range p.layout.rows {
		if err := next(codes); err != nil {
			return err
		}
		if err := visit(row, codes); err != nil {
			return err
		}
	}
	return nil
}
