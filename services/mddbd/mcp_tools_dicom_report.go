package main

import "context"

// The tool dicom_report: GET /v1/dicom/report as JSON, without what says who the
// patient is unless the call asks for it.

func mcpDicomReportTool() MCPTool {
	return MCPTool{
		Name: "dicom_report",
		Description: "Everything stored and measured about an imaging study in one answer: how it was scanned, each organ that has a mask with its size, " +
			"density and shape, the findings with what a clinician decided about each, the spine, the aorta and the body where they were measured, and all of it over the earlier dates of the subject, with the error of every " +
			"measurement and a glossary. Findings under unconfirmed are suggestions nobody has checked. A confidence is no probability. Give the disclaimer and the " +
			"limits with what you report. By default there are no keys, no subject and no dates in it.",
		InputSchema: mcpObjectSchema(map[string]interface{}{
			"collection":          mcpProp("string", "Collection that holds the imported studies"),
			"study":               mcpProp("string", "Study key from dicom_timeline"),
			"deidentify":          mcpProp("boolean", "Leave out keys, the subject and dates, and say the time before the study instead (default true)"),
			"referenceCollection": mcpProp("string", "Collection with studies of other subjects to compare the organs with"),
			"references":          mcpReferences(),
			"measureMissing":      mcpProp("boolean", "Measure the spine, the aorta and the body in the studies of the subject where that was not done, up to 5 minutes (default false)"),
		}, "collection", "study"),
	}
}

func (s *MCPToolServer) toolDicomReport(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[map[string]any](callDicomTool(ctx, s, args, &dicomReportRequest{Deidentify: new(true)},
		func(s *Server, ctx context.Context, q *dicomReportRequest) (map[string]any, error) {
			q.References.personFor(s)
			report, err := s.dicomReport(ctx, q)
			if err != nil {
				return nil, err
			}
			report.withoutTypedText() // whatever the setting says
			if !s.Dicom.McpIdentifiers {
				report.withoutPerson()
			}
			return dicomToolShort(report, false), nil
		}))
}
