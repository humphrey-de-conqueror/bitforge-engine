package tests

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/humphrey-de-conqueror/bitforge-engine/domains/artifacts"
	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/artifacts/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/artifacts/repositories"
	secretsv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/secrets/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/events"
)

type stubArtifactSecretsAPI struct{}

func (s *stubArtifactSecretsAPI) StoreSecret(_ context.Context, c secretsv1.StoreSecretCmd) (secretsv1.SecretMetadata, error) {
	return secretsv1.SecretMetadata{Ref: c.Ref}, nil
}
func (s *stubArtifactSecretsAPI) DeleteSecret(_ context.Context, _ secretsv1.SecretRef) error { return nil }
func (s *stubArtifactSecretsAPI) ResolveSecretRef(_ context.Context, ref secretsv1.SecretRef) (secretsv1.ResolvedSecret, error) {
	return secretsv1.ResolvedSecret{Ref: ref, Bytes: []byte("ECDSA_KEY")}, nil
}
func (s *stubArtifactSecretsAPI) ListSecretRefs(_ context.Context) ([]secretsv1.SecretMetadata, error) {
	return nil, nil
}

func TestArtifactsPublishDigestAndSign(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	srcBin := filepath.Join(tmp, "Image")
	_ = os.WriteFile(srcBin, []byte("FAKE_ARM64_KERNEL_BINARY"), 0o644)

	svc, err := artifacts.NewService(
		repositories.NewInMemoryArtifactRepo(),
		&stubArtifactSecretsAPI{},
		filepath.Join(tmp, "store"),
		events.NewInMemoryBus(),
	)
	if err != nil {
		t.Fatalf("NewService failed: %v", err)
	}

	manifest, err := svc.PublishArtifact(ctx, v1.PublishArtifactCmd{
		BuildID:       "build-1",
		BoardID:       "rpi4b",
		BoardName:     "Raspberry Pi 4B",
		Arch:          "aarch64",
		KernelLabel:   "Linux Kernel 6.6.58",
		Bootloader:    "U-Boot",
		FileName:      "Image",
		SourceFile:    srcBin,
		SigningKeyRef: "secret://signing/dev-p256",
	})
	if err != nil {
		t.Fatalf("PublishArtifact failed: %v", err)
	}
	if !manifest.Signed || len(manifest.SHA256) != 64 {
		t.Fatalf("expected signed manifest with 64-char sha256, got %+v", manifest)
	}
}