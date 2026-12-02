package v1

import "context"

type StackFamily string

const (
	FamilyLinux  StackFamily = "Linux"
	FamilyRTOS   StackFamily = "RTOS"
	FamilyMCUSDK StackFamily = "MCU-SDK"
)

type ResourceSource struct {
	Mode string `json:"mode"` // "mirror" | "git" | "local"
	URI  string `json:"uri"`
	Ref  string `json:"ref,omitempty"`
}

type StackPlugin struct {
	ID              string         `json:"id"`
	Name            string         `json:"name"`
	Family          StackFamily    `json:"family"`
	Tagline         string         `json:"tagline"`
	Versions        []string       `json:"versions"`
	DefaultVersion  string         `json:"default_version"`
	DefaultSource   ResourceSource `json:"default_source"`
	ConfigFormat    string         `json:"config_format"`
	RequiredProbeID string         `json:"required_probe_id"`
	PluginRunnerBin string         `json:"plugin_runner_bin,omitempty"` // External plugin executable protocol
}

type PartitionSlot struct {
	Name      string `json:"name"`
	OffsetHex string `json:"offset_hex"`
	Size      string `json:"size"`
}

type BoardSpec struct {
	ID                string          `json:"id"`
	Name              string          `json:"name"`
	Arch              string          `json:"arch"`
	TargetTriple      string          `json:"target_triple"`
	CPU               string          `json:"cpu"`
	Flash             string          `json:"flash"`
	RAM               string          `json:"ram"`
	PinHighlights     string          `json:"pin_highlights"`
	DefaultBootloader string          `json:"default_bootloader"`
	DefaultFlasher    string          `json:"default_flasher"`
	QemuCommand       string          `json:"qemu_command"`
	DefaultPartitions []PartitionSlot `json:"default_partitions"`
}

type Service interface {
	ListBoards(ctx context.Context) ([]BoardSpec, error)
	GetBoardSpec(ctx context.Context, boardID string) (BoardSpec, error)
	ListStackPlugins(ctx context.Context) ([]StackPlugin, error)
	GetStackPlugin(ctx context.Context, pluginID string) (StackPlugin, error)
}