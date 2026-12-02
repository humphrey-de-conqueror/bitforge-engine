package host_environment

import (
	"context"
	"fmt"
	"time"

	v1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/host_environment/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/host_environment/infrastructure"
	"github.com/humphrey-de-conqueror/bitforge-engine/domains/host_environment/repositories"
	secretsv1 "github.com/humphrey-de-conqueror/bitforge-engine/domains/secrets/api/v1"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/events"
	"github.com/humphrey-de-conqueror/bitforge-engine/shared/ports"
)

type ServiceImpl struct {
	repo          repositories.HostRepository
	secretsSvc    secretsv1.Service
	runnerFactory func(ctx context.Context, host v1.HostProfile) (ports.ProcessRunner, error)
	bus           events.Publisher
}

func NewService(
	repo repositories.HostRepository,
	secretsSvc secretsv1.Service,
	runnerFactory func(ctx context.Context, host v1.HostProfile) (ports.ProcessRunner, error),
	bus events.Publisher,
) v1.Service {
	return &ServiceImpl{
		repo:          repo,
		secretsSvc:    secretsSvc,
		runnerFactory: runnerFactory,
		bus:           bus,
	}
}

func (s *ServiceImpl) RegisterHost(_ context.Context, cmd v1.RegisterHostCmd) (v1.HostProfile, error) {
	id := fmt.Sprintf("host-%d", time.Now().UnixNano())
	if cmd.Kind == v1.HostLocalhost {
		id = "localhost"
	}
	port := cmd.SSHPort
	if cmd.Kind == v1.HostCloudSSH && port == 0 {
		port = 22
	}
	profile := v1.HostProfile{
		ID:             id,
		Name:           cmd.Name,
		Kind:           cmd.Kind,
		Address:        cmd.Address,
		SSHPort:        port,
		SSHUser:        cmd.SSHUser,
		SSHKeyRef:      cmd.SSHKeyRef,
		ContainerImage: cmd.ContainerImage,
	}
	if err := s.repo.Save(profile); err != nil {
		return v1.HostProfile{}, err
	}
	return profile, nil
}

func (s *ServiceImpl) ListHosts(_ context.Context) ([]v1.HostProfile, error) {
	return s.repo.List()
}

func (s *ServiceImpl) ProbeEnvironment(ctx context.Context, hostID string) (v1.EnvironmentReport, error) {
	host, err := s.repo.Get(hostID)
	if err != nil {
		return v1.EnvironmentReport{}, err
	}
	if host.Kind == v1.HostCloudSSH && host.SSHKeyRef != "" {
		if _, err := s.secretsSvc.ResolveSecretRef(ctx, host.SSHKeyRef); err != nil {
			return v1.EnvironmentReport{}, fmt.Errorf("failed to resolve SSH key ref %s: %w", host.SSHKeyRef, err)
		}
	}

	runner, err := s.runnerFactory(ctx, host)
	if err != nil {
		return v1.EnvironmentReport{
			HostID:          host.ID,
			HostKind:        host.Kind,
			Reachable:       false,
			ProbedAtRFC3339: time.Now().UTC().Format(time.RFC3339),
		}, nil
	}

	probes, containerReady := infrastructure.ProbeWithRunner(ctx, runner)
	report := v1.EnvironmentReport{
		HostID:          host.ID,
		HostKind:        host.Kind,
		Reachable:       true,
		ContainerReady:  containerReady,
		Probes:          probes,
		ProbedAtRFC3339: time.Now().UTC().Format(time.RFC3339),
	}

	if s.bus != nil {
		_ = s.bus.Publish(ctx, events.DomainEvent{
			ID:          fmt.Sprintf("evt-%d", time.Now().UnixNano()),
			Topic:       "EnvironmentProbed",
			AggregateID: host.ID,
			OccurredAt:  time.Now().UTC(),
			Payload:     report,
		})
	}
	return report, nil
}

func (s *ServiceImpl) GetHostConnectionSpec(_ context.Context, hostID string) (v1.HostConnectionSpec, error) {
	host, err := s.repo.Get(hostID)
	if err != nil {
		return v1.HostConnectionSpec{}, err
	}
	ws := "/tmp/bitforge-workspaces"
	if host.Kind == v1.HostCloudSSH {
		ws = "/var/tmp/bitforge-workspaces"
	}
	return v1.HostConnectionSpec{
		HostProfile:   host,
		WorkspaceRoot: ws,
	}, nil
}