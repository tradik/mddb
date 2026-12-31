package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"mddb/internal/volume"

	"golang.org/x/sync/errgroup"
)

// Decoding a whole series into memory, for dicom_volume_cache.go.

const (
	// dicomVolumeMaxBytes bounds one decoded series: 1536 slices of 512×512.
	// It leaves a quarter of dicomMaskMemory to others.
	dicomVolumeMaxBytes = 768 << 20
	// dicomVolumeReaders is how many slices of a series are decoded at once.
	dicomVolumeReaders = 8
	// dicomVolumeLoadTime ends a decoding, which nobody may be waiting for any
	// more. The largest series takes a few seconds.
	dicomVolumeLoadTime = time.Minute
)

var (
	errDicomVolumeBusy = error(&dicomError{status: http.StatusServiceUnavailable, retryAfter: dicomSegmentRetrySeconds,
		message: "the server has no memory left to show this series in another plane: try again later"})
	errDicomVolumeTooLarge = dicomNoPlane("it is too large")
)

// dicomVolumeLoad decodes a series. free gives back the memory it took.
type dicomVolumeLoad func(context.Context) (values []uint16, free func(), err error)

// volumeBytes is the memory all slices take.
func (d *dicomSeries) volumeBytes() int64 {
	return 2 * d.sliceValues() * int64(len(d.manifest.Slices))
}

// volume returns the stored values of all slices, one slice after the other in
// row order. They are valid until release is called.
func (d *dicomSeries) volume(ctx context.Context) (values []uint16, release func(), err error) {
	if d.volumeBytes() > dicomVolumeMaxBytes {
		return nil, nil, errDicomVolumeTooLarge
	}
	key := dicomVolumeKey{stored: string(d.reader.ref.key("")), digest: dicomSeriesDigest(d.manifest)}
	return dicomVolumes.use(ctx, key, d.reader.readVolume)
}

// readVolume reads all slices as readSlice does, several at once.
func (r *volumeReader) readVolume(ctx context.Context) (values []uint16, free func(), err error) {
	size := r.manifest.Rows * r.manifest.Cols
	count := size * len(r.manifest.Slices)
	free, err = takeDicomMemory(ctx, 2*int64(count))
	if err != nil {
		if errors.Is(err, errDicomSegmentBusy) {
			err = errDicomVolumeBusy
		}
		return nil, nil, err
	}
	values = make([]uint16, count)
	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(dicomVolumeReaders)
	for i := range r.manifest.Slices {
		group.Go(func() error {
			if err := ctx.Err(); err != nil {
				return err
			}
			_, err := r.readSlice(i, values[i*size:(i+1)*size:(i+1)*size])
			return err
		})
	}
	if err := group.Wait(); err != nil {
		free()
		return nil, nil, err
	}
	return values, free, nil
}

// takeDicomMemory takes a part of dicomMaskMemory. Decoded volumes nobody is
// reading make room for it, the one that was not used for longest first.
func takeDicomMemory(ctx context.Context, bytes int64) (release func(), err error) {
	if err := ctx.Err(); err != nil {
		return nil, err // nothing is dropped for a client that left
	}
	dicomVolumes.want(1)
	defer dicomVolumes.want(-1)
	for !dicomMaskMemory.TryAcquire(bytes) {
		if !dicomVolumes.dropIdle() {
			return takeDicomShare(ctx, dicomMaskMemory, bytes)
		}
	}
	return func() { dicomMaskMemory.Release(bytes) }, nil
}

// forgetReplicatedVolume drops the decoded volume of a series whose manifest a
// follower was told to replace or delete.
func forgetReplicatedVolume(key []byte) {
	if stored, ok := strings.CutSuffix(string(key), "|"+volume.ManifestKey); ok {
		dicomVolumes.forget(stored + "|")
	}
}
