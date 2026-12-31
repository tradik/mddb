package main

import (
	"context"
	"errors"
	"net/http"
	"time"

	"golang.org/x/sync/semaphore"

	"mddb/internal/segment"
)

// What growing a region and splitting a label volume may cost the server. How
// long either takes and how much memory it needs is up to the request, so a
// region has a deadline and places of its own, apart from those of searches,
// and both share one amount of memory.

const (
	// dicomMaxSegments is how many regions the server grows at the same time.
	// It is one thread of work each.
	dicomMaxSegments = 2
	// dicomMaskMemoryBytes is the memory all of them, the mask imports and the
	// decoded volumes (dicom_volume_cache.go) have together, and the most one of them can have. A region in 512×512×2000
	// voxels with the largest opening radius takes half of it at most. An operator
	// who allows an analysis more gives all of them more (growDicomMemory).
	dicomMaskMemoryBytes = 1 << 30
	// dicomMaskBatchBytes bounds the masks of an import that are held at once.
	// A volume with many labels is read several times.
	dicomMaskBatchBytes = 256 << 20
	// dicomMaskTotalBytes bounds all masks of an import and with it how many
	// times the volume is read. 104 labels in 512×512×2000 voxels take 6.8 GB.
	dicomMaskTotalBytes = 8 << 30
	// dicomSegmentRetrySeconds is when a request may be tried again that found
	// no place or no memory.
	dicomSegmentRetrySeconds = 10
	// dicomSegmentAnswerTime is what a request may take beyond its deadline:
	// to arrive, to wait for its place, and to be answered.
	dicomSegmentAnswerTime = time.Minute
)

// Variables only so that a test need not wait.
var (
	// dicomSegmentDeadline ends the work on one region. The largest usual
	// series, 512×512×2000 voxels with opening radius 3, takes a few seconds.
	dicomSegmentDeadline = time.Minute
	// dicomSegmentWait is how long a request waits for a place or for memory.
	dicomSegmentWait = 2 * time.Second
)

var (
	dicomSegmentPlaces = semaphore.NewWeighted(dicomMaxSegments)
	dicomMaskMemory    = semaphore.NewWeighted(dicomMaskMemoryBytes)
	// dicomMaskMemoryMost is the size of dicomMaskMemory.
	dicomMaskMemoryMost int64 = dicomMaskMemoryBytes
)

// growDicomMemory makes the shared memory large enough for one analysis of the
// size the operator allows. It is called once, before the server takes requests.
func growDicomMemory(analysis int64) {
	if analysis > dicomMaskMemoryMost {
		dicomMaskMemoryMost = analysis
		dicomMaskMemory = semaphore.NewWeighted(analysis)
	}
}

var (
	errDicomSegmentBusy = error(&dicomError{status: http.StatusServiceUnavailable, retryAfter: dicomSegmentRetrySeconds,
		message: "the server is working on as many masks as it can: try again later"})
	errDicomSegmentTooLong = dicomErrorf(http.StatusConflict,
		"growing the region took too long and was stopped: limit it with slices and box")
	errDicomSegmentTooLarge = dicomErrorf(http.StatusConflict,
		"the series is too large to grow a region in all of it: limit it with slices, or lower openingRadius")
	errDicomMasksTooLarge = dicomErrorf(http.StatusConflict,
		"the masks of a series of this size take too much memory: import fewer labels at a time, or a smaller series")
)

// takeDicomShare takes n of a limit, waiting for a moment when it is used up.
func takeDicomShare(ctx context.Context, limit *semaphore.Weighted, n int64) (release func(), err error) {
	wait, cancel := context.WithTimeout(ctx, dicomSegmentWait)
	defer cancel()
	if limit.Acquire(wait, n) != nil {
		if err := ctx.Err(); err != nil {
			return nil, err // the client left, or the time of the request is up
		}
		return nil, errDicomSegmentBusy
	}
	return func() { limit.Release(n) }, nil
}

