package api

import (
	"context"
	"net/http"
)

// Me is the response shape for GET /v1/me (user-service).
type Me struct {
	UserID int64  `json:"user_id"`
	Email  string `json:"email"`
	OrgID  int64  `json:"org_id"`
	Name   string `json:"name,omitempty"`
}

// GetMe returns the authenticated user.
func (c *Client) GetMe(ctx context.Context) (*Me, error) {
	var out Me
	if err := c.Do(ctx, http.MethodGet, "/v1/me", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Limits describes per-account upload limits returned by /v1/me/limits.
type Limits struct {
	MaxFileBytes  int64 `json:"max_file_bytes"`
	MaxTotalBytes int64 `json:"max_total_bytes"`
}

// GetLimits returns the upload limits for the current account.
func (c *Client) GetLimits(ctx context.Context) (*Limits, error) {
	var out Limits
	if err := c.Do(ctx, http.MethodGet, "/v1/me/limits", nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// --- backtests ---

// StudyCreateRequest matches the manifest contract negotiated with the
// order-service team. Only the fields we are confident about are included.
type StudyCreateRequest struct {
	StudyID     string            `json:"study_id,omitempty"` // attach to existing
	AlgorithmID string            `json:"algorithm_id"`
	Name        string            `json:"name,omitempty"`
	Tags        []string          `json:"tags,omitempty"`
	Metadata    map[string]any    `json:"metadata,omitempty"`
	Artifacts   []ExpectedArtifact `json:"artifacts,omitempty"`
}

// ExpectedArtifact lets the server pre-allocate storage slots if it wishes.
type ExpectedArtifact struct {
	Path        string `json:"path"`
	ContentType string `json:"content_type,omitempty"`
	SizeBytes   int64  `json:"size_bytes,omitempty"`
}

// StudyCreateResponse is what /v1/studies returns.
type StudyCreateResponse struct {
	StudyID string `json:"study_id"`
	RunID   string `json:"run_id"`
}

// CreateStudy negotiates a new study/run with the order-service.
func (c *Client) CreateStudy(ctx context.Context, req *StudyCreateRequest) (*StudyCreateResponse, error) {
	var out StudyCreateResponse
	if err := c.Do(ctx, http.MethodPost, "/v1/studies", req, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// FinalizeRun marks the run complete and triggers post-processing.
func (c *Client) FinalizeRun(ctx context.Context, runID string) error {
	return c.Do(ctx, http.MethodPost, "/v1/runs/"+runID+"/finalize", struct{}{}, nil)
}

// Run is the read model used by `backtest list` and `backtest get`.
type Run struct {
	RunID     string         `json:"run_id"`
	StudyID   string         `json:"study_id"`
	Status    string         `json:"status"`
	CreatedAt string         `json:"created_at"`
	Metrics   map[string]any `json:"metrics,omitempty"`
	URL       string         `json:"url,omitempty"`
}

// ListRuns returns recent runs (paginated server-side; Phase 1 just shows the
// first page).
func (c *Client) ListRuns(ctx context.Context, limit int) ([]Run, error) {
	if limit <= 0 {
		limit = 20
	}
	var out struct {
		Runs []Run `json:"runs"`
	}
	path := "/v1/runs?limit=" + itoa(limit)
	if err := c.Do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return out.Runs, nil
}

// GetRun returns a single run by id.
func (c *Client) GetRun(ctx context.Context, runID string) (*Run, error) {
	var out Run
	if err := c.Do(ctx, http.MethodGet, "/v1/runs/"+runID, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

func itoa(n int) string {
	// Avoid importing strconv just for this; n is small + non-negative.
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
