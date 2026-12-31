package main

import (
	"context"
	"maps"
	"net/http"
	"slices"
)

// GET /v1/dicom/collections: where the caller finds imaging studies. Any
// signed-in user may ask; a collection the caller may not read is left out.

// dicomCollectionsRequest has no parameters.
type dicomCollectionsRequest struct{}

func (*dicomCollectionsRequest) validate() error        { return nil }
func (*dicomCollectionsRequest) collectionName() string { return "" }
func (*dicomCollectionsRequest) action() string         { return "collections" }

// dicomCollection is a collection that holds imaging studies.
type dicomCollection struct {
	Name    string `json:"name"`
	Studies int    `json:"studies"`
	// CanWrite: the caller may import into it, mark structures and delete.
	CanWrite bool `json:"canWrite"`
}

func (s *Server) handleDicomCollections(w http.ResponseWriter, r *http.Request) {
	serveDicom(s, w, r, dicomEndpoint[*dicomCollectionsRequest, []dicomCollection]{
		method: http.MethodGet, run: s.dicomCollections, write: writeDicomJSON[[]dicomCollection], anyCollection: true,
		decode: func(*http.Request) (*dicomCollectionsRequest, error) { return &dicomCollectionsRequest{}, nil },
	})
}

// dicomCollections lists by name the collections with studies that the caller
// may read.
func (s *Server) dicomCollections(ctx context.Context, _ *dicomCollectionsRequest) ([]dicomCollection, error) {
	names, err := s.liveCollectionNames()
	if err != nil {
		return nil, err
	}
	tenant, found := TenantFromContext(ctx), []dicomCollection{}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		if !CollectionInTenant(tenant, name) || !s.mayDicom(ctx, ruleRead, name) {
			continue
		}
		_, studies, err := s.dicomSortedDocs(name, dicomKindStudy, nil, "key", true, 1)
		if err != nil {
			return nil, errDicomDocumentRead
		}
		if studies > 0 {
			writable := effectiveMode(s.Mode, s.Config.HTTP.Mode) != ModeRead && !s.collectionReadOnly(name)
			found = append(found, dicomCollection{name, studies, writable && s.mayDicom(ctx, ruleWrite, name)})
		}
	}
	return found, nil
}

// mayDicom applies the permissions of the caller to one collection.
func (s *Server) mayDicom(ctx context.Context, rule accessRule, collection string) bool {
	return s.authorize(ctx, rule, []string{collection}) == nil
}
