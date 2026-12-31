package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"mddb/internal/aorta"
	"mddb/internal/bodycomp/trunk"
	"mddb/internal/segment"
	"mddb/internal/spine"
)

// The memory of an analysis. One may take MDDB_DICOM_MAX_ANALYSIS_BYTES, out of the
// memory all work on masks and volumes shares. A series that needs more is measured
// again in larger voxels (dicom_analysis_reduced.go), and refused when that does not
// help either.

var errDicomPartsTooLarge = dicomRefusal(http.StatusRequestEntityTooLarge, "tooLarge", "the masks of this analysis take too much memory to be stored: measure without storing them")

// analysisBytes is what one analysis may take, reading included.
func (c dicomConfig) analysisBytes() int64 {
	if c.MaxAnalysisBytes < 1 { // a configuration that was not parsed
		return dicomDefaultMaxBytes
	}
	return min(c.MaxAnalysisBytes, dicomMaskMemoryMost)
}

func (s *Server) analysisLimit(needed int64) segment.MemoryLimit {
	return segment.MemoryLimit{Setting: dicomMaxAnalysisBytesEnv, LimitBytes: s.Dicom.analysisBytes(), NeededBytes: needed}
}

// stillReduced says whether a stored result may be used: one of a smaller volume is
// made again once the operator allows more memory.
func (s *Server) stillReduced(r *segment.Reduction) bool {
	return r == nil || r.Limit.LimitBytes >= s.Dicom.analysisBytes()
}

// tooLargeToMeasure refuses a series. The figures and the setting are for the
// operator and stand apart from the message.
func tooLargeToMeasure(limit segment.MemoryLimit, reducible bool) error {
	message := "the series is too large to be measured on this server, even at reduced resolution"
	if !reducible {
		message = "the series is too large for this analysis on this server, and it is not made at reduced resolution because it would miss or misjudge what is a few voxels wide"
	}
	return &dicomError{status: http.StatusRequestEntityTooLarge, message: message, detail: map[string]any{
		"reason": "tooLarge", "message": message, "limit": limit,
		"operator": fmt.Sprintf("%s is %d (%d MiB) and all voxels of this series need %d (%d MiB)",
			limit.Setting, limit.LimitBytes, limit.LimitBytes>>20, limit.NeededBytes, limit.NeededBytes>>20),
	}}
}

// refusalOf is what a package says about a series it does not measure: why, in words,
// and for one that is too large the memory it asks for. The reason is empty for
// another error.
func refusalOf(err error) (reason, message string, needBytes int64) {
	var ofSpine *spine.Refusal
	var ofAorta *aorta.Refusal
	var ofTrunk *trunk.Refusal
	switch {
	case errors.As(err, &ofSpine):
		return ofSpine.Reason, ofSpine.Message, ofSpine.NeedBytes
	case errors.As(err, &ofAorta):
		return ofAorta.Reason, ofAorta.Message, ofAorta.NeedBytes
	case errors.As(err, &ofTrunk):
		return ofTrunk.Reason, ofTrunk.Message, ofTrunk.NeedBytes
	}
	return "", "", 0
}

func needOf(err error) (needBytes int64, tooLarge bool) {
	reason, _, needBytes := refusalOf(err)
	return needBytes, reason == spine.ReasonTooLarge
}

// dicomBoxMm2 is the cross-section of the part of the body the spine or the aorta
// lies in, with room to spare.
const dicomBoxMm2 = 250 * 250

// dicomBoxedBytes corrects an upper bound that counts all voxels of a series: the
// analysis reads a box. A box that is larger after all is noticed (measureOnce).
func dicomBoxedBytes(bytes int64, in *dicomAnalysisInput) int64 {
	d, mm := in.volume.Dims, in.volume.Spacing
	voxels := 2 * float64(d.Slices) * float64(d.Rows) * float64(d.Columns)
	inBox := min(1, dicomBoxMm2/(float64(d.Rows)*mm.Row*float64(d.Columns)*mm.Column))
	return bytes - int64(voxels*(1-inBox))
}

// measureDicom runs an analysis in one of the places for work on masks, in the
// largest number of voxels there is memory for. The memory stays reserved for the
// masks it returns.
func measureDicom[R any](ctx context.Context, in *dicomAnalysisInput, a dicomAnalyser[R], memory *dicomMemory, masks bool) (*R, []*dicomNewMask, error) {
	release, err := takeDicomShare(ctx, dicomSegmentPlaces, 1)
	if err != nil {
		return nil, nil, err
	}
	defer release()
	result, parts, err := measureOnce(ctx, in, a, memory)
	needed, tooLarge := needOf(err)
	if tooLarge {
		needed += in.readingBytes()
		if result, parts, err = measureReduced(ctx, in, a, memory, in.s.analysisLimit(needed)); err != nil {
			return nil, nil, err
		}
	}
	if err != nil {
		return nil, nil, dicomAnalysisError(err)
	}
	if !masks {
		return result, nil, nil
	}
	if r := a.reductionOf(result); r != nil {
		if parts, err = in.enlarge(ctx, memory, parts, r); err != nil {
			return nil, nil, err
		}
	}
	parts, err = in.series.measureParts(ctx, parts)
	return result, parts, err
}

// measureOnce runs an analysis in the voxels of in. It reserves what the analysis is
// expected to take, and more when that turns out too little. The error is that of the
// package, with ReasonTooLarge when there is not enough memory.
func measureOnce[R any](ctx context.Context, in *dicomAnalysisInput, a dicomAnalyser[R], memory *dicomMemory) (*R, []*dicomNewMask, error) {
	limit, reading := in.s.Dicom.analysisBytes(), in.readingBytes()
	most := limit - reading
	if most < 1 {
		return nil, nil, trunk.RefuseSize(a.bytes(in), 0)
	}
	// Of a series that is no volume the need is 0, and the package says what is wrong.
	in.maxBytes = max(1, min(a.bytes(in), most))
	for {
		if err := memory.reserve(ctx, in.maxBytes+reading, errDicomPartsTooLarge); err != nil {
			return nil, nil, err
		}
		result, parts, err := a.run(ctx, in)
		need, tooLarge := needOf(err)
		if !tooLarge || need > most || need <= in.maxBytes {
			return result, parts, err
		}
		in.maxBytes = need
	}
}
