package tests

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/humphrey-de-conqueror/bitforge-engine/domains/secrets"
	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/secrets/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/secrets/repositories"
)

func TestSecretsContractAndEncryption(t *testing.T) {
	vaultPath := filepath.Join(t.TempDir(), "vault.json")
	vault, err := repositories.NewEncryptedFileVault(vaultPath, "test-master-key")
	if err != nil {
		t.Fatalf("failed to create vault: %v", err)
	}

	var svc v1.Service = secrets.NewService(vault)
	ctx := context.Background()

	ref := v1.SecretRef("secret://ssh/cloud-runner")
	_, err = svc.StoreSecret(ctx, v1.StoreSecretCmd{
		Ref:   ref,
		Kind:  v1.KindSSHPrivateKey,
		Label: "Cloud Runner Key",
		Value: []byte("-----BEGIN OPENSSH PRIVATE KEY-----\nSECRET_MATERIAL"),
	})
	if err != nil {
		t.Fatalf("StoreSecret failed: %v", err)
	}

	resolved, err := svc.ResolveSecretRef(ctx, ref)
	if err != nil {
		t.Fatalf("ResolveSecretRef failed: %v", err)
	}
	if string(resolved.Bytes) != "-----BEGIN OPENSSH PRIVATE KEY-----\nSECRET_MATERIAL" {
		t.Fatalf("unexpected decrypted secret: %q", string(resolved.Bytes))
	}
}