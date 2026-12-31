package main

import (
	"context"

	"mddb/internal/aorta"
	"mddb/internal/bodycomp"
	"mddb/internal/reference"
	"mddb/internal/spine"
)

// The tools dicom_spine, dicom_aorta, dicom_body and their comparisons. They
// take the arguments of the routes and answer in short, with everything that was
// measured on request. They store no masks, so that they only read.

// dicomToolHead starts the answers about one series.
type dicomToolHead struct {
	Collection string `json:"collection"`
	Key        string `json:"key"`
	StudyDate  string `json:"studyDate"`
}

// dicomToolEnd ends every answer.
type dicomToolEnd struct {
	// Full is the whole result with every place and outline, on request.
	Full       map[string]any `json:"full,omitempty"`
	Disclaimer string         `json:"disclaimer"`
}

type dicomSpineToolAnswer struct {
	dicomToolHead

	Spine dicomSpineBrief `json:"spine"`
	// References are given in the short form (mcp_tools_dicom_short.go).
	References []reference.Assessment `json:"references,omitempty"`
	dicomToolEnd
}

type dicomAortaToolAnswer struct {
	dicomToolHead

	Aorta      dicomAortaBrief        `json:"aorta"`
	SpineUsed  bool                   `json:"spineUsed"`
	References []reference.Assessment `json:"references,omitempty"`
	dicomToolEnd
}

type dicomBodyToolAnswer struct {
	dicomToolHead

	Body      dicomBodyBrief `json:"body"`
	SpineUsed bool           `json:"spineUsed"`
	// Stated is left out unless MCP clients may have facts about the patient.
	Stated     *dicomStated           `json:"stated,omitempty"`
	References []reference.Assessment `json:"references,omitempty"`
	dicomToolEnd
}

type dicomToolComparison[Brief any] struct {
	dicomPairHead

	Comparison Brief `json:"comparison"`
	dicomToolEnd
}

type (
	dicomSpineToolComparison = dicomToolComparison[dicomSpineChanges]
	dicomAortaToolComparison = dicomToolComparison[dicomPairBrief[dicomAortaChange, dicomAortaChange]]
	dicomBodyToolComparison  = dicomToolComparison[dicomPairBrief[dicomBodyWhole, dicomBodyChange]]
)

type (
	dicomSpineToolRequest struct {
		dicomAnalysisTarget

		Options    spine.Options        `json:"options,omitzero"`
		References dicomReferenceChoice `json:"references,omitzero"`
		Full       bool                 `json:"full,omitempty"`
	}
	dicomAortaToolRequest struct {
		dicomAnalysisTarget

		Options    aorta.Options        `json:"options,omitzero"`
		References dicomReferenceChoice `json:"references,omitzero"`
		Full       bool                 `json:"full,omitempty"`
	}
	dicomBodyToolRequest struct {
		dicomAnalysisTarget

		Options    bodycomp.Options     `json:"options,omitzero"`
		References dicomReferenceChoice `json:"references,omitzero"`
		Full       bool                 `json:"full,omitempty"`
	}
	dicomSpineCompareToolRequest struct {
		dicomSpineCompareRequest

		Full bool `json:"full,omitempty"`
	}
	dicomAortaCompareToolRequest struct {
		dicomAortaCompareRequest

		Full bool `json:"full,omitempty"`
	}
	dicomBodyCompareToolRequest struct {
		dicomBodyCompareRequest

		Full bool `json:"full,omitempty"`
	}
)

func (*dicomSpineToolRequest) action() string { return dicomAnalysisSpine }
func (*dicomAortaToolRequest) action() string { return dicomAnalysisAorta }
func (*dicomBodyToolRequest) action() string  { return dicomAnalysisBody }

func newDicomToolEnd(full bool, result any, disclaimer string) dicomToolEnd {
	if !full {
		return dicomToolEnd{Disclaimer: disclaimer}
	}
	return dicomToolEnd{wholeResult(result), disclaimer}
}

func (s *MCPToolServer) toolDicomSpine(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[map[string]any](callDicomTool(ctx, s, args, &dicomSpineToolRequest{},
		func(s *Server, ctx context.Context, q *dicomSpineToolRequest) (map[string]any, error) {
			q.References.personFor(s)
			a, err := s.dicomSpine(ctx, &dicomSpineRequest{dicomAnalysisTarget: q.dicomAnalysisTarget, Options: q.Options, References: q.References})
			if err != nil {
				return nil, err
			}
			return dicomToolShort(&dicomSpineToolAnswer{
				dicomToolHead{a.Collection, a.Key, a.StudyDate}, newDicomSpineBrief(a.Spine), a.References, newDicomToolEnd(q.Full, a.Spine, a.Disclaimer),
			}, false), nil
		}))
}

