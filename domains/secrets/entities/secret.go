package entities

import (
	"errors"
	"strings"
	"time"

	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/secrets/api/v1"
)

type SecretRecord struct {
	Ref        v1.SecretRef
	Kind       v1.SecretKind
	Label      string
	Ciphertext []byte
	CreatedAt  time.Time
}

func ValidateStoreCommand(cmd v1.StoreSecretCmd) error {
	if !strings.HasPrefix(string(cmd.Ref), "secret://") {
		return errors.New("secret ref must start with 'secret://'")
	}
	if len(cmd.Value) == 0 {
		return errors.New("secret value cannot be empty")
	}
	if strings.TrimSpace(cmd.Label) == "" {
		return errors.New("secret label is required")
	}
	return nil
}