package tests

import (
	"context"
	"testing"
	"time"

	"github.com/humphrey-de-conqueror/bitforge-engine/domains/build_pipeline"
	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/build_pipeline/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/build_pipeline/repositories"
	envv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/host_environment/api/v1"
	projectv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/project/api/v1"
	catalogv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/stack_catalog/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/events"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/ports"
)

type stubEnvAPI struct{}

func (s *stubEnvAPI) RegisterHost(_ context.Context, _ envv1.RegisterHostCmd) (envv1.HostProfile, error) {
	return envv1.HostProfile{}, nil
}
func (s *stubEnvAPI) ListHosts(_ context.Context) ([]envv1.HostProfile, error) { return nil, nil }
func (s *stubEnvAPI) ProbeEnvironment(_ context.Context, _ string) (envv1.EnvironmentReport, error) {
	return envv1.EnvironmentReport{}, nil
}
func (s *stubEnvAPI) GetHostConnectionSpec(_ context.Context, id string) (envv1.HostConnectionSpec, error) {
	return envv1.HostConnectionSpec{
		HostProfile:   envv1.HostProfile{ID: id, Address: "localhost"},
		WorkspaceRoot: "/tmp/ws",
	}, nil
}

type stubProjectAPI struct{}

func (s *stubProjectAPI) SaveProjectProfile(_ context.Context, p projectv1.ProjectProfile) (projectv1.ProjectProfile, error) {
	return p, nil
}
func (s *stubProjectAPI) GetProjectProfile(_ context.Context, _ string) (projectv1.ProjectProfile, error) {
	return projectv1.ProjectProfile{}, nil
}
func (s *stubProjectAPI) ListProjectProfiles(_ context.Context) ([]projectv1.ProjectProfile, error) {
	return nil, nil
}
func (s *stubProjectAPI) ResolveBuildSpec(_ context.Context, pid string) (projectv1.BuildSpecSnapshot, error) {
	return projectv1.BuildSpecSnapshot{
		SnapshotID:      "snap-1",
		ProjectID:       pid,
		Board:           catalogv1.BoardSpec{ID: "rpi4b", Name: "Raspberry Pi 4B", Arch: "aarch64"},
		Stack:           catalogv1.StackPlugin{ID: "linux", Name: "Linux Kernel"},
		ResolvedVersion: "6.6.58",
		Bootloader:      "U-Boot",
	}, nil
}

func TestBuildPipelineExecutionAndSummary(t *testing.T) {
	ctx := context.Background()
	bus := events.NewInMemoryBus()
	doneCh := make(chan v1.BuildJob, 1)

	_, _ = bus.Subscribe("BuildCompleted", func(_ context.Context, evt events.DomainEvent) error {
		doneCh <- evt.Payload.(v1.BuildJob)
		return nil
	})

	fakeRunner := ports.NewFakeProcessRunner()
	fakeRunner.Outputs["echo"] = "ok"

	svc := build_pipeline.NewService(
		repositories.NewInMemoryJobRepo(),
		&stubEnvAPI{},
		&stubProjectAPI{},
		func(_ context.Context, _ envv1.HostConnectionSpec) (ports.ProcessRunner, error) {
			return fakeRunner, nil
		},
		bus,
	)

	job, err := svc.StartBuild(ctx, v1.StartBuildCmd{ProjectID: "proj-1", HostID: "localhost"})
	if err != nil {
		t.Fatalf("StartBuild failed: %v", err)
	}

	select {
	case finished := <-doneCh:
		expected := "success to build aarch64 linux kernel 6.6.58 image"
		if finished.SummaryMsg != expected {
			t.Fatalf("got summary %q, want %q", finished.SummaryMsg, expected)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for build %s", job.ID)
	}
}