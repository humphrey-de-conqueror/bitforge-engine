package tests

import (
	"context"
	"testing"

	"github.com/humphrey-de-conqueror/bitforge-engine/domains/stack_catalog"
	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/stack_catalog/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/stack_catalog/repositories"
)

func TestStackCatalogContract(t *testing.T) {
	var svc v1.Service = stack_catalog.NewService(repositories.NewBuiltinCatalog())
	ctx := context.Background()

	boards, err := svc.ListBoards(ctx)
	if err != nil || len(boards) < 6 {
		t.Fatalf("expected >= 6 boards, got %d (err=%v)", len(boards), err)
	}

	plugins, err := svc.ListStackPlugins(ctx)
	if err != nil || len(plugins) < 8 {
		t.Fatalf("expected >= 8 stack plugins, got %d (err=%v)", len(plugins), err)
	}

	rpi, err := svc.GetBoardSpec(ctx, "rpi4b")
	if err != nil || rpi.Arch != "aarch64" {
		t.Fatalf("unexpected rpi4b board spec: %+v (err=%v)", rpi, err)
	}
}