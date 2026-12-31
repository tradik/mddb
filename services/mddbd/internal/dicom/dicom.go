// Package dicom reads DICOM files - computed tomography slices and projection
// X-ray images first of all - and describes what is in them: attributes, pixel
// values, a preview, the geometry of a series.
//
// It is written against the DICOM standard: PS3.3 (information objects), PS3.5
// (encoding), PS3.6 (data dictionary), PS3.10 (file format) and PS3.15 Annex E
// (de-identification). It reads and measures; it does not interpret an image.
//
// Input is treated as hostile. Every length is checked against Limits and
// against its container, and no error or warning ever carries the value of an
// element, because the value may identify a patient. The package logs nothing.
package dicom

import (
	"bytes"
	"io"
)

// Default limits, used for every Limits field left at zero.
const (
	DefaultMaxBytes      = 512 << 20
	DefaultMaxValueBytes = 64 << 10
	DefaultMaxDepth      = 16
	DefaultMaxPixels     = 128 << 20
)

// Limits bounds what one Parse call may consume. A zero field takes its default.
type Limits struct {
	// MaxBytes caps the bytes read; for a deflated file it caps the
	// compressed input and the inflated data set alike.
	MaxBytes int64
	// MaxValueBytes caps the value of one attribute that is kept in memory.
	MaxValueBytes int64
	// MaxDepth caps how deep sequences may nest.
	MaxDepth int
	// MaxPixels caps rows x columns x frames of pixel data that is loaded.
	MaxPixels int64
	// MaxFramePixels caps rows x columns; by default only MaxPixels does.
	MaxFramePixels int64
	// MaxInflatedBytes caps the data set of a deflated file once more, below
	// MaxBytes; by default only MaxBytes does.
	MaxInflatedBytes int64
}

func (l Limits) withDefaults() Limits {
	if l.MaxBytes <= 0 {
		l.MaxBytes = DefaultMaxBytes
	}
	if l.MaxValueBytes <= 0 {
		l.MaxValueBytes = DefaultMaxValueBytes
	}
	if l.MaxDepth <= 0 {
		l.MaxDepth = DefaultMaxDepth
	}
	if l.MaxPixels <= 0 {
		l.MaxPixels = DefaultMaxPixels
	}
	if l.MaxFramePixels <= 0 {
		l.MaxFramePixels = l.MaxPixels
	}
	if l.MaxInflatedBytes <= 0 {
		l.MaxInflatedBytes = l.MaxBytes
	}
	return l
}

// Options selects what Parse reads.
type Options struct {
	Pixels PixelMode
	Limits Limits
	// WrapInflated, when set, is put around the inflated data set of a deflated
	// file, so that a caller can count over several files what they inflate to.
	// An error of the reader it returns ends the parse and is its cause.
	WrapInflated func(io.Reader) io.Reader
}

// PixelMode says what Parse does with the pixel data.
type PixelMode int

const (
	// SkipPixels steps over the pixel data without buffering it, which also
	// shows whether the file is complete.
	SkipPixels PixelMode = iota
	// StopBeforePixels returns at the start of the pixel data. The reader is
	// used no further than one 16 KiB buffer ahead.
	StopBeforePixels
	// LoadPixels keeps the pixel data for the methods that need it.
	LoadPixels
)

// Instance is one parsed DICOM file.
type Instance struct {
	// Tech holds the attributes that describe the image and how it was made.
	Tech Technical
	// Identity holds the attributes that identify a person or a visit. It is
	// separate so that a caller can leave it out as a whole.
	Identity Identity
	// Warnings names oddities that did not stop the parse, never with values.
	Warnings []string
	// HasPixelData says the file carries Pixel Data, loaded or not.
	HasPixelData bool

	present []string
	pixels  pixelStore
}

const (
	preambleLength = 128
	magicEnd       = preambleLength + len(magic)
	magic          = "DICM"
)

// Sniff reports whether head, the first bytes of a file, belongs to a DICOM
// Part 10 file. It needs at least 132 bytes to say yes.
func Sniff(head []byte) bool {
	return len(head) >= magicEnd && string(head[preambleLength:magicEnd]) == magic
}

// Parse reads one DICOM file. Reading stops after the top-level Pixel Data
// element, so r may have unread bytes left. A problem confined to the pixel data
// layout does not fail Parse: the attributes are returned and the pixel methods
// report the error.
func Parse(r io.Reader, opts Options) (*Instance, error) {
	limits := opts.Limits.withDefaults()
	d := &decoder{
		src:    newSource(r, limits.MaxBytes),
		limits: limits,
		wrap:   opts.WrapInflated,
		values: make(map[tag][]byte),
		seen:   make(map[string]struct{}),
		inst:   &Instance{pixels: pixelStore{err: ErrNoPixelData}},
	}
	syntax, err := d.start()
	if err != nil {
		return nil, err
	}
	pixelData, found, err := d.readDataSet(syntax.enc)
	if err != nil {
		return nil, err
	}
	d.fill(d.newFiller(syntax.enc))
	d.inst.present = sortedNames(d.seen)
	if found {
		if err := d.readPixels(pixelData, syntax, opts.Pixels); err != nil {
			return nil, err
		}
	}
	return d.inst, nil
}

// start consumes everything before the data set and says how that is encoded.
func (d *decoder) start() (transferSyntax, error) {
	head, err := d.src.peek(acrProbeLength)
	if err != nil {
		return transferSyntax{}, d.fail(0, 0, err)
	}
	if Sniff(head) {
		return d.readMeta()
	}
	if looksLikeBareDataSet(head) {
		d.warn("the file has no DICOM header; it was read as Implicit VR Little Endian")
		return transferSyntax{enc: implicitLE}, nil
	}
	return transferSyntax{}, ErrNotDICOM
}

// readMeta reads the File Meta Information, which is Explicit VR Little Endian
// whatever the data set uses (PS3.10 section 7.1).
func (d *decoder) readMeta() (transferSyntax, error) {
	if err := d.src.skip(int64(magicEnd)); err != nil {
		return transferSyntax{}, d.fail(0, 0, err)
	}
	for {
		// The group is probed instead of trusting File Meta Information Group
		// Length, which writers get wrong.
		next, err := d.src.peek(2)
		if err != nil {
			return transferSyntax{}, d.fail(0, d.src.pos, err)
		}
		if !bytes.Equal(next, []byte{0x02, 0x00}) {
			break
		}
		el, err := d.readHeader(explicitLE, noEnd)
		if err != nil {
			return transferSyntax{}, err
		}
		if err := d.readElement(el, explicitLE, container{end: noEnd}); err != nil {
			return transferSyntax{}, err
		}
	}
	syntax, err := lookupSyntax(trimPadding(d.values[tagTransferSyntax]))
	if err != nil {
		return transferSyntax{}, d.fail(tagTransferSyntax, d.src.pos, err)
	}
	if syntax.deflated {
		d.src = d.src.inflated(d.limits.MaxInflatedBytes, d.wrap)
	}
	return syntax, nil
}
