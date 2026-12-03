
package tests

import (
	"context"
	"io"
	"testing"
	"time"

	artifactsv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/artifacts/api/v1"
	catalogv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/stack_catalog/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/target_session"
	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/target_session/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/events"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/ports"
)

type stubArtAPI struct{}

func (s *stubArtAPI) PublishArtifact(
	_ context.Context,
	_ artifactsv1.PublishArtifactCmd,
) (artifactsv1.ArtifactManifest, error) {
	return artifactsv1.ArtifactManifest{}, nil
}

func (s *stubArtAPI) GetArtifact(
	_ context.Context,
	id string,
) (artifactsv1.ArtifactManifest, error) {
	return artifactsv1.ArtifactManifest{
		ID:          id,
		StoragePath: "/tmp/Image",
	}, nil
}

func (s *stubArtAPI) ListArtifacts(
	_ context.Context,
) ([]artifactsv1.ArtifactManifest, error) {
	return nil, nil
}

func (s *stubArtAPI) OpenArtifactBinary(
	_ context.Context,
	_ string,
) (io.ReadCloser, artifactsv1.ArtifactManifest, error) {
	return nil, artifactsv1.ArtifactManifest{}, nil
}

type stubCatAPI struct{}

func (s *stubCatAPI) ListBoards(
	_ context.Context,
) ([]catalogv1.BoardSpec, error) {
	return nil, nil
}

func (s *stubCatAPI) GetBoardSpec(
	_ context.Context,
	id string,
) (catalogv1.BoardSpec, error) {
	return catalogv1.BoardSpec{
		ID:          id,
		QemuCommand: "qemu-system-aarch64 -M virt",
	}, nil
}

func (s *stubCatAPI) ListStackPlugins(
	_ context.Context,
) ([]catalogv1.StackPlugin, error) {
	return nil, nil
}

func (s *stubCatAPI) GetStackPlugin(
	_ context.Context,
	_ string,
) (catalogv1.StackPlugin, error) {
	return catalogv1.StackPlugin{}, nil
}

func TestTargetSessionQemuLifecycle(t *testing.T) {
	ctx := context.Background()
	bus := events.NewInMemoryBus()
	outCh := make(chan string, 1)

	_, _ = bus.Subscribe("SessionOutputChunk", func(
		_ context.Context,
		evt events.DomainEvent,
	) error {
		outCh <- evt.Payload.(string)
		return nil
	})

	fakeRunner := ports.NewFakeProcessRunner()
	fakeRunner.Binaries["qemu-system-aarch64"] = "/usr/bin/qemu-system-aarch64"
	fakeRunner.Outputs["qemu-system-aarch64"] = "Linux version 6.6.58 (bitforge@buildhost)"

	svc := target_session.NewService(
		&stubArtAPI{},
		&stubCatAPI{},
		fakeRunner,
		nil,
		nil,
		bus,
	)

	sess, err := svc.StartSession(ctx, v1.TargetConnection{
		Kind:       v1.SessionQEMU,
		BoardID:    "qemu-virt",
		ArtifactID: "art-1",
	})
	if err != nil {
		t.Fatalf("StartSession failed: %v", err)
	}

	select {
	case line := <-outCh:
		if line == "" {
			t.Fatalf("expected non-empty QEMU console output")
		}
	case <-time.After(time.Second):
		t.Fatalf("timed out waiting for QEMU console line")
	}

	if err := svc.StopSession(ctx, sess.ID); err != nil {
		t.Fatalf("StopSession failed: %v", err)
	}
}
