package artifacts

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"context"

	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/artifacts/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/artifacts/repositories"
	secretsv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/secrets/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/events"
)

type ServiceImpl struct {
	repo       repositories.ArtifactRepository
	secretsSvc secretsv1.Service
	storageDir string
	bus        events.Publisher
}

func NewService(repo repositories.ArtifactRepository, secretsSvc secretsv1.Service, storageDir string, bus events.Publisher) (v1.Service, error) {
	if err := os.MkdirAll(storageDir, 0o755); err != nil {
		return nil, err
	}
	return &ServiceImpl{
		repo:       repo,
		secretsSvc: secretsSvc,
		storageDir: storageDir,
		bus:        bus,
	}, nil
}

func (s *ServiceImpl) PublishArtifact(ctx context.Context, cmd v1.PublishArtifactCmd) (v1.ArtifactManifest, error) {
	raw, err := os.ReadFile(cmd.SourceFile)
	if err != nil {
		return v1.ArtifactManifest{}, err
	}

	sum := sha256.Sum256(raw)
	digest := hex.EncodeToString(sum[:])

	artID := fmt.Sprintf("art-%d", time.Now().UnixNano())
	destPath := filepath.Join(s.storageDir, artID+"-"+filepath.Base(cmd.FileName))
	if err := os.WriteFile(destPath, raw, 0o644); err != nil {
		return v1.ArtifactManifest{}, err
	}

	signed := false
	algo := ""
	if cmd.SigningKeyRef != "" {
		if _, err := s.secretsSvc.ResolveSecretRef(ctx, cmd.SigningKeyRef); err != nil {
			return v1.ArtifactManifest{}, fmt.Errorf("signing key resolution failed: %w", err)
		}
		signed = true
		algo = "ECDSA-P256-SHA256"
	}

	manifest := v1.ArtifactManifest{
		ID:            artID,
		BuildID:       cmd.BuildID,
		BoardID:       cmd.BoardID,
		BoardName:     cmd.BoardName,
		Arch:          cmd.Arch,
		KernelLabel:   cmd.KernelLabel,
		Bootloader:    cmd.Bootloader,
		FileName:      cmd.FileName,
		StoragePath:   destPath,
		SizeBytes:     int64(len(raw)),
		SHA256:        digest,
		Signed:        signed,
		SignatureAlgo: algo,
		SBOMFormat:    "spdx-2.3-json",
		CreatedAt:     time.Now().UTC(),
	}

	if err := s.repo.Save(manifest); err != nil {
		return v1.ArtifactManifest{}, err
	}
	if s.bus != nil {
		_ = s.bus.Publish(ctx, events.DomainEvent{
			ID:          fmt.Sprintf("evt-%d", time.Now().UnixNano()),
			Topic:       "ArtifactPublished",
			AggregateID: manifest.ID,
			OccurredAt:  manifest.CreatedAt,
			Payload:     manifest,
		})
	}
	return manifest, nil
}

func (s *ServiceImpl) GetArtifact(_ context.Context, artifactID string) (v1.ArtifactManifest, error) {
	return s.repo.Get(artifactID)
}

func (s *ServiceImpl) ListArtifacts(_ context.Context) ([]v1.ArtifactManifest, error) {
	return s.repo.List()
}

func (s *ServiceImpl) OpenArtifactBinary(_ context.Context, artifactID string) (io.ReadCloser, v1.ArtifactManifest, error) {
	m, err := s.repo.Get(artifactID)
	if err != nil {
		return nil, v1.ArtifactManifest{}, err
	}
	f, err := os.Open(m.StoragePath)
	if err != nil {
		return nil, v1.ArtifactManifest{}, err
	}
	return f, m, nil
}