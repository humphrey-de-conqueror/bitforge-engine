package repositories

import (
	"errors"
	"sync"

	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/project/api/v1"
)

type ProjectRepository interface {
	Save(p v1.ProjectProfile) error
	Get(id string) (v1.ProjectProfile, error)
	List() ([]v1.ProjectProfile, error)
}

type InMemoryProjectRepo struct {
	mu       sync.RWMutex
	projects map[string]v1.ProjectProfile
}

func NewInMemoryProjectRepo() *InMemoryProjectRepo {
	return &InMemoryProjectRepo{
		projects: make(map[string]v1.ProjectProfile),
	}
}

func (r *InMemoryProjectRepo) Save(p v1.ProjectProfile) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.projects[p.ID] = p
	return nil
}

func (r *InMemoryProjectRepo) Get(id string) (v1.ProjectProfile, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.projects[id]
	if !ok {
		return v1.ProjectProfile{}, errors.New("project profile not found")
	}
	return p, nil
}

func (r *InMemoryProjectRepo) List() ([]v1.ProjectProfile, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]v1.ProjectProfile, 0, len(r.projects))
	for _, p := range r.projects {
		out = append(out, p)
	}
	return out, nil
}