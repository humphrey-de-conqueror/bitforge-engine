package tests

import (
	"bytes"
	"context"
	"io"
	"testing"
	"time"

	artifactsv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/artifacts/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/flashing"
	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/flashing/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/flashing/repositories"
	secretsv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/secrets/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/events"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/ports"
)

type stubFlashArtAPI struct{}

func (s *stubFlashArtAPI) PublishArtifact(_ context.Context, _ artifactsv1.PublishArtifactCmd) (artifactsv1.ArtifactManifest, error) {
	return artifactsv1.ArtifactManifest{}, nil
}
func (s *stubFlashArtAPI) GetArtifact(_ context.Context, _ string) (artifactsv1.ArtifactManifest, error) {
	return artifactsv1.ArtifactManifest{}, nil
}
func (s *stubFlashArtAPI) ListArtifacts(_ context.Context) ([]artifactsv1.ArtifactManifest, error) {
	return nil, nil
}
func (s *stubFlashArtAPI) OpenArtifactBinary(_ context.Context, id string) (io.ReadCloser, artifactsv1.ArtifactManifest, error) {
	return io.NopCloser(bytes.NewBufferString("BINARY")), artifactsv1.ArtifactManifest{ID: id, StoragePath: "/tmp/Image"}, nil
}

type stubFlashSecAPI struct{}

func (s *stubFlashSecAPI) StoreSecret(_ context.Context, c secretsv1.StoreSecretCmd) (secretsv1.SecretMetadata, error) {
	return secretsv1.SecretMetadata{Ref: c.Ref}, nil
}
func (s *stubFlashSecAPI) DeleteSecret(_ context.Context, _ secretsv1.SecretRef) error { return nil }
func (s *stubFlashSecAPI) ResolveSecretRef(_ context.Context, ref secretsv1.SecretRef) (secretsv1.ResolvedSecret, error) {
	return secretsv1.ResolvedSecret{Ref: ref, Bytes: []byte("KEY")}, nil
}
func (s *stubFlashSecAPI) ListSecretRefs(_ context.Context) ([]secretsv1.SecretMetadata, error) {
	return nil, nil
}

type fakeDriver struct{}

func (f *fakeDriver) Supports(t string) bool { return t == "rpi-ssh" }
func (f *fakeDriver) Flash(_ context.Context, _ ports.FlashRequest, onProgress func(int, string)) error {
	onProgress(50, "Uploading Image via SFTP")
	onProgress(100, "Verified SHA-256 on target")
	return nil
}

func TestFlashingJobLifecycle(t *testing.T) {
	ctx := context.Background()
	bus := events.NewInMemoryBus()
	done := make(chan v1.FlashJob, 1)

	_, _ = bus.Subscribe("FlashCompleted", func(_ context.Context, evt events.DomainEvent) error {
		done <- evt.Payload.(v1.FlashJob)
		return nil
	})

	svc := flashing.NewService(repositories.NewInMemoryFlashRepo(), &stubFlashArtAPI{}, &stubFlashSecAPI{}, []ports.FlasherDriver{&fakeDriver{}}, bus)
	job, err := svc.StartFlashJob(ctx, v1.StartFlashCmd{
		ArtifactID: "art-1",
		BoardID:    "rpi4b",
		Transport:  "rpi-ssh",
		TargetURI:  "pi@192.168.1.142",
		Verify:     true,
		AuthKeyRef: "secret://ssh/rpi",
	})
	if err != nil {
		t.Fatalf("StartFlashJob failed: %v", err)
	}

	select {
	case finished := <-done:
		if finished.Status != v1.FlashSucceeded || finished.Progress != 100 {
			t.Fatalf("unexpected finished flash job: %+v", finished)
		}
	case <-time.After(time.Second):
		t.Fatalf("timed out waiting for flash job %s", job.ID)
	}
}