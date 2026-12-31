package main

import "net/http"

// The requests that release and list explanations (dicom_explain_docs.go).

// dicomApproveRequest is the text a clinician releases for a draft.
type dicomApproveRequest struct {
	Collection string `json:"collection"`
	// Key is that of the draft.
	Key  string `json:"key"`
	Text string `json:"text"`
}

func (q *dicomApproveRequest) collectionName() string { return q.Collection }

func (*dicomApproveRequest) action() string { return "explain.approve" }

func (q *dicomApproveRequest) validate() error {
	if err := checkDicomSeries(q.Collection, q.Key); err != nil {
		return err
	}
	if len(q.Text) > dicomMaxModelText {
		return dicomInvalid("text is longer than %d bytes", dicomMaxModelText)
	}
	if q.Text = plainModelText(q.Text); q.Text == "" {
		return dicomInvalid("missing text")
	}
	return nil
}

// dicomExplanationsRequest names a study.
type dicomExplanationsRequest struct {
	Collection, Key string
}

func (q *dicomExplanationsRequest) collectionName() string { return q.Collection }
func (*dicomExplanationsRequest) action() string           { return "explanations" }
func (q *dicomExplanationsRequest) validate() error        { return checkDicomSeries(q.Collection, q.Key) }

func (s *Server) handleDicomExplainApprove(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, dicomDescribeMaxBody)
	serveDicom(s, w, r, dicomEndpoint[*dicomApproveRequest, *dicomExplainResponse]{
		method: http.MethodPost, run: s.dicomApprove, write: writeDicomJSON[*dicomExplainResponse], writes: true,
		decode: func(r *http.Request) (*dicomApproveRequest, error) {
			req := &dicomApproveRequest{}
			return req, decodeDicomBody(r, req)
		},
	})
}

func (s *Server) handleDicomExplanations(w http.ResponseWriter, r *http.Request) {
	serveDicom(s, w, r, dicomEndpoint[*dicomExplanationsRequest, []dicomExplanation]{
		method: http.MethodGet, run: s.dicomExplanations, write: writeDicomJSON[[]dicomExplanation],
		decode: func(r *http.Request) (*dicomExplanationsRequest, error) {
			query := r.URL.Query()
			return &dicomExplanationsRequest{query.Get("collection"), query.Get("key")}, nil
		},
	})
}
