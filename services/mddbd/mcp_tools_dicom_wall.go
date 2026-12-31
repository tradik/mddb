package main

import (
	"context"

	"mddb/internal/bowel"
	"mddb/internal/wall"
)

// The tools dicom_wall, dicom_bowel and their comparisons, made like those of
// mcp_tools_dicom_analysis.go.

type dicomWallToolAnswer struct {
	dicomToolHead

	Wall      dicomWallBrief `json:"wall"`
	SpineUsed bool           `json:"spineUsed"`
	dicomToolEnd
}

type dicomBowelToolAnswer struct {
	dicomToolHead

	Bowel dicomBowelBrief `json:"bowel"`
	dicomBowelKnown
	dicomToolEnd
}

type (
	dicomWallToolComparison  = dicomToolComparison[dicomWallChanges]
	dicomBowelToolComparison = dicomToolComparison[dicomBowelChanges]

	dicomWallToolRequest struct {
		dicomAnalysisTarget

		Options wall.Options `json:"options,omitzero"`
		Full    bool         `json:"full,omitempty"`
	}
	dicomBowelToolRequest struct {
		dicomAnalysisTarget

		Options bowel.Options `json:"options,omitzero"`
		Full    bool          `json:"full,omitempty"`
	}
	dicomWallCompareToolRequest struct {
		dicomWallCompareRequest

		Full bool `json:"full,omitempty"`
	}
	dicomBowelCompareToolRequest struct {
		dicomBowelCompareRequest

		Full bool `json:"full,omitempty"`
	}
)

func (*dicomWallToolRequest) action() string  { return dicomAnalysisWall }
func (*dicomBowelToolRequest) action() string { return dicomAnalysisBowel }

// mcpDicomWallTools describes them; one and pair make the schemas.
func mcpDicomWallTools(one func(map[string]interface{}) map[string]interface{}, pair func(map[string]interface{}, any) map[string]interface{}) []MCPTool {
	wallOptions := mcpOptions("From when on a place of the wall is suggested; default those of the server", wall.Options{})
	bowelOptions := mcpOptions("From when on a measurement of the bowel marks a place; default those of the server", bowel.Options{})
	return []MCPTool{
		{
			Name: "dicom_wall", InputSchema: one(wallOptions),
			Description: "Follow the muscles and fascia around the abdomen in a CT series: places where contents of the abdomen may lie beyond them, parts of the midline where the rectus muscles are too far apart, " +
				"both groins and the opening of the diaphragm. Report notAssessed and limits with the places: a scan at rest can miss a defect. confidence is the clarity in the pictures and no probability." + dicomToolAnalysisEnd,
		},
		{
			Name: "dicom_wall_compare", InputSchema: pair(wallOptions, nil),
			Description: "Compare the abdominal wall of one subject at two dates: the places found on both dates or on one, with their changes, and the distance between the rectus muscles." + dicomToolCompareEnd,
		},
		{
			Name: "dicom_bowel", InputSchema: one(bowelOptions),
			Description: "Look at the bowel in a CT series: volumes of gas, fluid and dense content, calibres, gas-fluid levels, gas outside bowel and outpouchings, with places to review. " +
				"Read coverage first: only that part of the bowel was followed. Inflammation, polyps and tumours are not assessed. confidence is the clarity in the pictures and no probability." + dicomToolAnalysisEnd,
		},
		{
			Name: "dicom_bowel_compare", InputSchema: pair(bowelOptions, nil),
			Description: "Compare the bowel of one subject at two dates. The values in hourToHour change with every meal and say nothing about the bowel itself; only outpouchings and abrupt changes of calibre are matched between the dates." + dicomToolCompareEnd,
		},
	}
}

func (s *MCPToolServer) toolDicomWall(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[*dicomWallToolAnswer](callDicomTool(ctx, s, args, &dicomWallToolRequest{},
		func(s *Server, ctx context.Context, q *dicomWallToolRequest) (*dicomWallToolAnswer, error) {
			a, err := s.dicomWall(ctx, &dicomWallRequest{dicomAnalysisTarget: q.dicomAnalysisTarget, Options: q.Options})
			if err != nil {
				return nil, err
			}
			return &dicomWallToolAnswer{
				dicomToolHead{a.Collection, a.Key, a.StudyDate}, newDicomWallBrief(a.Wall), a.SpineUsed, newDicomToolEnd(q.Full, a.Wall, a.Disclaimer),
			}, nil
		}))
}

func (s *MCPToolServer) toolDicomBowel(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[*dicomBowelToolAnswer](callDicomTool(ctx, s, args, &dicomBowelToolRequest{},
		func(s *Server, ctx context.Context, q *dicomBowelToolRequest) (*dicomBowelToolAnswer, error) {
			a, err := s.dicomBowel(ctx, &dicomBowelRequest{dicomAnalysisTarget: q.dicomAnalysisTarget, Options: q.Options})
			if err != nil {
				return nil, err
			}
			return &dicomBowelToolAnswer{
				dicomToolHead{a.Collection, a.Key, a.StudyDate}, newDicomBowelBrief(a.Bowel), a.dicomBowelKnown, newDicomToolEnd(q.Full, a.Bowel, a.Disclaimer),
			}, nil
		}))
}

func (s *MCPToolServer) toolDicomWallCompare(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[*dicomWallToolComparison](callDicomTool(ctx, s, args, &dicomWallCompareToolRequest{},
		func(s *Server, ctx context.Context, q *dicomWallCompareToolRequest) (*dicomWallToolComparison, error) {
			a, err := s.dicomWallCompare(ctx, &q.dicomWallCompareRequest)
			if err != nil {
				return nil, err
			}
			brief := briefWallChanges(a.Comparison)
			brief.Warnings = a.noted(brief.Warnings)
			return &dicomWallToolComparison{a.dicomPairHead, brief, newDicomToolEnd(q.Full, a.Comparison, a.Disclaimer)}, nil
		}))
}

func (s *MCPToolServer) toolDicomBowelCompare(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[*dicomBowelToolComparison](callDicomTool(ctx, s, args, &dicomBowelCompareToolRequest{},
		func(s *Server, ctx context.Context, q *dicomBowelCompareToolRequest) (*dicomBowelToolComparison, error) {
			a, err := s.dicomBowelCompare(ctx, &q.dicomBowelCompareRequest)
			if err != nil {
				return nil, err
			}
			brief := briefBowelChanges(a.Comparison)
			brief.Warnings = a.noted(brief.Warnings)
			return &dicomBowelToolComparison{a.dicomPairHead, brief, newDicomToolEnd(q.Full, a.Comparison, a.Disclaimer)}, nil
		}))
}
