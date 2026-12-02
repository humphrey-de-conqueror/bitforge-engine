package v1

import (
	"context"
	"time"

	projectv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/project/api/v1"
)

type BuildStatus string

const (
	StatusQueued    BuildStatus = "queued"
	StatusRunning   BuildStatus = "running"
	StatusSucceeded BuildStatus = "succeeded"
	StatusFailed    BuildStatus = "failed"
	StatusCanceled  BuildStatus = "canceled"
)

type StartBuildCmd struct {
	ProjectID string `json:"project_id"`
	HostID    string `json:"host_id"`
}

type BuildJob struct {
	ID           string                      `json:"id"`
	ProjectID    string                      `json:"project_id"`
	BoardID      string                      `json:"board_id"` // Used for per-board queue serialization
	HostID       string                      `json:"host_id"`
	Status       BuildStatus                 `json:"status"`
	CurrentStage string                      `json:"current_stage"`
	Snapshot     projectv1.BuildSpecSnapshot `json:"snapshot"`
	SummaryMsg   string                      `json:"summary_msg,omitempty"`
	ErrorMsg     string                      `json:"error_msg,omitempty"`
	CreatedAt    time.Time                   `json:"created_at"`
	FinishedAt   *time.Time                  `json:"finished_at,omitempty"`
}

type Service interface {
	StartBuild(ctx context.Context, cmd StartBuildCmd) (BuildJob, error)
	CancelBuild(ctx context.Context, buildID string) error
	GetBuildJob(ctx context.Context, buildID string) (BuildJob, error)
	ListBuildJobs(ctx context.Context, limit int) ([]BuildJob, error)
}