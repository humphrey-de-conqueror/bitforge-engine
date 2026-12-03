package tests

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	artifactsv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/artifacts/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/build_pipeline"
	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/build_pipeline/api/v1"
	buildrepo "github.com/humphrey-de-conqueror/bitforge-engine/domains/build_pipeline/repositories"
	envv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/host_environment/api/v1"
	projectv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/project/api/v1"
	catalogv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/stack_catalog/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/events"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/ports"
)

type stubEnvSvc struct{ wsRoot string }

func (s *stubEnvSvc) RegisterHost(context.Context, envv1.RegisterHostCmd) (envv1.HostProfile, error) {
	return envv1.HostProfile{}, nil
}
func (s *stubEnvSvc) ListHosts(context.Context) ([]envv1.HostProfile, error) { return nil, nil }
func (s *stubEnvSvc) ProbeEnvironment(context.Context, string) (envv1.EnvironmentReport, error) {
	return envv1.EnvironmentReport{}, nil
}
func (s *stubEnvSvc) GetHostConnectionSpec(_ context.Context, hostID string) (envv1.HostConnectionSpec, error) {
	return envv1.HostConnectionSpec{
		HostProfile:   envv1.HostProfile{ID: hostID, Kind: envv1.HostLocalhost},
		WorkspaceRoot: s.wsRoot,
	}, nil
}

type stubProjectSvc struct{}

func (s *stubProjectSvc) SaveProjectProfile(_ context.Context, p projectv1.ProjectProfile) (projectv1.ProjectProfile, error) {
	return p, nil
}
func (s *stubProjectSvc) GetProjectProfile(context.Context, string) (projectv1.ProjectProfile, error) {
	return projectv1.ProjectProfile{}, nil
}
func (s *stubProjectSvc) ListProjectProfiles(context.Context) ([]projectv1.ProjectProfile, error) {
	return nil, nil
}
func (s *stubProjectSvc) ResolveBuildSpec(_ context.Context, projectID string) (projectv1.BuildSpecSnapshot, error) {
	return projectv1.BuildSpecSnapshot{
		SnapshotID:        "snap-test",
		ProjectID:         projectID,
		Board:             catalogv1.BoardSpec{ID: "rpi4b", Name: "Raspberry Pi 4 Model B", Arch: "aarch64"},
		Stack:             catalogv1.StackPlugin{ID: "linux", Name: "Linux Kernel"},
		ResolvedVersion:   "6.6.58",
		SynthesizedConfig: "CONFIG_PREEMPT_RT=y\n",
		Bootloader:        "U-Boot",
	}, nil
}

type stubArtifactsSvc struct {
	published []artifactsv1.ArtifactManifest
}

func (s *stubArtifactsSvc) PublishArtifact(_ context.Context, cmd artifactsv1.PublishArtifactCmd) (artifactsv1.ArtifactManifest, error) {
	if _, err := os.Stat(cmd.SourceFile); os.IsNotExist(err) {
		_ = os.WriteFile(cmd.SourceFile, []byte("SIMULATED_IMAGE_PAYLOAD"), 0o644)
	}
	m := artifactsv1.ArtifactManifest{
		ID:          "art-test-1",
		BuildID:     cmd.BuildID,
		BoardID:     cmd.BoardID,
		BoardName:   cmd.BoardName,
		Arch:        cmd.Arch,
		KernelLabel: cmd.KernelLabel,
		FileName:    cmd.FileName,
		SHA256:      "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
	}
	s.published = append(s.published, m)
	return m, nil
}
func (s *stubArtifactsSvc) GetArtifact(context.Context, string) (artifactsv1.ArtifactManifest, error) {
	return artifactsv1.ArtifactManifest{}, nil
}
func (s *stubArtifactsSvc) ListArtifacts(context.Context) ([]artifactsv1.ArtifactManifest, error) {
	return s.published, nil
}
func (s *stubArtifactsSvc) OpenArtifactBinary(context.Context, string) (io.ReadCloser, artifactsv1.ArtifactManifest, error) {
	return io.NopCloser(strings.NewReader("")), artifactsv1.ArtifactManifest{}, nil
}

func TestBuildPipelineAndArtifactAutoPublish(t *testing.T) {
	ctx := context.Background()
	bus := events.NewInMemoryBus()

	fakeRunner := ports.NewFakeProcessRunner()
	fakeRunner.Outputs["make"] = "stage completed"

	artStub := &stubArtifactsSvc{}
	buildSvc := build_pipeline.NewService(
		buildrepo.NewInMemoryJobRepo(),
		&stubEnvSvc{wsRoot: t.TempDir()},
		&stubProjectSvc{},
		artStub,
		func(_ context.Context, _ envv1.HostConnectionSpec) (ports.ProcessRunner, error) { return fakeRunner, nil },
		bus,
	)

	job, err := buildSvc.StartBuild(ctx, v1.StartBuildCmd{
		ProjectID: "proj-test",
		HostID:    "localhost",
	})
	if err != nil {
		t.Fatalf("StartBuild failed: %v", err)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		cur, err := buildSvc.GetBuildJob(ctx, job.ID)
		if err != nil {
			t.Fatal(err)
		}
		if cur.Status == v1.StatusSucceeded {
			if len(artStub.published) != 1 {
				t.Fatalf("expected 1 auto-published artifact, got %d", len(artStub.published))
			}
			return
		}
		if cur.Status == v1.StatusFailed {
			t.Fatalf("build failed: %s", cur.ErrorMsg)
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("timed out waiting for build job to succeed")
}