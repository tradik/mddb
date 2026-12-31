package dicom

import (
	"bufio"
	"bytes"
	"compress/flate"
	"errors"
	"io"
)

const (
	readBufferSize = 16 << 10
	// chunkSize is how much of a value is allocated at a time. As a multiple of
	// 2 and of 3 it never splits a 16-bit cell or a pair of packed 12-bit ones.
	chunkSize = 3 << 18
)

// source reads the input forward only, counting bytes against a cap.
type source struct {
	r   *bufio.Reader
	pos int64
	max int64
}

func newSource(r io.Reader, limit int64) *source {
	return &source{r: bufio.NewReaderSize(r, readBufferSize), max: limit}
}

// inflated continues with the rest of the input decompressed (PS3.5 section
// A.5: a raw RFC 1951 stream). The compressed side is capped too: empty deflate
// blocks consume input without ever producing output. wrap, when not nil, sees
// everything that is inflated.
func (s *source) inflated(limit int64, wrap func(io.Reader) io.Reader) *source {
	var r io.Reader = flate.NewReader(io.LimitReader(s.r, s.max-s.pos))
	if wrap != nil {
		r = wrap(r)
	}
	next := newSource(r, min(limit, s.max))
	next.pos = s.pos
	return next
}

// peek returns up to n of the next bytes; fewer when the input ends first.
func (s *source) peek(n int) ([]byte, error) {
	b, err := s.r.Peek(n)
	if errors.Is(err, io.EOF) {
		err = nil
	}
	return b, err
}

func (s *source) reserve(n int64) error {
	if n > s.max-s.pos {
		return ErrLimit
	}
	return nil
}

// read fills dst.
func (s *source) read(dst []byte) error {
	if err := s.reserve(int64(len(dst))); err != nil {
		return err
	}
	n, err := io.ReadFull(s.r, dst)
	s.pos += int64(n)
	return endedEarly(err)
}

// take returns the next n bytes in one piece.
func (s *source) take(n int64) ([]byte, error) {
	chunks, err := s.takeChunks(n)
	if len(chunks) == 1 {
		return chunks[0], err
	}
	return bytes.Join(chunks, nil), err
}

// takeChunks returns the next n bytes in pieces of chunkSize, the last one
// shorter. A piece is allocated when the one before it has arrived: a length the
// input does not back up costs at most one, and a value costs its own size.
func (s *source) takeChunks(n int64) ([][]byte, error) {
	if err := s.reserve(n); err != nil {
		return nil, err
	}
	var chunks [][]byte
	for ; n > 0; n -= chunkSize {
		chunk := make([]byte, min(n, chunkSize))
		if err := s.read(chunk); err != nil {
			return nil, err
		}
		chunks = append(chunks, chunk)
	}
	return chunks, nil
}

// skip steps over n bytes.
func (s *source) skip(n int64) error {
	if err := s.reserve(n); err != nil {
		return err
	}
	copied, err := io.CopyN(io.Discard, s.r, n)
	s.pos += copied
	return endedEarly(err)
}

func endedEarly(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return errTruncated
	}
	return err
}
