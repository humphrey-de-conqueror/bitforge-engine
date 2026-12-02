package tests

import (
	"context"
	"testing"

	"github.com/humphrey-de-conqueror/bitforge-engine/domains/project"
	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/project/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/project/repositories"
	catalogv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/stack_catalog/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/events"
)

type stubCatalogAPI struct{}

func (s *stubCatalogAPI) ListBoards(_ context.Context) ([]catalogv1.BoardSpec, error) { return nil, nil }
func (s *stubCatalogAPI) GetBoardSpec(_ context.Context, id string) (catalogv1.BoardSpec, error) {
	return catalogv1.BoardSpec{ID: id, Name: "Raspberry Pi 4B", Arch: "aarch64", DefaultBootloader: "U-Boot"}, nil
}
func (s *stubCatalogAPI) ListStackPlugins(_ context.Context) ([]catalogv1.StackPlugin, error) {
	return nil, nil
}
func (s *stubCatalogAPI) GetStackPlugin(_ context.Context, id string) (catalogv1.StackPlugin, error) {
	return catalogv1.StackPlugin{ID: id, Name: "Linux Kernel", DefaultVersion: "6.6.58", ConfigFormat: ".config"}, nil
}

func TestProjectSnapshotSynthesis(t *testing.T) {
	ctx := context.Background()
	svc := project.NewService(repositories.NewInMemoryProjectRepo(), &stubCatalogAPI{}, events.NewInMemoryBus())

	saved, err := svc.SaveProjectProfile(ctx, v1.ProjectProfile{
		ID:            "proj-rpi",
		Name:          "RPi RT Gateway",
		BoardID:       "rpi4b",
		StackPluginID: "linux",
		StackVersion:  "6.6.58 (LTS)",
		KconfigOverrides: []v1.KconfigOverride{
			{Symbol: "CONFIG_PREEMPT_RT", Value: "y", DefaultVal: "n"},
		},
		EnabledAddonIDs: []string{"ble", "mqtt-coap"},
	})
	if err != nil {
		t.Fatalf("SaveProjectProfile failed: %v", err)
	}

	snap, err := svc.ResolveBuildSpec(ctx, saved.ID)
	if err != nil {
		t.Fatalf("ResolveBuildSpec failed: %v", err)
	}
	if snap.ResolvedVersion != "6.6.58" || snap.Board.Arch != "aarch64" {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}
}