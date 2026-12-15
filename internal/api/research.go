package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
)

var experimentID = regexp.MustCompile(`^[a-f0-9]{64}$`)
var experimentPath = regexp.MustCompile(`^configurations/([a-f0-9]{64})/definition\.json\.gz$`)

type ExperimentInput struct {
	Name             string          `json:"name"`
	Description      string          `json:"description"`
	AlgorithmID      *int64          `json:"algorithm_id"`
	Definition       json.RawMessage `json:"definition"`
	RunConfiguration json.RawMessage `json:"run_configuration,omitempty"`
}

type Experiment struct {
	ID             string `json:"id"`
	Revision       string `json:"revision"`
	OrganizationID int64  `json:"organization_id,omitempty"`
	Name           string `json:"name"`
	Description    string `json:"description"`
	CandidateCount string `json:"candidate_count"`
}

type ExperimentPage struct {
	Items     []Experiment `json:"items"`
	NextToken *string      `json:"next_token"`
}

type ExperimentEstimate struct {
	CandidateCount string `json:"candidateCount"`
	Batch          struct {
		TotalBatches string `json:"totalBatches"`
	} `json:"batch"`
}

func researchPath(organizationID int64, resource string) (string, error) {
	if organizationID <= 0 {
		return "", fmt.Errorf("a selected organization is required")
	}
	return fmt.Sprintf("/web/v1/organizations/%d/research/%s", organizationID, resource), nil
}

func (c *Client) EstimateExperiment(ctx context.Context, organizationID int64, input ExperimentInput) (json.RawMessage, error) {
	path, err := researchPath(organizationID, "estimate")
	if err != nil {
		return nil, err
	}
	var result json.RawMessage
	err = c.Do(ctx, http.MethodPost, path, map[string]any{
		"definition": input.Definition, "batch_size": 64, "include_variants": true,
	}, &result)
	if err != nil {
		return nil, err
	}
	var estimate ExperimentEstimate
	if err := json.Unmarshal(result, &estimate); err != nil {
		return nil, fmt.Errorf("invalid experiment estimate: %w", err)
	}
	if estimate.CandidateCount == "" || estimate.Batch.TotalBatches == "" {
		return nil, fmt.Errorf("experiment estimate is missing candidate or batch counts")
	}
	return result, nil
}

func (c *Client) CreateExperiment(ctx context.Context, organizationID int64, input ExperimentInput) (*Experiment, error) {
	path, err := researchPath(organizationID, "signal-research-configurations")
	if err != nil {
		return nil, err
	}
	var result Experiment
	if err := c.Do(ctx, http.MethodPost, path, input, &result); err != nil {
		return nil, err
	}
	if !experimentID.MatchString(result.ID) || !experimentID.MatchString(result.Revision) {
		return nil, fmt.Errorf("experiment creation response is missing a valid ID or revision; review the website before retrying")
	}
	return &result, nil
}

func (c *Client) ListExperiments(ctx context.Context, organizationID int64, limit int, token string) (*ExperimentPage, error) {
	if limit < 1 || limit > 100 {
		return nil, fmt.Errorf("page limit must be 1-100")
	}
	query := url.Values{"prefix": {"configurations/"}, "limit": {fmt.Sprint(limit)}}
	if token != "" {
		query.Set("token", token)
	}
	path, err := researchPath(organizationID, "workspace?"+query.Encode())
	if err != nil {
		return nil, err
	}
	var workspace struct {
		Items []struct {
			Path string `json:"path"`
		} `json:"items"`
		NextToken *string `json:"next_token"`
	}
	if err := c.Do(ctx, http.MethodGet, path, nil, &workspace); err != nil {
		return nil, err
	}
	if workspace.Items == nil || workspace.NextToken != nil && (*workspace.NextToken == "" || *workspace.NextToken == token) {
		return nil, fmt.Errorf("invalid experiment listing response")
	}
	result := &ExperimentPage{Items: make([]Experiment, 0), NextToken: workspace.NextToken}
	for _, item := range workspace.Items {
		match := experimentPath.FindStringSubmatch(item.Path)
		if match == nil {
			continue
		}
		path, err := researchPath(organizationID, "signal-research-configurations/"+match[1])
		if err != nil {
			return nil, err
		}
		var saved struct {
			Experiment
			SchemaVersion int `json:"schema_version"`
			Definition    struct {
				Name string `json:"name"`
			} `json:"definition"`
		}
		if err := c.Do(ctx, http.MethodGet, path, nil, &saved); err != nil {
			return nil, err
		}
		if saved.ID != match[1] || saved.OrganizationID != organizationID ||
			(saved.SchemaVersion != 1 && saved.SchemaVersion != 2) {
			return nil, fmt.Errorf("saved experiment identity or organization is invalid")
		}
		if saved.Revision == "" {
			saved.Revision = saved.ID
		}
		if saved.SchemaVersion == 1 {
			saved.Name = saved.Definition.Name
		}
		if !experimentID.MatchString(saved.Revision) || saved.Name == "" {
			return nil, fmt.Errorf("saved experiment metadata is invalid")
		}
		result.Items = append(result.Items, saved.Experiment)
	}
	return result, nil
}
