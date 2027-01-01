package main

import "context"

// The tools of the connected segmentation model. They take the arguments of the
// routes under /v1/dicom/segmenter and give the same answers. A series that shows
// a head or face is sent only by a person: the tool has no argument for it. Nor is
// there a tool that chooses which outline counts.

// dicomSegmenterRunTool are the arguments of dicom_segmenter_run.
type dicomSegmenterRunTool struct {
	Collection string `json:"collection"`
	Key        string `json:"key"`
	Study      string `json:"study"`
}

func (q *dicomSegmenterRunTool) request() *dicomSegmenterRunRequest {
	return &dicomSegmenterRunRequest{Collection: q.Collection, Key: q.Key, Study: q.Study}
}

func (q *dicomSegmenterRunTool) collectionName() string { return q.Collection }
func (*dicomSegmenterRunTool) action() string           { return (*dicomSegmenterRunRequest)(nil).action() }
func (q *dicomSegmenterRunTool) validate() error        { return q.request().validate() }

// takesPlaceItself: the job runs after the answer.
func (*dicomSegmenterRunTool) takesPlaceItself() {
	// A marker: having the method is what dicomSlot asks for.
}

func mcpDicomSegmenterTools() []MCPTool {
	collection := mcpProp("string", "Collection that holds the imported studies")
	job := map[string]interface{}{"collection": collection, "id": mcpProp("string", "The id dicom_segmenter_run answered with")}
	return []MCPTool{
		{
			Name: "dicom_segmenter",
			Description: "Say whether a segmentation model is connected, which structures it outlines, and which jobs it has had for a collection. " +
				"The model is a service of the operator, outside the server.",
			InputSchema: mcpObjectSchema(map[string]interface{}{"collection": collection}, "collection"),
		},
		{
			Name: dicomSegmenterRunToolName,
			Description: "Send a CT series, or with study every suitable series of a study, to the connected segmentation model and store what it outlines as masks. " +
				"The values and the geometry of the series leave the server, so ask the user first. The answer is a job: follow it with dicom_segmenter_job. " +
				"The masks are candidates for a person to review, kept beside those the server finds; a clinician chooses which of the two reports use.",
			InputSchema: mcpObjectSchema(map[string]interface{}{
				"collection": collection,
				"key":        mcpProp("string", "Series key from dicom_timeline"),
				"study":      mcpProp("string", "Study key from dicom_timeline, instead of key"),
			}, "collection"),
		},
		{
			Name: "dicom_segmenter_job",
			Description: "The state of a segmentation job: every series with its progress, the stored masks, and why a structure or a series has none. " +
				"A job takes minutes: wait between two calls.",
			InputSchema: mcpObjectSchema(job, "collection", "id"),
		},
		{
			Name:        "dicom_segmenter_cancel",
			Description: "End a segmentation job. Masks it has stored stay.",
			InputSchema: mcpObjectSchema(job, "collection", "id"),
		},
	}
}

func (s *MCPToolServer) toolDicomSegmenter(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[*dicomSegmenterStatus](callDicomTool(ctx, s, args, &dicomSegmenterRequest{}, (*Server).segmenterStatus))
}

func (s *MCPToolServer) toolDicomSegmenterRun(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[*dicomSegmenterJobState](callDicomTool(ctx, s, args, &dicomSegmenterRunTool{},
		func(s *Server, ctx context.Context, q *dicomSegmenterRunTool) (*dicomSegmenterJobState, error) {
			if err := s.mayUseSegmenter(true); err != nil {
				return nil, err
			}
			return s.runSegmenter(ctx, q.request())
		}))
}

func (s *MCPToolServer) toolDicomSegmenterJob(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[*dicomSegmenterJobState](callDicomTool(ctx, s, args, &dicomSegmenterJobRequest{}, (*Server).segmenterJob))
}

func (s *MCPToolServer) toolDicomSegmenterCancel(ctx context.Context, args map[string]interface{}) (string, error) {
	return dicomToolJSON[*dicomSegmenterJobState](callDicomTool(ctx, s, args, &dicomSegmenterCancelRequest{}, (*Server).cancelSegmenterJob))
}

// outSegmenterModel is the model that made a mask.
func outSegmenterModel() map[string]interface{} { return outObject(outTexts("id", "version")) }
