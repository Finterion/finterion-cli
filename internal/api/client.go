// Package api is the HTTP client for the Finterion platform.
//
// In a future iteration this package will be generated from the user-service
// and order-service OpenAPI specs via oapi-codegen. For Phase 1 we hand-roll
// just enough of the surface to ship `login`, `whoami`, and the backtest
// upload flow.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Client talks to user-service + order-service.
type Client struct {
	baseURL    *url.URL
	token      string
	userAgent  string
	httpClient *http.Client
	timeout    time.Duration
}

// Options configures a new Client.
type Options struct {
	BaseURL   string
	Token     string
	UserAgent string
	Timeout   time.Duration
}

// New constructs a Client. baseURL must be HTTPS unless host is localhost.
func New(opts Options) (*Client, error) {
	u, err := url.Parse(opts.BaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse api url: %w", err)
	}
	if u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("api url must have a host and no credentials, query, or fragment")
	}
	if u.Scheme != "https" {
		host := u.Hostname()
		if u.Scheme != "http" || (host != "localhost" && host != "127.0.0.1" && host != "::1") {
			return nil, fmt.Errorf("api url must use https (got %s)", u.Scheme)
		}
	}
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = 30 * time.Second
	}
	return &Client{
		baseURL:   u,
		token:     opts.Token,
		userAgent: opts.UserAgent,
		timeout:   timeout,
		httpClient: &http.Client{
			Timeout: 0, // we set per-request via context; uploads have no idle timeout
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return http.ErrUseLastResponse
			},
			Transport: &http.Transport{
				ResponseHeaderTimeout: timeout,
			},
		},
	}, nil
}

// SetToken updates the bearer token (used by `login` after validation).
func (c *Client) SetToken(t string) { c.token = t }

// HTTPClient exposes the underlying http.Client (used by the upload package
// to share connection pooling and TLS state).
func (c *Client) HTTPClient() *http.Client { return c.httpClient }

// BaseURL returns the configured platform base URL.
func (c *Client) BaseURL() *url.URL { return c.baseURL }

// Token returns the current bearer token.
func (c *Client) Token() string { return c.token }

// UserAgent returns the configured user agent string.
func (c *Client) UserAgent() string { return c.userAgent }

// APIError represents a non-2xx response.
type APIError struct {
	Status           int
	RequestID        string
	Method           string
	Path             string
	Body             string
	ParsedCode       string `json:"code,omitempty"`
	ParsedMsg        string `json:"message,omitempty"`
	OAuthError       string `json:"error,omitempty"`
	OAuthDescription string `json:"error_description,omitempty"`
}

func (e *APIError) Error() string {
	msg := e.ParsedMsg
	if msg == "" {
		msg = e.OAuthDescription
	}
	if msg == "" {
		msg = e.OAuthError
	}
	if msg == "" {
		msg = strings.TrimSpace(e.Body)
	}
	if msg == "" {
		msg = http.StatusText(e.Status)
	}
	return fmt.Sprintf("%s %s -> %d: %s (request id: %s)",
		e.Method, e.Path, e.Status, msg, e.RequestID)
}

// IsUnauthorized reports whether the error is a 401.
func IsUnauthorized(err error) bool {
	var ae *APIError
	if errors.As(err, &ae) {
		return ae.Status == http.StatusUnauthorized
	}
	return false
}

// IsRetryable reports whether the error should be retried (5xx or network).
func IsRetryable(err error) bool {
	var ae *APIError
	if errors.As(err, &ae) {
		return ae.Status >= 500
	}
	// Treat any non-API error (network/timeout) as retryable; the caller
	// caps the retry count.
	return err != nil
}

// Do executes a request with auth + standard headers.
func (c *Client) Do(ctx context.Context, method, path string, body any, out any) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	var (
		reqBody io.Reader
		ct      string
	)
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("marshal body: %w", err)
		}
		reqBody = bytes.NewReader(buf)
		ct = "application/json"
	}

	relative, err := url.Parse(path)
	if err != nil || relative.IsAbs() || relative.Host != "" || relative.Fragment != "" {
		return fmt.Errorf("invalid API request path %q", path)
	}
	full := *c.baseURL
	full.Path = strings.TrimRight(full.Path, "/") + "/" + strings.TrimLeft(relative.Path, "/")
	full.RawPath = ""
	full.RawQuery = relative.RawQuery

	req, err := http.NewRequestWithContext(ctx, method, full.String(), reqBody)
	if err != nil {
		return err
	}
	c.applyHeaders(req, ct)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		ae := &APIError{
			Status:    resp.StatusCode,
			RequestID: resp.Header.Get("X-Request-Id"),
			Method:    method,
			Path:      path,
			Body:      string(raw),
		}
		_ = json.Unmarshal(raw, ae) // best effort
		return ae
	}

	if out != nil {
		if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
			return fmt.Errorf("decode response: %w", err)
		}
	} else {
		_, _ = io.Copy(io.Discard, resp.Body)
	}
	return nil
}

// applyHeaders sets Authorization, User-Agent, X-Request-Id, and content-type.
// Used by Do and exposed for the upload package.
func (c *Client) applyHeaders(req *http.Request, contentType string) {
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	if c.userAgent != "" {
		req.Header.Set("User-Agent", c.userAgent)
	}
	if req.Header.Get("X-Request-Id") == "" {
		req.Header.Set("X-Request-Id", uuid.NewString())
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Accept", "application/json")
}

// ApplyHeaders is a public helper for sibling packages (upload).
func (c *Client) ApplyHeaders(req *http.Request, contentType string) {
	c.applyHeaders(req, contentType)
}
