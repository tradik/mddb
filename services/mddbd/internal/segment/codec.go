package segment

import (
	"encoding/binary"
	"fmt"
	"sync"

	"github.com/klauspost/compress/zstd"
)

// Layout of an encoded slice, all fixed numbers little-endian:
//
//	0   4  magic "MSEG"
//	4   1  format version
//	5   3  reserved, zero
//	8   4  rows
//	12  4  columns
//	16  8  size of the decompressed runs
//	24  …  one zstd frame with a checksum
//
// The frame holds, for every row, the number of runs and for each run the
// distance from the end of the previous one (from column 0 for the first) and
// its length, all as unsigned varints.
const (
	sliceMagic       = "MSEG"
	sliceVersion     = 1
	sliceHeaderBytes = 24

	encoderWorkers = 4
	encoderWindow  = 1 << 20
)

// One encoder and one decoder serve the whole process; both are safe for
// concurrent use. They are built on first use, because most servers never
// store a mask.
var (
	sharedEncoder = sync.OnceValue(func() *zstd.Encoder {
		return must(zstd.NewWriter(nil,
			zstd.WithEncoderConcurrency(encoderWorkers),
			zstd.WithWindowSize(encoderWindow)))
	})
	sharedDecoder = sync.OnceValue(func() *zstd.Decoder {
		return must(zstd.NewReader(nil,
			zstd.WithDecoderConcurrency(0), // one worker per CPU
			// Output stops at the capacity of the destination: a frame that
			// inflates beyond the announced size fails.
			zstd.WithDecodeAllCapLimit(true)))
	})
)

// must is for constructors that fail only on wrong constant options.
func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

// maxRunBytes is an upper bound for the runs of one slice. The distances and
// lengths of a row add up to at most the number of columns, and a varint of
// value v takes at most 1 + v/128 bytes; there are at most columns + 1 of them
// and a count of up to 3 bytes.
func (l layout) maxRunBytes() uint64 {
	return uint64(l.rows) * uint64(l.columns+l.columns/128+4) // #nosec G115 -- Dims.validate keeps both positive
}

// EncodeSlice encodes one slice for storage. An empty slice and an index
// outside the volume give nil: there is nothing to store.
func (m *Mask) EncodeSlice(index int) []byte {
	p := m.at(index).orNil()
	if p == nil {
		return nil
	}
	raw := make([]byte, 0, 4*m.rows)
	var runs []Run
	for row := range m.rows {
		runs = m.appendRuns(runs[:0], p, row)
		raw = binary.AppendUvarint(raw, uint64(len(runs)))
		end := 0
		for _, run := range runs {
			raw = binary.AppendUvarint(raw, uint64(run.Start-end))     // #nosec G115 -- runs ascend
			raw = binary.AppendUvarint(raw, uint64(run.End-run.Start)) // #nosec G115 -- a run is not empty
			end = run.End
		}
	}
	out := make([]byte, 0, sliceHeaderBytes+len(raw)/2)
	out = append(out, sliceMagic...)
	out = append(out, sliceVersion, 0, 0, 0)
	out = binary.LittleEndian.AppendUint32(out, uint32(m.rows))    // #nosec G115 -- at most MaxDimension
	out = binary.LittleEndian.AppendUint32(out, uint32(m.columns)) // #nosec G115 -- at most MaxDimension
	out = binary.LittleEndian.AppendUint64(out, uint64(len(raw)))
	return sharedEncoder().EncodeAll(raw, out)
}

// DecodeSliceInto replaces one slice of the mask by an encoded one. Empty data
// is an empty slice, as EncodeSlice writes it; a stored chunk that went missing
// looks the same, so compare Count with the size stored beside the mask. The
// data does not say which slice it is. After an error the mask is unchanged.
func (m *Mask) DecodeSliceInto(data []byte, index int) error {
	if index < 0 || index >= len(m.planes) {
		return fmt.Errorf("%w: slice %d of %d", ErrOptions, index, len(m.planes))
	}
	if len(data) == 0 {
		m.planes[index] = nil
		return nil
	}
	size, err := m.parseHeader(data)
	if err != nil {
		return err
	}
	raw, err := sharedDecoder().DecodeAll(data[sliceHeaderBytes:], make([]byte, 0, size))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrCorruptMask, err)
	}
	if uint64(len(raw)) != size {
		return fmt.Errorf("%w: %d bytes of runs, expected %d", ErrCorruptMask, len(raw), size)
	}
	p, err := m.parseRuns(raw)
	if err != nil {
		return err
	}
	m.planes[index] = p
	return nil
}

// parseHeader checks the header and returns the size of the decompressed runs.
func (l layout) parseHeader(data []byte) (uint64, error) {
	if len(data) < sliceHeaderBytes {
		return 0, fmt.Errorf("%w: %d bytes is shorter than the header", ErrCorruptMask, len(data))
	}
	if string(data[:8]) != sliceMagic+string([]byte{sliceVersion, 0, 0, 0}) {
		return 0, fmt.Errorf("%w: wrong magic or version", ErrCorruptMask)
	}
	rows, columns := binary.LittleEndian.Uint32(data[8:]), binary.LittleEndian.Uint32(data[12:])
	if int64(rows) != int64(l.rows) || int64(columns) != int64(l.columns) {
		return 0, fmt.Errorf("%w: %d rows × %d columns, expected %d × %d",
			ErrCorruptMask, rows, columns, l.rows, l.columns)
	}
	size := binary.LittleEndian.Uint64(data[16:])
	if size > l.maxRunBytes() {
		return 0, fmt.Errorf("%w: %d bytes of runs is more than a slice can need", ErrCorruptMask, size)
	}
	return size, nil
}

// parseRuns builds the plane from decompressed runs. Only what EncodeSlice
// writes is accepted: runs that do not touch, and at least one.
func (l layout) parseRuns(raw []byte) (plane, error) {
	numbers := varints{data: raw}
	out := l.newPlane()
	found := false
	for row := range l.rows {
		end := 0
		for i := range numbers.next(l.columns) {
			gap := numbers.next(l.columns - end)
			length := numbers.next(l.columns - end - gap)
			if numbers.failed || length == 0 || (gap == 0 && i > 0) {
				return nil, fmt.Errorf("%w: wrong run in row %d", ErrCorruptMask, row)
			}
			l.setRun(out, row, end+gap, end+gap+length)
			end += gap + length
			found = true
		}
	}
	if numbers.failed || len(numbers.data) > 0 || !found {
		return nil, fmt.Errorf("%w: runs do not match the rows", ErrCorruptMask)
	}
	return out, nil
}

func (l layout) setRun(p plane, row, start, end int) {
	for column := start; column < end; column++ {
		l.set(p, row, column)
	}
}

// varints reads numbers until the first fault, then only zeros.
type varints struct {
	data   []byte
	failed bool
}

// next returns the next number, which must not be above limit.
func (v *varints) next(limit int) int {
	value, size := binary.Uvarint(v.data)
	if v.failed || size <= 0 || value > uint64(limit) { // #nosec G115 -- limits are not negative
		v.failed = true
		return 0
	}
	v.data = v.data[size:]
	return int(value) // #nosec G115 -- at most limit
}
