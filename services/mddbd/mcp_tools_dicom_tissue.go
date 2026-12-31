package main

import (
	"context"

	"mddb/internal/appendix"
	"mddb/internal/entheses"
)

// The tools dicom_appendix and dicom_entheses with their comparisons, made like
// those of mcp_tools_dicom_analysis.go.

type dicomAppendixToolAnswer struct {
	dicomToolHead

	Appendix dicomAppendixBrief `json:"appendix"`
	dicomAppendixKnown
	dicomToolEnd
}

type dicomEnthesesToolAnswer struct {
	dicomToolHead

	Entheses dicomEnthesesBrief `json:"entheses"`
	dicomEnthesesKnown
	dicomToolEnd
}

type (
	dicomAppendixToolComparison = dicomToolComparison[dicomAppendixChanges]
	dicomEnthesesToolComparison = dicomToolComparison[dicomEnthesesChanges]

	dicomAppendixToolRequest struct {
		dicomAppendixRequest

		Full bool `json:"full,omitempty"`
	}
	dicomAppendixCompareToolRequest struct {
		dicomAppendixCompareRequest

		Full bool `json:"full,omitempty"`
	}
	dicomEnthesesToolRequest struct {
		dicomEnthesesRequest

		Full bool `json:"full,omitempty"`
	}
	dicomEnthesesCompareToolRequest struct {
		dicomEnthesesCompareRequest

		Full bool `json:"full,omitempty"`
	}
)

// mcpDicomTissueTools describes them; one and pair make the schemas.
func mcpDicomTissueTools(one func(map[string]interface{}) map[string]interface{}, pair func(map[string]interface{}, any) map[string]interface{}) []MCPTool {
	appendixOptions := mcpOptions("In which scans the tube is looked for, and from which diameter on you want it listed; default those of the server", appendix.Options{})
	enthesesOptions := mcpOptions("From which density and size on a focus counts, and how near to a site; default those of the server", entheses.Options{})
	return []MCPTool{
		{
			Name: "dicom_appendix", InputSchema: one(appendixOptions),
			Description: "Look for the appendix at the caecum in a CT series: a thin tube, its diameter, wall, content, dense objects, and the fat and fluid around it. " +
				"Read status, statement and reasons first: uncertain means that the tube may be a vessel or a loop, notAssessable that the scan allows no answer. " +
				"Never report the appendix as normal. confidence is the part of the checks that passed and no probability." + dicomToolAnalysisEnd,
		},
		{
			Name: "dicom_appendix_compare", InputSchema: pair(appendixOptions, nil),
			Description: "Compare the appendix of one subject at two dates. Changes are held against their error only when it was found on both." + dicomToolCompareEnd,
		},
		{
			Name: "dicom_entheses", InputSchema: one(enthesesOptions),
			Description: "Look for calcium at the attachments of tendons to the pelvis and the thigh in a CT series, and measure both iliopsoas muscles at one level. " +
				"Give sitesNotAssessed with the places. CT does not show tears or inflammation of tendons, so say nothing about them." + dicomToolAnalysisEnd,
		},
		{
			Name: "dicom_entheses_compare", InputSchema: pair(enthesesOptions, nil),
			Description: "Compare the calcium at the attachments of tendons and both iliopsoas muscles of one subject at two dates." + dicomToolCompareEnd,
		},
	}
}

func (s *MCPToolServer) toolDicomAppendix(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[*dicomAppendixToolAnswer](callDicomTool(ctx, s, args, &dicomAppendixToolRequest{},
		func(s *Server, ctx context.Context, q *dicomAppendixToolRequest) (*dicomAppendixToolAnswer, error) {
			a, err := s.dicomAppendix(ctx, &q.dicomAppendixRequest)
			if err != nil {
				return nil, err
			}
			return &dicomAppendixToolAnswer{
				dicomToolHead{a.Collection, a.Key, a.StudyDate}, newDicomAppendixBrief(a.Appendix), a.dicomAppendixKnown, newDicomToolEnd(q.Full, a.Appendix, a.Disclaimer),
			}, nil
		}))
}

func (s *MCPToolServer) toolDicomAppendixCompare(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[*dicomAppendixToolComparison](callDicomTool(ctx, s, args, &dicomAppendixCompareToolRequest{},
		func(s *Server, ctx context.Context, q *dicomAppendixCompareToolRequest) (*dicomAppendixToolComparison, error) {
			a, err := s.dicomAppendixCompare(ctx, &q.dicomAppendixCompareRequest)
			if err != nil {
				return nil, err
			}
			return &dicomAppendixToolComparison{a.dicomPairHead, briefAppendixChanges(a.Comparison), newDicomToolEnd(q.Full, a.Comparison, a.Disclaimer)}, nil
		}))
}

func (s *MCPToolServer) toolDicomEntheses(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[*dicomEnthesesToolAnswer](callDicomTool(ctx, s, args, &dicomEnthesesToolRequest{},
		func(s *Server, ctx context.Context, q *dicomEnthesesToolRequest) (*dicomEnthesesToolAnswer, error) {
			a, err := s.dicomEntheses(ctx, &q.dicomEnthesesRequest)
			if err != nil {
				return nil, err
			}
			return &dicomEnthesesToolAnswer{
				dicomToolHead{a.Collection, a.Key, a.StudyDate}, newDicomEnthesesBrief(a.Entheses), a.dicomEnthesesKnown, newDicomToolEnd(q.Full, a.Entheses, a.Disclaimer),
			}, nil
		}))
}

func (s *MCPToolServer) toolDicomEnthesesCompare(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[*dicomEnthesesToolComparison](callDicomTool(ctx, s, args, &dicomEnthesesCompareToolRequest{},
		func(s *Server, ctx context.Context, q *dicomEnthesesCompareToolRequest) (*dicomEnthesesToolComparison, error) {
			a, err := s.dicomEnthesesCompare(ctx, &q.dicomEnthesesCompareRequest)
			if err != nil {
				return nil, err
			}
			return &dicomEnthesesToolComparison{a.dicomPairHead, briefEnthesesChanges(a.Comparison), newDicomToolEnd(q.Full, a.Comparison, a.Disclaimer)}, nil
		}))
}
