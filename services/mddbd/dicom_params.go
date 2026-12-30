package main

import (
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"mddb/internal/imgcompare"
	json "mddb/internal/jsonx"
	"mddb/internal/volume"
)

// Parameters shared by the DICOM requests: their bounds, their checks, and
// reading them from a query string.

// Bounds of the parameters.
const (
	dicomMaxKeyLength      = 512
	dicomMaxSubjectLength  = 128
	dicomMaxBodyPartLength = 64
	dicomMaxModalityLength = 16
	dicomMaxIntervals      = 32
	dicomMaxComparedSeries = 64
)

// dicomRange selects Start <= i < End, counted from 0.
type dicomRange struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// check verifies a range against the largest possible size; the function that
// knows the series checks it against the real one.
func (r *dicomRange) check(name string, size int) error {
	if r != nil && (r.Start < 0 || r.Start >= r.End || r.End > size) {
		return dicomInvalid("%s must satisfy 0 <= start < end <= %d", name, size)
	}
	return nil
}

// dicomBox selects a part of every slice, in rows and columns of the source
// image.
type dicomBox struct {
	Rows    *dicomRange `json:"rows,omitempty"`
	Columns *dicomRange `json:"columns,omitempty"`
}

func (b *dicomBox) check(name string) error {
	if b == nil {
		return nil
	}
	if err := b.Rows.check(name+".rows", volume.MaxDimension); err != nil {
		return err
	}
	return b.Columns.check(name+".columns", volume.MaxDimension)
}

// checkDicomText verifies a text parameter's presence and length.
func checkDicomText(name, value string, maxLength int, required bool) error {
	if required && strings.TrimSpace(value) == "" {
		return dicomInvalid("missing %s", name)
	}
	if len(value) > maxLength {
		return dicomInvalid("%s is longer than %d bytes", name, maxLength)
	}
	return nil
}

// checkDicomSeries verifies the two parameters that name one series.
func checkDicomSeries(collection, key string) error {
	if collection == "" {
		return dicomInvalid("missing collection")
	}
	return checkDicomText("key", key, dicomMaxKeyLength, true)
}

func checkDicomIntervals(intervals []imgcompare.Interval) error {
	if len(intervals) > dicomMaxIntervals {
		return dicomInvalid("at most %d intervals", dicomMaxIntervals)
	}
	for i, v := range intervals {
		if !dicomFinite(v.Min) || !dicomFinite(v.Max) || v.Min >= v.Max {
			return dicomInvalid("intervals[%d] must have a min below its max", i)
		}
	}
	return nil
}

func dicomFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// decodeDicomBody reads a JSON body into req.
func decodeDicomBody(r *http.Request, req any) error {
	if err := json.NewDecoder(r.Body).Decode(req); err != nil {
		return dicomInvalid("the request body is not valid JSON for this endpoint")
	}
	return nil
}

// dicomQuery reads numbers from a query string and keeps the first problem.
type dicomQuery struct {
	values url.Values
	err    error
}

// integer returns the parameter, or nil when it is absent.
func (q *dicomQuery) integer(name string) *int {
	raw := q.values.Get(name)
	if raw == "" {
		return nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		q.fail(dicomInvalid("%s must be an integer", name))
	}
	return &n
}

// number returns the parameter, or nil when it is absent.
func (q *dicomQuery) number(name string) *float64 {
	raw := q.values.Get(name)
	if raw == "" {
		return nil
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		q.fail(dicomInvalid("%s must be a number", name))
	}
	return &v
}

func (q *dicomQuery) fail(err error) {
	if q.err == nil {
		q.err = err
	}
}
