package volume

import (
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"sync"

	"github.com/klauspost/compress/zstd"
)

// encoderWorkers bounds the bands encoded at once. A worker holds more than a
// megabyte of tables for the life of the process and encodes far faster than
// the database can commit, so more of them would only use memory.
const encoderWorkers = 4

// One encoder and one decoder serve the whole process: EncodeAll and DecodeAll
// are safe for concurrent use, and each has a fixed set of workers, so further
// calls wait instead of using more memory. They are built on first use, because
// most servers never store an image.
var (
	sharedEncoder = sync.OnceValue(func() *zstd.Encoder {
		return must(zstd.NewWriter(nil,
			zstd.WithEncoderLevel(zstd.SpeedDefault),
			zstd.WithEncoderConcurrency(encoderWorkers),
			zstd.WithWindowSize(MaxBandBytes),
			// The header has a checksum of the raw values already.
			zstd.WithEncoderCRC(false)))
	})
	sharedDecoder = sync.OnceValue(func() *zstd.Decoder {
		return must(zstd.NewReader(nil,
			zstd.WithDecoderConcurrency(0), // one worker per CPU
			zstd.WithDecoderMaxMemory(MaxBandBytes),
			zstd.WithDecoderMaxWindow(MaxBandBytes),
			// Output stops at the capacity of the destination, which is the
			// exact raw size of the band: a frame that inflates further fails.
			zstd.WithDecodeAllCapLimit(true)))
	})
)

// scratchPool holds buffers for the raw or filtered form of one band.
var scratchPool = sync.Pool{New: func() any { return new([MaxBandBytes]byte) }}

var castagnoli = crc32.MakeTable(crc32.Castagnoli)

// must is for constructors that fail only on wrong constant options.
func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}
	return value
}

// EncodeBand encodes one band of whole rows. Every bit pattern survives, so
// signed values are passed as their two's-complement bits.
func EncodeBand(values []uint16, cols int) ([]byte, error) {
	rows, size, err := bandShape(values, cols)
	if err != nil {
		return nil, err
	}
	scratch := scratchPool.Get().(*[MaxBandBytes]byte)
	defer scratchPool.Put(scratch)
	raw := scratch[:size]
	putValues(raw, values)
	checksum := crc32.Checksum(raw, castagnoli)
	filter(raw, values, cols)

	out := make([]byte, 0, BandHeaderBytes+size/2)
	return sharedEncoder().EncodeAll(raw, appendHeader(out, cols, rows, checksum)), nil
}

// DecodeBand decodes a band the caller knows to have cols columns and rows
// rows. Any other band is refused.
func DecodeBand(data []byte, cols, rows int) ([]uint16, error) {
	if _, err := bandBytes(cols, rows); err != nil {
		return nil, err
	}
	values := make([]uint16, cols*rows)
	if err := DecodeBandInto(values, data, cols); err != nil {
		return nil, err
	}
	return values, nil
}

// DecodeBandInto is DecodeBand into the caller's memory, typically the part of
// a whole slice that the band covers; the length of dst sets the expected
// number of rows. After an error the content of dst is undefined.
func DecodeBandInto(dst []uint16, data []byte, cols int) error {
	rows, size, err := bandShape(dst, cols)
	if err != nil {
		return err
	}
	checksum, payload, err := parseHeader(data, cols, rows)
	if err != nil {
		return err
	}
	scratch := scratchPool.Get().(*[MaxBandBytes]byte)
	defer scratchPool.Put(scratch)
	raw, err := sharedDecoder().DecodeAll(payload, scratch[:0:size])
	if err != nil {
		return fmt.Errorf("%w: %w", ErrCorruptBand, err)
	}
	if len(raw) != size {
		return fmt.Errorf("%w: %d raw bytes, expected %d", ErrCorruptBand, len(raw), size)
	}
	unfilter(dst, raw, cols)
	putValues(raw, dst)
	if crc32.Checksum(raw, castagnoli) != checksum {
		return fmt.Errorf("%w: checksum does not match", ErrCorruptBand)
	}
	return nil
}

// bandShape returns the rows and the raw size of a band held in values.
func bandShape(values []uint16, cols int) (rows, size int, err error) {
	if cols < 1 || len(values)%cols != 0 {
		return 0, 0, fmt.Errorf("%w: %d values do not fill rows of %d columns", ErrInvalidSize, len(values), cols)
	}
	rows = len(values) / cols
	size, err = bandBytes(cols, rows)
	return rows, size, err
}

func putValues(raw []byte, values []uint16) {
	for i, value := range values {
		binary.LittleEndian.PutUint16(raw[i*bytesPerValue:], value)
	}
}

// filter writes values to out in the form that compresses best. Neighbouring
// rows are alike, so each value is replaced by its difference from the one a
// row above; the arithmetic wraps, which makes it exactly reversible. Zigzag
// then turns small differences of either sign into small numbers, and all low
// bytes go in front of all high bytes, which are nearly always zero.
func filter(out []byte, values []uint16, cols int) {
	low, high := out[:len(values)], out[len(values):]
	for i, value := range values {
		if i >= cols {
			value -= values[i-cols]
		}
		mapped := value<<1 ^ -(value >> 15)
		low[i], high[i] = byte(mapped&0xff), byte(mapped>>8)
	}
}

// unfilter undoes filter.
func unfilter(values []uint16, in []byte, cols int) {
	low, high := in[:len(values)], in[len(values):]
	for i := range values {
		mapped := uint16(low[i]) | uint16(high[i])<<8
		value := mapped>>1 ^ -(mapped & 1)
		if i >= cols {
			value += values[i-cols]
		}
		values[i] = value
	}
}
