package httpclient

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"

	json "mddb/internal/jsonx"
)

// maxErrorBytes bounds what a failing service can say back (as SEC-013 does
// for embedding providers): enough for an error string, not a page.
const maxErrorBytes = 512

// ServiceStatusError is an answer of a model service with a status other than
// 200. Its text names the status alone: what the service said may repeat what
// it was sent, so a caller has to ask for it.
type ServiceStatusError struct {
	Status int
	// Said is the start of the body.
	Said string
}

func (e *ServiceStatusError) Error() string {
	return fmt.Sprintf("the service answered with HTTP status %d", e.Status)
}

// PostServiceJSON sends body as JSON to a model service and returns the start of
// its answer, at most maxBytes. The key goes into a bearer header unless it is
// empty. url comes from the operator's configuration, checked with
// ValidateServiceURL; the context and the client limit the time.
func PostServiceJSON(ctx context.Context, client *http.Client, url, apiKey string, body any, maxBytes int64) ([]byte, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("encode request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(data)) // #nosec G704 -- URL from operator config, validated by ValidateServiceURL
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := client.Do(req) // #nosec G704 -- URL from operator config, validated by ValidateServiceURL
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		said, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBytes))
		return nil, &ServiceStatusError{Status: resp.StatusCode, Said: string(said)}
	}
	answer, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	return answer, nil
}