// dicomSlot takes the place of a request: a search slot, or for a region or a review one
// of dicomMaxSegments, so that searches go on whatever regions are being grown.
// The limit a tenant has on its concurrent searches counts both. A description
// has the one place of dicomDescribes.
func (s *Server) dicomSlot(ctx context.Context, req dicomRequest) (context.Context, func(), error) {
	switch req.(type) {
	case *dicomSegmentRequest, *dicomReviewRequest:
	case *dicomDescribeRequest, *dicomExplainRequest:
		// It mostly waits for the model, which must not keep others from
		// searching.
		release, err := dicomDescribes.take(ctx)
		return ctx, release, err
	case *dicomReportRequest:
		// The reviews it is made of take their places themselves.
		release, err := dicomReports.take(ctx)
		return ctx, release, err
	case interface{ takesPlaceItself() }:
		// A kept result needs no place: analyseDicom takes one to measure.
		release, err := s.tenantSearchSlot(ctx)
		if release == nil {
			release = noRelease
		}
		return ctx, release, err
	default:
		return s.searchSlot(ctx)
	}
	releaseTenant, err := s.tenantSearchSlot(ctx)
	if err != nil {
		return ctx, noRelease, err
	}
	if releaseTenant == nil {
		releaseTenant = noRelease
	}
	release, err := takeDicomShare(ctx, dicomSegmentPlaces, 1)
	if err != nil {
		releaseTenant()
		return ctx, noRelease, err
	}
	return ctx, bothReleases(release, releaseTenant), nil
}

// dicomMemory is the part of dicomMaskMemory a request holds.
type dicomMemory struct{ held int64 }

// reserve makes sure that the request holds the given number of bytes. More than
// there is at all is refused with tooLarge.
func (m *dicomMemory) reserve(ctx context.Context, bytes int64, tooLarge error) error {
	if bytes <= m.held {
		return nil
	}
	// Two requests that each held a part and waited for more would block each
	// other.
	m.release()
	if bytes > dicomMaskMemoryMost {
		return tooLarge
	}
	if _, err := takeDicomMemory(ctx, bytes); err != nil {
		return err
	}
	m.held = bytes
	return nil
}

func (m *dicomMemory) release() {
	dicomMaskMemory.Release(m.held)
	m.held = 0
}

// growBytes is the memory a region in some slices of the series takes at most:
// that of the package, and the stored values of the slice read last.
func (d *dicomSeries) growBytes(slices dicomRange, openingRadius int) int64 {
	dims := dicomDims(d.manifest)
	dims.Slices = slices.End - slices.Start
	return segment.GrowBytes(dims, openingRadius) + 2*d.sliceValues()
}

// splitBytes is the memory that splitting off and measuring some masks takes:
// their bits, and one slice of labels, of stored values and of rescaled ones.
func (d *dicomSeries) splitBytes(masks int) int64 {
	return int64(masks)*segment.MaskBytes(dicomDims(d.manifest)) + 5*d.sliceValues()
}

// dicomMaskBatch is how many of the masks of a volume are held at once. It
// refuses a volume whose masks take too much, one of them or all together.
func dicomMaskBatch(dims segment.Dims, masks int) (int, error) {
	each := segment.MaskBytes(dims)
	if each > dicomMaskBatchBytes || each*int64(masks) > dicomMaskTotalBytes {
		return 0, errDicomMasksTooLarge
	}
	return int(dicomMaskBatchBytes / max(1, each)), nil
}

// limitSegmentTime gives the work on a region its deadline. The error of the
// work goes through explain, which says so when the deadline ended it.
func limitSegmentTime(ctx context.Context) (limited context.Context, cancel func(), explain func(error) error) {
	limited, cancel = context.WithTimeoutCause(ctx, dicomSegmentDeadline, errDicomSegmentTooLong)
	return limited, cancel, func(err error) error {
		if errors.Is(err, context.DeadlineExceeded) && errors.Is(context.Cause(limited), errDicomSegmentTooLong) {
			return errDicomSegmentTooLong
		}
		return err
	}
}
