package v1

import (
	"context"
	"time"

	secretsv1 "github.com/humphrey-de-conqueror/bitforge-backend/domains/secrets/api/v1"
	catalogv1 "github.com/humphrey-de-conqueror/bitforge-backend/domains/stack_catalog/api/v1"
)

type KconfigOverride struct {
	Symbol     string `json:"symbol"`
	Value      string `json:"value"` // "y" | "m" | "n" | string
	DefaultVal string `json:"default_val"`
}

type ProjectProfile struct {
	ID                string                   `json:"id"`
	Name              string                   `json:"name"`
	BoardID           string                   `json:"board_id"`
	StackPluginID     string                   `json:"stack_plugin_id"`
	StackVersion      string                   `json:"stack_version"`
	Source            catalogv1.ResourceSource `json:"source"`
	KconfigOverrides  []KconfigOverride        `json:"kconfig_overrides"`
	FragmentPaths     []string                 `json:"fragment_paths"`
	PatchPaths        []string                 `json:"patch_paths"`
	OutOfTreeModules  []string                 `json:"out_of_tree_modules"`
	DtsOverlayContent string                   `json:"dts_overlay_content"`
	Bootloader        string                   `json:"bootloader"`
	KernelCmdline     string                   `json:"kernel_cmdline"`
	SecureBootEnabled bool                     `json:"secure_boot_enabled"`
	SigningKeyRef     secretsv1.SecretRef      `json:"signing_key_ref,omitempty"`
	EnabledAddonIDs   []string                 `json:"enabled_addon_ids"`
	UpdatedAt         time.Time                `json:"updated_at"`
}

// BuildSpecSnapshot is an immutable, self-contained build recipe (§2.4).
type BuildSpecSnapshot struct {
	SnapshotID         string                   `json:"snapshot_id"`
	ProjectID          string                   `json:"project_id"`
	CreatedAt          time.Time                `json:"created_at"`
	Board              catalogv1.BoardSpec      `json:"board"`
	Stack              catalogv1.StackPlugin    `json:"stack"`
	ResolvedVersion    string                   `json:"resolved_version"`
	Source             catalogv1.ResourceSource `json:"source"`
	SynthesizedConfig  string                   `json:"synthesized_config"`
	FragmentPaths      []string                 `json:"fragment_paths"`
	PatchPaths         []string                 `json:"patch_paths"`
	OutOfTreeModules   []string                 `json:"out_of_tree_modules"`
	DtsOverlayContent  string                   `json:"dts_overlay_content"`
	Bootloader         string                   `json:"bootloader"`
	KernelCmdline      string                   `json:"kernel_cmdline"`
	SecureBootEnabled  bool                     `json:"secure_boot_enabled"`
	SigningKeyRef      secretsv1.SecretRef      `json:"signing_key_ref,omitempty"`
}

type Service interface {
	SaveProjectProfile(ctx context.Context, profile ProjectProfile) (ProjectProfile, error)
	GetProjectProfile(ctx context.Context, projectID string) (ProjectProfile, error)
	ListProjectProfiles(ctx context.Context) ([]ProjectProfile, error)
	ResolveBuildSpec(ctx context.Context, projectID string) (BuildSpecSnapshot, error)
}