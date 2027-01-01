package segmenter

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"mddb/internal/httpclient"
	json "mddb/internal/jsonx"
)

const (
	// DefaultTimeout and MaxTimeout bound one series, waiting included.
	DefaultTimeout = 30 * time.Minute
	MaxTimeout     = 4 * time.Hour

	// callTime bounds the short calls, infoTime the one a person waits for.
	callTime = 30 * time.Second
	infoTime = 5 * time.Second
	// maxPoll is the longest pause between two questions about a job.
	maxPoll = 5 * time.Second
	// maxLostPolls is how many questions about a job may fail one after the
	// other, so that a short break of the network does not lose the work.
	maxLostPolls = 5
)

// Config is where the service is, from the configuration of the operator.
type Config struct {
	URL   string
	Token string // #nosec G117 -- operator credential, never logged or returned
	// AllowHTTP permits an address without TLS other than this machine.
	AllowHTTP bool
	Timeout   time.Duration
	// Poll is the pause before the first question about a job, which grows with
	// every one; 0 for the usual.
	Poll time.Duration
}

// CheckURL says what is wrong with an address, without looking it up.
func CheckURL(raw string, allowHTTP bool) error {
	u, err := url.Parse(raw)
	switch {
	case err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https":
		return errors.New("it must be an http or https URL")
	case u.User != nil || u.RawQuery != "" || u.Fragment != "":
		return errors.New("it must have no user, query or fragment")
	case u.Scheme == "http" && !allowHTTP && !httpclient.IsLoopbackHost(u.Hostname()):
		return errors.New("it must be https, unless the service is on this machine")
	}
	return nil
}

// Client is a service that can be asked.
type Client struct {
	config Config
	http   *http.Client
}

