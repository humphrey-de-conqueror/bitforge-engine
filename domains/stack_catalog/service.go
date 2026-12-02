package stack_catalog

import (
	"context"

	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/stack_catalog/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/stack_catalog/repositories"
)

type ServiceImpl struct {
	repo repositories.CatalogRepository
}

func NewService(repo repositories.CatalogRepository) v1.Service {
	return &ServiceImpl{repo: repo}
}

func (s *ServiceImpl) ListBoards(_ context.Context) ([]v1.BoardSpec, error) {
	return s.repo.AllBoards(), nil
}

func (s *ServiceImpl) GetBoardSpec(_ context.Context, boardID string) (v1.BoardSpec, error) {
	return s.repo.FindBoard(boardID)
}

func (s *ServiceImpl) ListStackPlugins(_ context.Context) ([]v1.StackPlugin, error) {
	return s.repo.AllPlugins(), nil
}

func (s *ServiceImpl) GetStackPlugin(_ context.Context, pluginID string) (v1.StackPlugin, error) {
	return s.repo.FindPlugin(pluginID)
}