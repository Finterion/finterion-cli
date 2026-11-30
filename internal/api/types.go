package api

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
)

// Me is the gateway's GET /web/me identity and membership response.
type Me struct {
	UserID        int64                    `json:"user_id"`
	Email         string                   `json:"email"`
	Username      string                   `json:"username"`
	Organizations []OrganizationMembership `json:"organizations"`
}

type OrganizationMembership struct {
	ID          int64    `json:"id"`
	Permissions []string `json:"permissions"`
}

type Organization struct {
	ID          int64    `json:"id"`
	Name        string   `json:"name"`
	Title       string   `json:"title"`
	Permissions []string `json:"permissions,omitempty"`
}

// GetMe returns the authenticated user.
func (c *Client) GetMe(ctx context.Context) (*Me, error) {
	var out Me
	if err := c.Do(ctx, http.MethodGet, "/web/me", nil, &out); err != nil {
		return nil, err
	}
	if out.UserID <= 0 {
		return nil, fmt.Errorf("identity response is missing a valid user_id")
	}
	return &out, nil
}

// OrganizationsFor resolves names only for memberships from the identity endpoint.
func (c *Client) OrganizationsFor(ctx context.Context, me *Me) ([]Organization, error) {
	organizations := make([]Organization, 0, len(me.Organizations))
	seen := make(map[int64]bool)
	for _, membership := range me.Organizations {
		if membership.ID <= 0 || seen[membership.ID] {
			return nil, fmt.Errorf("identity response contains an invalid or duplicate organization ID")
		}
		seen[membership.ID] = true
		var org Organization
		if err := c.Do(ctx, http.MethodGet, "/web/me/organizations/"+strconv.FormatInt(membership.ID, 10), nil, &org); err != nil {
			return nil, err
		}
		if org.ID != membership.ID {
			return nil, fmt.Errorf("organization response ID does not match requested membership")
		}
		org.Permissions = membership.Permissions
		organizations = append(organizations, org)
	}
	return organizations, nil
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
	StudyID     string             `json:"study_id,omitempty"` // attach to existing
	AlgorithmID string             `json:"algorithm_id"`
	Name        string             `json:"name,omitempty"`
	Tags        []string           `json:"tags,omitempty"`
	Metadata    map[string]any     `json:"metadata,omitempty"`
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
