package kfpclient

// The KFP API server (ml-pipeline) exposes a v2beta1 REST/JSON API generated
// from its swagger/proto definitions. We only decode the fields we need
// rather than importing the full generated client, to keep this exporter
// dependency-light and resilient to unrelated schema changes.

type pipeline struct {
	PipelineID  string `json:"pipeline_id"`
	DisplayName string `json:"display_name"`
	Name        string `json:"name"`
}

type pipelinesResponse struct {
	Pipelines     []pipeline `json:"pipelines"`
	TotalSize     int32      `json:"total_size"`
	NextPageToken string     `json:"next_page_token"`
}

type experimentsResponse struct {
	Experiments   []struct{} `json:"experiments"`
	TotalSize     int32      `json:"total_size"`
	NextPageToken string     `json:"next_page_token"`
}

type pipelineVersionReference struct {
	PipelineID        string `json:"pipeline_id"`
	PipelineVersionID string `json:"pipeline_version_id"`
}

type run struct {
	RunID                    string                   `json:"run_id"`
	DisplayName              string                   `json:"display_name"`
	State                    string                   `json:"state"` // e.g. SUCCEEDED, FAILED, RUNNING, PENDING, CANCELED, SKIPPED
	RecurringRunID           string                   `json:"recurring_run_id"`
	PipelineVersionReference pipelineVersionReference `json:"pipeline_version_reference"`
}

type runsResponse struct {
	Runs          []run  `json:"runs"`
	TotalSize     int32  `json:"total_size"`
	NextPageToken string `json:"next_page_token"`
}

type recurringRun struct {
	RecurringRunID           string                   `json:"recurring_run_id"`
	DisplayName              string                   `json:"display_name"`
	Status                   string                   `json:"status"` // ENABLED or DISABLED
	PipelineVersionReference pipelineVersionReference `json:"pipeline_version_reference"`
}

type recurringRunsResponse struct {
	RecurringRuns []recurringRun `json:"recurringRuns"`
	TotalSize     int32          `json:"total_size"`
	NextPageToken string         `json:"next_page_token"`
}
