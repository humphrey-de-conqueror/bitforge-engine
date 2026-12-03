package tests

import (
	"context"
	"testing"
	"time"

	"github.com/humphrey-de-conqueror/bitforge-engine/domains/artifacts"
	artrepo "github.com/humphrey-de-conqueror/bitforge-engine/domains/artifacts/repositories"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/build_pipeline"
	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/build_pipeline/api/v1"
	buildrepo "github.com/humphrey-de-conqueror/bitforge-engine/domains/build_pipeline/repositories"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/host_environment"
	envv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/host_environment/api/v1"
	envrepo "github.com/humphrey-de-conqueror/bitforge-engine/domains/host_environment/repositories"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/project"
	projv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/project/api/v1"
	projrepo "github.com/humphrey-de-conqueror/bitforge-engine/domains/project/repositories"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/secrets"
	secrepo "github.com/humphrey-de-conqueror/bitforge-engine/domains/secrets/repositories"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/stack_catalog"
	catrepo "github.com/humphrey-de-conqueror/bitforge-engine/domains/stack_catalog/repositories"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/events"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/ports"
)

func TestBuildPipelineAndArtifactAutoPublish(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	bus := events.NewInMemoryBus()

	vault, err := secrepo.NewEncryptedFileVault(tmp+"/vault.json", "test-pass")
	if err != nil {
		t.Fatal(err)
	}
	secSvc := secrets.NewService(vault)
	catSvc := stack_catalog.NewService(catrepo.NewBuiltinCatalog())

	fakeRunner := ports.NewFakeProcessRunner()
	fakeRunner.Outputs["make"] = "stage completed"

	envRepo := envrepo.NewInMemoryHostRepo()
	envSvc := host_environment.NewService(
		envRepo,
		secSvc,
		func(_ context.Context, _ envv1.HostProfile) (ports.ProcessRunner, error) { return fakeRunner, nil },
		bus,
	)

	projSvc := project.NewService(projrepo.NewInMemoryProjectRepo(), catSvc, bus)
	_, err = projSvc.SaveProjectProfile(ctx, projv1.ProjectProfile{
		ID:            "proj-test",
		Name:          "RPi4 Test",
		BoardID:       "rpi4b",
		StackPluginID: "linux",
		StackVersion:  "6.6.58 (LTS)",
	})
	if err != nil {
		t.Fatal(err)
	}

	artSvc, err := artifacts.NewService(artrepo.NewInMemoryArtifactRepo(), secSvc, tmp+"/artifacts", bus)
	if err != nil {
		t.Fatal(err)
	}

	buildSvc := build_pipeline.NewService(
		buildrepo.NewInMemoryJobRepo(),
		envSvc,
		projSvc,
		artSvc,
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
			arts, err := artSvc.ListArtifacts(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if len(arts) != 1 {
				t.Fatalf("expected 1 auto-published artifact, got %d", len(arts))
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