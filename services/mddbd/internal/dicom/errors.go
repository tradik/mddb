package dicom

import (
	"errors"
	"fmt"
	"io"
)

// Errors a caller can test for with errors.Is.
var (
	// ErrNotDICOM: the input does not start like a DICOM file.
	ErrNotDICOM = errors.New("not a DICOM file")
	// ErrMalformed: the input breaks the encoding rules or ends early.
	ErrMalformed = errors.New("malformed data")
	// ErrLimit: the input needs more than Limits allows.
	ErrLimit = errors.New("limit exceeded")
	// ErrUnsupportedTransferSyntax: from Parse, the encoding of the data set is
	// unknown; from a pixel method, the image compression is not decoded.
	ErrUnsupportedTransferSyntax = errors.New("transfer syntax not supported")
	// ErrUnsupportedPixelFormat: the pixels are not 8, 12 or 16-bit grayscale.
	ErrUnsupportedPixelFormat = errors.New("pixel format not supported")
	// ErrNoPixelData: the file has no pixel data, or Parse was not asked for it.
	ErrNoPixelData = errors.New("no pixel data was loaded")
	// ErrPixelData: the pixel data does not match its description.
	ErrPixelData = errors.New("pixel data does not match its description")
	// ErrNotHounsfield: the file does not say how to get Hounsfield units.
	ErrNotHounsfield = errors.New("pixel values are not in Hounsfield units")
	// ErrNotVolume: the series does not form a regular volume.
	ErrNotVolume = errors.New("series is not a regular volume")
	// ErrInvalidOption: the caller passed an option that makes no sense.
	ErrInvalidOption = errors.New("invalid option")
)

var errTruncated = fmt.Errorf("%w: the data ends early (%w)", ErrMalformed, io.ErrUnexpectedEOF)

// ParseError says where in the file reading failed. For a deflated file the
// offset counts inflated bytes from the start of the data set on.
type ParseError struct {
	Offset int64
	// Element is the tag, as "(gggg,eeee)", or empty when none was being read.
	Element string
	Err     error
}

// Error describes the failure without any element value.
func (e *ParseError) Error() string {
	if e.Element == "" {
		return fmt.Sprintf("dicom: offset %d: %v", e.Offset, e.Err)
	}
	return fmt.Sprintf("dicom: offset %d, element %s: %v", e.Offset, e.Element, e.Err)
}

// Unwrap returns the cause.
func (e *ParseError) Unwrap() error { return e.Err }

func malformed(reason string) error { return fmt.Errorf("%w: %s", ErrMalformed, reason) }
