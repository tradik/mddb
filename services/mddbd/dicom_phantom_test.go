package main

import (
	"testing"

	"mddb/internal/phantom"
	"mddb/internal/volume"
)

// The drawn trunk of package phantom as a stored CT series, for the tests of
// organs.

// phaCT is a scan of the body with cubes of 5 mm.
func phaCT(b *phantom.Body, how phantom.Lying) *serSeries {
	return phaScan(b.Scan(how, 5, 5, phantom.Half))
}

// phaScan is a scanned body as a series.
func phaScan(scan *phantom.Scan) *serSeries {
	how := scan.How
	c := serCT()
	c.header = volumeHeader(scan.Rows, scan.Columns)
	c.header.Geometry = &volume.Geometry{RowDirection: how[0], ColDirection: how[1], SliceNormal: how[2]}
	c.header.PixelSpacing = &volume.PixelSpacing{Row: scan.InPlane, Col: scan.InPlane, Anatomical: true}
	c.slices = nil
	for i := range scan.Slices {
		at := volume.Vector(scan.Origin)
		for axis := range at {
			at[axis] += float64(i) * scan.Slice * how[2][axis]
		}
		c.slices = append(c.slices, volume.Slice{
			SopHash: volume.SopHash("phantom", i), ImagePosition: at, RescaleSlope: 1, RescaleIntercept: -1024,
		})
	}
	c.value = func(slice, row, col int) uint16 {
		return uint16(max(0, int(scan.Values[(slice*scan.Rows+row)*scan.Columns+col])+1024)) // #nosec G115 -- CT values
	}
	return c
}

// phaStore stores the body as a series of docs, taken on a day.
func phaStore(t *testing.T, s *Server, key, date string, b *phantom.Body) {
	t.Helper()
	c := phaCT(b, phantom.Supine)
	c.meta[dicomMetaStudyDate], c.meta[dicomMetaSubjectID] = date, "S1"
	c.meta[metaParent] = "dicom/" + date
	c.store(t, s, "docs", key)
}
