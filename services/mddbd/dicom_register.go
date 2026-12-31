package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"

	"mddb/internal/register"
	"mddb/internal/segment"
	"mddb/internal/volume"
)

// The same organ of several studies in one frame (package register): the masks
// of two dates are laid on each other, and an image, a surface or a place of
// one date is given in the axes of the other, the reference.

var (
	errDicomNotOneSubject = dicomErrorf(http.StatusBadRequest, "the reference is a mask of another subject")
	errDicomNoFrame       = dicomReasonError(http.StatusConflict, "geometry",
		"places of two scans can be compared only in evenly spaced stacks of axial slices")
	errDicomFocusAlone = dicomReasonError(http.StatusConflict, "parentMask",
		"the mask of the organ this focus was taken from is gone, so its place cannot be compared")
	errDicomRegisterTooLarge = dicomErrorf(http.StatusConflict, "the mask is too large to be laid on that of another date")
)

// dicomAlignment is how a mask lies on the one of a reference.
type dicomAlignment struct {
	// reference is the mask the frame is that of, and frame its series; own is
	// the frame of the mask itself.
	reference  *dicomMask
	frame, own *register.Frame
	// toReference takes a point of the own scan to the reference.
	toReference register.Rigid
	report      register.Report
	// outline compares the two outlines, nil without a reference and for a
	// focus.
	outline *register.Outline
}

// dicomFrame places the voxels of a series in the patient.
func (d *dicomSeries) dicomFrame() (*register.Frame, error) {
	step, err := d.sliceStep()
	if err != nil {
		return nil, errDicomNoFrame
	}
	return newDicomFrame(d.manifest, step), nil
}

func newDicomFrame(m *volume.Manifest, step float64) *register.Frame {
	f := &register.Frame{Dims: dicomDims(m), Origin: m.Geometry.Origin}
	for a := range 3 {
		f.Steps[0][a] = m.Geometry.RowDirection[a] * m.PixelSpacing.Col
		f.Steps[1][a] = m.Geometry.ColDirection[a] * m.PixelSpacing.Row
		f.Steps[2][a] = m.Geometry.SliceNormal[a] * step
	}
	return f
}

// alignDicomMask lays the mask of a series on the reference, which is a mask of
// the same collection and subject; without one the mask stays where it is.
func (s *Server) alignDicomMask(ctx context.Context, d *dicomSeries, mask *dicomMask, collection, reference string, memory *dicomMemory) (*dicomAlignment, error) {
	own, err := d.dicomFrame()
	if err != nil {
		return nil, err
	}
	a := &dicomAlignment{reference: mask, frame: own, own: own, toReference: register.Identity(), report: register.Report{Status: register.StatusIdentity}}
	if reference == "" || reference == mask.Key {
		return a, nil
	}
	if a.reference, err = s.loadDicomMask(ctx, collection, reference); err != nil {
		return nil, err
	}
	if a.reference.subject != mask.subject {
		return nil, errDicomNotOneSubject
	}
	series, err := s.openDicomSeries(ctx, collection, a.reference.SeriesKey)
	if err == nil {
		err = a.reference.fits(series.manifest)
	}
	if err != nil {
		return nil, err
	}
	if a.frame, err = series.dicomFrame(); err != nil {
		return nil, err
	}
	// A focus is too small to be laid on another one: the organs are.
	here, err := s.outlineOf(ctx, collection, mask)
	if err != nil {
		return nil, err
	}
	there, err := s.outlineOf(ctx, collection, a.reference)
	if err != nil {
		return nil, err
	}
	if here.Key == there.Key {
		return a, nil
	}
	fitted, err := dicomFits.of(ctx, a.frame, there, a.own, here, memory)
	if err != nil {
		return nil, err
	}
	a.toReference, a.report = fitted.toReference, fitted.report
	if here == mask && there == a.reference {
		a.outline = &fitted.outline
	}
	return a, nil
}

// outlineOf is the mask whose outline tells how m lies: the organ for a focus,
// m itself for any other.
func (s *Server) outlineOf(ctx context.Context, collection string, m *dicomMask) (*dicomMask, error) {
	if m.Focus == nil {
		return m, nil
	}
	parent, err := s.loadDicomMask(ctx, collection, m.Focus.ParentMask)
	if errors.Is(err, errDicomNoMask) {
		return nil, errDicomFocusAlone
	}
	return parent, err
}

// dicomFit is what is kept of laying one mask on another: numbers, and no part
// of an image.
type dicomFit struct {
	toReference register.Rigid
	report      register.Report
	outline     register.Outline
}

// dicomFitCache keeps the fits of pairs of masks. The bits of a mask get a new
// name whenever they are written, so a fit of a mask that was replaced is not
// found again.
type dicomFitCache struct {
	mu   sync.Mutex
	kept map[string]dicomFit
	// order are the names, the oldest first.
	order []string
}

// dicomMaxFits is how many fits are kept, a few hundred bytes each.
const dicomMaxFits = 512

var dicomFits dicomFitCache

func (c *dicomFitCache) find(name string) (dicomFit, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	fit, ok := c.kept[name]
	return fit, ok
}

func (c *dicomFitCache) keep(name string, fit dicomFit) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.kept == nil {
		c.kept = map[string]dicomFit{}
	}
	if _, known := c.kept[name]; !known {
		c.order = append(c.order, name)
	}
	c.kept[name] = fit
	if len(c.order) > dicomMaxFits {
		delete(c.kept, c.order[0])
		c.order = c.order[1:]
	}
}

// of returns the fit of a mask on the reference, from the cache or
// calculated within the memory of the module.
func (c *dicomFitCache) of(ctx context.Context, frame *register.Frame, reference *dicomMask, own *register.Frame, mask *dicomMask, memory *dicomMemory) (dicomFit, error) {
	name := fmt.Sprintf("%s|%s|%s|%s", reference.docID, reference.dicomMaskInfo.bits, mask.docID, mask.dicomMaskInfo.bits)
	if fit, ok := c.find(name); ok {
		return fit, nil
	}
	bytes := register.ShapeBytes(frame, reference.Mask) + register.ShapeBytes(own, mask.Mask)
	if err := memory.reserve(ctx, bytes, errDicomRegisterTooLarge); err != nil {
		return dicomFit{}, err
	}
	fit, err := fitDicomMasks(ctx, frame, reference.Mask, own, mask.Mask)
	if err == nil {
		c.keep(name, fit)
	}
	return fit, err
}

func fitDicomMasks(ctx context.Context, frame *register.Frame, reference *segment.Mask, own *register.Frame, mask *segment.Mask) (dicomFit, error) {
	there, err := register.NewShape(ctx, frame, reference)
	if err != nil {
		return dicomFit{}, err
	}
	here, err := register.NewShape(ctx, own, mask)
	if err != nil {
		return dicomFit{}, err
	}
	fit, err := register.NewFit(ctx, there, here)
	if err != nil {
		return dicomFit{}, err
	}
	outline, err := register.CompareOutlines(ctx, there, here, fit)
	if !fit.Reliable {
		outline.Grown.Places, outline.Shrunk.Places = []register.Place{}, []register.Place{}
	}
	return dicomFit{toReference: fit.ToReference, report: register.ReportOf(fit, here), outline: outline}, err
}
