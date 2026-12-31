package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"

	"mddb/internal/audit"
	"mddb/internal/segmenter"
)

// What leaves the server for the segmentation model: whether a series may go, what
// is sent of it, and the record of that in the audit log.

func (s *Server) checkToSegment(ctx context.Context, collection, key string, allowRecognizable bool) error {
	doc, err := s.loadDicomSeriesDoc(ctx, collection, key)
	if err != nil {
		return err
	}
	return s.readDicomSeries(ctx, collection, key, func(d *dicomSeries) error {
		_, err := s.outgoingVolume(d, dicomCode(first(doc.Meta[dicomMetaBodyPart])), allowRecognizable)
		return err
	})
}

// outgoingVolume is what is sent of a series: its values and where they lie. It
// refuses a series without HU, one that is no regular stack, and one whose
// pictures may show who the person is.
func (s *Server) outgoingVolume(d *dicomSeries, bodyPart string, allowRecognizable bool) (*segmenter.Volume, error) {
	if err := d.checkHU(); err != nil {
		return nil, dicomReasonError(http.StatusConflict, dicomReasonNotCT, "%s", err)
	}
	frame, err := d.dicomFrame()
	if err != nil {
		return nil, dicomReasonError(http.StatusConflict, "geometry", "%s", err)
	}
	if _, err := s.mayDescribe(d.manifest, bodyPart, allowRecognizable); err != nil {
		return nil, err
	}
	reader, padding := d.maskReader()
	return &segmenter.Volume{Reader: reader, Padding: padding, Grid: segmenter.Grid{
		Slices: frame.Dims.Slices, Rows: frame.Dims.Rows, Columns: frame.Dims.Columns,
		OriginMm: frame.Origin, ColumnStepMm: frame.Steps[0], RowStepMm: frame.Steps[1], SliceStepMm: frame.Steps[2],
	}}, nil
}

// auditDicomSending records that a series is about to leave the server, for which
// host, whatever becomes of it.
func (s *Server) auditDicomSending(ctx context.Context, collection, key, subject, host string) {
	s.auditDicom(ctx, audit.AuditEvent{
		Action: "dicom.segmenter.send", Resource: "/v1/dicom/segmenter/run", Collection: collection, IP: mcpCallerFrom(ctx).clientIP,
	}, dicomAuditDetail{Status: http.StatusAccepted, SubjectID: subject, SeriesRef: dicomSeriesRef(collection, key), Host: host})
}

// dicomSeriesRef names a series in the audit log, whose key holds UIDs: the start
// of the SHA-256 of the collection and the key, with a line break between them.
func dicomSeriesRef(collection, key string) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{collection, key}, "\n")))
	return hex.EncodeToString(sum[:8])
}
