package repositories

import (
	"errors"
	"sync"

	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/artifacts/api/v1"
)

type ArtifactRepository interface {
	Save(manifest v1.ArtifactManifest) error
	Get(id string) (v1.ArtifactManifest, error)
	List() ([]v1.ArtifactManifest, error)
}

type InMemoryArtifactRepo struct {
	mu    sync.RWMutex
	items map[string]v1.ArtifactManifest
	order []string
}

func NewInMemoryArtifactRepo() *InMemoryArtifactRepo {
	return &InMemoryArtifactRepo{
		items: make(map[string]v1.ArtifactManifest),
	}
}

func (r *InMemoryArtifactRepo) Save(m v1.ArtifactManifest) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.items[m.ID]; !ok {
		r.order = append([]string{m.ID}, r.order...)
	}
	r.items[m.ID] = m
	return nil
}

func (r *InMemoryArtifactRepo) Get(id string) (v1.ArtifactManifest, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	m, ok := r.items[id]
	if !ok {
		return v1.ArtifactManifest{}, errors.New("artifact not found")
	}
	return m, nil
}

func (r *InMemoryArtifactRepo) List() ([]v1.ArtifactManifest, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]v1.ArtifactManifest, 0, len(r.order))
	for _, id := range r.order {
		out = append(out, r.items[id])
	}
	return out, nil
}