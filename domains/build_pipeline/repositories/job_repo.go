package repositories

import (
	"errors"
	"sync"

	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/build_pipeline/api/v1"
)

type JobRepository interface {
	Save(job v1.BuildJob) error
	Get(id string) (v1.BuildJob, error)
	List(limit int) ([]v1.BuildJob, error)
}

type InMemoryJobRepo struct {
	mu   sync.RWMutex
	jobs map[string]v1.BuildJob
	order []string
}

func NewInMemoryJobRepo() *InMemoryJobRepo {
	return &InMemoryJobRepo{
		jobs: make(map[string]v1.BuildJob),
	}
}

func (r *InMemoryJobRepo) Save(job v1.BuildJob) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.jobs[job.ID]; !exists {
		r.order = append([]string{job.ID}, r.order...)
	}
	r.jobs[job.ID] = job
	return nil
}

func (r *InMemoryJobRepo) Get(id string) (v1.BuildJob, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	j, ok := r.jobs[id]
	if !ok {
		return v1.BuildJob{}, errors.New("build job not found")
	}
	return j, nil
}

func (r *InMemoryJobRepo) List(limit int) ([]v1.BuildJob, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if limit <= 0 || limit > len(r.order) {
		limit = len(r.order)
	}
	out := make([]v1.BuildJob, 0, limit)
	for _, id := range r.order[:limit] {
		out = append(out, r.jobs[id])
	}
	return out, nil
}