package bodycomp

import (
	"encoding/json"
	"errors"
	"slices"

	"mddb/internal/spine"
)

// A result to keep outside the process. Compare measures both series again at the
// same height, so a saved result holds the planes and the spine besides what is
// exported.

type savedPlane struct {
	Values  []float64 `json:"v"`
	Z       float64   `json:"z"`
	Cut     bool      `json:"cut,omitempty"`
	CutDeep bool      `json:"cutDeep,omitempty"`
	Arms    bool      `json:"arms,omitempty"`
	Counted bool      `json:"counted,omitempty"`
}

type savedBody struct {
	Body   *Body        `json:"body"`
	Planes []savedPlane `json:"planes"`
	Step   float64      `json:"step"`
	Cell   float64      `json:"cell"`
	Spine  *spine.Spine `json:"spine"`
	Field  [2]float64   `json:"field"`
}

var errSaved = errors.New("bodycomp: this is no saved result")

// Save encodes a result for Load, without Classes.
func (b *Body) Save() ([]byte, error) {
	out := savedBody{Body: b, Planes: make([]savedPlane, len(b.stack.planes)), Step: b.stack.step, Cell: b.stack.cell, Spine: b.spine, Field: b.field}
	for i := range b.stack.planes {
		p := &b.stack.planes[i]
		out.Planes[i] = savedPlane{p.raw[:], p.z, p.cut, p.cutDeep, p.arms, p.counted}
	}
	return json.Marshal(out)
}

// Load decodes a saved result. Compare treats it like the one that was saved.
func Load(data []byte) (*Body, error) {
	var in savedBody
	if err := json.Unmarshal(data, &in); err != nil {
		return nil, err
	}
	wrong := func(p savedPlane) bool { return len(p.Values) != rawCount }
	if in.Body == nil || len(in.Planes) == 0 || slices.ContainsFunc(in.Planes, wrong) {
		return nil, errSaved
	}
	b := in.Body
	b.spine, b.field = in.Spine, in.Field
	b.stack = stack{planes: make([]plane, len(in.Planes)), step: in.Step, cell: in.Cell}
	for i, p := range in.Planes {
		b.stack.planes[i] = plane{raw(p.Values), p.Z, p.Cut, p.CutDeep, p.Arms, p.Counted}
	}
	return b, nil
}
