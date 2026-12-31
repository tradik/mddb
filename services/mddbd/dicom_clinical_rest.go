package main

import (
	"context"
	"net/http"
	"net/url"
)

// Serving the entries of clinicians (dicom_clinical_record.go).

// serveDicomEntry serves a route that takes a small JSON body and changes what is
// stored.
func serveDicomEntry[Q any, Req interface {
	*Q
	dicomRequest
}, Resp any](s *Server, w http.ResponseWriter, r *http.Request, run func(context.Context, Req) (Resp, error), write func(http.ResponseWriter, Resp) error) {
	r.Body = http.MaxBytesReader(w, r.Body, dicomEventMaxBody)
	serveDicom(s, w, r, dicomEndpoint[Req, Resp]{
		method: http.MethodPost, run: run, write: write, writes: true,
		decode: func(r *http.Request) (Req, error) {
			req := Req(new(Q))
			return req, decodeDicomBody(r, req)
		},
	})
}

// dicomFlag reads a parameter that is true or false, false when it is absent.
func dicomFlag(query url.Values, name string) (bool, error) {
	switch query.Get(name) {
	case "", "false":
		return false, nil
	case "true":
		return true, nil
	}
	return false, dicomInvalid("%s must be true or false", name)
}
