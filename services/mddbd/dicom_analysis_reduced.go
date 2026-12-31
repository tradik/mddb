package main

import (
	"context"
	"fmt"
	"math"
	"reflect"

	"mddb/internal/locate"
	"mddb/internal/segment"
	"mddb/internal/spine"
)

// Measuring a series that is too large in averaged voxels. The packages get a smaller
// volume with its own spacing and place, so millimetres need no correction. Voxel
// coordinates and masks of the result are brought back to the series, so that a
// viewer and the store know one grid only.

// dicomReducedMm is the largest side of an averaged voxel. The packages look at cells
// of 1.5 to 2.5 mm, so coarser voxels would lose what they look for. It is a variable
// only so that a test need not draw a large scan.
var dicomReducedMm = 2.5

const (
	// dicomReducedMost is the most voxels averaged along a side.
	dicomReducedMost = 4
	// dicomVoid is the value of places without image, as the packages know it.
	dicomVoid = -1024
)

// dicomReducedFields are the parts of a result that say it was made in larger voxels.
type dicomReducedFields struct {
	reduction **segment.Reduction
	warnings  *[]string
	// note is what the reader has to know about this analysis.
	note string
}

// reductionOf is nil for a result in all voxels, and for none.
func (a *dicomAnalyser[R]) reductionOf(result any) *segment.Reduction {
	r, ok := result.(*R)
	if !ok || r == nil || a.reduced == nil {
		return nil
	}
	return *a.reduced(r).reduction
}

// readingBytes is the memory reading the slices takes.
func (in *dicomAnalysisInput) readingBytes() int64 {
	bytes := 2 * in.series.sliceValues()
	if in.reduce != (segment.Reduce{}) {
		bytes += in.reduce.ReaderBytes(dicomDims(in.series.manifest))
	}
	return bytes
}

// dicomReductions lists the ways to make a volume smaller, the least one first:
// slices are averaged only when that is not enough within them.
func dicomReductions(mm segment.Spacing) []segment.Reduce {
	var out []segment.Reduce
	fits := func(factor int, side float64) bool { return float64(factor)*side <= dicomReducedMm }
	inPlane := 1
	for f := 2; f <= dicomReducedMost && fits(f, max(mm.Row, mm.Column)); f++ {
		inPlane = f
		out = append(out, segment.Reduce{Slices: 1, InPlane: f})
	}
	for f := 2; f <= dicomReducedMost && fits(f, mm.Slice); f++ {
		out = append(out, segment.Reduce{Slices: f, InPlane: inPlane})
	}
	return out
}

// measureReduced measures in the smallest voxels there is memory for.
func measureReduced[R any](ctx context.Context, in *dicomAnalysisInput, a dicomAnalyser[R], memory *dicomMemory, limit segment.MemoryLimit) (*R, []*dicomNewMask, error) {
	refused := tooLargeToMeasure(limit, a.reduced != nil)
	if a.reduced == nil {
		return nil, nil, refused
	}
	for _, by := range dicomReductions(in.volume.Spacing) {
		small := in.smaller(by)
		result, parts, err := measureOnce(ctx, small, a, memory)
		reason, _, _ := refusalOf(err)
		if reason == spine.ReasonTooLarge || reason == spine.ReasonThickSlices && by.Slices > 1 {
			continue
		}
		if err != nil {
			return nil, nil, dicomAnalysisError(err)
		}
		small.restore(result)
		says, mm := a.reduced(result), small.volume.Spacing
		*says.reduction = &segment.Reduction{
			FactorInPlane: by.InPlane, FactorSlices: by.Slices, Limit: limit,
			VoxelMm: segment.VoxelMm{Slice: roundTo(mm.Slice, 2), Row: roundTo(mm.Row, 2), Column: roundTo(mm.Column, 2)},
			Reason: fmt.Sprintf("Measured at reduced resolution because of the size of the series: in averaged voxels of %.1f × %.1f mm in the slice and %.1f mm between slices.",
				mm.Row, mm.Column, mm.Slice),
		}
		*says.warnings = append([]string{(*says.reduction).Reason + " " + says.note}, *says.warnings...)
		return result, parts, nil
	}
	return nil, nil, refused
}

