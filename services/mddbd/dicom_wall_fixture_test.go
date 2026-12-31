package main

import (
	"math"
	"strings"
	"testing"
)

// The drawn trunk with something in it: an opening in the front wall with tissue
// beyond it, a loop with gas that is wide in one half, and free gas under the
// front wall.

const (
	bellyBefore = "dicom/81/1"
	bellyAfter  = "dicom/82/1"
	bellyPair   = `"beforeKey":"` + bellyBefore + `","afterKey":"` + bellyAfter + `"`
)

type drawnBelly struct {
	drawnTrunk

	// sac is the radius of the fat beyond the front wall, which has a rim of tissue.
	sac float64
	// wide is the radius of the gas in the wide half of the loop, narrow that in the
	// other half.
	wide, narrow float64
	// free: there is gas outside the loop.
	free bool
}

// at is the value the belly has instead of that of the trunk.
func (b *drawnBelly) at(x, y, z float64) (float64, bool) {
	const height = 95.0
	if b.sac > 0 {
		away, neck := math.Hypot(math.Hypot(x, z-height), y+68+b.sac), math.Hypot(x, z-height)
		switch {
		case neck < b.sac*0.7 && y < -50 && y > -74, away < b.sac-3:
			return -100, true
		case away < b.sac:
			return 45, true
		}
	}
	if b.free && math.Abs(x) < 25 && math.Abs(z-160) < 20 && y > -60 && y < -53 {
		return -1000, true
	}
	r, radius := math.Hypot(x+52, y+12), b.narrow
	if z > 110 {
		radius = b.wide
	}
	switch {
	case radius == 0 || z < 35 || z > 190 || r > radius+3:
		return 0, false
	case r > radius || z < 38 || z > 187 || z > 107 && z < 110 && r > b.narrow:
		return 45, true
	}
	return -1000, true
}

func (b drawnBelly) store(t *testing.T, s *Server, key, date string) {
	t.Helper()
	c := b.series()
	trunk := c.value
	const inPlane, low, step = 2.0, -20.0, 3.0
	g := dicomDims(&c.header)
	left, front := -float64(g.Columns-1)*inPlane/2, -float64(g.Rows-1)*inPlane/2
	c.value = func(slice, row, column int) uint16 {
		if hu, ok := b.at(left+float64(column)*inPlane, front+float64(row)*inPlane, low+float64(slice)*step); ok {
			return uint16(hu + 1024) // #nosec G115 -- CT values
		}
		return trunk(slice, row, column)
	}
	c.meta[dicomMetaSubjectID], c.meta[dicomMetaStudyDate] = "S9", date
	c.meta[dicomMetaPosition], c.meta[dicomMetaContrast] = "HFS", "no"
	c.meta[metaParent] = key[:strings.LastIndex(key, "/")]
	c.store(t, s, "docs", key)
	trunkStudy(t, s, key, date, "S9", "80")
}

// bellyServer has two dates of one subject.
func bellyServer(t *testing.T) *Server {
	t.Helper()
	s := dicomTestServer(t)
	bellyScans(t, s)
	return s
}

func bellyScans(t *testing.T, s *Server) {
	t.Helper()
	drawnBelly{drawnTrunk{fat: 40, plain: true}, 14, 20, 7, false}.store(t, s, bellyBefore, "2024-01-10")
	drawnBelly{drawnTrunk{fat: 40, plain: true}, 18, 20, 7, true}.store(t, s, bellyAfter, "2025-01-09")
	t.Cleanup(func() { dicomAnalyses.forget("") })
}
