package main

import (
	"context"

	"mddb/internal/vessels"
)

// The tools dicom_vessels and dicom_vessels_compare, made like those of
// mcp_tools_dicom_analysis.go.

type dicomVesselsToolAnswer struct {
	dicomToolHead

	Vessels dicomVesselsBrief `json:"vessels"`
	dicomVesselsKnown
	dicomToolEnd
}

type (
	dicomVesselsToolComparison = dicomToolComparison[dicomVesselsChanges]

	dicomVesselsToolRequest struct {
		dicomAnalysisTarget

		Options vessels.Options `json:"options,omitzero"`
		Full    bool            `json:"full,omitempty"`
	}
	dicomVesselsCompareToolRequest struct {
		dicomVesselsCompareRequest

		Full bool `json:"full,omitempty"`
	}
)

func (*dicomVesselsToolRequest) action() string { return dicomAnalysisVessels }

// mcpDicomVesselsTools describes them; one and pair make the schemas.
func mcpDicomVesselsTools(one func(map[string]interface{}) map[string]interface{}, pair func(map[string]interface{}, any) map[string]interface{}) []MCPTool {
	options := mcpOptions("From when on a measurement of a vessel marks a place, and from which scan branches are followed; default those of the server", vessels.Options{})
	return []MCPTool{
		{
			Name: "dicom_vessels", InputSchema: one(options),
			Description: "Follow the branches of the aorta, the vena cava with its branches and the portal system in a CT series, with their diameters, calcium and places to review. " +
				"Read contrast and treeStatement first: without contrast agent no branches are followed, which says nothing about them. Report coverage, unresolved and limits with the places. " +
				"confidence is the part of the checks that passed and no probability." + dicomToolAnalysisEnd,
		},
		{
			Name: "dicom_vessels_compare", InputSchema: pair(options, vessels.CompareOptions{}),
			Description: "Compare the vessels of one subject at two dates, which must be at the same phase of the contrast agent. Two scans without contrast agent are compared by their calcium only." + dicomToolCompareEnd,
		},
	}
}

func (s *MCPToolServer) toolDicomVessels(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[*dicomVesselsToolAnswer](callDicomTool(ctx, s, args, &dicomVesselsToolRequest{},
		func(s *Server, ctx context.Context, q *dicomVesselsToolRequest) (*dicomVesselsToolAnswer, error) {
			a, err := s.dicomVessels(ctx, &dicomVesselsRequest{dicomAnalysisTarget: q.dicomAnalysisTarget, Options: q.Options})
			if err != nil {
				return nil, err
			}
			return &dicomVesselsToolAnswer{
				dicomToolHead{a.Collection, a.Key, a.StudyDate}, newDicomVesselsBrief(a.Vessels), a.dicomVesselsKnown, newDicomToolEnd(q.Full, a.Vessels, a.Disclaimer),
			}, nil
		}))
}

func (s *MCPToolServer) toolDicomVesselsCompare(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[*dicomVesselsToolComparison](callDicomTool(ctx, s, args, &dicomVesselsCompareToolRequest{},
		func(s *Server, ctx context.Context, q *dicomVesselsCompareToolRequest) (*dicomVesselsToolComparison, error) {
			a, err := s.dicomVesselsCompare(ctx, &q.dicomVesselsCompareRequest)
			if err != nil {
				return nil, err
			}
			brief := briefVesselsChanges(a.Comparison)
			brief.Warnings = a.noted(brief.Warnings)
			return &dicomVesselsToolComparison{a.dicomPairHead, brief, newDicomToolEnd(q.Full, a.Comparison, a.Disclaimer)}, nil
		}))
}