// smaller is the input with averaged voxels.
func (in *dicomAnalysisInput) smaller(by segment.Reduce) *dicomAnalysisInput {
	out := *in
	v := &out.volume
	whole := dicomDims(in.series.manifest)
	first := by.Centre()
	for i := range v.Origin {
		v.Origin[i] += first.Slice*v.Spacing.Slice*v.SliceDirection[i] +
			first.Row*v.Spacing.Row*v.ColumnDirection[i] + first.Column*v.Spacing.Column*v.RowDirection[i]
	}
	if v.SliceThicknessMm > 0 {
		v.SliceThicknessMm += float64(by.Slices-1) * v.Spacing.Slice
	}
	v.Reader = by.Reader(v.Reader, whole, dicomVoid, v.Padding)
	v.Dims, v.Spacing, v.Padding = by.Dims(whole), by.Spacing(v.Spacing), nil
	out.organs = make(map[locate.Organ]*segment.Mask, len(in.organs))
	for organ, mask := range in.organs {
		out.organs[organ] = by.Mask(mask)
	}
	out.reduce, out.kept = by, nil
	return &out
}

// enlarge brings the masks of a result to the grid of the series. The memory of the
// analysis is free by then.
func (in *dicomAnalysisInput) enlarge(ctx context.Context, memory *dicomMemory, parts []*dicomNewMask, r *segment.Reduction) ([]*dicomNewMask, error) {
	by, dims := segment.Reduce{Slices: r.FactorSlices, InPlane: r.FactorInPlane}, dicomDims(in.series.manifest)
	var bytes int64
	for _, n := range parts {
		if n.mask == nil {
			continue
		}
		if box, ok := n.mask.Bounds(); ok {
			one := dims
			one.Slices = (box.Slices.End - box.Slices.Start) * by.Slices
			bytes += segment.MaskBytes(one)
		}
	}
	if err := memory.reserve(ctx, 2*bytes+2*in.series.sliceValues(), errDicomPartsTooLarge); err != nil {
		return nil, err
	}
	for _, n := range parts {
		if n.mask != nil {
			n.mask = by.Enlarge(n.mask, dims)
		}
	}
	return parts, nil
}

// restore brings the voxel coordinates of a result to the grid of the series. Fields
// that are not part of the answer hold other results and are left alone.
func (in *dicomAnalysisInput) restore(result any) {
	w := dicomRestorer{by: in.reduce, seen: map[dicomSeenPart]bool{}}
	for _, kept := range in.kept {
		v := reflect.ValueOf(kept)
		w.seen[dicomSeenPart{v.Pointer(), v.Type()}] = true
	}
	w.walk(reflect.ValueOf(result))
}

type dicomSeenPart struct {
	at uintptr
	of reflect.Type
}

type dicomRestorer struct {
	by segment.Reduce
	// seen keeps a list or value two fields share from being moved twice.
	seen map[dicomSeenPart]bool
}

func (w *dicomRestorer) walk(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer, reflect.Slice:
		part := dicomSeenPart{v.Pointer(), v.Type()}
		if v.IsNil() || w.seen[part] {
			return
		}
		w.seen[part] = true
		if v.Kind() == reflect.Pointer {
			w.walk(v.Elem())
			return
		}
		for i := range v.Len() {
			w.walk(v.Index(i))
		}
	case reflect.Struct:
		w.fields(v)
	}
}

func (w *dicomRestorer) fields(v reflect.Value) {
	switch at := v.Addr().Interface().(type) {
	case *segment.Point:
		*at = w.by.Point(*at)
		return
	case *spine.Box:
		at.Slices = spine.Range{Start: at.Slices.Start * w.by.Slices, End: at.Slices.End * w.by.Slices}
		for _, r := range []*spine.Range{&at.Rows, &at.Columns} {
			*r = spine.Range{Start: r.Start * w.by.InPlane, End: r.End * w.by.InPlane}
		}
		return
	}
	for i := range v.NumField() {
		field := v.Type().Field(i)
		switch {
		case !field.IsExported() || field.Tag.Get("json") == "-":
		case field.Name == "Slice" && field.Type.Kind() == reflect.Int:
			v.Field(i).SetInt(int64(math.Round(w.by.Point(segment.Point{Slice: float64(v.Field(i).Int())}).Slice)))
		case field.Name == "Slice" && field.Type == reflect.TypeFor[*int](): // nil where no slice holds all of it
			if at, _ := v.Field(i).Interface().(*int); at != nil {
				v.Field(i).Set(reflect.ValueOf(new(int(math.Round(w.by.Point(segment.Point{Slice: float64(*at)}).Slice)))))
			}
		default:
			w.walk(v.Field(i))
		}
	}
}