// New checks a configuration and returns the client for it.
func New(c Config) (*Client, error) {
	if c.URL == "" || CheckURL(c.URL, c.AllowHTTP) != nil {
		return nil, ErrNotConfigured
	}
	address, err := httpclient.ValidateServiceURL(c.URL)
	if err != nil {
		return nil, ErrNotConfigured
	}
	c.URL = strings.TrimRight(address, "/")
	if c.Timeout <= 0 {
		c.Timeout = DefaultTimeout
	}
	c.Timeout = min(c.Timeout, MaxTimeout)
	if c.Poll <= 0 {
		c.Poll = 500 * time.Millisecond
	}
	return &Client{config: c, http: &http.Client{
		// A redirect would send the pixels to an address nobody configured.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

// Host is the host of the service, for the audit log.
func (c *Client) Host() string {
	u, _ := url.Parse(c.config.URL) // checked by New
	return u.Host
}

// Info asks the service what it is and whether it takes jobs.
func (c *Client) Info(ctx context.Context) (*Info, error) {
	ctx, cancel := context.WithTimeout(ctx, infoTime)
	defer cancel()
	info := &Info{}
	if err := c.ask(ctx, http.MethodGet, "/v1/info", info); err != nil {
		return nil, err
	}
	return info, info.check()
}

// Segment sends a volume, waits for the result and has the service forget both.
// progress is called whenever the service was asked; it may be nil.
func (c *Client) Segment(ctx context.Context, v *Volume, progress func(Progress)) (*Result, error) {
	ctx, cancel := context.WithTimeout(ctx, c.config.Timeout)
	defer cancel()
	id := newJobID()
	path := "/v1/jobs/" + id
	defer func() {
		// Also after a failure and when the caller left: the service must not
		// keep the volume, or go on working on it.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), callTime)
		defer cancel()
		_ = c.ask(ctx, http.MethodDelete, path, nil)
	}()
	if err := c.submit(ctx, v, id); err != nil {
		return nil, err
	}
	if err := c.wait(ctx, path, progress); err != nil {
		return nil, err
	}
	body, err := c.call(ctx, http.MethodGet, path+"/result", nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()
	data, err := io.ReadAll(io.LimitReader(body, MaxResultBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxResultBytes {
		return nil, invalid("it is larger than %d MiB", MaxResultBytes>>20)
	}
	return readResult(data, id, &v.Grid)
}

// newJobID names a job with a random number: nothing about the series.
func newJobID() string {
	name := make([]byte, 16)
	_, _ = rand.Read(name) // it never fails: see crypto/rand
	return hex.EncodeToString(name)
}

// submit sends the volume while it is being read.
func (c *Client) submit(ctx context.Context, v *Volume, id string) error {
	source, sink := io.Pipe()
	written := make(chan error, 1)
	go func() {
		err := v.write(ctx, sink, id)
		_ = sink.CloseWithError(err)
		written <- err
	}()
	body, err := c.call(ctx, http.MethodPost, "/v1/jobs", source)
	_ = source.Close() // ends the writing when the service did not read it all
	if failed := <-written; failed != nil && !errors.Is(failed, io.ErrClosedPipe) {
		err = failed // the series, not the service
	}
	if body != nil {
		httpclient.DrainAndClose(body)
	}
	var refused *httpclient.ServiceStatusError
	if errors.As(err, &refused) && (refused.Status == http.StatusTooManyRequests || refused.Status == http.StatusServiceUnavailable) {
		return ErrBusy
	}
	return err
}

// wait asks about a job until it is done.
func (c *Client) wait(ctx context.Context, path string, progress func(Progress)) error {
	lost := 0
	for pause := c.config.Poll; ; pause = min(maxPoll, pause*3/2) {
		if err := rest(ctx, pause); err != nil {
			return err
		}
		var p Progress
		err := c.askShort(ctx, path, &p)
		var refused *httpclient.ServiceStatusError
		if errors.As(err, &refused) && refused.Status == http.StatusNotFound {
			return ErrLost
		}
		if err != nil {
			if lost++; ctx.Err() != nil || lost >= maxLostPolls {
				return errors.Join(ctx.Err(), err)
			}
			continue
		}
		lost = 0
		if done, err := take(p, progress); done || err != nil {
			return err
		}
	}
}

// rest waits for a while, or until the context ends.
func rest(ctx context.Context, pause time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(pause):
		return nil
	}
}

// take looks at the state of a job and passes it on while the job is not done.
// progress may be nil.
func take(p Progress, progress func(Progress)) (done bool, err error) {
	if p.Fraction != nil && !(*p.Fraction >= 0 && *p.Fraction <= 1) {
		p.Fraction = nil
	}
	switch p.State {
	case StateDone:
		return true, nil
	case StateFailed:
		return false, ErrFailed
	case StateQueued, StateRunning:
		if progress != nil {
			progress(p)
		}
		return false, nil
	}
	return false, invalid("the job has an unknown state")
}

func (c *Client) askShort(ctx context.Context, path string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, callTime)
	defer cancel()
	return c.ask(ctx, http.MethodGet, path, out)
}

// ask makes a call without a body and reads a short JSON answer into out, which
// may be nil.
func (c *Client) ask(ctx context.Context, method, path string, out any) error {
	body, err := c.call(ctx, method, path, nil)
	if err != nil {
		return err
	}
	defer httpclient.DrainAndClose(body)
	if out == nil {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(body, maxHeaderBytes))
	if err != nil {
		return err
	}
	if json.Unmarshal(data, out) != nil {
		return invalid("it is no JSON of the expected form")
	}
	return nil
}

// call returns the body of an answer with a status of success. The error of any
// other is a *httpclient.ServiceStatusError without what the service said: that
// may repeat what it was sent.
func (c *Client) call(ctx context.Context, method, path string, body io.Reader) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.config.URL+path, body) // #nosec G704 -- URL from operator config, validated by ValidateServiceURL
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/gzip")
	}
	if c.config.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.config.Token)
	}
	// The result is gzip already; without this the transport would ask for
	// another layer.
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := c.http.Do(req) // #nosec G704 -- as above
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		httpclient.DrainAndClose(resp.Body)
		return nil, &httpclient.ServiceStatusError{Status: resp.StatusCode}
	}
	return resp.Body, nil
}

// TimedOut reports whether a call failed because the service took too long.
func TimedOut(err error) bool {
	var ne net.Error
	return errors.Is(err, context.DeadlineExceeded) || errors.As(err, &ne) && ne.Timeout()
}
