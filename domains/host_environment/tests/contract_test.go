package tests

import (
	"context"
	"errors"
	"testing"

	"github.com/humphrey-de-conqueror/bitforge-engine/domains/host_environment"
	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/host_environment/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/host_environment/repositories"
	secretsv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/secrets/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/events"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/ports"
)

type stubSecretsAPI struct {
	items map[secretsv1.SecretRef][]byte
}

func (s *stubSecretsAPI) StoreSecret(_ context.Context, cmd secretsv1.StoreSecretCmd) (secretsv1.SecretMetadata, error) {
	s.items[cmd.Ref] = cmd.Value
	return secretsv1.SecretMetadata{Ref: cmd.Ref, Kind: cmd.Kind, Label: cmd.Label}, nil
}
func (s *stubSecretsAPI) DeleteSecret(_ context.Context, ref secretsv1.SecretRef) error {
	delete(s.items, ref)
	return nil
}
func (s *stubSecretsAPI) ResolveSecretRef(_ context.Context, ref secretsv1.SecretRef) (secretsv1.ResolvedSecret, error) {
	val, ok := s.items[ref]
	if !ok {
		return secretsv1.ResolvedSecret{}, errors.New("secret not found")
	}
	return secretsv1.ResolvedSecret{Ref: ref, Bytes: val}, nil
}
func (s *stubSecretsAPI) ListSecretRefs(_ context.Context) ([]secretsv1.SecretMetadata, error) {
	return nil, nil
}

func TestHostEnvironmentProbeAndCloudRegistration(t *testing.T) {
	ctx := context.Background()
	secAPI := &stubSecretsAPI{items: map[secretsv1.SecretRef][]byte{}}

	keyRef := secretsv1.SecretRef("secret://ssh/cloud-01")
	_, _ = secAPI.StoreSecret(ctx, secretsv1.StoreSecretCmd{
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
		secAPI,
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