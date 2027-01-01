package main

import (
	"math"
	"net/http"
	"slices"
	"strings"

	"mddb/internal/bodycomp"
	"mddb/internal/locate"
	"mddb/internal/segment"
	"mddb/internal/spine"
	"mddb/internal/volume"
	"mddb/internal/wall"
)

// What an analysis gets of a series: its values, its place in the patient, and
// what is known about it.

// dicomAnalysisTarget names the series of a request.
type dicomAnalysisTarget struct {
	Collection string `json:"collection"`
	Key        string `json:"key"`
}

func (q *dicomAnalysisTarget) collectionName() string { return q.Collection }

func (q *dicomAnalysisTarget) validate() error { return checkDicomSeries(q.Collection, q.Key) }

// takesPlaceItself marks the requests that need a place only when no result is
// kept (dicomSlot).
func (*dicomAnalysisTarget) takesPlaceItself() {
	// A marker: having the method is what dicomSlot asks for.
}

// dicomAnalysisInput is a series on its way into an analysis.
type dicomAnalysisInput struct {
	s          *Server
	collection string
	series     *dicomSeries
	meta       dicomMeta
	volume     spine.Series
	// spine is the kept result of the same series, nil without one; spineName
	// tells results that used different ones apart.
	spine     *spine.Spine
	spineName string
	// kidneyPolesMm are the heights of the lower ends of the kidneys.
	kidneyPolesMm []float64
	// more names whatever else went into the analysis.
	more []string
	// wall is the result of the wall, nil without one.
	wall *wall.Wall
	// organs are masks of the same grid as volume.
	organs map[locate.Organ]*segment.Mask
	// kept are parts of the result that are in the voxels of the series already.
	kept []any
	// reduce is how many voxels of the series are averaged into one of volume, zero
	// for none.
	reduce segment.Reduce
	// maxBytes is the memory the package may take.
	maxBytes int64
}

func (s *Server) newDicomAnalysisInput(d *dicomSeries, collection string, meta dicomMeta) (*dicomAnalysisInput, error) {
	if err := d.checkHU(); err != nil {
		return nil, err
	}
	v, err := d.analysisVolume()
	if err != nil {
		return nil, err
	}
	v.SliceThicknessMm = derefFloat64(meta.number(dicomMetaSliceThickness), 0)
	return &dicomAnalysisInput{s: s, collection: collection, series: d, meta: meta, volume: v}, nil
}

// useSpine takes the result of the spine there is.
func (in *dicomAnalysisInput) useSpine() {
	if found, options := in.s.latestAnalysis(in.collection, in.series, dicomAnalysisSpine); found != nil {
		in.spine, in.spineName = found.(*spine.Spine), options
	}
}

// analysedFacts are what the analyses use of a series document besides its slices.
func (m dicomMeta) analysedFacts() [3]string {
	return [3]string{m.text(dicomMetaSliceThickness), m.text(dicomMetaContrast), m.text(dicomMetaPosition)}
}

// name is that of the result of an analysis of this series.
func (in *dicomAnalysisInput) name(kind string, options any) dicomAnalysisName {
	name := in.series.analysisName(kind)
	facts := in.meta.analysedFacts()
	name.options = strings.Join(append([]string{
		dicomAnalysisText(options), facts[0], facts[1], facts[2],
		dicomAnalysisText(in.kidneyPolesMm), in.spineName,
	}, in.more...), "\n")
	return name
}

// analysisName is the part of the name that is the same for all options.
func (d *dicomSeries) analysisName(kind string) dicomAnalysisName {
	return dicomAnalysisName{kind: kind, stored: string(d.reader.ref.key("")), digest: dicomSeriesDigest(d.manifest)}
}

// contrastAgent is what the scan states about contrast agent, nil for nothing.
func (in *dicomAnalysisInput) contrastAgent() *bool {
	switch in.meta.yesNo(dicomMetaContrast) {
	case "yes":
		return new(true)
	case "no":
		return new(false)
	}
	return nil
}

// position is how the patient lay, empty when the scan does not state it.
func (in *dicomAnalysisInput) position() string {
	code := in.meta.text(dicomMetaPosition)
	if len(code) < 3 {
		return ""
	}
	return map[string]string{
		"S": bodycomp.PositionSupine, "P": bodycomp.PositionProne, "DL": bodycomp.PositionLeftSide, "DR": bodycomp.PositionRightSide,
	}[code[2:]]
}

var errDicomNotEven = dicomRefusal(http.StatusUnprocessableEntity, spine.ReasonGeometry,
	"the slices are not one evenly spaced stack whose place in the patient is known")

// analysisVolume describes the stack for the packages. Its slices may be shifted
// against each other evenly, as by a tilted gantry.
func (d *dicomSeries) analysisVolume() (spine.Series, error) {
	m, g := d.manifest, d.manifest.Geometry
	last := len(m.Slices) - 1
	uneven := slices.ContainsFunc(m.GeometryIssues, func(issue string) bool {
		return issue == volume.IssueDuplicatePosition || issue == volume.IssueSliceGap || issue == volume.IssueIrregularSpacing
	})
	if g == nil || m.PixelSpacing == nil || !m.PixelSpacing.Anatomical || last < 1 || uneven {
		return spine.Series{}, errDicomNotEven
	}
	from, to := m.Slices[0].ImagePosition, m.Slices[last].ImagePosition
	var step spine.Vec
	for i := range step {
		step[i] = (to[i] - from[i]) / float64(last)
	}
	length := math.Hypot(math.Hypot(step[0], step[1]), step[2])
	for i := range m.Slices {
		var off [3]float64
		for a := range off {
			off[a] = m.Slices[i].ImagePosition[a] - from[a] - float64(i)*step[a]
		}
		near := math.Hypot(math.Hypot(off[0], off[1]), off[2]) < length/2
		if !near { // also when a position is not a number
			return spine.Series{}, errDicomNotEven
		}
	}
	direction := step
	for i := range direction {
		direction[i] /= length
	}
	reader, padding := d.maskReader()
	return spine.Series{
		Dims: dicomDims(m), Spacing: segment.Spacing{Slice: length, Row: m.PixelSpacing.Row, Column: m.PixelSpacing.Col},
		Origin: spine.Vec(from), RowDirection: spine.Vec(g.RowDirection), ColumnDirection: spine.Vec(g.ColDirection), SliceDirection: direction,
		Modality: m.Modality, Padding: padding, Reader: reader,
	}, nil
}
