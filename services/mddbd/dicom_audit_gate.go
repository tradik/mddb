package main

import (
	"context"
	"net/http"
	"slices"
	"strings"
)

// Who was refused at the door: the gates in front of the module answer before
// a handler or a tool runs, so they record a refused caller themselves, with
// the event the handler or tool would have left. No document was read, so the
// event names no subject. Entry points of other modules leave none.

const (
	dicomRoutePrefix = "/v1/dicom/"
	dicomToolPrefix  = "dicom_"
	// dicomUploadRoute takes DICOM files among others while the module is on.
	dicomUploadRoute  = "/v1/upload"
	dicomImportAction = "import"
	// dicomMaxAuditedNames bounds the collections named in a refused request:
	// a caller without credentials chooses them.
	dicomMaxAuditedNames = 256
)

// dicomRouteAction names a request to the module in the audit log, "" for any
// other. Until an upload is read nobody knows what it holds, so with the
// module on every one counts as an import that was tried.
func dicomRouteAction(r *http.Request) string {
	switch {
	case routeFeature(r.URL.Path) == FeatureDicom:
		return strings.ReplaceAll(strings.TrimPrefix(r.URL.Path, dicomRoutePrefix), "/", ".")
	case r.URL.Path == dicomUploadRoute && r.Method == http.MethodPost:
		return dicomImportAction
	}
	return ""
}

// auditDicomRefusal records a REST request that a gate refused with status.
// names are the collections it named, as far as the gate read them.
func (s *Server) auditDicomRefusal(r *http.Request, names []string, status int) {
	if s == nil || !s.featureEnabled(FeatureDicom) {
		return
	}
	if action := dicomRouteAction(r); action != "" {
		s.auditDicomRequest(r, action, refusedCollections(names), "", status)
	}
}

// auditDicomToolRefusal records a call of an MCP tool that the tool gate
// refused with err.
func (s *Server) auditDicomToolRefusal(ctx context.Context, tool string, args map[string]any, err error) {
	if toolFeature(tool) == FeatureDicom {
		s.auditDicomTool(ctx, dicomToolAction(tool), refusedCollections(collectionsFromArgs(args)), "", dicomDenied(err))
	}
}

// dicomToolAction is the action of a tool: that of the route it stands for.
func dicomToolAction(tool string) string {
	return strings.ReplaceAll(strings.TrimPrefix(tool, dicomToolPrefix), "_", ".")
}

// refusedCollections is the collection of an event about a refused request: a
// request can name several, and was refused for one of them.
func refusedCollections(names []string) string {
	names = slices.Compact(slices.Sorted(slices.Values(names)))
	return clipDicomText(strings.Join(names, ","), dicomMaxAuditedNames)
}
