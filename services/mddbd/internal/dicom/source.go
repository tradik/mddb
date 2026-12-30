package dicom

import (
	"bufio"
	"bytes"
	"compress/flate"
	"errors"
	"io"
)

const readBufferSize = 16 << 10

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
// blocks consume input without ever producing output.
func (s *source) inflated() *source {
	limited := io.LimitReader(s.r, s.max-s.pos)
	next := newSource(flate.NewReader(limited), s.max)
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

// take returns the next n bytes. The buffer grows with the data that arrives,
// so a length the input does not back up costs no memory.
func (s *source) take(n int64) ([]byte, error) {
	var buf bytes.Buffer
	err := s.copyTo(&buf, n)
	return buf.Bytes(), err
}

func (s *source) skip(n int64) error { return s.copyTo(io.Discard, n) }

func (s *source) copyTo(w io.Writer, n int64) error {
	if err := s.reserve(n); err != nil {
		return err
	}
	copied, err := io.CopyN(w, s.r, n)
	s.pos += copied
	return endedEarly(err)
}

func endedEarly(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return errTruncated
	}
	return err
}
