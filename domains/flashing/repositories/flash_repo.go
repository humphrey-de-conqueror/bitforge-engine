package repositories

import (
	"errors"
	"sync"

	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/flashing/api/v1"
)

type FlashRepository interface {
	Save(job v1.FlashJob) error
	Get(id string) (v1.FlashJob, error)
	List(limit int) ([]v1.FlashJob, error)
}

type InMemoryFlashRepo struct {
	mu    sync.RWMutex
	jobs  map[string]v1.FlashJob
	order []string
}

func NewInMemoryFlashRepo() *InMemoryFlashRepo {
	return &InMemoryFlashRepo{jobs: make(map[string]v1.FlashJob)}
}

func (r *InMemoryFlashRepo) Save(job v1.FlashJob) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.jobs[job.ID]; !ok {
		r.order = append([]string{job.ID}, r.order...)
	}
	r.jobs[job.ID] = job
	return nil
}

func (r *InMemoryFlashRepo) Get(id string) (v1.FlashJob, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	j, ok := r.jobs[id]
	if !ok {
		return v1.FlashJob{}, errors.New("flash job not found")
	}
	return j, nil
}

func (r *InMemoryFlashRepo) List(limit int) ([]v1.FlashJob, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if limit <= 0 || limit > len(r.order) {
		limit = len(r.order)
	}
	out := make([]v1.FlashJob, 0, limit)
	for _, id := range r.order[:limit] {
		out = append(out, r.jobs[id])
	}
	return out, nil
}