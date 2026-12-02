package project

import (
	"context"
	"fmt"
	"time"

	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/project/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/project/entities"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/project/repositories"
	catalogv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/stack_catalog/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/events"
)

type ServiceImpl struct {
	repo       repositories.ProjectRepository
	catalogSvc catalogv1.Service
	bus        events.Publisher
}

func NewService(repo repositories.ProjectRepository, catalogSvc catalogv1.Service, bus events.Publisher) v1.Service {
	return &ServiceImpl{repo: repo, catalogSvc: catalogSvc, bus: bus}
}

func (s *ServiceImpl) SaveProjectProfile(_ context.Context, profile v1.ProjectProfile) (v1.ProjectProfile, error) {
	if profile.ID == "" {
		profile.ID = fmt.Sprintf("proj-%d", time.Now().UnixNano())
	}
	profile.UpdatedAt = time.Now().UTC()
	if err := s.repo.Save(profile); err != nil {
		return v1.ProjectProfile{}, err
	}
	return profile, nil
}

func (s *ServiceImpl) GetProjectProfile(_ context.Context, projectID string) (v1.ProjectProfile, error) {
	return s.repo.Get(projectID)
}

func (s *ServiceImpl) ListProjectProfiles(_ context.Context) ([]v1.ProjectProfile, error) {
	return s.repo.List()
}

func (s *ServiceImpl) ResolveBuildSpec(ctx context.Context, projectID string) (v1.BuildSpecSnapshot, error) {
	profile, err := s.repo.Get(projectID)
	if err != nil {
		return v1.BuildSpecSnapshot{}, err
	}
	board, err := s.catalogSvc.GetBoardSpec(ctx, profile.BoardID)
	if err != nil {
		return v1.BuildSpecSnapshot{}, err
	}
	stack, err := s.catalogSvc.GetStackPlugin(ctx, profile.StackPluginID)
	if err != nil {
		return v1.BuildSpecSnapshot{}, err
	}

	snap := entities.BuildSnapshot(profile, board, stack)
	if s.bus != nil {
		_ = s.bus.Publish(ctx, events.DomainEvent{
			ID:          fmt.Sprintf("evt-%d", time.Now().UnixNano()),
			Topic:       "BuildSpecResolved",
			AggregateID: snap.SnapshotID,
			OccurredAt:  time.Now().UTC(),
			Payload:     snap,
		})
	}
	return snap, nil
}