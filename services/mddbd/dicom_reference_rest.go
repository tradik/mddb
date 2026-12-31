package main

import (
	"context"
	"net/http"

	"mddb/internal/reference"
)

// GET /v1/dicom/references: the table of published reference values the server
// uses, that of the operator when there is one.

// dicomReferencesRequest is empty: the table is the same for everybody.
type dicomReferencesRequest struct{}

type dicomReferenceList struct {
	Entries   []reference.Entry `json:"entries"`
	Statement string            `json:"statement"`
}

func (*dicomReferencesRequest) collectionName() string { return "" }
func (*dicomReferencesRequest) action() string         { return "references" }
func (*dicomReferencesRequest) validate() error        { return nil }

func (s *Server) handleDicomReferences(w http.ResponseWriter, r *http.Request) {
	serveDicom(s, w, r, dicomEndpoint[*dicomReferencesRequest, *dicomReferenceList]{
		method: http.MethodGet, anyCollection: true, write: writeDicomJSON[*dicomReferenceList],
		decode: func(*http.Request) (*dicomReferencesRequest, error) { return &dicomReferencesRequest{}, nil },
		run: func(context.Context, *dicomReferencesRequest) (*dicomReferenceList, error) {
			return &dicomReferenceList{s.Dicom.referenceEntries(), reference.Statement}, nil
		},
	})
}
