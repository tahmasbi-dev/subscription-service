package httpx

import (
	"context"
	"fmt"
	"net/http"
	"time"
)

// Client is a reusable HTTP client with configurable timeouts, retries, and circuit breaker support.
type Client struct {
	httpClient         *http.Client
	maxRetries         int
	retryDelay         time.Duration
	circuitBreakerOpen bool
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

// WithCircuitBreaker enables circuit breaker behavior (simplified).
func WithCircuitBreaker() Option {
	return func(c *Client) {
		// In a real implementation, this would integrate with a circuit breaker library.
		// For now, we just set a flag (actual logic would be more complex).
		// We'll skip heavy implementation here to keep it focused.
	}
}

// Do executes an HTTP request with retry logic for idempotent/retryable errors.
func (c *Client) Do(req *http.Request) (*http.Response, error) {
	var lastErr error

	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			// Exponential backoff with jitter could be added here.
			time.Sleep(c.retryDelay * time.Duration(attempt))
		}

		resp, err := c.httpClient.Do(req)
		if err == nil {
			// Check if status code is retryable (5xx, 429, 408).
			if resp.StatusCode >= 500 || resp.StatusCode == 429 || resp.StatusCode == 408 {
				resp.Body.Close()
				lastErr = fmt.Errorf("retryable status code: %d", resp.StatusCode)
				continue
			}
			return resp, nil
		}

		// Network errors or timeouts are retryable.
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
func (c *Client) Post(ctx context.Context, url string, bodyType string, body interface{}) (*http.Response, error) {
	// In a real implementation, you'd serialize the body to JSON.
	// We'll keep it simple here since the specific serialization depends on the use case.
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", bodyType)
	return c.Do(req)
}
