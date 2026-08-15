package kfpclient

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// Client talks to the internal ml-pipeline API server.
type Client struct {
	baseURL string
	http    *http.Client
	pageSz  int32
}

func New(baseURL string, timeout time.Duration, pageSize int32) *Client {
	if pageSize <= 0 {
		pageSize = 100
	}
	return &Client{
		baseURL: baseURL,
		http:    &http.Client{Timeout: timeout},
		pageSz:  pageSize,
	}
}

func (c *Client) getJSON(path string, query url.Values, out interface{}) error {
	u := fmt.Sprintf("%s%s", c.baseURL, path)
	if len(query) > 0 {
		u = u + "?" + query.Encode()
	}
	req, err := http.NewRequest(http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("request to %s failed: %w", u, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unexpected status %d from %s", resp.StatusCode, u)
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("decoding response from %s: %w", u, err)
	}
	return nil
}

func (c *Client) baseQuery(namespace string) url.Values {
	q := url.Values{}
	q.Set("page_size", fmt.Sprintf("%d", c.pageSz))
	if namespace != "" {
		q.Set("namespace", namespace)
	}
	return q
}

// Pipeline is a minimal pipeline descriptor (id + human-readable name).
type Pipeline struct {
	ID   string
	Name string
}

// ListPipelines returns the pipelines visible in a namespace, resolving a
// human-readable name for each (display_name, falling back to name, then id).
func (c *Client) ListPipelines(namespace string) ([]Pipeline, error) {
	q := c.baseQuery(namespace)
	var out []Pipeline
	token := ""
	for {
		if token != "" {
			q.Set("page_token", token)
		}
		var resp pipelinesResponse
		if err := c.getJSON("/apis/v2beta1/pipelines", q, &resp); err != nil {
			return nil, err
		}
		for _, p := range resp.Pipelines {
			name := p.DisplayName
			if name == "" {
				name = p.Name
			}
			if name == "" {
				name = p.PipelineID
			}
			out = append(out, Pipeline{ID: p.PipelineID, Name: name})
		}
		if resp.NextPageToken == "" {
			break
		}
		token = resp.NextPageToken
	}
	return out, nil
}

// ExperimentCount returns the number of experiments in a namespace.
func (c *Client) ExperimentCount(namespace string) (int32, error) {
	q := c.baseQuery(namespace)
	var total int32
	token := ""
	for {
		if token != "" {
			q.Set("page_token", token)
		}
		var resp experimentsResponse
		if err := c.getJSON("/apis/v2beta1/experiments", q, &resp); err != nil {
			return 0, err
		}
		total += int32(len(resp.Experiments))
		if resp.NextPageToken == "" {
			break
		}
		token = resp.NextPageToken
	}
	return total, nil
}

// RunInfo is a minimal per-run descriptor.
type RunInfo struct {
	ID             string
	Name           string
	State          string
	PipelineID     string
	RecurringRunID string
}

// ListRuns returns per-run detail (id, display name, state, owning pipeline id)
// for a namespace. Callers can derive state counts, per-pipeline usage, and a
// run_id -> pipeline_id mapping from a single pass.
func (c *Client) ListRuns(namespace string) ([]RunInfo, error) {
	q := c.baseQuery(namespace)
	var out []RunInfo
	token := ""
	for {
		if token != "" {
			q.Set("page_token", token)
		}
		var resp runsResponse
		if err := c.getJSON("/apis/v2beta1/runs", q, &resp); err != nil {
			return nil, err
		}
		for _, r := range resp.Runs {
			name := r.DisplayName
			if name == "" {
				name = r.RunID
			}
			state := r.State
			if state == "" {
				state = "UNKNOWN"
			}
			out = append(out, RunInfo{
				ID:             r.RunID,
				Name:           name,
				State:          state,
				PipelineID:     r.PipelineVersionReference.PipelineID,
				RecurringRunID: r.RecurringRunID,
			})
		}
		if resp.NextPageToken == "" {
			break
		}
		token = resp.NextPageToken
	}
	return out, nil
}

// RecurringRunInfo is a minimal per-recurring-run descriptor.
type RecurringRunInfo struct {
	ID         string
	Name       string
	Status     string
	PipelineID string
}

// ListRecurringRuns returns per-recurring-run detail for a namespace.
func (c *Client) ListRecurringRuns(namespace string) ([]RecurringRunInfo, error) {
	q := c.baseQuery(namespace)
	var out []RecurringRunInfo
	token := ""
	for {
		if token != "" {
			q.Set("page_token", token)
		}
		var resp recurringRunsResponse
		if err := c.getJSON("/apis/v2beta1/recurringruns", q, &resp); err != nil {
			return nil, err
		}
		for _, rr := range resp.RecurringRuns {
			name := rr.DisplayName
			if name == "" {
				name = rr.RecurringRunID
			}
			status := rr.Status
			if status == "" {
				status = "UNKNOWN"
			}
			out = append(out, RecurringRunInfo{
				ID:         rr.RecurringRunID,
				Name:       name,
				Status:     status,
				PipelineID: rr.PipelineVersionReference.PipelineID,
			})
		}
		if resp.NextPageToken == "" {
			break
		}
		token = resp.NextPageToken
	}
	return out, nil
}

// Healthy checks API server reachability via the healthz endpoint.
func (c *Client) Healthy() error {
	var out struct {
		MultiUser bool `json:"multi_user"`
	}
	return c.getJSON("/apis/v2beta1/healthz", nil, &out)
}
