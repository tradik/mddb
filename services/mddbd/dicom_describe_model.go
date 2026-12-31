package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode"

	"mddb/internal/describe"
	"mddb/internal/httpclient"
)

// The model that describes images: whether there is one that may be asked, and
// asking it. It has settings of its own, a stored default configuration of kind
// "describe" or else MDDB_DESCRIBE_*. Those of the embedding and reranking
// providers never stand in: they were given for text.

// dicomMaxModelText bounds the text of the model, in bytes.
const dicomMaxModelText = 16 << 10

// dicomReasonError is a refusal with a code a client can act on.
func dicomReasonError(status int, reason, format string, args ...any) error {
	err := dicomErrorf(status, format, args...).(*dicomError)
	err.detail = map[string]any{"reason": reason}
	return err
}

var (
	errDicomDescribeNoAuth = dicomReasonError(http.StatusForbidden, "noAuth",
		"images are sent to a model only on a server with authentication: set MDDB_AUTH_ENABLED=true")
	errDicomDescribeOff = dicomReasonError(http.StatusForbidden, "off",
		"sending images to a model is switched off: %s=true allows it", dicomDescribeEnv)
	errDicomNoDescribingModel = dicomReasonError(http.StatusConflict, "notConfigured",
		"no describing model is configured: set MDDB_DESCRIBE_API_URL, MDDB_DESCRIBE_API_KEY and MDDB_DESCRIBE_MODEL, "+
			"or a complete default configuration of kind describe")
)

// describingModel is the model images may be sent to now, or the reason why
// there is none. It is looked up every time, so that a changed or removed
// configuration counts from the next request on.
func (s *Server) describingModel() (*describe.Client, error) {
	switch {
	case !s.featureEnabled(FeatureDicom) || !s.Dicom.Describe:
		return nil, errDicomDescribeOff
	case !s.authOn():
		// MDDB_DICOM_ALLOW_NO_AUTH does not count here: somebody has to answer
		// for every image that leaves.
		return nil, errDicomDescribeNoAuth
	}
	config := describe.ConfigFromEnv()
	if stored, err := s.defaultModelConfig(ConfigKindDescribe); err == nil {
		config = describe.Config{APIURL: stored.APIURL, APIKey: stored.APIKey, Model: stored.Model,
			Timeout: time.Duration(stored.TimeoutMs) * time.Millisecond}
	}
	model, err := describe.New(config)
	if err != nil {
		return nil, errDicomNoDescribingModel
	}
	return model, nil
}

// askDescribingModel sends a text, with images or without, and returns what the
// model wrote.
func askDescribingModel(ctx context.Context, model *describe.Client, instructions, prompt string, images []describe.Image) (string, error) {
	noteDicomSent(ctx, len(images), model.Model())
	text, err := model.Describe(ctx, instructions, prompt, images)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err() // the client left
		}
		return "", dicomModelError(err)
	}
	if text = cleanModelText(text); text == "" {
		return "", dicomModelError(describe.ErrInvalidResponse)
	}
	return text, nil
}

// dicomModelError is the refusal for a failed call. Neither the client nor the
// log gets what the model's service said, which may repeat what it was sent, or
// the text of a network error, which names its address.
func dicomModelError(err error) error {
	refused := &dicomError{status: http.StatusBadGateway, message: "the describing model cannot be reached"}
	var failed *httpclient.ServiceStatusError
	switch {
	case errors.As(err, &failed):
		refused.message = "the describing model refused the request"
		refused.detail = map[string]any{"providerStatus": failed.Status}
		slog.Warn("the describing model refused a request", "status", failed.Status)
		return refused
	case errors.Is(err, describe.ErrInvalidResponse):
		refused.message = describe.ErrInvalidResponse.Error()
	case describe.TimedOut(err):
		refused.message = "the describing model did not answer in time"
	}
	slog.Warn("no description was made", "reason", refused.message)
	return refused
}

// cleanModelText is what the model wrote without control characters and those
// that change the direction of text, cut to dicomMaxModelText. Lines stay.
func cleanModelText(text string) string {
	text = strings.Map(func(r rune) rune {
		if r != '\n' && r != '\t' && unicode.In(r, unicode.Cc, unicode.Bidi_Control) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(text, ""))
	if len(text) > dicomMaxModelText {
		text = strings.ToValidUTF8(text[:dicomMaxModelText], "")
	}
	return strings.TrimSpace(text)
}
