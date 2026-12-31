package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"

	"mddb/internal/httpclient"
	"mddb/internal/segmenter"
)

// The connection to a segmentation model the operator runs as a service of its
// own (package segmenter, docs/DICOM-API.md): POST /v1/dicom/segmenter/run sends
// a series or a study to it and stores what comes back as masks.
//
// Pixels leave the server here, so everything has to agree first: the module, an
// address in the configuration, a signed-in user with write permission and the
// series itself (dicom_segmenter_run.go). Only values and geometry are sent. The
// outlines are candidates like those of the server.

var (
	errDicomSegmenterNoAuth = dicomReasonError(http.StatusForbidden, "noAuth",
		"series are sent to a segmentation model only on a server with authentication: set MDDB_AUTH_ENABLED=true")
	errDicomNoSegmenter = dicomReasonError(http.StatusConflict, dicomFallbackNotConfigured,
		"no segmentation model is configured: set %s", dicomSegmenterURLEnv)
	errDicomSegmenterAddress = dicomReasonError(http.StatusConflict, dicomFallbackNotConfigured,
		"%s names an address the server may not use: one in a private network needs MDDB_OUTBOUND_ALLOW_PRIVATE=true, or its host in MDDB_OUTBOUND_ALLOWLIST", dicomSegmenterURLEnv)
)

// segmenter is the model series may be sent to now, or the reason why there is
// none.
func (s *Server) segmenter() (*segmenter.Client, error) {
	switch {
	case !s.featureEnabled(FeatureDicom) || s.Dicom.Segmenter.URL == "":
		return nil, errDicomNoSegmenter
	case !s.authOn():
		// As for descriptions, MDDB_DICOM_ALLOW_NO_AUTH does not count: somebody has
		// to answer for every series that leaves.
		return nil, errDicomSegmenterNoAuth
	}
	client, err := segmenter.New(s.Dicom.Segmenter.Config)
	if err != nil {
		return nil, errDicomSegmenterAddress
	}
	return client, nil
}

// dicomSegmenterError is the refusal for a failed job. Neither the client nor the
// log gets what the service said, or its address. An error of the series itself
// is returned as it is.
func dicomSegmenterError(err error) error {
	var status *httpclient.ServiceStatusError
	var invalid *segmenter.InvalidError
	var network net.Error
	var call *url.Error
	reason, message := "", ""
	switch {
	case err == nil || errors.Is(err, context.Canceled):
		return err
	case errors.Is(err, segmenter.ErrBusy):
		reason, message = "busy", err.Error()
	case errors.Is(err, segmenter.ErrFailed):
		reason, message = "failed", err.Error()
	case errors.Is(err, segmenter.ErrLost):
		reason, message = "lost", err.Error()
	case errors.As(err, &invalid):
		reason, message = "invalidAnswer", err.Error()
	case errors.As(err, &status):
		reason, message = "refused", fmt.Sprintf("the segmenter refused the request with status %d", status.Status)
	case segmenter.TimedOut(err):
		reason, message = "timeout", "the segmenter did not finish in time"
	case errors.As(err, &call), errors.As(err, &network), errors.Is(err, io.ErrUnexpectedEOF):
		reason, message = "unreachable", "the segmenter cannot be reached"
	default:
		return err
	}
	slog.Warn("a series was not segmented", "reason", reason, "message", message)
	return dicomReasonError(http.StatusBadGateway, reason, "%s", message)
}

// dicomSegmenterRequest asks what the service is and which jobs there are.
type dicomSegmenterRequest struct {
	Collection string `json:"collection"`
}

func (q *dicomSegmenterRequest) collectionName() string { return q.Collection }
func (*dicomSegmenterRequest) action() string           { return "segmenter" }
func (*dicomSegmenterRequest) takesPlaceItself()        {} // it waits for the service

func (q *dicomSegmenterRequest) validate() error {
	if q.Collection == "" {
		return dicomInvalid("missing collection")
	}
	return nil
}

// dicomSegmenterStatus describes the service, with the jobs of a collection.
type dicomSegmenterStatus struct {
	ContractVersion int `json:"contractVersion"`
	// Model, Ready, Structures and EmbeddingDimension are what the service says;
	// Problem is set in their place when it gave no usable answer.
	Model              *segmenter.Model         `json:"model,omitempty"`
	Ready              bool                     `json:"ready"`
	Structures         []dicomSegmenterMeaning  `json:"structures"`
	EmbeddingDimension int                      `json:"embeddingDimension"`
	Problem            string                   `json:"problem,omitempty"`
	MaxJobs            int                      `json:"maxJobs"`
	Jobs               []dicomSegmenterJobState `json:"jobs"`
}

// dicomSegmenterMeaning is a structure the model knows.
type dicomSegmenterMeaning struct {
	Name string `json:"name"`
	// Organ is the one of the server it is stored as, absent for none.
	Organ string `json:"organ,omitempty"`
	// Stored is false for a name the operator left out.
	Stored bool `json:"stored"`
}

func (s *Server) handleDicomSegmenter(w http.ResponseWriter, r *http.Request) {
	serveDicom(s, w, r, dicomEndpoint[*dicomSegmenterRequest, *dicomSegmenterStatus]{
		method: http.MethodGet, run: s.segmenterStatus, write: writeDicomJSON[*dicomSegmenterStatus],
		decode: func(r *http.Request) (*dicomSegmenterRequest, error) {
			return &dicomSegmenterRequest{Collection: r.URL.Query().Get("collection")}, nil
		},
	})
}

func (s *Server) segmenterStatus(ctx context.Context, req *dicomSegmenterRequest) (*dicomSegmenterStatus, error) {
	client, err := s.segmenter()
	if err != nil {
		return nil, err
	}
	status := &dicomSegmenterStatus{
		ContractVersion: segmenter.ContractVersion, Structures: []dicomSegmenterMeaning{}, MaxJobs: s.Dicom.Segmenter.MaxJobs,
		Jobs: s.segmenterJobs.of(req.Collection),
	}
	info, err := client.Info(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err() // the client left
		}
		status.Problem = dicomSegmenterError(err).Error()
		return status, nil
	}
	status.Model, status.Ready, status.EmbeddingDimension = &info.Model, info.Ready, info.EmbeddingDimension
	for _, name := range info.Structures {
		organ, stored := s.Dicom.Segmenter.organ(name)
		status.Structures = append(status.Structures, dicomSegmenterMeaning{name, organ, stored})
	}
	return status, nil
}
