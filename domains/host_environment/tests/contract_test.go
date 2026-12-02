package tests

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/humphrey-de-conqueror/bitforge-engine/domains/host_environment"
	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/host_environment/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/host_environment/repositories"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/secrets"
	secretsv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/secrets/api/v1"
	secretsrepo "github.com/humphrey-de-conqueror/bitforge-engine/domains/secrets/repositories"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/events"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/ports"
)

func TestHostEnvironmentProbeAndCloudRegistration(t *testing.T) {
	ctx := context.Background()
	vault, _ := secretsrepo.NewEncryptedFileVault(filepath.Join(t.TempDir(), "vault.json"), "secret")
	secSvc := secrets.NewService(vault)

	keyRef := secretsv1.SecretRef("secret://ssh/cloud-01")
	_, _ = secSvc.StoreSecret(ctx, secretsv1.StoreSecretCmd{
		Ref:   keyRef,
		Kind:  secretsv1.KindSSHPrivateKey,
		Label: "Cloud Runner",
		Value: []byte("PRIVATE_KEY_DATA"),
	})

	fakeRunner := ports.NewFakeProcessRunner()
	fakeRunner.Binaries["aarch64-linux-gnu-gcc"] = "/usr/bin/aarch64-linux-gnu-gcc"
	fakeRunner.Binaries["dtc"] = "/usr/bin/dtc"
	fakeRunner.Binaries["qemu-system-aarch64"] = "/usr/bin/qemu-system-aarch64"

	bus := events.NewInMemoryBus()
	eventReceived := false
	_, _ = bus.Subscribe("EnvironmentProbed", func(_ context.Context, _ events.DomainEvent) error {
		eventReceived = true
		return nil
	})

	svc := host_environment.NewService(
		repositories.NewInMemoryHostRepo(),
		secSvc,
		func(_ context.Context, _ v1.HostProfile) (ports.ProcessRunner, error) {
			return fakeRunner, nil
		},
		bus,
	)

	cloudHost, err := svc.RegisterHost(ctx, v1.RegisterHostCmd{
		Name:      "GCP Asia Runner",
		Kind:      v1.HostCloudSSH,
		Address:   "203.0.113.42",
		SSHUser:   "builder",
		SSHKeyRef: keyRef,
	})
	if err != nil {
		t.Fatalf("RegisterHost failed: %v", err)
	}

	report, err := svc.ProbeEnvironment(ctx, cloudHost.ID)
	if err != nil {
		t.Fatalf("ProbeEnvironment failed: %v", err)
	}
	if !report.Reachable || !eventReceived {
		t.Fatalf("expected reachable report and EnvironmentProbed event, got %+v", report)
	}
}