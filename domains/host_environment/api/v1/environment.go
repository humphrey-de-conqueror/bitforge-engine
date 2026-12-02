package v1

import (
	"context"
	secretsv1 "github.com/humphrey-de-conqueror/bitforge-backend/domains/secrets/api/v1"
)

type HostKind string

const (
	HostLocalhost HostKind = "localhost"
	HostCloudSSH  HostKind = "cloud_ssh"
)

type HostProfile struct {
	ID             string              `json:"id"`
	Name           string              `json:"name"`
	Kind           HostKind            `json:"kind"`
	Address        string              `json:"address"` // "localhost", IPv4/IPv6, or domain
	SSHPort        int                 `json:"ssh_port,omitempty"`
	SSHUser        string              `json:"ssh_user,omitempty"`
	SSHKeyRef      secretsv1.SecretRef `json:"ssh_key_ref,omitempty"`
	ContainerImage string              `json:"container_image,omitempty"` // Optional reproducible build container
}

type RegisterHostCmd struct {
	Name           string              `json:"name"`
	Kind           HostKind            `json:"kind"`
	Address        string              `json:"address"`
	SSHPort        int                 `json:"ssh_port,omitempty"`
	SSHUser        string              `json:"ssh_user,omitempty"`
	SSHKeyRef      secretsv1.SecretRef `json:"ssh_key_ref,omitempty"`
	ContainerImage string              `json:"container_image,omitempty"`
}

type ToolProbe struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Category  string `json:"category"`
	Available bool   `json:"available"`
	Version   string `json:"version"`
	Location  string `json:"location"`
}

type EnvironmentReport struct {
	HostID          string      `json:"host_id"`
	HostKind        HostKind    `json:"host_kind"`
	Reachable       bool        `json:"reachable"`
	ContainerReady  bool        `json:"container_ready"`
	Probes          []ToolProbe `json:"probes"`
	ProbedAtRFC3339 string      `json:"probed_at"`
}

// HostConnectionSpec is consumed by build_pipeline to execute commands on the chosen host.
type HostConnectionSpec struct {
	HostProfile
	WorkspaceRoot string `json:"workspace_root"`
}

type Service interface {
	RegisterHost(ctx context.Context, cmd RegisterHostCmd) (HostProfile, error)
	ListHosts(ctx context.Context) ([]HostProfile, error)
	ProbeEnvironment(ctx context.Context, hostID string) (EnvironmentReport, error)
	GetHostConnectionSpec(ctx context.Context, hostID string) (HostConnectionSpec, error)
}