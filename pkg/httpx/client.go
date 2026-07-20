package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"time"
)

const maxBackoff = 10 * time.Second

// Client is a reusable HTTP client with configurable timeouts, retries support.
type Client struct {
	httpClient *http.Client
	maxRetries int
	retryDelay time.Duration
}

// Option defines a functional option for configuring the HTTP client.
type Option func(*Client)

// NewClient creates a new HTTP client with default settings.
func NewClient(opts ...Option) *Client {
	c := &Client{
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		maxRetries: 3,
		retryDelay: 500 * time.Millisecond,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// WithTimeout sets the request timeout.
func WithTimeout(timeout time.Duration) Option {
	return func(c *Client) {
		c.httpClient.Timeout = timeout
	}
}

// WithRetry sets the maximum number of retries and the delay between them.
func WithRetry(maxRetries int, delay time.Duration) Option {
	return func(c *Client) {
		c.maxRetries = maxRetries
		c.retryDelay = delay
	}
}

// Do executes an HTTP request with retry logic for idempotent/retryable errors.
func (c *Client) Do(req *http.Request) (*http.Response, error) {
	var lastErr error
	// Store the original body for retries (if it's a GET, body is nil)
	var bodyBytes []byte
	if req.Body != nil && req.GetBody == nil {
		// If GetBody is not set, we cannot retry safely; we'll read it once.
		// Better to enforce that callers use GetBody or we create a fresh reader each time.
		// For simplicity, we'll copy the body.
		var err error
		bodyBytes, err = io.ReadAll(req.Body)
		req.Body.Close()
		if err != nil {
			return nil, err
		}
	}

	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		select {
		case <-req.Context().Done():
			return nil, req.Context().Err()
		default:
		}

		if attempt > 0 {
			backoff := c.retryDelay * time.Duration(1<<attempt)
			jitter := time.Duration(rand.Int63n(int64(backoff / 2)))
			sleep := backoff + jitter
			if sleep > maxBackoff {
				sleep = maxBackoff
			}
			time.Sleep(sleep)
		}

		// Recreate the body for retries
		if len(bodyBytes) > 0 {
			req.Body = io.NopCloser(bytes.NewReader(bodyBytes))
			req.ContentLength = int64(len(bodyBytes))
		}

		resp, err := c.httpClient.Do(req)
		if err == nil {
			if resp.StatusCode >= 500 || resp.StatusCode == 429 || resp.StatusCode == 408 {
				resp.Body.Close()
				lastErr = fmt.Errorf("retryable status code: %d", resp.StatusCode)
				continue
			}
			return resp, nil
		}
		lastErr = err
	}
	return nil, fmt.Errorf("max retries exceeded: %w", lastErr)
}

// Get is a convenience method for GET requests.
func (c *Client) Get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	return c.Do(req)
}

// Post is a convenience method for POST requests.
func (c *Client) Post(ctx context.Context, url string, contentType string, body interface{}) (*http.Response, error) {
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, &buf)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", contentType)
	return c.Do(req)
}