func (s *MCPToolServer) toolDicomAorta(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[map[string]any](callDicomTool(ctx, s, args, &dicomAortaToolRequest{},
		func(s *Server, ctx context.Context, q *dicomAortaToolRequest) (map[string]any, error) {
			q.References.personFor(s)
			a, err := s.dicomAorta(ctx, &dicomAortaRequest{dicomAnalysisTarget: q.dicomAnalysisTarget, Options: q.Options, References: q.References})
			if err != nil {
				return nil, err
			}
			return dicomToolShort(&dicomAortaToolAnswer{
				dicomToolHead{a.Collection, a.Key, a.StudyDate}, newDicomAortaBrief(a.Aorta), a.SpineUsed, a.References, newDicomToolEnd(q.Full, a.Aorta, a.Disclaimer),
			}, false), nil
		}))
}

func (s *MCPToolServer) toolDicomBody(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[map[string]any](callDicomTool(ctx, s, args, &dicomBodyToolRequest{},
		func(s *Server, ctx context.Context, q *dicomBodyToolRequest) (map[string]any, error) {
			q.References.personFor(s)
			a, err := s.dicomBody(ctx, &dicomBodyRequest{dicomAnalysisTarget: q.dicomAnalysisTarget, Options: q.Options, References: q.References})
			if err != nil {
				return nil, err
			}
			if !s.Dicom.McpIdentifiers {
				a.Stated = nil
			}
			return dicomToolShort(&dicomBodyToolAnswer{
				dicomToolHead{a.Collection, a.Key, a.StudyDate}, newDicomBodyBrief(a.Body), a.SpineUsed, a.Stated, a.References, newDicomToolEnd(q.Full, a.Body, a.Disclaimer),
			}, false), nil
		}))
}

func (s *MCPToolServer) toolDicomSpineCompare(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[*dicomSpineToolComparison](callDicomTool(ctx, s, args, &dicomSpineCompareToolRequest{},
		func(s *Server, ctx context.Context, q *dicomSpineCompareToolRequest) (*dicomSpineToolComparison, error) {
			a, err := s.dicomSpineCompare(ctx, &q.dicomSpineCompareRequest)
			if err != nil {
				return nil, err
			}
			brief := briefSpineChanges(a.Comparison)
			brief.Warnings = a.noted(brief.Warnings)
			return &dicomSpineToolComparison{a.dicomPairHead, brief, newDicomToolEnd(q.Full, a.Comparison, a.Disclaimer)}, nil
		}))
}

func (s *MCPToolServer) toolDicomAortaCompare(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[*dicomAortaToolComparison](callDicomTool(ctx, s, args, &dicomAortaCompareToolRequest{},
		func(s *Server, ctx context.Context, q *dicomAortaCompareToolRequest) (*dicomAortaToolComparison, error) {
			a, err := s.dicomAortaCompare(ctx, &q.dicomAortaCompareRequest)
			if err != nil {
				return nil, err
			}
			brief := briefAortaChanges(a.Comparison)
			brief.Warnings = a.noted(brief.Warnings)
			return &dicomAortaToolComparison{a.dicomPairHead, brief, newDicomToolEnd(q.Full, a.Comparison, a.Disclaimer)}, nil
		}))
}

// toolDicomBodyCompare leaves out the table with the stated weight and height,
// which are facts about the patient; dicom_body gives them where that is allowed.
func (s *MCPToolServer) toolDicomBodyCompare(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[*dicomBodyToolComparison](callDicomTool(ctx, s, args, &dicomBodyCompareToolRequest{},
		func(s *Server, ctx context.Context, q *dicomBodyCompareToolRequest) (*dicomBodyToolComparison, error) {
			a, err := s.dicomBodyCompare(ctx, &q.dicomBodyCompareRequest)
			if err != nil {
				return nil, err
			}
			brief := briefBodyChanges(a.Comparison)
			brief.Warnings = a.noted(brief.Warnings)
			return &dicomBodyToolComparison{a.dicomPairHead, brief, newDicomToolEnd(q.Full, a.Comparison, a.Disclaimer)}, nil
		}))
}
