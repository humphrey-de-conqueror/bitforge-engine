package repositories

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"

	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/secrets/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/secrets/entities"
)

type VaultRepository interface {
	Save(rec entities.SecretRecord) error
	Get(ref v1.SecretRef) (entities.SecretRecord, error)
	Delete(ref v1.SecretRef) error
	List() ([]entities.SecretRecord, error)
}

// EncryptedFileVault stores secrets encrypted at rest using AES-256-GCM.
type EncryptedFileVault struct {
	mu       sync.RWMutex
	filePath string
	key      [32]byte
}

func NewEncryptedFileVault(filePath, masterPassphrase string) (*EncryptedFileVault, error) {
	if err := os.MkdirAll(filepath.Dir(filePath), 0o700); err != nil {
		return nil, err
	}
	return &EncryptedFileVault{
		filePath: filePath,
		key:      sha256.Sum256([]byte(masterPassphrase)),
	}, nil
}

func (v *EncryptedFileVault) Encrypt(plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(v.key[:])
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plaintext, nil), nil
}

func (v *EncryptedFileVault) Decrypt(ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(v.key[:])
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(ciphertext) < gcm.NonceSize() {
		return nil, errors.New("corrupted secret ciphertext")
	}
	nonce, data := ciphertext[:gcm.NonceSize()], ciphertext[gcm.NonceSize():]
	return gcm.Open(nil, nonce, data, nil)
}

func (v *EncryptedFileVault) loadAll() (map[v1.SecretRef]entities.SecretRecord, error) {
	records := make(map[v1.SecretRef]entities.SecretRecord)
	raw, err := os.ReadFile(v.filePath)
	if errors.Is(err, os.ErrNotExist) {
		return records, nil
	}
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return records, nil
	}
	err = json.Unmarshal(raw, &records)
	return records, err
}

func (v *EncryptedFileVault) writeAll(records map[v1.SecretRef]entities.SecretRecord) error {
	raw, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(v.filePath, raw, 0o600)
}

func (v *EncryptedFileVault) Save(rec entities.SecretRecord) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	records, err := v.loadAll()
	if err != nil {
		return err
	}
	records[rec.Ref] = rec
	return v.writeAll(records)
}

func (v *EncryptedFileVault) Get(ref v1.SecretRef) (entities.SecretRecord, error) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	records, err := v.loadAll()
	if err != nil {
		return entities.SecretRecord{}, err
	}
	rec, ok := records[ref]
	if !ok {
		return entities.SecretRecord{}, errors.New("secret ref not found")
	}
	return rec, nil
}

func (v *EncryptedFileVault) Delete(ref v1.SecretRef) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	records, err := v.loadAll()
	if err != nil {
		return err
	}
	delete(records, ref)
	return v.writeAll(records)
}

func (v *EncryptedFileVault) List() ([]entities.SecretRecord, error) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	records, err := v.loadAll()
	if err != nil {
		return nil, err
	}
	out := make([]entities.SecretRecord, 0, len(records))
	for _, r := range records {
		out = append(out, r)
	}
	return out, nil
}