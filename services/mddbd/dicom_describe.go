package main

import (
	"context"
	"net/http"
	"slices"
	"time"
	"unicode/utf8"

	"golang.org/x/text/language"

	"mddb/internal/describe"
	"mddb/internal/volume"
)

// POST /v1/dicom/describe: a language model outside the server gets some slices
// of a series as images, and what it writes is stored under the series.
//
// This is the only function of the module that lets pixels leave the server, so
// everything has to agree first: the module, MDDB_DICOM_DESCRIBE, a model with
// settings of its own, a signed-in user with write permission, and the series
// (dicom_describe_images.go, which also decides what goes along). There is no
// MCP tool for it: a model must not be able to send images out.

const (
	dicomDescribeSlices    = 8  // unless the request says otherwise
	dicomDescribeMaxSlices = 16 // of one request
	dicomDescribeMaxFocus  = 500
	// dicomDescribeMaxBody bounds the body of a request.
	dicomDescribeMaxBody = 64 << 10
	// dicomDescribeRetrySeconds is when a request may be tried again that found
	// another one running.
	dicomDescribeRetrySeconds = 15
	// dicomDescribeAnswerTime is what a request may take beyond the call of the
	// model: to draw the images, and to store and send the answer.
	dicomDescribeAnswerTime = time.Minute
)

var errDicomDescribeBusy = error(&dicomError{status: http.StatusServiceUnavailable, retryAfter: dicomDescribeRetrySeconds,
	message: "the server is having another description made: try again later"})

// dicomDescribes has one place: the server makes one description at a time.
var dicomDescribes = callerLimit{total: 1, perCaller: 1, full: errDicomDescribeBusy, callerFull: errDicomDescribeBusy}

// dicomWindowNumbers is a window of a request; both numbers are needed.
type dicomWindowNumbers struct {
	Center *float64 `json:"center"`
	Width  *float64 `json:"width"`
}

// dicomDescribeRequest names a series and what of it to describe.
type dicomDescribeRequest struct {
	Collection string `json:"collection"`
	Key        string `json:"key"`
	// Slices are the images to send, counted from 0; or Count of them, spread
	// over the series or over the slices of Mask.
	Slices []int  `json:"slices"`
	Count  int    `json:"count"`
	Mask   string `json:"mask"`
	// Window defaults to that of the series.
	Window *dicomWindowNumbers `json:"window"`
	// Language is the BCP 47 tag of the language to write in.
	Language string `json:"language"`
	// Focus is sent to the model as it is.
	Focus string `json:"focus"`
	// AllowRecognizable lets images go that show a head or face.
	AllowRecognizable bool `json:"allowRecognizable"`

	// image holds the parameters shared with GET /v1/dicom/image; set by
	// validate.
	image dicomImageRequest
}

func (q *dicomDescribeRequest) collectionName() string { return q.Collection }

func (*dicomDescribeRequest) action() string { return "describe" }

func (q *dicomDescribeRequest) validate() error {
	q.image = dicomImageRequest{Collection: q.Collection, Key: q.Key, Mask: q.Mask, MaxSize: dicomDescribeMaxEdge}
	if w := q.Window; w != nil {
		if w.Center == nil || w.Width == nil {
			return dicomInvalid("window needs center and width")
		}
		q.image.Center, q.image.Width = w.Center, w.Width
	}
	if err := q.image.validate(); err != nil {
		return err
	}
	if err := q.checkSlices(); err != nil {
		return err
	}
	if q.Language == "" {
		q.Language = "en"
	}
	tag, err := language.Parse(q.Language)
	if err != nil || len(q.Language) > dicomMaxLanguage || len(tag.Extensions()) > 0 {
		return dicomInvalid("language must be a BCP 47 tag such as en or pt-BR")
	}
	q.Language = tag.String()
	if utf8.RuneCountInString(q.Focus) > dicomDescribeMaxFocus {
		return dicomInvalid("focus is longer than %d characters", dicomDescribeMaxFocus)
	}
	q.Focus = clipDicomText(q.Focus, len(q.Focus))
	return nil
}

// dicomMaxLanguage is the length of a tag that the standard asks everybody to
// accept (RFC 5646 section 4.4.1).
const dicomMaxLanguage = 35

// checkSlices requires one way to choose slices, and sorts those that are named.
func (q *dicomDescribeRequest) checkSlices() error {
	if q.Slices == nil {
		if q.Count == 0 {
			q.Count = dicomDescribeSlices
		}
		if q.Count < 1 || q.Count > dicomDescribeMaxSlices {
			return dicomInvalid("count must be 1 to %d", dicomDescribeMaxSlices)
		}
		return nil
	}
	if q.Count != 0 || q.Mask != "" {
		return dicomInvalid("give either slices, or count and mask")
	}
	slices.Sort(q.Slices)
	n := len(q.Slices)
	if n == 0 || n > dicomDescribeMaxSlices || len(slices.Compact(slices.Clone(q.Slices))) != n {
		return dicomInvalid("slices must hold 1 to %d different slices", dicomDescribeMaxSlices)
	}
	if q.Slices[0] < 0 || q.Slices[n-1] >= volume.MaxSlices {
		return dicomInvalid("slices must be 0 to %d", volume.MaxSlices-1)
	}
	return nil
}

func (s *Server) handleDicomDescribe(w http.ResponseWriter, r *http.Request) {
	// The model takes longer than the write timeout, which began with the
	// request.
	liftWriteDeadline(w, r)
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(describe.MaxTimeout + dicomDescribeAnswerTime))
	r.Body = http.MaxBytesReader(w, r.Body, dicomDescribeMaxBody)
	serveDicom(s, w, r, dicomEndpoint[*dicomDescribeRequest, *dicomDescribeResponse]{
		method: http.MethodPost, decode: decodeDicomDescribe, run: s.dicomDescribe, write: writeDicomJSON[*dicomDescribeResponse], writes: true,
	})
}

func decodeDicomDescribe(r *http.Request) (*dicomDescribeRequest, error) {
	req := &dicomDescribeRequest{}
	return req, decodeDicomBody(r, req)
}

// dicomDescribe has the images of a validated request described and stores the
// text. Nothing is read before it is known that they may be sent.
func (s *Server) dicomDescribe(ctx context.Context, req *dicomDescribeRequest) (*dicomDescribeResponse, error) {
	model, err := s.describingModel()
	if err != nil {
		return nil, err
	}
	outgoing, err := s.dicomImagesToDescribe(ctx, req)
	if err != nil {
		return nil, err
	}
	text, err := askDescribingModel(ctx, model, outgoing.prompt(req), outgoing.images)
	if err != nil {
		return nil, err
	}
	return s.storeDicomDescription(ctx, req, &dicomNewDescription{
		text: text, model: model.Model(), language: req.Language, indexes: outgoing.indexes, window: outgoing.window,
		digest: outgoing.digest, warning: outgoing.warning, orientation: outgoing.layout.orientation(),
	})
}
