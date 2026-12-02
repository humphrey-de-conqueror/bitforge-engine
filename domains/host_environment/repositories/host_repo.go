package repositories

import (
	"errors"
	"sync"

	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/host_environment/api/v1"
)

type HostRepository interface {
	Save(host v1.HostProfile) error
	Get(id string) (v1.HostProfile, error)
	List() ([]v1.HostProfile, error)
}

type InMemoryHostRepo struct {
	mu    sync.RWMutex
	hosts map[string]v1.HostProfile
}

func NewInMemoryHostRepo() *InMemoryHostRepo {
	return &InMemoryHostRepo{
		hosts: map[string]v1.HostProfile{
			"localhost": {
				ID:      "localhost",
				Name:    "Local Workstation",
				Kind:    v1.HostLocalhost,
				Address: "localhost",
			},
		},
	}
}

func (r *InMemoryHostRepo) Save(host v1.HostProfile) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.hosts[host.ID] = host
	return nil
}

func (r *InMemoryHostRepo) Get(id string) (v1.HostProfile, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	h, ok := r.hosts[id]
	if !ok {
		return v1.HostProfile{}, errors.New("host profile not found")
	}
	return h, nil
}

func (r *InMemoryHostRepo) List() ([]v1.HostProfile, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]v1.HostProfile, 0, len(r.hosts))
	for _, h := range r.hosts {
		out = append(out, h)
	}
	return out, nil
}