package secrets

import (
	"context"
	"time"

	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/secrets/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/secrets/entities"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/secrets/repositories"
)

type ServiceImpl struct {
	vault *repositories.EncryptedFileVault
}

func NewService(vault *repositories.EncryptedFileVault) v1.Service {
	return &ServiceImpl{vault: vault}
}

func (s *ServiceImpl) StoreSecret(_ context.Context, cmd v1.StoreSecretCmd) (v1.SecretMetadata, error) {
	if err := entities.ValidateStoreCommand(cmd); err != nil {
		return v1.SecretMetadata{}, err
	}
	cipherBytes, err := s.vault.Encrypt(cmd.Value)
	if err != nil {
		return v1.SecretMetadata{}, err
	}
	now := time.Now().UTC()
	rec := entities.SecretRecord{
		Ref:        cmd.Ref,
		Kind:       cmd.Kind,
		Label:      cmd.Label,
		Ciphertext: cipherBytes,
		CreatedAt:  now,
	}
	if err := s.vault.Save(rec); err != nil {
		return v1.SecretMetadata{}, err
	}
	return v1.SecretMetadata{
		Ref:       rec.Ref,
		Kind:      rec.Kind,
		Label:     rec.Label,
		CreatedAt: now.Format(time.RFC3339),
	}, nil
}

func (s *ServiceImpl) DeleteSecret(_ context.Context, ref v1.SecretRef) error {
	return s.vault.Delete(ref)
}

func (s *ServiceImpl) ResolveSecretRef(_ context.Context, ref v1.SecretRef) (v1.ResolvedSecret, error) {
	rec, err := s.vault.Get(ref)
	if err != nil {
		return v1.ResolvedSecret{}, err
	}
	plain, err := s.vault.Decrypt(rec.Ciphertext)
	if err != nil {
		return v1.ResolvedSecret{}, err
	}
	return v1.ResolvedSecret{
		Ref:   rec.Ref,
		Kind:  rec.Kind,
		Bytes: plain,
	}, nil
}

func (s *ServiceImpl) ListSecretRefs(_ context.Context) ([]v1.SecretMetadata, error) {
	recs, err := s.vault.List()
	if err != nil {
		return nil, err
	}
	out := make([]v1.SecretMetadata, 0, len(recs))
	for _, r := range recs {
		out = append(out, v1.SecretMetadata{
			Ref:       r.Ref,
			Kind:      r.Kind,
			Label:     r.Label,
			CreatedAt: r.CreatedAt.Format(time.RFC3339),
		})
	}
	return out, nil
}