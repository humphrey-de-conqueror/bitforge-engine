package v1

import (
	"context"
	"time"

	secretsv1 "github.com/humphrey-de-conqueror/bitforge-backend/domains/secrets/api/v1"
)

type FlashJobStatus string

const (
	FlashQueued    FlashJobStatus = "queued"
	FlashRunning   FlashJobStatus = "running"
	FlashSucceeded FlashJobStatus = "succeeded"
	FlashFailed    FlashJobStatus = "failed"
)

type StartFlashCmd struct {
	ArtifactID string              `json:"artifact_id"`
	BoardID    string              `json:"board_id"` // Serialized per board
	Transport  string              `json:"transport"` // "rpi-ssh" | "stlink" | "jlink" | "esptool" | "dfu-util" | "fastboot" | "dd"
	TargetURI  string              `json:"target_uri"`
	OffsetHex  string              `json:"offset_hex,omitempty"`
	Verify     bool                `json:"verify"`
	AuthKeyRef secretsv1.SecretRef `json:"auth_key_ref,omitempty"` // For RPi SSH flashing
}

type FlashJob struct {
	ID         string         `json:"id"`
	ArtifactID string         `json:"artifact_id"`
	BoardID    string         `json:"board_id"`
	Transport  string         `json:"transport"`
	TargetURI  string         `json:"target_uri"`
	Status     FlashJobStatus `json:"status"`
	Progress   int            `json:"progress_pct"`
	Message    string         `json:"message"`
	CreatedAt  time.Time      `json:"created_at"`
	FinishedAt *time.Time     `json:"finished_at,omitempty"`
}

type Service interface {
	StartFlashJob(ctx context.Context, cmd StartFlashCmd) (FlashJob, error)
	GetFlashJob(ctx context.Context, flashID string) (FlashJob, error)
	ListFlashJobs(ctx context.Context, limit int) ([]FlashJob, error)
}