package v1

import (
	"context"
	"io"
	"time"

	secretsv1 "github.com/humphrey-de-conqueror/bitforge-backend/domains/secrets/api/v1"
)

type ArtifactManifest struct {
	ID            string    `json:"id"`
	BuildID       string    `json:"build_id"`
	BoardID       string    `json:"board_id"`
	BoardName     string    `json:"board_name"`
	Arch          string    `json:"arch"`
	KernelLabel   string    `json:"kernel_label"`
	Bootloader    string    `json:"bootloader"`
	FileName      string    `json:"file_name"`
	StoragePath   string    `json:"storage_path"`
	SizeBytes     int64     `json:"size_bytes"`
	SHA256        string    `json:"sha256"`
	Signed        bool      `json:"signed"`
	SignatureAlgo string    `json:"signature_algo,omitempty"`
	SBOMFormat    string    `json:"sbom_format"` // e.g. "spdx-2.3-json"
	CreatedAt     time.Time `json:"created_at"`
}

type PublishArtifactCmd struct {
	BuildID       string              `json:"build_id"`
	BoardID       string              `json:"board_id"`
	BoardName     string              `json:"board_name"`
	Arch          string              `json:"arch"`
	KernelLabel   string              `json:"kernel_label"`
	Bootloader    string              `json:"bootloader"`
	FileName      string              `json:"file_name"`
	SourceFile    string              `json:"source_file"`
	SigningKeyRef secretsv1.SecretRef `json:"signing_key_ref,omitempty"`
}

type Service interface {
	PublishArtifact(ctx context.Context, cmd PublishArtifactCmd) (ArtifactManifest, error)
	GetArtifact(ctx context.Context, artifactID string) (ArtifactManifest, error)
	ListArtifacts(ctx context.Context) ([]ArtifactManifest, error)
	OpenArtifactBinary(ctx context.Context, artifactID string) (io.ReadCloser, ArtifactManifest, error)
}