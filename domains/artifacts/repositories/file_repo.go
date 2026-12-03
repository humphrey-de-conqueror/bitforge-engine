package repositories

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"

	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/artifacts/api/v1"
)

// FileArtifactRepo persists ArtifactManifest records to a local JSON file alongside binary payloads.
type FileArtifactRepo struct {
	mu       sync.RWMutex
	filePath string
	items    map[string]v1.ArtifactManifest
}

func NewFileArtifactRepo(filePath string) (*FileArtifactRepo, error) {
	if err := os.MkdirAll(filepath.Dir(filePath), 0o755); err != nil {
		return nil, err
	}
	r := &FileArtifactRepo{
		filePath: filePath,
		items:    make(map[string]v1.ArtifactManifest),
	}
	raw, err := os.ReadFile(filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return r, nil
		}
		return nil, err
	}
	var list []v1.ArtifactManifest
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	for _, m := range list {
		r.items[m.ID] = m
	}
	return r, nil
}

func (r *FileArtifactRepo) Save(m v1.ArtifactManifest) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.items[m.ID] = m
	return r.flushLocked()
}

func (r *FileArtifactRepo) Get(id string) (v1.ArtifactManifest, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	m, ok := r.items[id]
	if !ok {
		return v1.ArtifactManifest{}, errors.New("artifact not found: " + id)
	}
	return m, nil
}

func (r *FileArtifactRepo) List() ([]v1.ArtifactManifest, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]v1.ArtifactManifest, 0, len(r.items))
	for _, m := range r.items {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	return out, nil
}

func (r *FileArtifactRepo) flushLocked() error {
	list := make([]v1.ArtifactManifest, 0, len(r.items))
	for _, m := range r.items {
		list = append(list, m)
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp := r.filePath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, r.filePath)
}