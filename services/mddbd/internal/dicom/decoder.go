package dicom

import (
	"io"
	"slices"
)

// decoder walks the data set, keeps the attributes the package knows and steps
// over everything else.
type decoder struct {
	src     *source
	limits  Limits
	wrap    func(io.Reader) io.Reader // see Options.WrapInflated
	scratch [4]byte
	values  map[tag][]byte
	seen    map[string]struct{}
	inst    *Instance
}

// container is the sequence or item being read: where it ends, how deep it is.
type container struct {
	end   int64
	depth int
}

func (d *decoder) fail(t tag, offset int64, err error) error {
	e := &ParseError{Offset: offset, Err: err}
	if t != 0 {
		e.Element = t.String()
	}
	return e
}

func (d *decoder) warn(text string) {
	if !slices.Contains(d.inst.Warnings, text) {
		d.inst.Warnings = append(d.inst.Warnings, text)
	}
}

// readDataSet reads top-level elements up to Pixel Data, whose header it
// returns, or to the end of the input. Everything the package needs has a lower
// tag than Pixel Data, and stopping there tolerates trailing garbage.
func (d *decoder) readDataSet(enc encoding) (pixelData element, found bool, err error) {
	top := container{end: noEnd}
	start := d.src.pos
	for {
		rest, err := d.src.peek(1)
		if err != nil {
			return element{}, false, d.fail(0, d.src.pos, endedEarly(err))
		}
		if len(rest) == 0 {
			break
		}
		el, err := d.readHeader(enc, top.end)
		if err != nil {
			return element{}, false, err
		}
		if el.tag == tagPixelData {
			return el, true, nil
		}
		if err := d.readElement(el, enc, top); err != nil {
			return element{}, false, err
		}
	}
	if d.src.pos == start {
		return element{}, false, d.fail(0, start, malformed("the data set is empty"))
	}
	return element{}, false, nil
}

func (d *decoder) readElement(el element, enc encoding, c container) error {
	if el.tag.group() == delimiterGroup {
		return d.fail(el.tag, el.offset, malformed("item or delimiter outside a sequence"))
	}
	if el.length != 0 {
		d.note(el.tag, c.depth)
	}
	if c.depth > 0 || el.open() || !kept[el.tag] {
		return d.skipValue(el, enc, c)
	}
	if int64(el.length) > d.limits.MaxValueBytes {
		return d.fail(el.tag, el.offset, ErrLimit)
	}
	value, err := d.src.take(int64(el.length))
	if err != nil {
		return d.fail(el.tag, el.offset, err)
	}
	d.values[el.tag] = value
	return nil
}

// note records that a non-empty element is there, without its value.
func (d *decoder) note(t tag, depth int) {
	if name := profileName(t); name != "" {
		d.seen[name] = struct{}{}
	}
	if depth > 0 {
		return
	}
	switch t {
	case tagContrastSequence:
		d.inst.Tech.ContrastUsed = FlagYes
	case tagVOILUTSequence:
		d.inst.Tech.HasVOILUT = true
	case tagFunctionalGroups:
		d.warn("attributes stored in multi-frame functional groups are not read")
	}
}

func (d *decoder) skipValue(el element, enc encoding, c container) error {
	switch {
	case el.vr == vrSQ:
		return d.walkSequence(el, enc, c)
	case !el.open():
		if err := d.src.skip(int64(el.length)); err != nil {
			return d.fail(el.tag, el.offset, err)
		}
		return nil
	case el.vr == vrOB, el.vr == vrOW, el.vr == 0 && el.tag == tagPixelData:
		return d.walkFragments(enc, c, func(f element) error { return d.src.skip(int64(f.length)) })
	case el.vr == vrUN, el.vr == 0:
		// PS3.5 section 6.2.2: UN of undefined length holds a sequence in
		// Implicit VR Little Endian, whatever surrounds it.
		return d.walkSequence(el, implicitLE, c)
	default:
		return d.fail(el.tag, el.offset, malformed("undefined length is not allowed here"))
	}
}

func (d *decoder) walkSequence(el element, enc encoding, c container) error {
	c.depth++
	if c.depth > d.limits.MaxDepth {
		return d.fail(el.tag, el.offset, ErrLimit)
	}
	if !el.open() {
		c.end = d.src.pos + int64(el.length)
	}
	for el.open() || d.src.pos < c.end {
		item, err := d.readHeader(enc, c.end)
		if err != nil {
			return err
		}
		if item.tag == tagSequenceEnd && el.open() {
			return nil
		}
		if item.tag != tagItem {
			return d.fail(item.tag, item.offset, malformed("expected a sequence item"))
		}
		if err := d.walkItem(item, enc, c); err != nil {
			return err
		}
	}
	return nil
}

func (d *decoder) walkItem(item element, enc encoding, c container) error {
	if !item.open() {
		c.end = d.src.pos + int64(item.length)
	}
	for item.open() || d.src.pos < c.end {
		el, err := d.readHeader(enc, c.end)
		if err != nil {
			return err
		}
		if el.tag == tagItemEnd && item.open() {
			return nil
		}
		if err := d.readElement(el, enc, c); err != nil {
			return err
		}
	}
	return nil
}

// walkFragments steps through encapsulated pixel data (PS3.5 section A.4) and
// hands every item, the Basic Offset Table first, to consume.
func (d *decoder) walkFragments(enc encoding, c container, consume func(element) error) error {
	for {
		item, err := d.readHeader(enc, c.end)
		if err != nil {
			return err
		}
		if item.tag == tagSequenceEnd {
			return nil
		}
		if item.tag != tagItem || item.open() {
			return d.fail(item.tag, item.offset, malformed("expected a pixel data fragment"))
		}
		if err := consume(item); err != nil {
			return d.fail(item.tag, item.offset, err)
		}
	}
}
