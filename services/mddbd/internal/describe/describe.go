// Package describe asks a language model that accepts images to put a few
// pictures into words.
//
// It speaks one request shape, POST {apiUrl}/chat/completions with the pictures
// as data URIs, and is built like internal/rerank: its settings, one transport,
// and errors that say what went wrong without repeating what was sent. It knows
// nothing about where the pictures come from; whether they may leave the server
// is decided before it is called.
package describe

import (
	"context"
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"mddb/internal/envconf"
	"mddb/internal/httpclient"
	json "mddb/internal/jsonx"
)

const (
	// DefaultTimeout and MaxTimeout bound one call.
	DefaultTimeout = time.Minute
	MaxTimeout     = 2 * time.Minute

	// maxResponseBytes bounds an answer, which is a page of text at most.
	maxResponseBytes = 1 << 20
)

// ErrNotConfigured: the URL, the key or the model is missing, or the URL is not
// one the server may call.
var ErrNotConfigured = errors.New("the describing model needs a usable URL, a key and a model name")

// ErrInvalidResponse marks an answer that holds no text.
var ErrInvalidResponse = errors.New("the describing model returned no text")

// Config is the describing model's settings, from the environment or from a
// stored configuration. Nothing stands in for one that is missing: pictures go
// only where the operator said that pictures go.
type Config struct {
	APIURL  string
	APIKey  string // #nosec G117 -- operator credential, never logged or returned
	Model   string
	Timeout time.Duration
}

// ConfigFromEnv reads MDDB_DESCRIBE_*.
func ConfigFromEnv() Config {
	return Config{
		APIURL:  os.Getenv("MDDB_DESCRIBE_API_URL"),
		APIKey:  os.Getenv("MDDB_DESCRIBE_API_KEY"),
		Model:   os.Getenv("MDDB_DESCRIBE_MODEL"),
		Timeout: time.Duration(envconf.Int("MDDB_DESCRIBE_TIMEOUT_MS", int(DefaultTimeout/time.Millisecond))) * time.Millisecond,
	}
}

// Client is a model that can be asked.
type Client struct {
	config Config
	http   *http.Client
}

// New checks a configuration and returns the client for it.
func New(c Config) (*Client, error) {
	if c.APIURL == "" || c.APIKey == "" || c.Model == "" {
		return nil, ErrNotConfigured
	}
	url, err := httpclient.ValidateServiceURL(c.APIURL)
	if err != nil {
		return nil, ErrNotConfigured
	}
	c.APIURL = strings.TrimRight(url, "/") + "/chat/completions"
	if c.Timeout <= 0 {
		c.Timeout = DefaultTimeout
	}
	c.Timeout = min(c.Timeout, MaxTimeout)
	return &Client{config: c, http: &http.Client{
		Timeout: c.Timeout,
		// A redirect would send the pictures to an address nobody configured.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

// Model is the configured model name.
func (c *Client) Model() string { return c.config.Model }

// Image is one picture and the line that introduces it.
type Image struct {
	Caption string
	PNG     []byte
}

type message struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

type part struct {
	Type     string    `json:"type"`
	Text     string    `json:"text,omitempty"`
	ImageURL *imageURL `json:"image_url,omitempty"`
}

type imageURL struct {
	URL string `json:"url"`
}

type request struct {
	Model    string    `json:"model"`
	Messages []message `json:"messages"`
}

type response struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
}

// Describe sends the instructions, the text and the pictures, and returns what
// the model wrote. The error of a refused call is a
// *httpclient.ServiceStatusError.
func (c *Client) Describe(ctx context.Context, instructions, text string, images []Image) (string, error) {
	parts := []part{{Type: "text", Text: text}}
	for _, image := range images {
		parts = append(parts, part{Type: "text", Text: image.Caption}, part{Type: "image_url",
			ImageURL: &imageURL{"data:image/png;base64," + base64.StdEncoding.EncodeToString(image.PNG)}})
	}
	raw, err := httpclient.PostServiceJSON(ctx, c.http, c.config.APIURL, c.config.APIKey, request{
		Model: c.config.Model, Messages: []message{{"system", instructions}, {"user", parts}},
	}, maxResponseBytes)
	if err != nil {
		return "", err
	}
	var answer response
	if json.Unmarshal(raw, &answer) != nil || len(answer.Choices) == 0 || strings.TrimSpace(answer.Choices[0].Message.Content) == "" {
		return "", ErrInvalidResponse
	}
	return answer.Choices[0].Message.Content, nil
}

// TimedOut reports whether a call failed because the model took too long.
func TimedOut(err error) bool {
	var ne net.Error
	return errors.Is(err, context.DeadlineExceeded) || errors.As(err, &ne) && ne.Timeout()
}
