package flashing

import (
	"context"
	"fmt"
	"sync"
	"time"

	artifactsv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/artifacts/api/v1"
	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/flashing/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/flashing/repositories"
	secretsv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/secrets/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/events"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/ports"
)

type ServiceImpl struct {
	repo         repositories.FlashRepository
	artifactsSvc artifactsv1.Service
	secretsSvc   secretsv1.Service
	drivers      []ports.FlasherDriver
	bus          events.Publisher

	mu         sync.Mutex
	boardLocks map[string]chan struct{}
}

func NewService(
	repo repositories.FlashRepository,
	artifactsSvc artifactsv1.Service,
	secretsSvc secretsv1.Service,
	drivers []ports.FlasherDriver,
	bus events.Publisher,
) v1.Service {
	return &ServiceImpl{
		repo:         repo,
		artifactsSvc: artifactsSvc,
		secretsSvc:   secretsSvc,
		drivers:      drivers,
		bus:          bus,
		boardLocks:   make(map[string]chan struct{}),
	}
}

func (s *ServiceImpl) acquireBoardSlot(boardID string) chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	ch, ok := s.boardLocks[boardID]
	if !ok {
		ch = make(chan struct{}, 1)
		s.boardLocks[boardID] = ch
	}
	return ch
}

func (s *ServiceImpl) StartFlashJob(ctx context.Context, cmd v1.StartFlashCmd) (v1.FlashJob, error) {
	rc, manifest, err := s.artifactsSvc.OpenArtifactBinary(ctx, cmd.ArtifactID)
	if err != nil {
		return v1.FlashJob{}, err
	}
	_ = rc.Close()

	if cmd.AuthKeyRef != "" {
		if _, err := s.secretsSvc.ResolveSecretRef(ctx, cmd.AuthKeyRef); err != nil {
			return v1.FlashJob{}, fmt.Errorf("failed to resolve flash auth key: %w", err)
		}
	}

	var selected ports.FlasherDriver
	for _, d := range s.drivers {
		if d.Supports(cmd.Transport) {
			selected = d
			break
		}
	}
	if selected == nil {
		return v1.FlashJob{}, fmt.Errorf("no flasher driver registered for transport %q", cmd.Transport)
	}

	job := v1.FlashJob{
		ID:         fmt.Sprintf("flash-%d", time.Now().UnixNano()),
		ArtifactID: cmd.ArtifactID,
		BoardID:    cmd.BoardID,
		Transport:  cmd.Transport,
		TargetURI:  cmd.TargetURI,
		Status:     v1.FlashQueued,
		Progress:   0,
		Message:    "Queued for target board " + cmd.BoardID,
		CreatedAt:  time.Now().UTC(),
	}
	if err := s.repo.Save(job); err != nil {
		return v1.FlashJob{}, err
	}

	go s.runFlash(job, manifest.StoragePath, cmd, selected)
	return job, nil
}

func (s *ServiceImpl) runFlash(job v1.FlashJob, imagePath string, cmd v1.StartFlashCmd, driver ports.FlasherDriver) {
	slot := s.acquireBoardSlot(job.BoardID)
	slot <- struct{}{}
	defer func() { <-slot }()

	ctx := context.Background()
	job.Status = v1.FlashRunning
	_ = s.repo.Save(job)

	err := driver.Flash(ctx, ports.FlashRequest{
		Transport: cmd.Transport,
		TargetURI: cmd.TargetURI,
		ImagePath: imagePath,
		OffsetHex: cmd.OffsetHex,
		Verify:    cmd.Verify,
	}, func(pct int, msg string) {
		job.Progress = pct
		job.Message = msg
		_ = s.repo.Save(job)
		if s.bus != nil {
			_ = s.bus.Publish(ctx, events.DomainEvent{
				ID:          fmt.Sprintf("evt-%d", time.Now().UnixNano()),
				Topic:       "FlashProgress",
				AggregateID: job.ID,
				OccurredAt:  time.Now().UTC(),
				Payload:     job,
			})
		}
	})

	now := time.Now().UTC()
	job.FinishedAt = &now
	if err != nil {
		job.Status = v1.FlashFailed
		job.Message = err.Error()
		_ = s.repo.Save(job)
		if s.bus != nil {
			_ = s.bus.Publish(ctx, events.DomainEvent{
				ID:          fmt.Sprintf("evt-%d", time.Now().UnixNano()),
				Topic:       "FlashFailed",
				AggregateID: job.ID,
				OccurredAt:  now,
				Payload:     job,
			})
		}
		return
	}

	job.Status = v1.FlashSucceeded
	job.Progress = 100
	job.Message = fmt.Sprintf("Flashed & verified on %s via %s", cmd.TargetURI, cmd.Transport)
	_ = s.repo.Save(job)
	if s.bus != nil {
		_ = s.bus.Publish(ctx, events.DomainEvent{
			ID:          fmt.Sprintf("evt-%d", time.Now().UnixNano()),
			Topic:       "FlashCompleted",
			AggregateID: job.ID,
			OccurredAt:  now,
			Payload:     job,
		})
	}
}

func (s *ServiceImpl) GetFlashJob(_ context.Context, flashID string) (v1.FlashJob, error) {
	return s.repo.Get(flashID)
}

func (s *ServiceImpl) ListFlashJobs(_ context.Context, limit int) ([]v1.FlashJob, error) {
	return s.repo.List(limit)
}