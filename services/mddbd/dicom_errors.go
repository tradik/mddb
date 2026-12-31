package main

import (
	"context"
	"strconv"
	"strings"

	"mddb/internal/segment"
	"mddb/internal/stats"
)

// The errors of what the module measures (packages stats and segment): how they
// are stored with a mask, answered next to the values, and carried over to a
// change between two dates.

// dicomErrorFactor is how many times its uncertainty a change must exceed to
// count as one.
const dicomErrorFactor = 1

const dicomLimitNoError = "The measurement error of one of the masks is not known: it was made by an older server. Make the mask again."

// dicomErrors are uncertainties by the name of the value next to them. One that
// is not known is left out.
type dicomErrors map[string]*stats.Uncertainty

func (e dicomErrors) known() dicomErrors {
	for name, u := range e {
		if u == nil {
			delete(e, name)
		}
	}
	return e
}

// dicomBeyond says by the name of a value whether its change exceeds the error;
// a change whose error is not known is left out.
type dicomBeyond map[string]bool

func (e dicomErrors) beyond(changes map[string]float64) dicomBeyond {
	out := dicomBeyond{}
	for name, change := range changes {
		if b := stats.Beyond(change, e[name]); b != nil {
			out[name] = *b
		}
	}
	return out
}

// setError stores an uncertainty as its terms, "source value" each.
func (m dicomMeta) setError(key string, u *stats.Uncertainty) {
	if u == nil {
		return
	}
	terms := make([]string, len(u.Basis))
	for i, t := range u.Basis {
		terms[i] = t.Source + " " + dicomNumber(t.PlusMinus)
	}
	m.set(key, terms...)
}

// readError reads what setError stored, nil for nothing.
func (m dicomMeta) readError(key string, digits int) *stats.Uncertainty {
	var terms []stats.Term
	for _, text := range m[key] {
		source, value, _ := strings.Cut(text, " ")
		if v, err := strconv.ParseFloat(value, 64); err == nil {
			terms = append(terms, stats.Term{Source: source, PlusMinus: v})
		}
	}
	if len(terms) == 0 {
		return nil
	}
	return stats.Combine(digits, terms...)
}

// edge is the range a grown mask was made with, nil for another one.
func (i *dicomMaskInfo) edge() *segment.Edge {
	if i.Grown == nil {
		return nil
	}
	return &segment.Edge{Min: i.Grown.HuMin, Max: i.Grown.HuMax}
}

// assess measures the errors of a mask of the series; nil when the size of a
// voxel is not known.
func (d *dicomSeries) assess(ctx context.Context, mask *segment.Mask, edge *segment.Edge) (*segment.Assessment, error) {
	spacing := dicomMaskSpacing(d.manifest)
	if spacing == nil {
		return nil, nil
	}
	reader, _ := d.maskReader()
	return segment.Assess(ctx, mask, reader, *spacing, edge)
}

// dicomMaskErrors are those of the values stored with a mask.
type dicomMaskErrors struct{ volumeMm3, meanHu, maxDiameterMm *stats.Uncertainty }

func (e *dicomMaskErrors) meta(m dicomMeta) {
	m.setError(dicomMetaVolumeError, e.volumeMm3)
	m.setError(dicomMetaMeanHuError, e.meanHu)
	m.setError(dicomMetaMaxDiameterError, e.maxDiameterMm)
}

func newDicomMaskErrors(m dicomMeta) dicomMaskErrors {
	return dicomMaskErrors{m.readError(dicomMetaVolumeError, 1), m.readError(dicomMetaMeanHuError, 1), m.readError(dicomMetaMaxDiameterError, 1)}
}

func (e *dicomMaskErrors) answer() dicomErrors {
	return dicomErrors{"volumeMm3": e.volumeMm3, "meanHu": e.meanHu, "maxDiameterMm": e.maxDiameterMm}.known()
}

// measureErrors fills in the errors of a mask that is not stored yet. A focus
// brings its own, from the rule that made it.
func (d *dicomSeries) measureErrors(ctx context.Context, n *dicomNewMask) error {
	var edge *segment.Edge
	if n.report != nil {
		edge = &segment.Edge{Min: n.report.Min, Max: n.report.Max}
	}
	a, err := d.assess(ctx, n.mask, edge)
	if a == nil {
		return err
	}
	n.errors.fill(a, d)
	return nil
}

// fill takes the errors from an assessment. That of the volume stays when there is
// one.
func (e *dicomMaskErrors) fill(a *segment.Assessment, d *dicomSeries) {
	e.meanHu = a.MeanError()
	if e.volumeMm3 == nil {
		e.volumeMm3 = a.VolumeError(derefFloat64(dicomVoxelVolume(d.manifest), 0), 1)
	}
}
